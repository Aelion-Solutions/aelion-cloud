# Aelion Cloud - Go panel

Panel REST API, embedded dashboard, panel Connect-RPC (`/rpc`), and daemon Session RPC on **one** listener (h2c, optional TLS).

## Prerequisites

- Go 1.26+
- Local infra from the repo root:

```powershell
cd docker
docker compose -f docker-compose.local.yml up -d
```

Defaults used by integration tests (override with env):

| Variable | Default |
|----------|---------|
| `TEST_DATABASE_URL` | `postgresql://aelion:aelion_dev@localhost:5432/aelion_dev` |
| `TEST_REDIS_URL` | `redis://:aelion_redis_dev@localhost:6380/0` |

Postgres credentials match `docker/docker-compose.local.yml` (`aelion` / `aelion_dev`). Redis is published on host port **6380**.

## Build and unit tests

```powershell
cd backend
$env:PATH += ";$(go env GOPATH)\bin"
go build ./...
go vet ./...
go test ./...
```

From the repo root: `yarn test:backend`, `yarn build:panel`, `yarn lint:backend`.

`yarn build:panel` exports the Next.js UI, copies it into `internal/ui/dist`, and compiles `aelion-panel`. `go test` uses a placeholder page in that embed so a frontend export is not required.

Schema tables and Postgres enums are generated from `spec/models/*.tsp` via `yarn codegen`. sqlc **queries** in `internal/store/queries/` are edited manually; run `yarn codegen` (or `cd backend && sqlc generate`) after query changes.

## Integration tests

Integration tests use the `integration` build tag, real Postgres, and real Redis. Each run creates an isolated database (`aelion_test_<random>`) and applies goose + River migrations.

```powershell
cd backend
go test -tags=integration ./... -count=1
```

If Postgres or Redis is unreachable, tests call `t.Skip` rather than fail.

## Run the server

```powershell
cd backend
go run ./cmd/aelion-panel
```

Or from the repo root: `yarn dev:backend` (listens on **:8080**).

A built `aelion-panel` binary starts in the **foreground** with console logs. It is not a Windows/systemd service unless you run `aelion-panel install` (the service launches `aelion-panel service`).

User directories (override with `AELION_DATA_DIR`, which uses `<dir>/{.env,data,logs}`):

| Mode | Config | Data | Logs |
| --- | --- | --- | --- |
| Linux service (default production) | `/etc/aelion/panel.env` | `/var/lib/aelion/panel` | `/var/log/aelion/panel` |
| Linux console (unprivileged) | `~/.config/aelion/panel` | `~/.local/share/aelion/panel` | `~/.local/state/aelion/panel` |
| Windows service | `%ProgramData%\Aelion\panel` | `...\panel\data` | `...\panel\logs` |
| Windows console | `%LOCALAPPDATA%\Aelion\panel` | `...\panel\data` | `...\panel\logs` |

Install the binary under `/opt/aelion/bin` (Linux) or `%ProgramFiles%\Aelion` (Windows). Do not store data next to the exe. `go run` / `yarn dev:backend` keep repo-relative `./data` and `./logs`. macOS is not a supported host OS.

`aelion-panel install` / `uninstall` register an OS service (`aelion-panel service` under systemd / Windows SCM). Interactive runs stay in the foreground.

Configure via root `.env` (see repo `.env.example`). Required: `DATABASE_URL`, `REDIS_URL`. Production also requires `JWT_SECRET` and `JWT_REFRESH_SECRET`.
