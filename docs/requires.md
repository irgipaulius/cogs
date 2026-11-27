# Runtime requirements (`requires_*`)

An app that needs host packages at runtime (an interpreter, a CLI, native
libraries for a background job) declares them in `cogs.app.toml`, so installing
the app provisions them instead of the job failing later:

```toml
# Command that exits 0 when everything is present; runs in the app directory.
requires_check = ["sh", "scripts/python.sh", "scripts/worker.py", "--check"]
# Packages that satisfy it, per host family (space-separated names).
requires_freebsd = "py311-sqlite3 py311-numpy"
requires_debian = "python3 python3-numpy"
requires_alpine = "python3 py3-numpy"
requires_darwin = "python numpy"
```

Each release snapshots the app's committed files next to its binary
(`.cogs/releases/<app>/<commit>/app/`), and the `build_release` stage runs
`requires_check` there, so the check and the packages always match the commit
being deployed. If it fails:

- CoGS running as root (or with `COGS_PKG_ESCALATE=sudo` / `doas`, used
  non-interactively) installs the packages for the host with `pkg` or `apt-get`,
  then runs the check again.
- Before installing it does a dry run and refuses if the install would upgrade,
  reinstall or remove packages already on the host; that is an OS upgrade
  decision for the operator.
- Otherwise the reconcile stops with the exact install command to run, and the
  dashboard shows it. `cogs doctor` reports the same.

Package names are validated; `requires_*` never runs arbitrary root commands.
`apk` and `brew` hosts get the command printed rather than run.

At runtime an app finds its own committed files (scripts, assets) for the running
release with `release.AppFile("scripts/worker.py")`; it falls back to the
relative path under `go run` and in tests.
