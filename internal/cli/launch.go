package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/irgipaulius/cogs/internal/cli/ux"
	"github.com/irgipaulius/cogs/pkg/appbuild"
	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/buildenv"
	"github.com/irgipaulius/cogs/pkg/launch"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

func cmdLaunch(args []string) error {
	flags, err := parseLaunchFlags(args)
	if err != nil {
		return err
	}
	return runLaunch(flags)
}

func runLaunch(flags launchFlags) error {
	abs, err := resolveLaunchProjectDir(flags.dir)
	if err != nil {
		return err
	}
	m, err := launch.Load(abs)
	if err != nil {
		return fmt.Errorf("launch: %w", err)
	}
	resolveListen(abs, &m)
	wsRoot, _, _ := workspace.FindRoot(abs)

	if !flags.quick {
		if err := ensureWranglerLogin(wsRoot); err != nil {
			return err
		}
	}

	envPath := filepath.Join(abs, ".env")
	var pageHost, apiHost, domain string
	if !flags.pickZone {
		pageHost, apiHost, _ = hostsFromEnv(envPath)
		if pageHost != "" && m.Zone != "" && zoneFromPageHost(pageHost) != m.Zone {
			fmt.Printf("\n.env zone %s does not match cogs.app.toml zone %s — using the toml zone\n", zoneFromPageHost(pageHost), m.Zone)
			pageHost, apiHost = "", ""
		}
		if pageHost != "" {
			domain = zoneFromPageHost(pageHost)
			fmt.Println("\nReusing hostnames from .env:")
			fmt.Println("  UI :", pageHost)
			fmt.Println("  API:", apiHost)
		}
	}
	if pageHost == "" {
		var err error
		if m.Zone != "" {
			domain = m.Zone
		} else if flags.yes || !stdinIsInteractive() {
			domain, err = onlyCloudflareZone()
			if err != nil {
				return fmt.Errorf("%w — set zone in cogs.app.toml (cogs doctor)", err)
			}
		} else {
			domain, err = pickCloudflareZone()
			if err != nil {
				return err
			}
		}
		domain = strings.TrimSpace(domain)
		if domain == "" {
			return fmt.Errorf("zone is required — add a site at dash.cloudflare.com or use cogs launch --skip-pages --skip-tunnel for local-only")
		}
		pageHost = m.PageSubdomain + "." + domain
		apiHost = m.APISubdomain + "." + domain
		if m.IsCombined() {
			apiHost = pageHost
		}
		fmt.Println("\nPlanned hostnames:")
		if m.IsCombined() {
			fmt.Println("  Admin:", pageHost)
		} else {
			fmt.Println("  UI :", pageHost)
			fmt.Println("  API:", apiHost)
		}
	}

	if flags.quick {
		fmt.Println("\nQuick redeploy — UI + Worker assets + migrate + backend release (skipping D1/R2/tunnel/DNS provisioning)")
	} else {
		explainLaunchNetworking(m, pageHost, apiHost)
	}
	if !flags.quick && m.Attachments {
		explainBlobStorage(abs, m)
	}

	if !flags.yes && !globals.Yes {
		ok, err := askYesNo("Continue?", true)
		if err != nil || !ok {
			return nil
		}
	}

	if m.IsCombined() {
		if err := ensureAdminInitialized(abs); err != nil {
			return err
		}
		wsRoot, _, err := workspace.FindRoot(abs)
		if err == nil {
			_ = startSupervisorBackground(wsRoot)
		}
	}

	if globals.DryRun {
		ux.Plan("launch dry-run", []string{
			"listen: " + listenAddr(m.BindHost, m.Port),
			"UI: https://" + pageHost,
			"API: https://" + apiHost,
			"quick: " + fmt.Sprint(flags.quick),
		})
		return nil
	}

	if m.IsCombined() {
		if err := ensureAdminEnv(envPath, m, pageHost); err != nil {
			return err
		}
	} else if err := ensureEnv(envPath, m, pageHost, apiHost); err != nil {
		return err
	}
	if !m.IsCombined() {
		if err := ensureBlobStorage(abs); err != nil {
			return err
		}
	}

	if !flags.quick && needsPublicHostnames(flags.skipPages, flags.skipTunnel) {
		if err := ensureLaunchDNSPrerequisite(abs, domain); err != nil {
			return err
		}
	}

	if !flags.quick && !m.IsCombined() && strings.TrimSpace(m.D1Name) != "" {
		fmt.Println("\n→ Cloudflare D1 (edge read replica)")
		_ = wranglerTryCreate(wsRoot, "d1", "create", m.D1Name)

		if m.Attachments && m.R2Bucket != "" {
			fmt.Println("→ R2 bucket (optional — edge sync via cogs sync; local COGS_BLOB_DIR by default)")
			_ = wranglerTryCreate(wsRoot, "r2", "bucket", "create", m.R2Bucket)
		}
	}

	if !flags.quick {
		if !flags.skipTunnel {
			fmt.Println("→ Tunnel (create + ingress + API DNS)")
			_ = wranglerTryCreate(wsRoot, "tunnel", "create", m.TunnelName)
		}
	}

	if !flags.skipUIBuild {
		if err := buildLaunchFrontend(abs, flags.quick); err != nil {
			return err
		}
	}

	if !flags.skipPages && !m.IsCombined() {
		_ = appbuild.RestoreTrackedUIArtifacts(abs, m.PagesDir)
		if err := appbuild.WritePageConfig(abs, pageHost, apiHost, m); err != nil {
			return err
		}
		appCfg, _ := appcfg.Load(abs)
		if appCfg.DeployMode != appcfg.DeployPull {
			fmt.Println("→ Worker static assets deploy")
			if err := deployWorkerStaticAssets(abs, pageHost, m); err != nil {
				return err
			}
		}
	}

	if !flags.quick && needsPublicHostnames(flags.skipPages, flags.skipTunnel) {
		if m.IsCombined() {
			fmt.Println("→ Admin hostname (tunnel ingress + DNS)")
			if err := configureCombinedHost(abs, m, pageHost); err != nil {
				return fmt.Errorf("admin hostname: %w", err)
			}
		} else if needsSplitAPIDNS(flags.skipPages, flags.skipTunnel) {
			fmt.Println("→ API hostname (tunnel ingress + DNS)")
			if err := configureSplitPublicHosts(abs, m, apiHost); err != nil {
				return fmt.Errorf("public hostnames: %w\nRe-run after fixing DNS, or: cogs tunnel fix --dir %s", err, abs)
			}
		}
	}

	fmt.Println("\n→ SQLite migrate + Go server")
	if !flags.quick {
		if err := ensureGoModTidy(abs); err != nil {
			return err
		}
	}
	if m.IsCombined() {
		if err := ensureAdminInitialized(abs); err != nil {
			return err
		}
	} else if err := runAppBinary(abs, "migrate", "-env", ".env"); err != nil {
		return err
	}

	// Full launch: stop tunnel/API before cutover. Quick redeploy builds first, then swaps below.
	if !flags.quick && !flags.skipTunnel {
		_ = stopTunnel(abs, m.TunnelName)
		stopApp(abs)
	}

	ux.Title("Running locally")
	ux.Info("API listen " + listenAddr(m.BindHost, m.Port))
	if flags.skipTunnel {
		fmt.Println("Tunnel skipped (--skip-tunnel); API is local only.")
	} else {
		fmt.Printf("Public API (when tunnel is up): https://%s\n", apiHost)
	}
	if !flags.skipPages {
		fmt.Printf("Public UI: https://%s\n", pageHost)
	}

	if flags.quick {
		if err := deployBackendQuick(abs, m, "redeploy"); err != nil {
			return err
		}
	} else {
		switch flags.serveMode {
		case serveSkip:
			ux.OK("skipped API serve (--no-serve)")
		case serveBackground:
			if err := startAppBackground(abs); err != nil {
				return err
			}
		case serveForeground:
			if err := startAppBackground(abs); err != nil {
				return err
			}
		}
	}

	appCfg, _ := appcfg.Load(abs)
	if !flags.quick && !m.IsCombined() && appCfg.DeployMode == appcfg.DeployPull {
		setupPullModeBuildsBestEffort(abs, appCfg, pageHost, apiHost)
	}

	if !flags.skipTunnel && !flags.noTunnelBG {
		ux.Step("Starting Cloudflare tunnel in background (via npx wrangler)…")
		if err := startTunnelBackground(abs, m.TunnelName); err != nil {
			ux.Warn(fmt.Sprintf("tunnel: %v — retry: cogs tunnel start %s", err, m.TunnelName))
		}
	} else if !flags.skipTunnel {
		ux.Info(fmt.Sprintf("Start tunnel when ready: cogs tunnel start %s", m.TunnelName))
	}

	if !globals.DryRun {
		wsRoot, _, _ := workspace.FindRoot(abs)
		action := "launch"
		if flags.quick {
			action = "redeploy"
		}
		recordLaunchDeploy(wsRoot, abs, action, m, pageHost, apiHost)
	}
	return nil
}

