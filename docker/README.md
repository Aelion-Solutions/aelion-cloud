# Docker

Container images and compose files for Aelion Cloud.

## Port model

| Port | Service | Who listens | Who connects |
|------|---------|-------------|--------------|
| **80** | Panel (HTTP / h2c) | `aelion-panel` | Browsers, daemons, optional Caddy |
| **443** | Panel HTTPS (or Caddy) | Panel TLS or Caddy | Browsers, daemons |
| **8080** | Panel (dev only) | `yarn dev:panel` | Next.js HMR on :3000, local daemons |
| **3000** | Next.js HMR | `yarn dev:ui` | Developers only - not a production port |
| **25565+** | Minecraft game servers | Daemon host | Players |

Product ports are **80** and **443**. UI, REST `/api`, and Connect-RPC `/rpc` (panel streams **and** daemon sessions) share that origin.

- Browser: `https://panel.example.com/` (UI), `/api/...`, `/rpc/...`
- Daemon: `https://panel.example.com/rpc` over HTTP/2. HTTP uses the same host and port as the panel (not a sibling RPC port).
- Override daemon target: `AELION_RPC_URL=https://panel.example.com/rpc`
- `AELION_RPC_HTTP2_PORT` is a rare HTTP-only override; it is not required.

`DAEMON_RPC_PORT` / the old :3002 listener are gone.

## Images

| Image | Dockerfile | Purpose | Exposes |
|-------|------------|---------|---------|
| `aelion-cloud/panel` | `docker/Dockerfile.panel` | Single Go binary with embedded UI | `80`, `443` |
| `aelion-cloud/daemon` | `docker/Dockerfile.daemon` | Node agent on game hosts | Game ports only (`25565+`) |

The daemon image includes Eclipse Temurin OpenJDK 25 (multi-arch `linux/amd64` + `linux/arm64`). The panel runtime image is Alpine with **no Node.js**.

## Build

From the repo root:

```bash
docker build -t aelion-cloud/panel:dev -f docker/Dockerfile.panel .
docker build -t aelion-cloud/daemon:dev -f docker/Dockerfile.daemon .
```

Native panel binary (export UI, embed, compile):

```bash
yarn build:panel
```

Install as an OS service: `aelion-panel install` / `aelion-daemon install`.

## Release pipeline

`.github/workflows/docker.yml` builds and publishes both images (`linux/amd64` + `linux/arm64`, with provenance & SBOM attestations) to GHCR whenever a GitHub Release is published (or via `workflow_dispatch`).

- **Path:** `ghcr.io/aelion-solutions/aelion-cloud/panel`, `ghcr.io/aelion-solutions/aelion-cloud/daemon` (GHCR paths are always lowercase, regardless of the `Aelion-Solutions` org casing).
- **Tags applied per build:**

  | Tag | When |
  |-----|------|
  | `<tag-ref>` (e.g. `v1.2.3`) | Always — the literal pushed/released tag |
  | `{{major}}.{{minor}}.{{patch}}`, `{{major}}.{{minor}}`, `{{major}}` | Always, from semver |
  | `sha-<short-sha>` | Always |
  | `latest` | Only on a published, non-prerelease GitHub Release with no `-` in the tag |
  | `rc` | Tag contains `-rc` |
  | `nightly` | Tag contains `-nightly` |

- **Pull a release directly:** `docker pull ghcr.io/aelion-solutions/aelion-cloud/panel:nightly` (`latest` exists from the first stable release on)
- Compose files without a `build:` block (`docker-compose.distributed.yml`, `examples/docker/*.yml`) default `PANEL_IMAGE`/`DAEMON_IMAGE` to this GHCR path — override with a locally built tag (e.g. `aelion-cloud/panel:dev`) to test unreleased changes instead.
- **Manual republish:** re-run via `workflow_dispatch` with `tag: <existing tag>` on GitHub-hosted `ubuntu-latest` (`GITHUB_TOKEN` already has `packages: write`).

## Compose files

| File | Purpose |
|------|---------|
| `docker/docker-compose.yml` | Panel + daemon (external PostgreSQL, Redis) on port 80 |
| `docker/docker-compose.prod.yml` | Production stack with Caddy, Postgres, Redis |
| `docker/docker-compose.dev.yml` | Local dependency stack (+ optional panel dev container on 8080) |
| `docker/docker-compose.distributed.yml` | Distributed deployment reference |
| `docker/docker-compose.local.yml` | Postgres, Redis, MinIO for host-native dev |
| `docker/docker-compose.local-https.yml` | Local Caddy HTTPS proxy to host Next :3000 + panel :8080 |
| `docker/docker-compose.daemon-dev.yml` | Standalone daemon against host panel (auto-register via `AELION_TOKEN`) |
| `docker/docker-compose.sonarqube.yml` | Self-hosted SonarQube Community Build + Postgres for local/homelab code quality & coverage |

Examples in `examples/docker/`:

| File | Purpose |
|------|---------|
| `examples/docker/docker-compose.full.yml` | Full stack in one project |
| `examples/docker/docker-compose.external.yml` | Panel + daemon against external services |

`examples/docker/docker-compose.full.yml` is the recommended quickstart — it pulls the published
GHCR release images, no build step required. `docker/docker-compose.yml` /
`docker-compose.prod.yml` build from source instead (use those when testing local changes).

Typical example run:

```bash
docker compose -f examples/docker/docker-compose.full.yml --env-file examples/docker/.env up -d
```

