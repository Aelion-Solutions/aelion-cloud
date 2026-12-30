# Example Docker Setup

This example folder contains two compose modes:
- `docker-compose.full.yml` -> all services in one compose (PostgreSQL, Redis, panel, daemon)
- `docker-compose.external.yml` -> only panel + daemon, using external PostgreSQL/Redis

## 1) Prepare env

```bash
cd examples/docker
[ -f .env ] || install -m 600 .env.example .env
# Fill in random passwords and secrets
for key in POSTGRES_PASSWORD REDIS_PASSWORD JWT_SECRET JWT_REFRESH_SECRET TWO_FACTOR_ENCRYPTION_KEY; do
  sed -i "s/^$key=$/$key=$(openssl rand -hex 32)/" .env
done
```

Compose stops with an error if one of them is missing. Keep a copy of `.env`:
without `TWO_FACTOR_ENCRYPTION_KEY`, two-factor logins stop working. PostgreSQL
keeps the password of its first start, so don't change it in `.env` later.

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

Get the setup token and open the panel at `http://<server-ip>/`:

```bash
docker compose -f docker-compose.full.yml logs panel | grep -A 1 "SETUP TOKEN"
```

Signing in over plain HTTP only works on localhost and private addresses. On a
rented server, use a tunnel (`ssh -L 8080:localhost:80 user@server`, then
`http://localhost:8080`) or set up HTTPS.

### Connect the node

The daemon container keeps restarting until it is registered:

1. In the panel, open **Nodes**, click **Add node** and copy the token
   ("Copy as": raw token).
2. Set it as `AELION_TOKEN` in `.env`.
3. Run `docker compose -f docker-compose.full.yml up -d` again.

The node publishes ports 25565 to 25575. Widen the range in the compose file
for more servers.

## 4) Run external mode (optional)

Set the `POSTGRES_*` and `REDIS_*` values in `.env` to your servers first.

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
- If external services require TLS, set the full `DATABASE_URL` and `REDIS_URL` in `.env`. They override the other values.
