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

## 2) Build images (optional if already pulled)

```bash
cd ../..
docker build -t aelion-cloud/panel:latest -f docker/Dockerfile.panel .
docker build -t aelion-cloud/daemon:latest -f docker/Dockerfile.daemon .
```

## 3) Run full stack (all services in compose)

```bash
cd examples/docker
docker compose -f docker-compose.full.yml --env-file .env up -d
```

## 4) Check full stack

```bash
docker compose -f docker-compose.full.yml --env-file .env ps
docker compose -f docker-compose.full.yml --env-file .env logs -f panel
docker compose -f docker-compose.full.yml --env-file .env logs -f daemon
```

## 5) Run external mode (optional)

```bash
cd examples/docker
docker compose -f docker-compose.external.yml --env-file .env up -d
```

## 6) Check external mode

```bash
docker compose -f docker-compose.external.yml --env-file .env ps
docker compose -f docker-compose.external.yml --env-file .env logs -f panel
docker compose -f docker-compose.external.yml --env-file .env logs -f daemon
```

## Notes

- Image names used:
  - `aelion-cloud/panel`
  - `aelion-cloud/daemon`
- You can override images with `PANEL_IMAGE` and `DAEMON_IMAGE`.
- **Ports:** panel publishes **80** (and **443** when Caddy or panel TLS is used). UI, `/api`, and `/rpc` (including daemon sessions) share that origin. The daemon is an outbound client - it does not listen on any API port.
- If external services require TLS, provide full `DATABASE_URL` and `REDIS_URL` and leave host/port vars as defaults.
