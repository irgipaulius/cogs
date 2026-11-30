# Writing a CoGS app

Follow this page exactly. The reconcile **validate** stage checks the layout
and naming rules below and says what to change when one is broken.

A CoGS app is a **Go API** that CoGS builds and runs on its host, plus a
**static UI** that a Cloudflare Worker serves. CoGS creates the Worker, Tunnel
and DNS records; do not create them by hand.

## The layout

One repository per app, everything at the repository root:

```
cogs.app.toml        # app settings (below)
go.mod
cmd/app/main.go      # the API: `serve` and `migrate` subcommands
migrations/          # goose .sql files, embedded in the binary
public/index.html    # the UI (static files)
package.json         # must have a "build" script
package-lock.json    # needed when a parent directory has one (Builds then runs npm ci)
wrangler.toml        # the UI Worker
```

Do not mix in another project: if the repository root already belongs to
something else (another Worker, another package.json), put the CoGS app in its
own sub-directory with all of the files above and set
`root_directory = "<that directory>"`. CoGS builds `./cmd/app` there and
Cloudflare runs `npm run build` and `npx wrangler deploy` there.

## `cogs.app.toml`

Flat `key = value` lines, strings quoted, no `[tables]`. Copy this and change
the values:

```toml
name = "notes"                 # app id, lowercase, unique on the host
kind = "split"                 # Worker UI + API on the host
zone = "example.com"           # Cloudflare zone
page_subdomain = "notes"       # UI:  https://notes.example.com
api_subdomain = "notes-api"    # API: https://notes-api.example.com
bind_host = "127.0.0.1"
port = 18800                   # unique per host
pages_dir = "public"
worker_name = "cogs-notes"     # must equal `name` in wrangler.toml
tunnel_name = "cogs-notes"
deploy_mode = "pull"
deploy_branch = "main"
git_repo = "owner/notes"
# root_directory = "app"       # only when the app is not at the repository root
```

Optional keys: `d1_name`, `r2_bucket`, `max_upload_bytes` (int bytes),
`backup*` ([backups.md](backups.md)), `requires_*` (below).
Removing an app deletes only the Cloudflare resources CoGS created for it. A
`d1_name` or `r2_bucket` that already existed is used and left in place.

## Deploy modes: who starts the deploy

- **`pull` (recommended): a GitHub push starts it.** Cloudflare Workers Builds
  builds and deploys the UI; when that succeeds, CoGS builds and swaps in the
  API for the same commit. The repository's GitHub account must have the
  Cloudflare Workers Builds GitHub App installed ([deploy.md](deploy.md)).
- **`push`: CoGS starts it** (dashboard redeploy or reconcile). CoGS runs
  `npm install` and `npm run build` **on its own host** and uploads the UI. The
  host may be FreeBSD, where npm packages with native binaries (`wrangler`,
  `workerd`, `sharp`, …) fail to install. Keep push-mode UIs dependency-free.

## Install, retry, remove

- **Install:** dashboard **Add app** → repository, or on the host
  `cogs add owner/repo --mode pull --zone example.com --page notes`
  (`--mode` defaults to `push`; `--name` defaults to the repository name).
  Pull mode needs the one-time host setup in [deploy.md](deploy.md) (GitHub App,
  Builds token); the validate stage checks it and the repository before any
  Cloudflare resource is created.
- **Fix and retry:** a pull app is connected to its GitHub pushes only after the
  first install passes validate. Until then, "Retry now" and the automatic
  retry both fetch the branch and check out its tip (there is no pinned
  release yet). After a healthy release exists, retry fetches if needed but
  stays on that commit — it does not deploy new branch commits.
- **Remove:** dashboard **Delete** (on every app card) or `cogs remove <app>`.

## `wrangler.toml` and `package.json`

```toml
name = "cogs-notes"            # = worker_name
compatibility_date = "2024-06-01"
workers_dev = false

[[routes]]
pattern = "notes.example.com"  # = page_subdomain.zone
custom_domain = true

[assets]
directory = "./public"
```

```json
{ "private": true, "scripts": { "build": "node -e 0" } }
```

`build` may do real work; it gets `COGS_PUBLIC_API_URL` and
`COGS_PUBLIC_PAGE_ORIGIN` in its environment. Never put secrets in
`wrangler.toml` (`[vars]` are committed); the API reads secrets from the host's
`.env`.

## The API (`cmd/app`)

- Built with `go build ./cmd/app`, `CGO_ENABLED=0`: use pure-Go dependencies
  (SQLite: `pkg/sqliteopen`).
- `serve -env .env`: listen on `config.Load(env).ListenAddr` and answer
  `GET /health` with 200 quickly. CoGS starts each new release and waits for
  `/health` before switching to it.
- `migrate -env .env`: apply goose migrations and exit. CoGS runs it after every
  build, so migrations must be forward-only and safe to re-run.
- Background jobs: call `jobs.Expect(name, every)` once and `jobs.Report(name,
  err)` after every run; `/health` from `pkg/server` then reports a failing job.
- Host tools the app runs (Python, a CLI): declare `requires_check` and
  `requires_<os>` ([requires.md](requires.md)) and find committed scripts with
  `release.AppFile("scripts/x.py")`.

## Minimal example

`cmd/app/main.go`:

```go
package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/irgipaulius/cogs/pkg/config"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: app serve|migrate [-env .env]")
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	env := fs.String("env", ".env", "env file")
	_ = fs.Parse(os.Args[2:])
	cfg, err := config.Load(*env)
	if err != nil {
		log.Fatal(err)
	}
	switch os.Args[1] {
	case "migrate":
		// open cfg.DBPath, run goose.Up on the embedded migrations
	case "serve":
		mux := http.NewServeMux()
		mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
		log.Fatal(http.ListenAndServe(cfg.ListenAddr, mux))
	}
}
```

With `cogs.app.toml`, `wrangler.toml` and `package.json` as above and a
`public/index.html` that calls `https://notes-api.example.com`, this installs
from the CoGS dashboard (**Add app** → repository) or, on the host, with
`cogs add owner/notes --mode push --zone example.com --page notes`.

## Checklist

- [ ] All files of [the layout](#the-layout) are in one directory (the
      repository root, or `root_directory`).
- [ ] `wrangler.toml` `name` = `worker_name`; its route = `page_subdomain.zone`.
- [ ] `package.json` has a `build` script.
- [ ] `cmd/app` builds with `CGO_ENABLED=0` and handles `serve` and `migrate`.
- [ ] `GET /health` returns 200 without network calls.
- [ ] `name`, hostnames and `port` are not used by another app on the host.
- [ ] No secrets in committed files.
- [ ] Background jobs report with `jobs.Report`; host tools are in `requires_*`.
