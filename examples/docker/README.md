# Example Docker Setup

This example folder contains two compose modes:
- `docker-compose.full.yml` -> all services in one compose (PostgreSQL, Redis, panel, daemon)
- `docker-compose.external.yml` -> only panel + daemon, using external PostgreSQL/Redis

## 1) Prepare env

```bash
cd examples/docker
cp .env.example .env
# edit .env
```

## 2) Run full stack (pulls prebuilt GHCR images by default)

```bash
cd examples/docker
docker compose -f docker-compose.full.yml --env-file .env up -d
```

Optional — build images locally instead of pulling from GHCR (set `PANEL_IMAGE` / `DAEMON_IMAGE` in `.env` to match):

```bash
cd ../..
docker build -t ghcr.io/aelion-solutions/aelion-cloud/panel:nightly -f docker/Dockerfile.panel .
docker build -t ghcr.io/aelion-solutions/aelion-cloud/daemon:nightly -f docker/Dockerfile.daemon .
```

## 3) Check full stack

```bash
docker compose -f docker-compose.full.yml --env-file .env ps
docker compose -f docker-compose.full.yml --env-file .env logs -f panel
docker compose -f docker-compose.full.yml --env-file .env logs -f daemon
```

## 4) Run external mode (optional)

```bash
cd examples/docker
docker compose -f docker-compose.external.yml --env-file .env up -d
```

## 5) Check external mode

```bash
docker compose -f docker-compose.external.yml --env-file .env ps
docker compose -f docker-compose.external.yml --env-file .env logs -f panel
docker compose -f docker-compose.external.yml --env-file .env logs -f daemon
```

## Notes

- Default GHCR images used by the compose files:
  - `ghcr.io/aelion-solutions/aelion-cloud/panel:nightly`
  - `ghcr.io/aelion-solutions/aelion-cloud/daemon:nightly`
- There is no stable release yet, so `latest` does not exist. Switch to it once 0.8.0 is released.
- You can override images with `PANEL_IMAGE` and `DAEMON_IMAGE` in `.env`.
- **Ports:** panel publishes **80** (and **443** when Caddy or panel TLS is used). UI, `/api`, and `/rpc` (including daemon sessions) share that origin. The daemon is an outbound client - it does not listen on any API port.
- If external services require TLS, provide full `DATABASE_URL` and `REDIS_URL` and leave host/port vars as defaults.
