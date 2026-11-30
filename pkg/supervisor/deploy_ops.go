package supervisor

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/irgipaulius/cogs/pkg/cockpit"
	"github.com/irgipaulius/cogs/pkg/deploy"
	"github.com/irgipaulius/cogs/pkg/reconcile"
	"github.com/irgipaulius/cogs/pkg/state"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

func deployStatus(wsRoot string) (json.RawMessage, error) {
	df, err := cockpit.LoadDeployments(wsRoot)
	if err != nil {
		return nil, err
	}
	type appStatus struct {
		Meta   cockpit.AppMeta       `json:"meta"`
		Events []cockpit.DeployEvent `json:"recent_events"`
	}
	out := map[string]appStatus{}
	for app, meta := range df.Meta {
		st := appStatus{Meta: meta}
		for i := len(df.Events) - 1; i >= 0 && len(st.Events) < 10; i-- {
			if df.Events[i].App == app {
				st.Events = append(st.Events, df.Events[i])
			}
		}
		out[app] = st
	}
	b, err := json.Marshal(out)
	return b, err
}

func rollbackApp(ctx context.Context, wsRoot, appName string) (string, error) {
	if !hasApp(wsRoot, appName) {
		return "", fmt.Errorf("unknown app %q", appName)
	}
	return deploy.RollbackBackend(ctx, wsRoot, appName, nil)
}

func redeployApp(ctx context.Context, wsRoot, appName string) (detail string, err error) {
	st, err := state.Open(wsRoot)
	if err != nil {
		return "", err
	}
	defer st.Close()
	if err := reconcile.Run(ctx, st, appName, reconcile.Options{FollowBranch: true, ForceRebuild: true}); err != nil {
		return "", err
	}
	return "redeployed origin branch tip", nil
}

func hasApp(wsRoot, name string) bool {
	_, ws, err := workspace.FindRoot(wsRoot)
	if err != nil {
		return false
	}
	_, err = workspace.ResolveApp(wsRoot, ws, name)
	return err == nil
}
