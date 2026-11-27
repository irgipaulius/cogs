package cli

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/irgipaulius/cogs/internal/cli/ux"
	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/boot"
	"github.com/irgipaulius/cogs/pkg/cfprovision"
	"github.com/irgipaulius/cogs/pkg/githubauth"
	"github.com/irgipaulius/cogs/pkg/launch"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

func setupPullModeBuildsBestEffort(projectDir string, app appcfg.App, pageHost, apiHost string) {
	fmt.Println("→ Pull mode (Workers Builds for UI; CoGS deploys backend on build events)")
	if err := setupPullModeBuilds(projectDir, app, pageHost, apiHost); err != nil {
		ux.Warn("pull mode setup: " + err.Error())
	}
}

func setupPullModeBuilds(projectDir string, app appcfg.App, pageHost, apiHost string) error {
	if app.DeployMode != appcfg.DeployPull {
		return nil
	}
	wsRoot, _, _ := workspace.FindRoot(projectDir)
	if githubauth.Token(wsRoot) == "" {
		return fmt.Errorf("GitHub not signed in — run: cogs github login (pull mode UI builds need repo access)")
	}
	accountID, err := cloudflareAccountID()
	if err != nil {
		return err
	}
	m, err := launch.Load(projectDir)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := cfprovision.SetupPullBuilds(ctx, cfprovision.PullBuilds{
		WSRoot:    wsRoot,
		AppDir:    projectDir,
		App:       app,
		PageHost:  pageHost,
		APIHost:   apiHost,
		AccountID: accountID,
		Log:       os.Stdout,
		DeployInitialUI: func() error {
			_, err := cfprovision.DeployWorker(wsRoot, projectDir, pageHost, apiHost, "", m)
			return err
		},
	}); err != nil {
		return err
	}
	fmt.Printf("Pull mode: Workers Builds connected for %s (branch %s)\n", app.GitRepo, app.DeployBranch)
	fmt.Printf("Wrote %s — restart cogs up to poll build events\n", boot.UpEnvPath(wsRoot))
	return nil
}
