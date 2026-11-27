package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/irgipaulius/cogs/pkg/cfbuilds"
	"github.com/irgipaulius/cogs/pkg/cfclient"
	"github.com/irgipaulius/cogs/pkg/cfprovision"
	"github.com/irgipaulius/cogs/pkg/cftoken"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

const cfBuildsUsage = `usage:
  cogs cf builds status            show the pull-mode Cloudflare setup
  cogs cf builds token             save the Workers Builds API token (read from stdin)
  cogs cf builds use <name|uuid>   choose the build token pull-mode apps deploy with`

// cfBuilds configures the Cloudflare credentials pull-mode apps need, so a host can
// be set up from the CLI instead of hand-writing files under .cogs/cloudflare/.
func cfBuilds(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("%s", cfBuildsUsage)
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	root, _, err := workspace.FindRoot(wd)
	if err != nil {
		return fmt.Errorf("cogs cf builds: %w", err)
	}
	ctx := context.Background()
	accountID := func() (string, error) {
		return (&cfclient.Client{WSRoot: root, OAuth: wranglerOAuthToken}).AccountID(ctx)
	}
	switch args[0] {
	case "token":
		acct, err := accountID()
		if err != nil {
			return err
		}
		return cfBuildsSaveToken(root, acct, os.Stdin, os.Stdout, "")
	case "use":
		if len(args) != 2 {
			return fmt.Errorf("%s", cfBuildsUsage)
		}
		acct, err := accountID()
		if err != nil {
			return err
		}
		return cfBuildsUse(root, acct, args[1], os.Stdout, "")
	case "status":
		acct, err := accountID()
		if err != nil {
			return err
		}
		creds, err := cfprovision.ResolvePullCredentials(ctx, root, acct)
		if err != nil {
			return err
		}
		fmt.Printf("✓ Workers Builds API token works; builds deploy with build token %s\n", creds.BuildTokenUUID)
		return nil
	default:
		return fmt.Errorf("%s", cfBuildsUsage)
	}
}

// cfBuildsSaveToken reads one token line from in, checks it can list the account's
// build tokens, then stores it. The token is never echoed.
func cfBuildsSaveToken(root, accountID string, in io.Reader, out io.Writer, baseURL string) error {
	if in == io.Reader(os.Stdin) && stdinIsInteractive() {
		fmt.Fprint(out, "Paste the Workers Builds API token: ")
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	token := strings.TrimSpace(line)
	if token == "" {
		return fmt.Errorf("no token on stdin — %s", cfprovision.PullBuildsTokenHint)
	}
	client := cfbuilds.Client{AccountID: accountID, Token: token, BaseURL: baseURL}
	tokens, err := client.BuildTokens()
	if err != nil {
		return fmt.Errorf("token check failed, not saved: %w", err)
	}
	if err := workspace.SaveBuildsToken(root, token); err != nil {
		return err
	}
	fmt.Fprintln(out, "✓ Saved Workers Builds API token to .cogs/cloudflare/builds.token")
	if _, err := cfbuilds.PickBuildToken(tokens, workspace.BuildTokenChoice(root)); err != nil {
		fmt.Fprintln(out, "  next: "+err.Error())
	}
	return nil
}

// cfBuildsUse records the build token choice after checking it exists.
func cfBuildsUse(root, accountID, choice string, out io.Writer, baseURL string) error {
	token, err := resolveBuildsAPIToken(root)
	if err != nil {
		return err
	}
	client := cfbuilds.Client{AccountID: accountID, Token: token, BaseURL: baseURL}
	tokens, err := client.BuildTokens()
	if err != nil {
		return err
	}
	uuid, err := cfbuilds.PickBuildToken(tokens, choice)
	if err != nil {
		return err
	}
	if err := workspace.SaveBuildTokenChoice(root, uuid); err != nil {
		return err
	}
	fmt.Fprintf(out, "✓ Pull-mode apps deploy with build token %s\n", uuid)
	return nil
}

func resolveBuildsAPIToken(root string) (string, error) {
	r := cftoken.Resolver{WSRoot: root, OAuth: wranglerOAuthToken}
	t, err := r.For(context.Background(), cftoken.ScopeBuilds)
	if err != nil {
		return "", fmt.Errorf("%w — %s", err, cfprovision.PullBuildsTokenHint)
	}
	return t, nil
}
