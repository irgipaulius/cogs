package reconcile

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/irgipaulius/cogs/pkg/appadd"
	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/appinstall"
	"github.com/irgipaulius/cogs/pkg/apppath"
	"github.com/irgipaulius/cogs/pkg/cfprovision"
	"github.com/irgipaulius/cogs/pkg/deploy"
	"github.com/irgipaulius/cogs/pkg/gitconfig"
	"github.com/irgipaulius/cogs/pkg/githubauth"
	"github.com/irgipaulius/cogs/pkg/gomod"
	"github.com/irgipaulius/cogs/pkg/launch"
	"github.com/irgipaulius/cogs/pkg/release"
	"github.com/irgipaulius/cogs/pkg/state"
)

// Options controls one reconcile run.
type Options struct {
	Commit       string
	ForceRebuild bool
	FollowBranch bool     // manual Redeploy/Retry: origin/<branch> tip, not the pin
	StagesOnly   []string // empty = all
}

// Run executes the reconcile pipeline for one app.
func Run(ctx context.Context, st *state.Store, appID string, opts Options) error {
	app, err := st.GetApp(appID)
	if err != nil {
		return err
	}
	unlock, err := lockApp(st.WSRoot(), appID)
	if err != nil {
		return err
	}
	defer unlock()

	logPath := filepath.Join(st.WSRoot(), ".cogs", "logs", "reconcile", appID, fmt.Sprintf("%d.log", time.Now().Unix()))
	_ = os.MkdirAll(filepath.Dir(logPath), 0o750)
	logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	logger := io.MultiWriter(logFile)
	if logFile != nil {
		defer logFile.Close()
	}

	runID, err := st.BeginRun(appID, logPath)
	if err != nil {
		return err
	}
	_ = st.SetConvergedOnly(appID, false)

	runErr := runPipeline(ctx, st, app, runID, opts, logger)
	if runErr != nil {
		_ = st.FinishRun(runID, "failed", runErr.Error())
		_ = st.SetConverged(appID, false, runErr.Error())
		return runErr
	}
	_ = st.FinishRun(runID, "succeeded", "")
	_ = st.SetConverged(appID, true, "")
	return nil
}

