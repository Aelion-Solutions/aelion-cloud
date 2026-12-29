# Aelion Daemon (AEmon)

Aelion Daemon (AEmon) is the remote node agent that runs on each Minecraft server host. It manages server processes, monitors resource usage, and communicates with the **panel** over Connect-RPC Session (HTTP/2).

The daemon is written in Go and is designed to be lightweight, secure, and easy to deploy.

## Deploy Methods

- **Docker**: Recommended for local deps. Use `docker/Dockerfile.daemon` or the compose files under `docker/`.
  - **Host panel + container daemon**: `docker/docker-compose.daemon-dev.yml` - set `AELION_TOKEN` for auto-registration on first start.
- **Linux systemd**: The supported production path. Install the binary under `/opt/aelion/bin` and run `aelion-daemon install`.
- **Windows service**: Install under `%ProgramFiles%\Aelion` and run `aelion-daemon.exe install`. Data is `%ProgramData%\Aelion`.

## Binary Builds

From the repo root:

```bash
yarn build:daemon
```

Or from `daemon/`:

```bash
make build
make cross-compile   # linux/windows targets in bin/
```

Output binaries:

- `daemon/bin/aelion-daemon` (or `aelion-daemon.exe` on Windows)
- `daemon/bin/daemonctl` (or `daemonctl.exe` on Windows)

## Development

Run the daemon in the foreground:

```bash
yarn dev:daemon
```

Equivalent from `daemon/`:

```bash
go run ./cmd/aelion-daemon
```

Run tests and static checks:

```bash
go test ./...
make fmt-check   # verify gofmt -s on cmd/ + internal/
make lint        # golangci-lint via go run (see daemon/.golangci.yml)
```

From the repo root:

```bash
yarn lint:daemon      # gofmt -s check + golangci-lint (CI lint job; cross-platform)
yarn fmt:daemon       # apply gofmt -s to cmd/ + internal/
yarn typecheck        # TS workspaces + daemon go build (compile check)
```

`yarn lint` includes daemon formatting and `golangci-lint` (errcheck, govet, ineffassign, staticcheck, unused). `yarn typecheck` compiles the daemon (`go build ./...`) but does not re-run gofmt or golangci-lint - those live in lint only.

Run `yarn fmt:daemon` before committing Go changes. `gofmt` is idempotent once applied (including normalizing `//comment` → `// comment`); CI fails only when formatted output is not committed. Go files use LF line endings (see root `.gitattributes`).

`node scripts/daemon-lint.mjs` (also wired as `yarn lint:daemon`) uses a pinned `golangci-lint` v2 via `go run` (see `daemon/.golangci.yml`); no global install or `make` required.

Proto-generated Go code lives in the shared `gen/go/` module and is produced by
`yarn proto:install-plugins` (once) then `yarn proto:generate` at the
repo root. Plugins are local (`protoc-gen-go`, `protoc-gen-connect-go`); remote
BSR codegen is not used.

## Daemon Control CLI (`daemonctl`)

The easiest way to manage the daemon locally:

```bash
yarn daemonctl register --token <TOKEN> --panel-url <URL>
yarn daemonctl start
yarn daemonctl status
yarn daemonctl stop
```

Or after `make build`, invoke `daemon/bin/daemonctl` directly.

### Commands

| Command | Description |
|---------|-------------|
| `register` | Register this node with the panel. Supports `--token`, `--panel-url`, and `--force`. |
| `start` | Start the daemon in the background. |
| `stop` | Stop the daemon gracefully. |
| `restart` | Restart the daemon. |
| `status` | Show registration and process status. |
| `run` | Run the daemon in foreground (useful for development). |
| `logs` | Show recent daemon logs. |
| `reset` | Wipe data for testing. See [Reset for Testing](#reset-for-testing). |
| `unregister` | Remove local registration credentials (stops daemon if running). |
| `kill` | Force kill the daemon. |
| `rotate-keys` | Rotate authentication keys. |

### Environment Variables

| Variable | Description |
|----------|-------------|
| `AELION_TOKEN` | Registration token (Docker entrypoint auto-registers when set) |
| `AELION_PANEL_URL` | Panel origin for registration |
| `AELION_ADMIN_BIND` | Override localhost admin API bind (`unix:…` or `tcp:127.0.0.1:9100`) |
| `AELION_FORCE` | Skip confirmation prompts |
| `AELION_DATA_DIR` | Override data root (`daemon/`, `servers/`, `logs/`). Unset: `go run` uses `<repo>/data`. Linux **service** (the supported production path): `/var/lib/aelion` + `/var/log/aelion/daemon` + `/etc/aelion/daemon.env`. Unprivileged Linux console: XDG. Windows service: `%ProgramData%\Aelion`; Windows console: `%LOCALAPPDATA%\Aelion`. Binary install prefix: `/opt/aelion/bin` or `%ProgramFiles%\Aelion`. |
| `LOG_LEVEL` | Log verbosity (`debug` / `info` / `warn` / `error`; `yarn dev:daemon` defaults to `debug`) |
| `AELION_LOG_CONSOLE` | Mirror slog to the terminal (`1` default; set `0` to file-only) |
| `AELION_SFTP_ENABLED` | SFTP listener (`yarn dev:daemon` defaults to `true`; production compose stays off) |
| `AELION_SFTP_PORT` | SFTP listen port (default `2222`) |
| `GROUP_IMAGE_CACHE_MAX_MB` | Size limit for the group server golden images in `<cache>/grim` (default `10240`; `0` disables). Least recently used images are removed first, outdated templates before current ones. |
| `GROUP_IMAGE_CACHE_MAX_AGE_HOURS` | How long an image of an outdated template is kept after its last use (default `72`; `0` disables) |

Quick register when env vars are set:

```bash
export AELION_TOKEN="your-token"
export AELION_PANEL_URL="https://panel.yourdomain.com"
yarn daemonctl register
```

## Registering Nodes

On first start, the daemon checks for a valid RSA key pair under the data directory. If none exist, it generates a pair and prompts for registration with the panel. After registration, the daemon exposes a **localhost-only admin API** (Unix socket at `<data>/daemon/admin.sock` on Linux/Docker, or `127.0.0.1:9100` on Windows) for live RPC session status. Query it with `daemonctl status` or `daemonctl health`.

## Reset for Testing

```bash
yarn daemonctl reset
yarn daemonctl reset --all --yes
yarn daemonctl reset --servers --logs
yarn daemonctl reset --credentials   # include unregister without prompt
yarn daemonctl reset --no-credentials  # skip unregister prompt
yarn daemonctl reset --templates
yarn daemonctl unregister
```

Default `reset` wipes servers, logs, and runtime files, then asks whether to unregister. The daemon is stopped before cleanup. Use `--yes` or `AELION_FORCE=1` to skip the proceed prompt (unregister still prompts unless `--credentials` or `--no-credentials`).

## Direct `aelion-daemon` Commands

The `aelion-daemon` binary also supports a small CLI for service-style deployments:

- `aelion-daemon` - start in foreground (must be registered)
- `aelion-daemon register --token <TOKEN> --panel-url <URL>`
- `aelion-daemon status`
- `aelion-daemon rotate-keys`
- `aelion-daemon unregister`

Useful when running under systemd or Docker where `daemonctl` process management is not needed.

## Layout

| Path | Purpose |
|------|---------|
| `cmd/aelion-daemon/` | Main daemon entrypoint |
| `cmd/daemonctl/` | Control CLI |
| `internal/` | Application packages |
