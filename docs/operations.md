# Operations

Plugroot should have one predictable host command:

```bash
plugroot <subcommand>
```

The installed `/usr/local/bin/plugroot` launcher delegates to the real binary in
the code checkout, normally `/opt/plugroot/bin/plugroot`, and adds the expected
`--root /opt/plugroot` argument. This keeps daily operations consistent without
requiring operators to remember checkout paths.

## Command Shape

Use subcommands for operator actions:

```bash
plugroot status
plugroot doctor
plugroot release-check
plugroot tui
plugroot apply --dry-run
plugroot repos sync
plugroot up example-web
plugroot logs example-web
```

Avoid adding separate dash-named host commands such as `plugroot-tui`. They make
the interface harder to predict and drift away from the CLI help text. If a
shortcut is needed later, prefer a shell alias outside the repo instead of a new
installed command.

## Health Checks

`plugroot doctor` is the read-only first stop before cleanup work. It checks:

- the code/state boundary
- public audit findings
- declared service health
- CPU load, memory, and root disk pressure
- failed system and user units
- broad UFW allow rules
- public Tailscale Funnel exposure
- unexpected wildcard TCP listeners
- stale Docker containers, networks, volumes, and cache
- retired tmux sessions
- stale FUSE mounts

By default it exits nonzero for errors. Use `--strict` when warnings should also
fail a check, and `--json` when another tool needs structured output.

## Release Checks

Run `plugroot release-check` before publishing, pulling into production, or
restarting an important service. It fails when the code/state boundary is not
clean, tracked files fail the public audit, the Plugroot checkout is dirty, or a
manifest-managed repo checkout has uncommitted changes.

## Emergency Export

Before a reinstall, disk migration, or state-root move, create a manual
encrypted rescue bundle:

```bash
plugroot backup check
plugroot backup
```

Use `plugroot backup /media/$USER/USB` when writing directly to a mounted
external disk. See `docs/emergency.md` for passphrase guidance, restore notes,
and the exact capture scope.

To inspect a backup from another machine:

```bash
plugroot restore check /media/$USER/USB
```

To restore a fresh host after prerequisites are installed:

```bash
plugroot restore /media/$USER/USB
plugroot restore finish
```

## Applying Changes

Before a real `plugroot apply`, run:

```bash
plugroot boundary --strict
plugroot audit-public
plugroot apply --dry-run
```

The dry run should show only the files, directories, repos, and units you expect
to touch. Host-specific files copied by `apply` should come from the private
state root, not from the public checkout.

By default, `plugroot apply` skips repository network updates. Use
`plugroot repos sync` when you want to clone, fetch, or pull managed repos, or
`plugroot apply --sync-repos` when you intentionally want syncing combined with
an apply.

## Binary releases

A `systemd` service whose unit runs `<state root>/releases/<id>/current/<id>`
gets new builds through `plugroot release`:

```text
plugroot release motehold                      # list builds, mark current
plugroot release motehold target/release/motehold --restart
plugroot release motehold rollback --restart
```

Each build is copied into `releases/<id>/<UTC stamp>/` and `current` is
flipped with one rename, so the previous build stays on disk for rollback.
Without `--restart` the running service keeps the old build until
`plugroot restart <id>`. The releases directory must be writable by whoever
runs the command (root-owned directories need `sudo`).

## Web dashboard

`plugroot web` serves a small private dashboard.

- Plugroot Web Basic auth / login through `PLUGROOT_WEB_USER` and
  `PLUGROOT_WEB_PASSWORD`; optional only while every bind address is loopback.
- Minimal unauthenticated component health at
  `/.well-known/linuxmice/component`; it exposes no service inventory, state
  paths, repository details, or credentials.
- `plugroot web` accepts repeated `--bind` flags, and `PLUGROOT_WEB_BIND` may
  list comma-separated addresses. Keep `127.0.0.1:8786` in that list on a host
  whose dashboard binds a private carrier address, so the loopback endpoint
  declared in `linuxmice-component.toml` stays reachable for LinuxMice.

`linuxmice-component.toml` is the canonical optional catalog declaration for
that status surface. Plugroot does not require LinuxMice to run and LinuxMice
does not read Plugroot's private manifest or runtime state.
