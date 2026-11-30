package reconcile

import (
	"testing"

	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/state"
)

func TestApplyManifestDesiredCombinedLeavesHostOverrides(t *testing.T) {
	d := state.AppDesired{
		ID: "dory", DeployMode: "pull", Zone: "example.com",
		PageSubdomain: "dory", APISubdomain: "dory-api", Repo: "host/dory",
	}
	got := applyManifestDesired(d, appcfg.App{
		Kind: "combined", DeployMode: "push", Zone: "ignored.example",
		PageSubdomain: "ignored", APISubdomain: "ignored-api", GitRepo: "owner/dory",
	})
	if got.DeployMode != "push" {
		t.Fatalf("deploy_mode %q", got.DeployMode)
	}
	if got.APISubdomain != "" {
		t.Fatalf("api_subdomain should be cleared, got %q", got.APISubdomain)
	}
	if got.Zone != "example.com" || got.PageSubdomain != "dory" || got.Repo != "host/dory" {
		t.Fatalf("host overrides changed: %+v", got)
	}
}

func TestApplyManifestDesiredSplitKeepsAPISubdomain(t *testing.T) {
	d := state.AppDesired{DeployMode: "pull", APISubdomain: "app-api"}
	got := applyManifestDesired(d, appcfg.App{Kind: "split", DeployMode: "pull"})
	if got.APISubdomain != "app-api" || got.DeployMode != "pull" {
		t.Fatalf("split changed: %+v", got)
	}
}
