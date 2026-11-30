package cfprovision

import (
	"testing"

	"github.com/irgipaulius/cogs/pkg/state"
)

func TestDesiredHostsCombinedUsesOnlyPageHost(t *testing.T) {
	got := desiredHosts("app.example.com", "app-api.example.com", true)
	if len(got) != 1 || !got["app.example.com"] || got["app-api.example.com"] {
		t.Fatalf("combined desired=%v", got)
	}
	split := desiredHosts("app.example.com", "app-api.example.com", false)
	if !split["app.example.com"] || !split["app-api.example.com"] {
		t.Fatalf("split desired=%v", split)
	}
}

func TestStaleOwnedDNSAndHostnameClaims(t *testing.T) {
	desired := desiredHosts("app.example.com", "app.example.com", true)
	owned := []state.OwnedResource{
		{Kind: "dns_record", ExternalID: "keep", MetaJSON: `{"hostname":"app.example.com","zone_id":"z"}`},
		{Kind: "dns_record", ExternalID: "drop", MetaJSON: `{"hostname":"app-api.example.com","zone_id":"z"}`},
		{Kind: "worker", ExternalID: "cogs-app", MetaJSON: `{"hostname":"app.example.com"}`},
	}
	stale := staleOwnedDNS(owned, desired)
	if len(stale) != 1 || stale[0].ExternalID != "drop" {
		t.Fatalf("stale dns %+v", stale)
	}
	claims := []state.HostnameClaim{
		{Hostname: "app.example.com", Kind: "page"},
		{Hostname: "app-api.example.com", Kind: "api"},
	}
	dropped := staleHostnameClaims(claims, desired)
	if len(dropped) != 1 || dropped[0].Hostname != "app-api.example.com" {
		t.Fatalf("stale claims %+v", dropped)
	}
}

func TestPruneIngressDropsStaleHostKeepsOthers(t *testing.T) {
	got := pruneIngress([]ingressRule{
		{Hostname: "app-api.example.com", Service: "http://127.0.0.1:1"},
		{Hostname: "other.example.com", Path: "/x", Service: "http://127.0.0.1:2"},
		{Service: "http_status:404"},
	}, map[string]bool{"app-api.example.com": true})
	if len(got) != 2 || got[0].Hostname != "other.example.com" || got[0].Path != "/x" || got[1].Service != "http_status:404" {
		t.Fatalf("got %+v", got)
	}
}
