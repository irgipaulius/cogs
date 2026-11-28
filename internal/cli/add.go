package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/irgipaulius/cogs/internal/cli/ux"
	"github.com/irgipaulius/cogs/pkg/gitpublic"
	"github.com/irgipaulius/cogs/pkg/hostcheck"
	"github.com/irgipaulius/cogs/pkg/state"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

// cmdAdd is the CLI twin of the admin "Add app" button: it records the app as
// desired and leaves the install to `cogs up`, which reconciles every app that
// has not converged.
func cmdAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	name := fs.String("name", "", "app name (default: repository name)")
	mode := fs.String("mode", "push", "deploy mode: push or pull")
	page := fs.String("page", "", "page subdomain")
	zone := fs.String("zone", "", "zone, e.g. example.com")
	if err := fs.Parse(repoLast(args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: cogs add <owner/repo> [--name N] [--mode push|pull] [--page SUB] [--zone ZONE]")
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	root, _, err := workspace.FindRoot(wd)
	if err != nil {
		return err
	}
	st, err := state.Open(root)
	if err != nil {
		return err
	}
	defer st.Close()
	id, err := addApp(st, root, fs.Arg(0), *name, *mode, *page, *zone)
	if err != nil {
		return err
	}
	ux.OK("queued " + id + " — cogs up installs it within a few minutes")
	return nil
}

func addApp(st *state.Store, root, repo, name, mode, page, zone string) (string, error) {
	repo = gitpublic.NormalizeFullName(repo)
	if repo == "" {
		return "", fmt.Errorf("repo required (owner/name)")
	}
	id := strings.TrimSpace(name)
	if id == "" {
		id = repo[strings.LastIndex(repo, "/")+1:]
	}
	mode = strings.TrimSpace(mode)
	if mode != "push" && mode != "pull" {
		return "", fmt.Errorf("mode must be push or pull")
	}
	page, zone = strings.TrimSpace(page), strings.TrimSpace(zone)
	if err := hostcheck.ValidateSubdomain(page); err != nil {
		return "", err
	}
	if zone != "" {
		conflicts, err := hostcheck.FindHostConflicts(root, page, zone, id)
		if err != nil {
			return "", err
		}
		if len(conflicts) > 0 {
			return "", fmt.Errorf("%s", conflicts[0])
		}
		if err := st.CheckHostnames(id, page, "", zone); err != nil {
			return "", err
		}
	}
	if existing, _ := st.AppByRepo(repo); existing != "" && existing != id {
		return "", fmt.Errorf("repository already installed as %s", existing)
	}
	err := st.SetDesired(state.AppDesired{
		ID: id, Present: true, Repo: repo, Branch: "main",
		DeployMode: mode, Zone: zone, PageSubdomain: page,
	})
	return id, err
}

// repoLast lets the repository come before the flags: Go's flag package stops at
// the first positional argument.
func repoLast(args []string) []string {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return args
	}
	return append(append([]string{}, args[1:]...), args[0])
}
