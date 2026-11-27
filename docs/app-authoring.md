# Writing a CoGS app

This is the contract between an app repository and CoGS: what files must exist,
what goes in `cogs.app.toml`, and what CoGS does with them. Coding agents: follow
it literally and finish with the [checklist](#checklist). The reconcile
**validate** stage checks most of these rules and its error says what to change.

## What CoGS runs

A CoGS app is a **Go HTTP API** that runs on the CoGS host, plus (for `split`
apps) a **static UI** served by a Cloudflare Worker.

| Part | Built from | Served at |
|------|-----------|-----------|
| API | `go build ./cmd/app` in the build directory, run as `cogs-app serve -env .env` | `https://<api_subdomain>.<zone>` → Tunnel → `bind_host:port` |
| UI (`split`) | files in `pages_dir` (after `npm run build`, if any) | `https://<page_subdomain>.<zone>` (Worker static assets) |
| UI (`combined`) | embedded in the Go binary | `https://<page_subdomain>.<zone>`, same host as the API |

The **build directory** is `root_directory` (relative to the git repository
root) when set, otherwise the directory holding `cogs.app.toml`.

## Repository layout

Minimal split app with its own repository (`cogs.app.toml` at the root, so no
`root_directory`):

```
cogs.app.toml
go.mod                 # module for the API
cmd/app/main.go        # package main: serve | migrate subcommands
internal/db/migrations/00001_init.sql
public/index.html      # pages_dir: the static UI
package.json           # pull mode: must have a "build" script
wrangler.toml          # pull mode: the UI Worker, name = worker_name
```

In a monorepo, put the app in a sub-directory (for example `apps/notes/`) with
the same files inside it, and set `root_directory = "apps/notes"`.

**One build directory holds everything.** `go.mod` + `cmd/app/`, `package.json`
and `wrangler.toml` all live in the build directory. A repository whose root
already has another project's `package.json`/`wrangler.toml` (for example a
separate Worker) must not reuse them: give the CoGS app its own directory with
its own files and point `root_directory` at it.

## `cogs.app.toml`

Flat TOML: `key = value` lines and `#` comments, no `[tables]`. Strings are
quoted, numbers and booleans are bare.

| Key | Type | Required | Example | Meaning |
|-----|------|----------|---------|---------|
| `name` | string | yes | `"notes"` | App id. Lowercase, unique on the host. |
| `kind` | string | yes | `"split"` | `split` (Worker UI + API host) or `combined` (one host, UI embedded in the binary). |
| `zone` | string | yes | `"example.com"` | Cloudflare zone the hostnames live in. |
| `page_subdomain` | string | yes | `"notes"` | UI host = `notes.example.com`. Empty means the zone apex. |
| `api_subdomain` | string | split | `"notes-api"` | API host = `notes-api.example.com`. Defaults to `<page_subdomain>-api`. |
| `bind_host` | string | yes | `"127.0.0.1"` | Address the API listens on. Keep loopback; the Tunnel reaches it. |
| `port` | int | yes | `18800` | API port. Unique per host. |
| `pages_dir` | string | split | `"public"` | Static UI directory, relative to the app directory. |
| `worker_name` | string | split | `"cogs-notes"` | Cloudflare Worker serving the UI. |
| `tunnel_name` | string | no | `"cogs-notes"` | Cloudflare Tunnel name. |
| `pages_project` | string | no | `"cogs-notes"` | Legacy name; used as the Worker name when `worker_name` is empty. |
| `deploy_mode` | string | no | `"pull"` | `push` (default) or `pull`. See below. `pull` needs `kind = "split"`. |
| `deploy_branch` | string | no | `"main"` | Branch that deploys. Default `main`. |
| `git_repo` | string | pull | `"owner/notes"` | GitHub repository. |
| `root_directory` | string | no | `"apps/notes"` | Build directory relative to the repository root. |
| `d1_name` | string | no | `"cogs-notes-edge"` | Optional D1 edge cache (SQLite on the host stays the source of truth). |
| `r2_bucket` | string | no | `"cogs-notes-files"` | Optional R2 bucket. |
| `max_upload_bytes` | int | no | `52428800` | Request body limit. |
| `attachments`, `blob_key_prefix` | bool, string | no | `true`, `"notes/"` | Blob storage options. |
| `backup`, `backup_every`, `backup_keep`, … | | no | `true`, `"24h"`, `7` | SQLite snapshots, see [backups.md](backups.md). |
| `requires_check`, `requires_<os>` | array, string | no | see below | Host packages, see [requires.md](requires.md). |

Hostnames must be unique across apps on the host; validate refuses a hostname
another app owns. CoGS creates the DNS records, the Tunnel ingress for the API
host and the Worker custom domain for the UI host. Do not create them by hand.

## Deploy modes: who starts the deploy

Both modes deploy the **API** the same way (CoGS builds the commit on the host,
health-checks it, then swaps it in). They differ in who notices the new commit
and who builds the **UI**.

- **`push`**: CoGS starts it. A reconcile (dashboard, `cogs redeploy`, or the
  periodic loop) fetches the branch, builds the UI on the CoGS host
  (`npm install` + `npm run build` when there is a `package.json`) and uploads
  it with `wrangler deploy`. Nothing has to be configured in Cloudflare.
- **`pull`**: GitHub starts it. A push to `deploy_branch` triggers
  **Cloudflare Workers Builds**, which clones the repository and runs, in the
  build directory, `npm run build` then `npx wrangler deploy`. When the build
  succeeds, Cloudflare sends an event to a queue that CoGS reads, and CoGS
  then deploys the API for that commit. A failed UI build leaves the running
  API alone.

Pull mode therefore needs, committed in the build directory:

