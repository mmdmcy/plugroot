# Plugroot

Control center for one small private server, driven by a manifest: Docker Compose stacks, Git checkouts, systemd services, private ports, with a terminal and a web dashboard.

Not a PaaS. Meant for localhost or a private network, never the public Internet.
One Go program, standard library only.


## Layout

- `*.go`: The `plugroot` command: manifest, apply, services, doctor, backup and restore, releases, TUI, web.
- `plugroot.toml`: The public manifest; `plugroot.local.example.toml` and `.env.example` show the private overlay.
- `deploy/`: Compose file and systemd units for a host.
- `examples/compose/`: A neutral Compose stack bound to `PLUGROOT_PRIVATE_IP`.
- `scripts/plugroot`: Launcher that adds `--root` and `sudo` where a command needs it.
- `archive/rust/`: The earlier Rust version, with its tests; not shipped.
- `docs/`: [Architecture](docs/architecture.md), [manifest](docs/manifest.md), [operations](docs/operations.md), [security](docs/security.md), [backup and restore](docs/restore.md), [emergency export](docs/emergency.md), [migration](docs/migration.md).


## Status

| Check                 | Linux |
|-----------------------|-------|
| `go vet`, `go test`   | Y     |

Linux with systemd; Docker for Compose services.


## Use

Two roots: the code root, a Git checkout safe to push, and the state root, private and never a Git repository.

```sh
sudo install -d -o "$USER" -g "$USER" -m 700 /opt/plugroot-state
cp .env.example /opt/plugroot-state/.env
cp plugroot.local.example.toml /opt/plugroot-state/plugroot.local.toml
go run . doctor
go run . apply --dry-run
go run . tui
```

| Command | Does |
|---------|------|
| `status [--json]`, `list` | Every service and repository, and its state. |
| `apply [--dry-run] [--sync-repos]` | Writes files, folders and units the manifest asks for. |
| `repos sync` | Clones, fetches or pulls the managed checkouts. |
| `up`, `down`, `restart`, `logs SERVICE\|all` | Service lifecycle. |
| `doctor [--json] [--strict]`, `release-check` | Read-only host, Docker and service checks. |
| `release SERVICE [BINARY\|rollback] [--restart]` | Installs a new build of a systemd service, keeps the old one for rollback. |
| `backup [check] [DIR]`, `restore [check\|finish] [DIR]` | Backup of both roots, restore on a fresh host. |
| `emergency export --output DIR --yes` | Encrypted rescue export. |
| `tui [--once]`, `web [--bind ADDR]...` | Terminal and web dashboards (web on `127.0.0.1:8786`). |
| `boundary [--strict]`, `audit-public [--install-hook]` | Checks that no private state is in the code root or the repository. |

Every command but `restore` takes `--root PATH` for the code root.
Files read: `plugroot.toml`, `$PLUGROOT_STATE_ROOT/.env`, `$PLUGROOT_STATE_ROOT/plugroot.local.toml`.


## Build

```sh
CGO_ENABLED=0 GOPROXY=off go build -trimpath -ldflags '-s -w' -o plugroot .
gofmt -l . && go vet ./... && go test ./...
./plugroot audit-public && ./plugroot boundary --strict
```


## License

MIT, see [LICENSE](LICENSE).