func ensureEnv(path string, m launch.Manifest, pageHost, apiHost string) error {
	if _, err := os.Stat(path); err == nil {
		ux.Info("Using existing .env")
		if err := setEnvKey(path, "COGS_LISTEN", listenAddr(m.BindHost, m.Port)); err != nil {
			return err
		}
		return appendEnvKeys(path, map[string]string{
			"COGS_PUBLIC_PAGE_ORIGIN": "https://" + pageHost,
			"COGS_PUBLIC_API_URL":     "https://" + apiHost,
			"COGS_OBS":                "file",
			"COGS_BLOB_STORE":         "fs",
			"COGS_BLOB_DIR":           "data/blobs",
		})
	}
	secret, _ := randomHex(32)
	content := fmt.Sprintf(`COGS_LISTEN=%s
COGS_DB_PATH=data/todo.db
COGS_SESSION_SECRET=%s
COGS_PUBLIC_PAGE_ORIGIN=https://%s
COGS_PUBLIC_API_URL=https://%s
COGS_BLOB_STORE=fs
COGS_BLOB_DIR=data/blobs
COGS_MAX_UPLOAD_BYTES=%d
# Optional R2 (only if COGS_BLOB_STORE=r2 or cogs sync to edge):
COGS_R2_BUCKET=%s
COGS_R2_ACCOUNT_ID=
COGS_R2_ACCESS_KEY_ID=
COGS_R2_SECRET_ACCESS_KEY=
COGS_D1_ACCOUNT_ID=
COGS_D1_DATABASE_ID=
COGS_D1_API_TOKEN=
COGS_OBS=file
COGS_OBS_LOG=
`, listenAddr(m.BindHost, m.Port), secret, pageHost, apiHost, m.MaxUploadBytes, m.R2Bucket)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return err
	}
	fmt.Println("Wrote", path)
	return nil
}