- `wrangler.toml` with `name` equal to `worker_name`, a custom-domain route for
  the page host and an `[assets]` directory:

  ```toml
  name = "cogs-notes"
  compatibility_date = "2024-06-01"
  workers_dev = false

  [[routes]]
  pattern = "notes.example.com"
  custom_domain = true

  [assets]
  directory = "./public"
  ```

- `package.json` with a `build` script. A static UI with nothing to build can use
  `"build": "node -e 0"`. CoGS sets `COGS_PUBLIC_API_URL` and
  `COGS_PUBLIC_PAGE_ORIGIN` in the build environment.
- Do not put secrets in `wrangler.toml` `[vars]`: they are committed and public
  to anyone with repository access. The API's secrets belong in the host `.env`.

On first install CoGS deploys the Worker once itself so Workers Builds can attach
to it. If the UI cannot be built on the host, it deploys a placeholder page and
the first Workers Build replaces it.

## Build and npm on the host

The CoGS host may be FreeBSD, macOS, Linux or Windows. Anything built **on the
host** (the Go API always; the UI in push mode) must build there:

- Go: `CGO_ENABLED=0`, so use pure-Go dependencies (for SQLite,
  `modernc.org/sqlite` via `pkg/sqliteopen`).
- npm (push mode): dependencies with platform-native binaries, such as `workerd`
  (pulled in by `wrangler`), `esbuild` on uncommon platforms or `sharp`, can fail
  to install on FreeBSD. Keep UI build dependencies small, or use pull mode so
  the UI builds on Cloudflare.
- Build failures show the failing command's last output lines in the dashboard
  and the reconcile log.

## The API process

`cmd/app/main.go` takes a subcommand and `-env <file>`:

- `serve`: listen on `config.Load(...).ListenAddr` (`COGS_LISTEN`, which CoGS sets) and
  answer `GET /health` with 200. Using `pkg/server.NewMux` gives you `/health`
  and job health for free.
- `migrate`: apply database migrations and exit (see below).

`pkg/config.Load(envFile)` reads `COGS_*` settings (`COGS_DB_PATH`,
`COGS_PUBLIC_PAGE_ORIGIN`, `COGS_PUBLIC_API_URL`, …). CoGS starts a new release
on a spare port and waits for `/health` before switching traffic, so `/health`
must not depend on the network or on slow jobs.

## Migrations

Use goose SQL files embedded in the binary:

```go
//go:embed migrations/*.sql
var migrations embed.FS

func MigrateUp(ctx context.Context, db *sql.DB) error {
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("sqlite"); err != nil {
		return err
	}
	return goose.UpContext(ctx, db, "migrations")
}
```

The reconcile `migrate` stage runs `cogs-app migrate -env .env` after each new
release is built. Migrations must be forward-only and safe to run again
("no migrations to run" is the normal message when nothing changed). A binary
without a `migrate` subcommand is skipped.

## Runtime requirements

Scripts or tools the app runs at runtime (a Python scraper, a CLI) are declared
with `requires_check` and `requires_<os>` so installing the app installs them.
Find committed files of the running release with `release.AppFile("scripts/x.py")`
instead of a path relative to the working directory. Full reference:
[requires.md](requires.md).

## Background job health

A background job that only logs its errors looks healthy from outside. Report
every run so `/health` (and the dashboard) shows a failing or stuck job:

```go
jobs.Expect("poll", 15*time.Minute) // stale after 3 missed intervals
go func() {
	for range time.Tick(15 * time.Minute) {
		jobs.Report("poll", poll(ctx))
	}
}()
```

`/health` stays 200 but reports `"degraded": true` with the job's last error.

## Minimal example

`cogs.app.toml`:

```toml
name = "notes"
kind = "split"
zone = "example.com"
page_subdomain = "notes"
api_subdomain = "notes-api"
bind_host = "127.0.0.1"
port = 18800
pages_dir = "public"
worker_name = "cogs-notes"
tunnel_name = "cogs-notes"
deploy_mode = "pull"
deploy_branch = "main"
git_repo = "owner/notes"
```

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
		// open cfg.DBPath and run goose migrations here
	case "serve":
		mux := http.NewServeMux()
		mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
		log.Fatal(http.ListenAndServe(cfg.ListenAddr, mux))
	}
}
```

`public/index.html` fetches from `https://notes-api.example.com`, and
`package.json` / `wrangler.toml` are as in [pull mode](#deploy-modes-who-starts-the-deploy).

## Checklist

- [ ] `cogs.app.toml` sits in the app directory with `name`, `kind`, `zone`,
      `page_subdomain`, `api_subdomain` (split), `bind_host`, `port`, `pages_dir`
      and `worker_name` (split).
- [ ] Hostnames and port are not used by another app on the host.
- [ ] `root_directory` (if set) is a real directory in the repository and holds
      the app's own `go.mod` and `cmd/app/`.
- [ ] `go build ./cmd/app` works with `CGO_ENABLED=0`.
- [ ] `cmd/app` handles `serve` and `migrate` with `-env`, and `serve` answers
      `GET /health` quickly.
- [ ] Migrations are embedded goose files and safe to re-run.
- [ ] Pull mode: `git_repo` is set; the build directory has `wrangler.toml`
      (`name` = `worker_name`, route = page host, `[assets]`) and a
      `package.json` with a `build` script.
- [ ] Push mode: the UI build's npm dependencies install on the host OS.
- [ ] No secrets in committed files (`wrangler.toml` `[vars]`, `.env`).
- [ ] Runtime tools are declared with `requires_*`; scripts are found with
      `release.AppFile`.
- [ ] Background jobs call `jobs.Expect` and `jobs.Report`.
