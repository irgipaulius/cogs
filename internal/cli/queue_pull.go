package cli

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/boot"
	"github.com/irgipaulius/cogs/pkg/cfclient"
	"github.com/irgipaulius/cogs/pkg/cfprovision"
	"github.com/irgipaulius/cogs/pkg/cftoken"
	"github.com/irgipaulius/cogs/pkg/cfqueue"
	"github.com/irgipaulius/cogs/pkg/deploy"
	"github.com/irgipaulius/cogs/pkg/reconcile"
	"github.com/irgipaulius/cogs/pkg/state"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

const defaultQueueName = cfprovision.DeployQueueName

var (
	queuePullLastErr string
	queuePullLogMu   sync.Mutex
)

// buildEnqueuer is the long-lived reconcile manager owned by cogs up.
type buildEnqueuer interface {
	Enqueue(appID string, opts reconcile.Options)
}

// pullDeployQueueOnce pulls one batch of Workers Builds events and hands matching
// builds to rec. st and rec belong to cogs up and outlive this call: reconciles run
// asynchronously, so they must not use a store this function opens and closes.
func pullDeployQueueOnce(root string, ws workspace.Root, st *state.Store, rec buildEnqueuer) {
	queueID := deployQueueID(root)
	if queueID == "" {
		return
	}
	if st == nil || rec == nil {
		// Leave messages on the queue until there is somewhere to deliver them.
		logQueuePullErr("queue pull: state store unavailable")
		return
	}
	cf := &cfclient.Client{WSRoot: root, OAuth: wranglerOAuthToken}
	ctx := context.Background()
	token, err := cf.Token(ctx, cftoken.ScopeQueue)
	if err != nil {
		logQueuePullErr("queue pull token: " + err.Error())
		return
	}
	accountID, err := cf.AccountID(ctx)
	if err != nil {
		logQueuePullErr("queue pull account: " + err.Error())
		return
	}
	msgs, err := cfqueue.PullBatch(accountID, queueID, token, 10)
	if err != nil {
		logQueuePullErr("queue pull: " + err.Error())
		return
	}
	clearQueuePullErr()
	acks := handleDeployQueueMessages(root, ws, st, rec, msgs)
	if err := cfqueue.AckBatch(accountID, queueID, token, acks); err != nil {
		logQueuePullErr("queue ack: " + err.Error())
	}
}

// handleDeployQueueMessages records failed builds, enqueues reconciles for the
// newest successful build per app, and returns the lease IDs to ack.
func handleDeployQueueMessages(root string, ws workspace.Root, st *state.Store, rec buildEnqueuer, msgs []cfqueue.Message) []string {
	match := func(ev cfqueue.BuildEvent) (string, string) {
		return matchBuildEvent(root, ws, ev)
	}
	acks, enqueue := planQueueBuilds(root, st, msgs, match)
	for _, msg := range msgs {
		ev, ok := cfqueue.ParseBuildEvent(msg.Body)
		if !ok {
			continue
		}
		if !strings.Contains(ev.Type, "build.failed") {
			continue
		}
		appID, branch := matchBuildEvent(root, ws, ev)
		if appID == "" {
			continue
		}
		if branch != "" && ev.Branch != "" && !strings.EqualFold(branch, ev.Branch) {
			continue
		}
		errMsg := ev.Error
		if errMsg == "" {
			errMsg = "Workers build failed"
		}
		_ = deploy.RecordBuildFailure(root, appID, ev.CommitHash, errMsg)
		log.Printf("queue: %s Workers build failed: %s", appID, errMsg)
		if msg.LeaseID != "" {
			acks = append(acks, msg.LeaseID)
		}
	}
	for appID, commit := range enqueue {
		rec.Enqueue(appID, reconcile.Options{Commit: commit})
		log.Printf("queue: %s reconcile queued after Workers build %s", appID, commit)
	}
	seen := map[string]struct{}{}
	for _, id := range acks {
		seen[id] = struct{}{}
	}
	for _, msg := range msgs {
		if msg.LeaseID == "" {
			continue
		}
		if _, ok := seen[msg.LeaseID]; ok {
			continue
		}
		acks = append(acks, msg.LeaseID)
	}
	return acks
}

// deployQueueID is the deploy queue cogs up polls. Pull setup writes it to
// cogs-up.env, possibly after cogs up started (first pull app installed from the
// admin), so re-read that file while the id is still unknown.
func deployQueueID(root string) string {
	get := func() string {
		if id := strings.TrimSpace(os.Getenv("COGS_DEPLOY_QUEUE_ID")); id != "" {
			return id
		}
		return strings.TrimSpace(os.Getenv("COGS_CF_QUEUE_ID"))
	}
	if id := get(); id != "" {
		return id
	}
	boot.LoadUpEnvIntoProcess(root)
	return get()
}

func logQueuePullErr(msg string) {
	queuePullLogMu.Lock()
	defer queuePullLogMu.Unlock()
	if msg == queuePullLastErr {
		return
	}
	queuePullLastErr = msg
	log.Print(msg)
}

func clearQueuePullErr() {
	queuePullLogMu.Lock()
	queuePullLastErr = ""
	queuePullLogMu.Unlock()
}

func matchBuildEvent(root string, ws workspace.Root, ev cfqueue.BuildEvent) (appID, deployBranch string) {
	worker := strings.TrimSpace(ev.WorkerName)
	repoHint := strings.ToLower(strings.TrimSpace(ev.RepoName))
	for _, a := range ws.Apps {
		dir := filepath.Join(root, a.Path)
		app, err := appcfg.Load(dir)
		if err != nil || app.DeployMode != appcfg.DeployPull {
			continue
		}
		name := strings.TrimSpace(app.WorkerName)
		if name == "" {
			name = app.PagesProject
		}
		if worker != "" && name != "" && name == worker {
			return a.Name, app.DeployBranch
		}
		if repoHint != "" && app.GitRepo != "" {
			gr := strings.ToLower(app.GitRepo)
			if strings.Contains(gr, repoHint) || strings.Contains(repoHint, gr) ||
				strings.HasSuffix(gr, "/"+repoHint) {
				return a.Name, app.DeployBranch
			}
		}
	}
	return "", ""
}