func runPipeline(ctx context.Context, st *state.Store, app state.AppView, runID string, opts Options, log io.Writer) (err error) {
	wsRoot := st.WSRoot()
	if !app.Present {
		return stage(st, app.ID, runID, "gc", log, func() error { return gcApp(ctx, st, app.ID) })
	}

	defer func() {
		_ = stage(st, app.ID, runID, "gc", log, func() error { return pruneReleases(st, app.ID) })
	}()

	var appDir string
	var tunnelID string
	cfCfg := cfprovision.NewConfig(wsRoot, log)
	buildCommit := strings.TrimSpace(opts.Commit)
	if buildCommit == "" {
		if cur, _ := release.ReadCurrent(wsRoot, app.ID); cur != "" {
			buildCommit = cur
		} else if opts.ForceRebuild {
			buildCommit = gitHEAD(wsRoot)
		}
	}

	if err := stage(st, app.ID, runID, "source", log, func() error {
		var gitRel string
		var err error
		appDir, gitRel, err = appinstall.ResolveAppDir(ctx, wsRoot, app.ID, app.Repo)
		if err != nil {
			return err
		}
		// Clones are a cache. Fetch and check out the intended commit before
		// validate. No current release means origin/<branch> (a failed first
		// install picks up a later push). A pinned release stays on that SHA.
		// Never reset the workspace checkout itself.
		if gitRel != "" && filepath.Clean(gitRel) != "." {
			gitRoot := filepath.Join(wsRoot, filepath.FromSlash(gitRel))
			cur, _ := release.ReadCurrent(wsRoot, app.ID)
			ref := deploy.RefForReconcile(opts.Commit, cur, app.Branch, opts.FollowBranch)
			sha, err := deploy.SyncCheckout(ctx, gitRoot, ref, githubauth.Token(wsRoot))
			if err != nil {
				return err
			}
			if opts.FollowBranch || buildCommit == "" {
				buildCommit = sha
			}
		}
		_ = gitconfig.EnsureSafeDirectory(ctx, wsRoot, wsRoot)
		appRel, _ := filepath.Rel(wsRoot, appDir)
		if strings.HasPrefix(appRel, "..") {
			return fmt.Errorf("app dir outside workspace")
		}
		d := app.AppDesired
		d.Present = true
		d.AppPath = filepath.ToSlash(appRel)
		d.GitRoot = filepath.ToSlash(gitRel)
		if cfg, err := appcfg.Load(appDir); err == nil {
			d = applyManifestDesired(d, cfg)
		}
		if needsPatchAppMeta(app, appDir) {
			if err := appadd.PatchAppMeta(appDir, d.Repo, d.DeployMode, d.Zone, d.PageSubdomain, d.PageSubdomain == "" && d.Zone != ""); err != nil {
				return err
			}
		}
		_, err = appadd.RegisterFromDir(wsRoot, app.ID, appDir, app.Repo, app.DeployMode, d.GitRoot)
		if err != nil && !strings.Contains(err.Error(), "already exists") {
			return err
		}
		return st.SetDesired(d)
	}); err != nil {
		return err
	}

	if err := stage(st, app.ID, runID, "validate", log, func() error {
		if appDir == "" {
			var e error
			appDir, e = resolveAppDir(wsRoot, app)
			if e != nil {
				return e
			}
		}
		if err := st.CheckHostnames(app.ID, app.PageSubdomain, app.APISubdomain, app.Zone); err != nil {
			return err
		}
		if err := gomod.CheckLocalReplace(appDir); err != nil {
			return err
		}
		if cfg, err := appcfg.Load(appDir); err == nil {
			if err := appcfg.CheckGoMain(appDir, cfg); err != nil {
				return err
			}
		}
		return cfprovision.PreflightPull(ctx, cfCfg, st, app, appDir)
	}); err != nil {
		return err
	}

	if err := stage(st, app.ID, runID, "build_workspace", log, func() error {
		if _, err := gomod.FixLocalReplace(appDir, wsRoot); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}

	if err := stage(st, app.ID, runID, "secrets", log, func() error {
		m, err := launch.Load(appDir)
		if err != nil {
			return err
		}
		pageHost, apiHost := cfprovision.Hosts(app, m)
		return cfprovision.EnsureEnv(appDir, m, pageHost, apiHost)
	}); err != nil {
		return err
	}

	buildErr := stage(st, app.ID, runID, "build_release", log, func() error {
		detail, err := deploy.DeployBackend(ctx, wsRoot, deploy.Options{
			AppID:           app.ID,
			Commit:          buildCommit,
			Mode:            app.DeployMode,
			Action:          "reconcile",
			SkipIfUnchanged: true,
			ForceRebuild:    opts.ForceRebuild,
			Log:             log,
		})
		if err != nil {
			return err
		}
		fmt.Fprintln(log, detail)
		return nil
	})
	buildFailed := buildErr != nil
	if buildFailed {
		m, _ := launch.Load(appDir)
		combined := m.IsCombined()
		if _, ok := release.CurrentBinary(wsRoot, app.ID, combined); !ok {
			return buildErr
		}
		msg := fmt.Sprintf("build failed (continuing with existing release): %v", buildErr)
		fmt.Fprintln(log, msg)
		_ = st.SetConverged(app.ID, false, msg)
	}

	var cfErrs []string
	if err := softStage(st, app.ID, runID, "migrate", log, func() error {
		cfg, err := appcfg.Load(appDir)
		if err != nil {
			return err
		}
		m, _ := launch.Load(appDir)
		bin, ok := release.CurrentBinary(wsRoot, app.ID, m.IsCombined())
		if !ok {
			return fmt.Errorf("migrate: no release binary")
		}
		if !deploy.SupportsMigrate(appDir, bin, cfg) {
			fmt.Fprintln(log, "migrate: skipped (binary has no migrate command)")
			return nil
		}
		cmd := exec.CommandContext(ctx, bin, "migrate", "-env", ".env")
		cmd.Dir = appDir
		out, err := cmd.CombinedOutput()
		fmt.Fprint(log, string(out))
		if err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		return nil
	}); err != nil {
		cfErrs = append(cfErrs, err.Error())
	}

	_ = stage(st, app.ID, runID, "activate", log, func() error { return nil })

	if err := softStage(st, app.ID, runID, "cf_resources", log, func() error {
		return cfprovision.EnsureD1R2(ctx, cfCfg, st, app, appDir)
	}); err != nil {
		cfErrs = append(cfErrs, err.Error())
	}
	if err := softStage(st, app.ID, runID, "tunnel", log, func() error {
		var err error
		tunnelID, err = cfprovision.EnsureTunnel(ctx, cfCfg, st, app, appDir)
		return err
	}); err != nil {
		cfErrs = append(cfErrs, err.Error())
	}
	if err := softStage(st, app.ID, runID, "worker", log, func() error {
		return cfprovision.EnsureWorker(ctx, cfCfg, st, app, appDir)
	}); err != nil {
		cfErrs = append(cfErrs, err.Error())
	}
	if err := softStage(st, app.ID, runID, "dns", log, func() error {
		return cfprovision.EnsureDNS(ctx, cfCfg, st, app, appDir, tunnelID)
	}); err != nil {
		cfErrs = append(cfErrs, err.Error())
	}
	if len(cfErrs) > 0 {
		return fmt.Errorf("%s", strings.Join(cfErrs, "; "))
	}
	return nil
}

func stage(st *state.Store, appID, runID, name string, log io.Writer, fn func() error) error {
	_ = st.UpdateRunStage(runID, name, "running")
	fmt.Fprintf(log, "\n=== %s ===\n", name)
	err := fn()
	status := "succeeded"
	errMsg := ""
	if err != nil {
		status = "failed"
		// Name the stage: soft stages' errors are joined into one message.
		err = fmt.Errorf("%s: %w", name, err)
		errMsg = err.Error()
		fmt.Fprintf(log, "FAILED: %s\n", errMsg)
		_ = st.SetConverged(appID, false, errMsg)
	} else {
		fmt.Fprintln(log, "ok")
	}
	_ = st.RecordStage(runID, name, status, "", errMsg)
	if err != nil {
		return err
	}
	return nil
}

func softStage(st *state.Store, appID, runID, name string, log io.Writer, fn func() error) error {
	return stage(st, appID, runID, name, log, fn)
}

func resolveAppDir(wsRoot string, app state.AppView) (string, error) {
	if app.AppPath != "" {
		p := filepath.Join(wsRoot, filepath.FromSlash(app.AppPath))
		if apppath.IsEphemeral(p) {
			if dir, ok := appinstall.WorkspaceAppDir(wsRoot, app.ID); ok {
				return dir, nil
			}
		} else if _, err := os.Stat(filepath.Join(p, appcfg.Filename)); err == nil {
			return p, nil
		}
	}
	if dir, ok := appinstall.WorkspaceAppDir(wsRoot, app.ID); ok {
		return dir, nil
	}
	return "", fmt.Errorf("app path unknown for %s", app.ID)
}

func needsPatchAppMeta(app state.AppView, appDir string) bool {
	if apppath.IsEphemeral(appDir) {
		return false
	}
	return strings.TrimSpace(app.Repo) != "" ||
		strings.TrimSpace(app.DeployMode) != "" ||
		strings.TrimSpace(app.Zone) != "" ||
		strings.TrimSpace(app.PageSubdomain) != ""
}
