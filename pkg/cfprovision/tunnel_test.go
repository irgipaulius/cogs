package cfprovision

import (
	"context"
	"testing"
)

// Regression: a tunnel created through the API starts with a hostname-less
// http_status:503 catch-all; merging kept it as rule #1 and Cloudflare rejected
// the config ("Rule #1 is matching the hostname ”").
func TestMergeIngressDropsExistingCatchAll(t *testing.T) {
	got := mergeIngress([]ingressRule{{Service: "http_status:503"}}, "api.example.com", "http://127.0.0.1:18790")
	if len(got) != 2 || got[0].Hostname != "api.example.com" || got[1].Hostname != "" || got[1].Service != "http_status:404" {
		t.Fatalf("got %+v", got)
	}
}

func TestMergeIngressKeepsOtherHostsBeforeCatchAll(t *testing.T) {
	got := mergeIngress([]ingressRule{
		{Hostname: "other.example.com", Path: "/x", Service: "http://127.0.0.1:1"},
		{Service: "http_status:404"},
	}, "api.example.com", "http://127.0.0.1:2")
	if len(got) != 3 || got[0].Hostname != "other.example.com" || got[0].Path != "/x" || got[2].Service != "http_status:404" {
		t.Fatalf("got %+v", got)
	}
}

func TestEnsureTunnelIngressRefusesEmptyHostname(t *testing.T) {
	if err := ensureTunnelIngress(context.Background(), nil, "acct", "tid", " ", "http://127.0.0.1:1"); err == nil {
		t.Fatal("empty hostname accepted")
	}
}
