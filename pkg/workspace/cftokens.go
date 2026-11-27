package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const cfCloudflareDir = ".cogs/cloudflare"

// CFTokensRegistry maps zones to token files under the workspace (shared by all apps).
type CFTokensRegistry struct {
	Entries []CFTokenEntry `json:"entries"`
}

// CFTokenEntry is one DNS API token scoped to one or more zones.
type CFTokenEntry struct {
	Zones []string `json:"zones"`
	File  string   `json:"file"`
}

func cloudflareDir(wsRoot string) string {
	return filepath.Join(wsRoot, cfCloudflareDir)
}

func registryPath(wsRoot string) string {
	return filepath.Join(cloudflareDir(wsRoot), "tokens.json")
}

func defaultTokenPath(wsRoot string) string {
	return filepath.Join(cloudflareDir(wsRoot), "dns.token")
}

func zoneTokenFile(zone string) string {
	zone = strings.TrimSpace(strings.ToLower(zone))
	zone = strings.ReplaceAll(zone, "..", ".")
	return "dns-" + zone + ".token"
}

// LoadCFTokensRegistry reads tokens.json (optional).
func LoadCFTokensRegistry(wsRoot string) (CFTokensRegistry, error) {
	var reg CFTokensRegistry
	b, err := os.ReadFile(registryPath(wsRoot))
	if err != nil {
		if os.IsNotExist(err) {
			return reg, nil
		}
		return reg, err
	}
	if err := json.Unmarshal(b, &reg); err != nil {
		return reg, err
	}
	return reg, nil
}

func readTokenFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	t := strings.TrimSpace(string(b))
	if t == "" {
		return "", os.ErrNotExist
	}
	return t, nil
}

// DNSTokenForZone returns a workspace DNS token for zone (registry entry, then default dns.token).
func DNSTokenForZone(wsRoot, zone string) (string, error) {
	if wsRoot == "" {
		return "", os.ErrNotExist
	}
	zone = strings.ToLower(strings.TrimSpace(zone))
	if zone != "" {
		reg, _ := LoadCFTokensRegistry(wsRoot)
		dir := cloudflareDir(wsRoot)
		for _, e := range reg.Entries {
			for _, z := range e.Zones {
				if strings.EqualFold(strings.TrimSpace(z), zone) {
					if p, err := readTokenFile(filepath.Join(dir, e.File)); err == nil {
						return p, nil
					}
				}
			}
		}
	}
	return readTokenFile(defaultTokenPath(wsRoot))
}

// SaveDNSToken stores a token at workspace root for reuse across apps (zone-scoped file + registry).
func SaveDNSToken(wsRoot, zone, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return os.ErrInvalid
	}
	dir := cloudflareDir(wsRoot)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	zone = strings.ToLower(strings.TrimSpace(zone))
	fileName := zoneTokenFile(zone)
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(defaultTokenPath(wsRoot), []byte(token+"\n"), 0o600); err != nil {
		return err
	}
	reg, _ := LoadCFTokensRegistry(wsRoot)
	found := false
	for i, e := range reg.Entries {
		for _, z := range e.Zones {
			if strings.EqualFold(z, zone) {
				reg.Entries[i].File = fileName
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		reg.Entries = append(reg.Entries, CFTokenEntry{
			Zones: []string{zone},
			File:  fileName,
		})
	}
	b, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(registryPath(wsRoot), append(b, '\n'), 0o600)
}

func buildsTokenPath(wsRoot string) string {
	return filepath.Join(cloudflareDir(wsRoot), "builds.token")
}

// BuildsToken returns the workspace Workers Builds API token (.cogs/cloudflare/builds.token).
// Wrangler's OAuth session has no Workers Builds scope, so pull-mode setup needs this
// (or COGS_CF_BUILDS_API_TOKEN / COGS_CF_API_TOKEN).
func BuildsToken(wsRoot string) (string, error) {
	if wsRoot == "" {
		return "", os.ErrNotExist
	}
	return readTokenFile(buildsTokenPath(wsRoot))
}

// SaveBuildsToken stores the workspace Workers Builds API token (mode 0600).
func SaveBuildsToken(wsRoot, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(cloudflareDir(wsRoot), 0o700); err != nil {
		return err
	}
	return os.WriteFile(buildsTokenPath(wsRoot), []byte(token+"\n"), 0o600)
}

// BuildTokenChoice is the Workers Builds build token (uuid or name) chosen for this
// install: COGS_CF_BUILD_TOKEN, else .cogs/cloudflare/build_token. Empty means
// "use the account's only build token".
func BuildTokenChoice(wsRoot string) string {
	if v := strings.TrimSpace(os.Getenv("COGS_CF_BUILD_TOKEN")); v != "" {
		return v
	}
	if wsRoot == "" {
		return ""
	}
	v, _ := readTokenFile(filepath.Join(cloudflareDir(wsRoot), "build_token"))
	return v
}

// SaveBuildTokenChoice records which Workers Builds build token (uuid or name)
// pull-mode apps deploy with (.cogs/cloudflare/build_token).
func SaveBuildTokenChoice(wsRoot, choice string) error {
	choice = strings.TrimSpace(choice)
	if choice == "" {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(cloudflareDir(wsRoot), 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(cloudflareDir(wsRoot), "build_token"), []byte(choice+"\n"), 0o600)
}
