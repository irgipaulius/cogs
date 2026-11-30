# Changelog

## v0.1.1 — unreleased

- Reconcile drops stale public hostnames when an app's desired hosts change (for example split → combined): unused API DNS, tunnel ingress, hostname claims, and the static UI Worker (plus its Workers Builds hook). The committed `deploy_mode` is applied so a combined app is not patched back to pull. Ingress prune also uses stale DNS names and leftover tunnel hostnames that still point at the app, so a hostname is not left published after its DNS claim was already removed.
- Admin dashboard metrics: one bounded `GET /api/metrics/history` load, then new samples over SSE (`/api/metrics/stream`) with `Last-Event-ID` resume. `/api/metrics/latest` (full 900-sample history on every poll) and `/api/cockpit` are removed.
- `cogs launch` interactive deploy (Wrangler login, domain, Pages, tunnel, D1, R2, local server)
- `apps/todo` (formerly examples/todo-app) with offline queue, image uploads, stress controls
- Workspace orchestrator (`cogs.workspace.json`, `cogs apps list`, launch by app name)
- Cross-platform CLI install scripts (`scripts/install.sh`, `scripts/install.ps1`)
- `pkg/cors`, `pkg/launch`, R2 raw upload/get helpers

## v0.1.0 — 2026-10-20

- Initial public boilerplate: `pkg/*`, embedded `cogs new` template, `cogs` CLI
- Outbox-based D1/R2 sync, private tunnel helpers, docs and examples