## Environment variables

### Panel

| Variable | Default | Purpose |
|----------|---------|---------|
| `PORT` | `80` prod / `8080` dev | Unified listener (UI, `/api`, `/rpc`) |
| `HTTPS_PORT` | `443` prod / disabled dev | TLS listener when `TLS_CERT`/`TLS_KEY` are set |
| `SERVE_UI` | `true` | Keep `true` in production. `false` / `--no-ui` skips the embedded dashboard (local Go-only / tests) |
| `UI_DIR` | embed | Serve an on-disk export instead of the embedded UI |
| `TRUST_PROXY` | `false` | Set `true` when Caddy/nginx terminates TLS |
| `TRUSTED_PROXIES` | loopback | Comma-separated proxy IPs/CIDRs trusted for `X-Forwarded-*` when `TRUST_PROXY=true` (e.g. Docker bridge CIDRs `172.16.0.0/12,10.0.0.0/8,127.0.0.1/8,::1/128`) |
| `DAEMON_RPC_ALLOW_CLEARTEXT` | `false` | Opt-in cleartext h2c in production on isolated networks |
| `TLS_CERT` / `TLS_KEY` | - | Panel terminates TLS itself (optional; Caddy can do it instead) |

### Daemon container

| Variable | Default | Purpose |
|----------|---------|---------|
| `AELION_PANEL_URL` | `http://localhost:8080` | Panel origin (`--panel-url` at register) |
| `AELION_RPC_HTTP2_PORT` | *(unset)* | Rare HTTP RPC port override |
| `AELION_RPC_URL` | *(derived)* | Full RPC base override, e.g. `https://panel.example.com/rpc` |
| `AELION_RPC_TLS_CA` | - | Custom CA for HTTPS daemon RPC |
| `AELION_RPC_TLS_INSECURE` | - | Skip TLS verification (local dev only) |
| `AELION_DATA_DIR` | `/app/data` | Credentials + connection state |
| `AELION_TOKEN` | - | Registration token; entrypoint auto-registers on first start when set |
| `AELION_SFTP_ENABLED` | `false` | Opt-in SFTP listener. Off in production compose by default |
| `AELION_SFTP_PORT` | `2222` | SFTP listen port. Publish on the daemon host when enabled |
| `AELION_PUBLIC_IP` | - | Address advertised to SFTP clients |

### Standalone dev daemon (second node on same host)

Against a panel already running on the host (`yarn dev:panel` on `:8080`):

```bash
# 1. Create node in panel → copy registration token
# 2. Start container (registers automatically, then connects)
AELION_TOKEN=<token> docker compose -f docker/docker-compose.daemon-dev.yml up -d --build

# Logs / status
docker compose -f docker/docker-compose.daemon-dev.yml logs -f daemon
docker compose -f docker/docker-compose.daemon-dev.yml exec daemon daemonctl status
```

Second isolated instance (different data volume + game ports - set `COMPOSE_PROJECT_NAME` so volumes do not collide):

```bash
COMPOSE_PROJECT_NAME=aelion-daemon-2 \
DAEMON_CONTAINER_NAME=aelion-daemon-2 \
DAEMON_GAME_PORT_START=25587 \
DAEMON_GAME_PORT_END=25597 \
AELION_TOKEN=<token2> \
docker compose -f docker/docker-compose.daemon-dev.yml up -d --build
```

See `docker/.env.daemon-dev.example` for all variables.

### Distributed / firewall

On the **panel host**, allow inbound **80/443**. Do not expose a separate daemon RPC port.

On **node hosts**, allow **outbound** TCP to the panel (`:443` for HTTPS, or `:80`/`:8080` on trusted networks), and inbound **25565+** for players. If you enable SFTP (`AELION_SFTP_ENABLED=true`), also allow inbound TCP on `AELION_SFTP_PORT` (default 2222). The daemon does not listen for panel traffic - it connects outbound only.

Caddy, when used, is one upstream:

```caddy
reverse_proxy panel:80 {
    transport http { versions h2c }
}
```

## Health checks

| Service | Check |
|---------|-------|
| Panel | `GET http://localhost/api/health` (or `:8080` in dev) |
| Daemon | Live RPC connected via `daemonctl health` (`docker/healthcheck-daemon.sh` → localhost admin API) |

## First-run setup

On first boot (before the setup wizard is completed), the panel generates a one-time setup token and prints it to its own startup output -
it is never written to the database. The setup wizard requires this token
before it can create the initial admin account.

```bash
docker compose -f docker/docker-compose.yml logs -f panel
```

Bare-metal/dev: check the terminal running `yarn dev:panel` /
`aelion-panel`. The token is cleared once setup completes.

## Notes

- Prefer full `DATABASE_URL` and `REDIS_URL` when using external managed services.
- `docker-compose.dev.yml` includes an optional `backend` service (container `aelion-panel-dev`) built from `docker/Dockerfile.backend.dev` (Go panel with live-mounted `backend/`). For host-native dev, use `yarn dev:panel` instead.
- `NEXT_PUBLIC_API_URL` is unset for the embedded panel (same origin). `yarn dev:ui` rewrites `/api` and `/rpc` to `http://localhost:8080` when it is empty.
- Production compose uses Docker networks `aelion-internal` (postgres/redis/panel) and `aelion-public` (panel + Caddy). The dashboard ships as a static export inside `aelion-panel`; there is no separate Node UI service.
