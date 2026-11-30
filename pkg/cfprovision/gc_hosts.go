package cfprovision

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/cfbuilds"
	"github.com/irgipaulius/cogs/pkg/cfclient"
	"github.com/irgipaulius/cogs/pkg/state"
)

// desiredHosts is the public hostnames an app should keep after this reconcile.
// Combined apps use one hostname (the page host) for UI and API.
func desiredHosts(pageHost, apiHost string, combined bool) map[string]bool {
	out := map[string]bool{}
	if pageHost = strings.ToLower(strings.TrimSpace(pageHost)); pageHost != "" {
		out[pageHost] = true
	}
	if !combined {
		if apiHost = strings.ToLower(strings.TrimSpace(apiHost)); apiHost != "" {
			out[apiHost] = true
		}
	}
	return out
}

func hostnameFromOwned(r state.OwnedResource) string {
	var meta struct {
		Hostname string `json:"hostname"`
	}
	_ = json.Unmarshal([]byte(r.MetaJSON), &meta)
	return strings.ToLower(strings.TrimSpace(meta.Hostname))
}

// staleOwnedDNS returns DNS records this app created for hostnames it no longer wants.
func staleOwnedDNS(owned []state.OwnedResource, desired map[string]bool) []state.OwnedResource {
	var out []state.OwnedResource
	for _, r := range owned {
		if r.Kind != "dns_record" {
			continue
		}
		host := hostnameFromOwned(r)
		if host == "" || desired[host] {
			continue
		}
		out = append(out, r)
	}
	return out
}

// staleHostnameClaims returns claimed hostnames that are not in the desired set.
func staleHostnameClaims(claims []state.HostnameClaim, desired map[string]bool) []state.HostnameClaim {
	var out []state.HostnameClaim
	for _, c := range claims {
		host := strings.ToLower(strings.TrimSpace(c.Hostname))
		if host == "" || desired[host] {
			continue
		}
		out = append(out, c)
	}
	return out
}

// dropSet is the hostnames this app should remove from DNS, claims, and ingress.
// It includes stale DNS records even after those hostname claims have been deleted,
// so ingress is still pruned.
func dropSet(owned []state.OwnedResource, claims []state.HostnameClaim, desired map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, r := range staleOwnedDNS(owned, desired) {
		if host := hostnameFromOwned(r); host != "" {
			out[host] = true
		}
	}
	for _, c := range staleHostnameClaims(claims, desired) {
		if host := strings.ToLower(strings.TrimSpace(c.Hostname)); host != "" {
			out[host] = true
		}
	}
	return out
}

// staleIngressHosts are published tunnel hostnames that are not desired but still
// point at this app's local service (orphaned after a previous partial GC).
func staleIngressHosts(existing []ingressRule, desired map[string]bool, localService string) map[string]bool {
	out := map[string]bool{}
	for _, r := range existing {
		host := strings.ToLower(strings.TrimSpace(r.Hostname))
		if host == "" || desired[host] {
			continue
		}
		if r.Service == localService {
			out[host] = true
		}
	}
	return out
}

// dropStalePublicHosts removes DNS, tunnel ingress, and hostname claims this app
// no longer needs (for example after a split app becomes combined).
func dropStalePublicHosts(ctx context.Context, cfg Config, st *state.Store, app state.AppView, accountID, tunnelID, pageHost, apiHost, localService string, combined bool) error {
	desired := desiredHosts(pageHost, apiHost, combined)
	owned, err := st.ListOwned(app.ID)
	if err != nil {
		return err
	}
	claims, err := st.ListHostnames(app.ID)
	if err != nil {
		return err
	}
	stale := dropSet(owned, claims, desired)
	for _, r := range staleOwnedDNS(owned, desired) {
		var meta struct {
			ZoneID string `json:"zone_id"`
		}
		_ = json.Unmarshal([]byte(r.MetaJSON), &meta)
		if meta.ZoneID != "" && r.ExternalID != "" {
			if err := deleteDNSRecord(ctx, cfg.Client, meta.ZoneID, r.ExternalID); err != nil {
				return fmt.Errorf("delete stale dns %s: %w", hostnameFromOwned(r), err)
			}
		}
		_ = st.DeleteOwned(app.ID, r.Kind, r.ExternalID)
		if host := hostnameFromOwned(r); host != "" {
			_ = st.DropHostname(app.ID, host)
			logf(cfg.Log, "dropped DNS %s", host)
		}
	}
	for host := range dropSet(nil, claims, desired) {
		_ = st.DropHostname(app.ID, host)
	}
	if tunnelID != "" {
		if cfg.Client != nil && strings.TrimSpace(localService) != "" {
			ingress, err := getTunnelIngress(ctx, cfg.Client, accountID, tunnelID)
			if err == nil {
				for host := range staleIngressHosts(ingress, desired, localService) {
					stale[host] = true
				}
			} else if len(stale) == 0 {
				return err
			}
		}
		if len(stale) > 0 {
			if err := pruneTunnelIngress(ctx, cfg.Client, accountID, tunnelID, stale); err != nil {
				return err
			}
			for host := range stale {
				logf(cfg.Log, "dropped tunnel ingress %s", host)
			}
		}
	}
	return nil
}

// retireFrontend removes the static UI Worker (and its Workers Builds hook) when
// a split app becomes combined. The page hostname stays claimed for the tunnel.
func retireFrontend(ctx context.Context, cfg Config, st *state.Store, app state.AppView, appDir string) error {
	owned, err := st.ListOwned(app.ID)
	if err != nil {
		return err
	}
	var workers []state.OwnedResource
	for _, r := range owned {
		if r.Kind == "worker" && strings.TrimSpace(r.ExternalID) != "" {
			workers = append(workers, r)
		}
	}
	if len(workers) == 0 {
		return nil
	}
	if cfg.Client == nil {
		cfg.Client = &cfclient.Client{WSRoot: st.WSRoot()}
	}
	disconnectPullBuilds(ctx, cfg, st, appDir, workers)
	for _, r := range workers {
		name := strings.TrimSpace(r.ExternalID)
		if err := deleteWorker(st.WSRoot(), name); err != nil {
			return fmt.Errorf("delete worker %s: %w", name, err)
		}
		_ = st.DeleteOwned(app.ID, r.Kind, r.ExternalID)
		logf(cfg.Log, "dropped worker %s", name)
	}
	return nil
}

func disconnectPullBuilds(ctx context.Context, cfg Config, st *state.Store, appDir string, workers []state.OwnedResource) {
	accountID, err := cfg.Client.AccountID(ctx)
	if err != nil {
		logf(cfg.Log, "workers builds disconnect skipped: %v", err)
		return
	}
	creds, err := ResolvePullCredentials(ctx, st.WSRoot(), accountID)
	if err != nil {
		logf(cfg.Log, "workers builds disconnect skipped: %v", err)
		return
	}
	client := cfbuilds.Client{AccountID: accountID, Token: creds.APIToken}
	seen := map[string]bool{}
	if app, err := appcfg.Load(appDir); err == nil {
		if name := strings.TrimSpace(app.WorkerName); name != "" {
			seen[name] = false
		}
	}
	for _, r := range workers {
		seen[strings.TrimSpace(r.ExternalID)] = false
	}
	for name := range seen {
		tag, err := client.WorkerScriptTag(name)
		if err != nil {
			continue
		}
		if err := client.DisconnectWorker(tag); err != nil {
			logf(cfg.Log, "workers builds disconnect %s: %v", name, err)
			continue
		}
		logf(cfg.Log, "workers builds disconnected %s", name)
	}
}