func setEnvKey(path, key, value string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	prefix := key + "="
	found := false
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			lines[i] = prefix + value
			found = true
			break
		}
	}
	if !found {
		lines = append(lines, prefix+value)
	}
	out := strings.Join(lines, "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return os.WriteFile(path, []byte(out), 0o600)
}

func appendEnvKeys(path string, kv map[string]string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := string(b)
	for k, v := range kv {
		if strings.Contains(lines, k+"=") {
			continue
		}
		lines += fmt.Sprintf("%s=%s\n", k, v)
	}
	return os.WriteFile(path, []byte(lines), 0o600)
}

func writePageConfig(path, pageHost, apiHost string, m launch.Manifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	extra := ""
	if strings.Contains(m.Name, "todo") {
		extra = "  localKey: \"cogs_todo_v1\",\n  offlineQueueKey: \"cogs_todo_offline_v1\",\n"
	}
	if b, err := os.ReadFile(path); err == nil && configDeclares(string(b), pageHost, apiHost) {
		return nil
	}
	body := fmt.Sprintf(`// Generated from cogs.app.toml — do not hand-edit.
window.COGS_CONFIG = {
  pageOrigin: "https://%s",
  apiBase: "https://%s",
%s};
`, pageHost, apiHost, extra)
	return os.WriteFile(path, []byte(body), 0o644)
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func runGo(dir string, args ...string) error {
	wsRoot, _, _ := workspace.FindRoot(dir)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	env, err := buildenv.EnvForBuild(wsRoot, dir, os.Environ())
	if err != nil {
		return err
	}
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
