
<p align="center">
  <img width="778" height="270" alt="Aelion Cloud" src="./docs/assets/aelion-cloud-banner.svg" />
</p>

# Aelion Cloud

[![CI](https://github.com/Aelion-Solutions/aelion-cloud/actions/workflows/ci.yml/badge.svg)](https://github.com/Aelion-Solutions/aelion-cloud/actions/workflows/ci.yml)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](./LICENSE)
[![Quality Gate Status](https://sonar.vrsn.dev/api/project_badges/measure?project=aelion-cloud&metric=alert_status&token=sqb_92bbc80ff883a98d4f53f2428347a6faad730b34)](https://sonar.vrsn.dev/summary/new_code?id=aelion-cloud)
[![Coverage](https://sonar.vrsn.dev/api/project_badges/measure?project=aelion-cloud&metric=coverage&token=sqb_92bbc80ff883a98d4f53f2428347a6faad730b34)](https://sonar.vrsn.dev/summary/new_code?id=aelion-cloud)
[![Maintainability Rating](https://sonar.vrsn.dev/api/project_badges/measure?project=aelion-cloud&metric=software_quality_maintainability_rating&token=sqb_92bbc80ff883a98d4f53f2428347a6faad730b34)](https://sonar.vrsn.dev/summary/new_code?id=aelion-cloud)
[![Security Rating](https://sonar.vrsn.dev/api/project_badges/measure?project=aelion-cloud&metric=software_quality_security_rating&token=sqb_92bbc80ff883a98d4f53f2428347a6faad730b34)](https://sonar.vrsn.dev/summary/new_code?id=aelion-cloud)

![Panel](https://img.shields.io/badge/panel-0.8.0--nightly.5-3b82f6)
![Daemon](https://img.shields.io/badge/daemon-0.5.0-0f766e)

Aelion Cloud is the main platform repo. It runs Minecraft infrastructure across multiple nodes via daemons.

> See `docs/CONTRIBUTING.md` for contribution flow and `docs/COMMIT_MESSAGE_FORMAT.md` for commit message examples.

## Current Release States

> Aelion Cloud is still in early stages (**Alpha**). Expect breaking changes at any time.

> Aelion Cloud is a **hobby** project. See the Regarding AI-Paired Programming & Branch System section below for more context about AI usage and development flow.

### Documentation Disclaimer
Most docs and Markdown files in this repo were written with AI assistance. I'll rewrite and refine them manually when I find the time. I check Docs for errors and clarity, but if you see something that doesn't make sense, it might be an AI artifact. Please open an issue or PR to fix it when you do.


### Regarding AI-Paired Programming & Branch System 
I do not use AI to write code that I don't understand or can't test myself. 
This project is a big scope for one person, and using AI to help with writing helps me and, in the end, also users of Aelion Cloud.
All code is manually reviewed and tested by me to ensure quality and correctness.
I try to keep the codebase clean and maintainable from AI garbage/artifacts/hallucinations, and I welcome contributions that fix mistakes I overlooked.

Active development happens on branch **`devel`**. Pull requests and Renovate updates target `devel`. When changes are tested by me, `devel` gets merged into **`master`** (RC line). Stable releases are cut from `master` only.
Nightlies publish from `devel`, RCs from `master`.

## Web UI

![Aelion Cloud Dashboard](docs/screenshots/dashboard.png)

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/server-console.png" alt="Server console view with fleet context rail, live ANSI logs, player presence strip, and inline player avatars" />
      <br />
      <sub><b>Live Server Console</b> — fleet context rail, ANSI log streaming, presence strip, and command bar</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/players.png" alt="Live network players view with player avatars, server and group filters, latency readouts, and transfer or kick actions" />
      <br />
      <sub><b>Live Network Players</b> — real-time roster, latency telemetry, and one-click transfer or kick</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/groups.png" alt="Auto-scaling game server groups with elastic scaling policies and template rollout controls" />
      <br />
      <sub><b>Auto-Scaling Server Groups</b> — elastic scaling rules, drift detection, and gradual rollouts</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/templates.png" alt="Versioned server templates ledger with multi-node sync status and drift checks" />
      <br />
      <sub><b>Versioned Templates</b> — reusable server blueprints synced across all AEmon nodes</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/admin.png" alt="Cluster administration view with grouped navigation rail, host metrics, and multi-panel HA leader locks" />
      <br />
      <sub><b>Cluster Administration</b> — host health, database metrics, and multi-panel HA leader locks</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/dashboard-light.png" alt="Aelion Cloud Dashboard in Light Mode" />
      <br />
      <sub><b>Light &amp; Dark Themes</b> — full theme support across telemetry, capacity, and fleet views</sub>
    </td>
  </tr>
</table>

## What Is Here

```text
aelion-cloud/
|- backend/    Go panel (`cmd/aelion-panel`)
|- frontend/   Next.js dashboard source
|- daemon/     AEmon node agent (Go)
|- shared/     Shared TypeScript types and proto codegen
|- spec/       TypeSpec source of truth (proto, OpenAPI, mappers)
|- docker/     Compose files and images
`- scripts/    Repo-level scripts
```

## Stack

- Node.js 22+ (24+ recommended) - `frontend` and `shared` workspaces
- Yarn 4 workspaces (`shared`, `frontend`, `spec`)
- Go 1.26+ - panel (`backend/`) and AEmon (`daemon/`); not Yarn workspaces
- TypeScript - frontend and shared
- Next.js 16
- PostgreSQL, Redis (required), River (jobs in Postgres)
- Connect-RPC

## Quick Start

### Self-Hosters (Docker Compose — 2-Minute Deploy)

```bash
cd examples/docker
[ -f .env ] || install -m 600 .env.example .env
# Fill in random passwords and secrets
for key in POSTGRES_PASSWORD REDIS_PASSWORD JWT_SECRET JWT_REFRESH_SECRET TWO_FACTOR_ENCRYPTION_KEY; do
  sed -i "s/^$key=$/$key=$(openssl rand -hex 32)/" .env
done
docker compose -f docker-compose.full.yml up -d
# Setup token for the browser
docker compose -f docker-compose.full.yml logs panel | grep -A 1 "SETUP TOKEN"
```

Prebuilt container images are published to GHCR (`ghcr.io/aelion-solutions/aelion-cloud/panel:nightly` and `ghcr.io/aelion-solutions/aelion-cloud/daemon:nightly`). There is no stable release yet, so the examples use the `nightly` images. See [`examples/docker/README.md`](./examples/docker/README.md) for connecting the node and using an external DB/Redis.

Without Docker, one command installs the panel with PostgreSQL and Redis on Debian, Ubuntu or Rocky Linux and prints a link to the web setup:

```bash
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh | sudo bash
```

### Contributors (Local Development)

```bash
cp .env.example .env
yarn dev:infra          # starts local Postgres (5432), Redis (6380), and MinIO via docker/docker-compose.local.yml
corepack enable
yarn install
yarn dev:panel          # Go panel (UI + /api + /rpc) on :8080
```

Optionally run the Next.js dashboard with HMR (`yarn dev:ui` on `:3000`, proxying `/api` and `/rpc` to `:8080`) and AEmon (`yarn dev:daemon`). Run `yarn build` when you want to compile the full embedded-UI production binaries.

Environment loading is root-first for the main app bundle.

- Use the repo root `.env` for shared panel, dashboard, and daemon values
- Use `backend/.env` only when you need panel-process overrides
- Use `daemon/.env` only when a node needs machine-specific overrides
- Frontend env values that reach the browser must still use the `NEXT_PUBLIC_` prefix

Production listens on **80/443**. Local `yarn dev:panel` is the panel on **:8080**; `yarn dev:ui` is Next HMR on **:3000** (rewrites `/api` and `/rpc` to :8080). Production UI is a static export embedded in `aelion-panel` (`yarn build:panel`), not a Node SSR process.

## Daily Commands

```bash
yarn dev:infra      # local Postgres + Redis + MinIO (docker/docker-compose.local.yml)
yarn dev:panel      # panel (`aelion-panel`) on :8080
yarn dev:ui         # Next.js HMR on :3000 (optional)
yarn dev:daemon     # AEmon

yarn lint
yarn lint:fix
yarn typecheck
yarn test               # Go panel unit tests
yarn test:coverage      # full Go + Vitest coverage (feeds SonarQube)
yarn coverage:report    # generate local HTML coverage reports
yarn scan
yarn build              # shared + frontend export + aelion-panel + daemon
```

Useful full checks:

```bash
yarn ci
yarn ci:full
```

`yarn ci` matches normal CI gate.

`yarn lint:fix` runs frontend ESLint autofix from repo root.

`yarn scan` runs `fallow` for repo-wide TypeScript and JavaScript analysis. Extra modes are flags on that same command (`yarn scan --summary`, `yarn scan dead-code --summary`, `yarn scan audit`).

## Versioning

Panel (shared + backend + frontend) and Daemon have independent version tracks.

```bash
yarn sync-versions                        # sync panel files from spec/project.tsp
yarn set-version 1.1.0                    # set panel version
yarn set-daemon-version 0.6.0             # set daemon version (version.go + badge)
```

- `yarn sync-versions` regenerates from `spec/project.tsp`, then syncs the panel version into root and workspace `package.json` files and the Panel README badge (does not touch daemon)
- `yarn set-version <version>` updates `spec/project.tsp` and then runs the panel sync
- `yarn set-daemon-version <version>` updates `daemon/internal/version/version.go` and the Daemon README badge
- One Yarn/package module only: `node scripts/sync-versions.js set-module-version frontend 1.1.0` (`shared`, `frontend`, or `daemon`)

## Docs

- `frontend/src/app/docs/` - user-facing docs at `/docs`
- `frontend/README.md` - dashboard package
- `backend/README.md` - panel Go build and integration tests
- `daemon/README.md` - AEmon build, register, `daemonctl`
- `docker/README.md` - ports, images, compose
- `docs/CONTRIBUTING.md` / `docs/CODE_CONVENTIONS.md` - contributor workflow and standards


## Related Repos

- Core Aero Plugins: [Aelion Aero](https://github.com/Aelion-Solutions/aelion-aero)
- Modules (Signs, Party, Proxy): [Aelion Aero Modules](https://github.com/Aelion-Solutions/aelion-aero-modules)
- CLI: [Aelion Cloud CLI (`aecli`)](https://github.com/Aelion-Solutions/aelioncloud-cli)

## License

- **Community Edition:** Licensed under the **GNU Affero General Public License v3.0 (`AGPL-3.0-only`)** — see [`LICENSE`](./LICENSE). Free to self-host, inspect, modify, and contribute; modified versions operated over a network must disclose their source under AGPL-3.0.
- **Commercial / Hosting Licenses:** Separate commercial licenses are available for hosting providers or networks requiring proprietary modifications or white-labeling without AGPL-3.0 source-disclosure obligations.
- **Contributors:** Submitting a pull request is subject to [`CLA.md`](./CLA.md).


![Node.js](https://img.shields.io/badge/node-%3E%3D22.0.0-339933?logo=node.js&logoColor=white)
![Yarn](https://img.shields.io/badge/yarn-4.14.1-2C8EBB?logo=yarn&logoColor=white)
![TypeScript](https://img.shields.io/badge/typescript-5.3.3-3178C6?logo=typescript&logoColor=white)
![Next.js](https://img.shields.io/badge/next.js-16.4.5-000000?logo=next.js&logoColor=white)
![Go](https://img.shields.io/badge/go-1.26+-00ADD8?logo=go&logoColor=white)

<p align="center">
  <img src="./docs/assets/aelion-footer-icon.svg" alt="Aelion Cloud" width="48" /><br>
  <sub>Built with 💞, 😭, 🤖 and 🦊</sub>
</p>
