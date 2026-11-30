package deploy

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// RefForReconcile is the git ref the source stage should check out: an
// explicit commit, else the pinned current release, else origin/<branch>.
func RefForReconcile(commit, currentRelease, branch string) string {
	if s := strings.TrimSpace(commit); s != "" {
		return s
	}
	if s := strings.TrimSpace(currentRelease); s != "" {
		return s
	}
	return branchRef(branch)
}

// SyncCheckout fetches origin and checks the repo out at ref (a SHA or
// origin/<branch>). Untracked files such as .env are left in place.
func SyncCheckout(ctx context.Context, gitRoot, ref, token string) (string, error) {
	sha, err := ResolveCommit(ctx, gitRoot, ref, token)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "git", "-C", gitRoot, "checkout", "--force", "--detach", sha)
	cmd.Env = gitEnv(token)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git checkout %s: %w: %s", shortSHA(sha), err, strings.TrimSpace(string(out)))
	}
	return sha, nil
}
