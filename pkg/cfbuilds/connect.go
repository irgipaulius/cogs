package cfbuilds

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// codeNoBuildConfig is returned by GET /builds/workers/{tag} for a Worker not connected to Git.
const codeNoBuildConfig = 12040

// GitRepository identifies the GitHub repository a Worker builds from.
type GitRepository struct {
	ProviderAccountID   string // GitHub owner id
	ProviderAccountName string // GitHub owner login
	RepoID              string // GitHub repository id
	RepoName            string // repository name without owner
	Branch              string // production branch
}

// Settings are the production build settings for a connected Worker.
type Settings struct {
	BuildCommand   string
	DeployCommand  string
	RootDirectory  string // relative to repo root; "" = repository root
	BuildTokenUUID string
	Env            map[string]string // build-time variables (not secret)
}

type envVar struct {
	Value    string `json:"value"`
	IsSecret bool   `json:"is_secret"`
}

type buildConfig struct {
	GitRepository struct {
		RepoID string `json:"repo_id"`
		Branch string `json:"branch"`
	} `json:"git_repository"`
	ProductionSettings struct {
		BuildCommand   string            `json:"build_command"`
		DeployCommand  string            `json:"deploy_command"`
		RootDirectory  string            `json:"root_directory"`
		BuildTokenUUID string            `json:"build_token_uuid"`
		Env            map[string]envVar `json:"environment_variables"`
	} `json:"production_settings"`
}

func (s Settings) body() map[string]any {
	ps := map[string]any{
		"build_command":    s.BuildCommand,
		"deploy_command":   s.DeployCommand,
		"build_token_uuid": s.BuildTokenUUID,
		"root_directory":   rootDir(s.RootDirectory),
	}
	if len(s.Env) > 0 {
		env := map[string]any{}
		for k, v := range s.Env {
			env[k] = envVar{Value: v}
		}
		ps["environment_variables"] = env
	}
	return ps
}

// previewBody is the Preview base config: production settings with the preview deploy command.
func (s Settings) previewBody() map[string]any {
	b := s.body()
	b["deploy_command"] = "npx wrangler preview"
	return b
}

func rootDir(d string) string {
	d = strings.Trim(strings.TrimSpace(d), "/")
	if d == "" {
		return "/"
	}
	return d
}

func (cfg *buildConfig) matches(repo GitRepository, s Settings) bool {
	ps := cfg.ProductionSettings
	if cfg.GitRepository.RepoID != repo.RepoID || cfg.GitRepository.Branch != repo.Branch ||
		ps.BuildCommand != s.BuildCommand || ps.DeployCommand != s.DeployCommand ||
		ps.BuildTokenUUID != s.BuildTokenUUID || rootDir(ps.RootDirectory) != rootDir(s.RootDirectory) {
		return false
	}
	for k, v := range s.Env {
		if got, ok := ps.Env[k]; !ok || got.Value != v {
			return false
		}
	}
	return true
}

// ConnectWorker connects a Worker to its GitHub repository with production build
// settings (Builds API "build configuration"), or updates settings that drifted.
// It returns false when the existing configuration already matches.
func (c *Client) ConnectWorker(scriptTag string, repo GitRepository, s Settings) (changed bool, err error) {
	if repo.Branch == "" {
		repo.Branch = "main"
	}
	path := fmt.Sprintf("/accounts/%s/builds/workers/%s", c.AccountID, scriptTag)
	b, err := c.do(http.MethodGet, path, nil)
	var apiErr *APIError
	switch {
	case err == nil:
		var cur buildConfig
		if err := json.Unmarshal(b, &cur); err != nil {
			return false, err
		}
		if cur.GitRepository.RepoID != "" && cur.GitRepository.RepoID != repo.RepoID {
			return false, fmt.Errorf("worker already builds from another repository (repo id %s) — disconnect it in the dashboard first", cur.GitRepository.RepoID)
		}
		if cur.matches(repo, s) {
			return false, nil
		}
		_, err = c.do(http.MethodPatch, path, map[string]any{
			"git_repository":      map[string]any{"branch": repo.Branch},
			"production_settings": s.body(),
		})
		return err == nil, err
	case errors.As(err, &apiErr) && (apiErr.hasCode(codeNoBuildConfig) || apiErr.Status == http.StatusNotFound):
		_, err = c.do(http.MethodPost, fmt.Sprintf("/accounts/%s/builds/workers", c.AccountID), map[string]any{
			"script_tag": scriptTag,
			"git_repository": map[string]any{
				"provider_type":         "github",
				"provider_account_id":   repo.ProviderAccountID,
				"provider_account_name": repo.ProviderAccountName,
				"repo_id":               repo.RepoID,
				"repo_name":             repo.RepoName,
				"branch":                repo.Branch,
			},
			"production_settings": s.body(),
			// The API rejects a create without previews_base_config ("Invalid request
			// body"), even with Previews off.
			"previews_enabled":     false,
			"previews_base_config": s.previewBody(),
		})
		return err == nil, err
	default:
		return false, err
	}
}

// DisconnectWorker removes the Workers Builds configuration for a Worker so a
// later push cannot redeploy it. Missing configs are already disconnected.
func (c *Client) DisconnectWorker(scriptTag string) error {
	_, err := c.do(http.MethodDelete, fmt.Sprintf("/accounts/%s/builds/workers/%s", c.AccountID, scriptTag), nil)
	var apiErr *APIError
	if errors.As(err, &apiErr) && (apiErr.hasCode(codeNoBuildConfig) || apiErr.Status == http.StatusNotFound) {
		return nil
	}
	return err
}

// BuildToken is a Workers Builds build token (used by Builds to deploy the Worker).
type BuildToken struct {
	UUID string `json:"build_token_uuid"`
	Name string `json:"build_token_name"`
}

// BuildTokens lists the account's build tokens.
func (c *Client) BuildTokens() ([]BuildToken, error) {
	b, err := c.do(http.MethodGet, fmt.Sprintf("/accounts/%s/builds/tokens", c.AccountID), nil)
	if err != nil {
		return nil, err
	}
	var out []BuildToken
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// PickBuildToken returns want (a uuid or name) when set, else the only build token.
func PickBuildToken(tokens []BuildToken, want string) (string, error) {
	want = strings.TrimSpace(want)
	if want != "" {
		for _, t := range tokens {
			if t.UUID == want || t.Name == want {
				return t.UUID, nil
			}
		}
		return "", fmt.Errorf("build token %q not found", want)
	}
	switch len(tokens) {
	case 0:
		return "", fmt.Errorf("no Workers Builds build token — create one in the Cloudflare dashboard (Workers & Pages → a Worker → Settings → Builds → API token), then re-run")
	case 1:
		return tokens[0].UUID, nil
	}
	names := make([]string, 0, len(tokens))
	for _, t := range tokens {
		names = append(names, t.Name)
	}
	sort.Strings(names)
	return "", fmt.Errorf("several Workers Builds build tokens (%s) — choose one with `cogs cf builds use <name>` (or COGS_CF_BUILD_TOKEN)", strings.Join(names, ", "))
}
