# Agents.md

This file provides orientation for AI agents working in this repository
(product overview, commands, architecture).

For coding standards, prefer the
[code conventions](./docs/CODE_CONVENTIONS.md) document.
For setup and PR workflow, prefer
[contributing](./docs/CONTRIBUTING.md).
This file complements those documents; it does not replace them.
Agents should follow the same standards unless a documented exception in
the code conventions Allowed Exceptions section applies.

## What is Aelion Cloud

Aelion Cloud is a **multi-node Minecraft cloud / server management** platform.

### Terminology (use these names)

| Name | Binary / image | What it is |
|------|----------------|------------|
| **Aelion Cloud** | (the product) | The platform as a whole. |
| **Panel** | `aelion-panel`, image `aelion-cloud/panel` | The control plane: dashboard UI + REST `/api` + Connect-RPC `/rpc` (browser streams **and** AEmon sessions) in **one process**. Product ports **80/443** (dev **8080**). |
| **AEmon** | `aelion-daemon`, image `aelion-cloud/daemon` | The node agent. Connects **outbound** to the panel `/rpc`. Manages Minecraft processes on a **node**. |
| **Node** | (a machine) | A host running AEmon. |
| **Dashboard / UI** | (not a separate service) | The web interface. Production: static export embedded in the panel. Dev only: `yarn dev:ui` on :3000 (HMR). |

**Do not use these as product names:**

- **Backend / frontend** - repo folders (`backend/`, `frontend/`) and `yarn dev:panel` / `yarn dev:ui` (aliases: `dev:backend` / `dev:frontend`) are **source layout / dev scripts**, not shipped services. There is no product Node SSR UI server; use `yarn build:panel`.
- **AEpi** - old name for the API-only backend. Retired; say **panel**.
- **Master / supervisor / wings** - leftover Pterodactyl-style wording. The panel is not a “master”; AEmon is not a “wings” or supervisor. Crypto **master secret** (key encryption) is unrelated - keep that phrase.

**Operator env / CLI:**

- Daemons register with `AELION_PANEL_URL` and `aelion-daemon register --panel-url` (short `-u`).
- Removed: `MASTER_URL`, `AELION_BACKEND_URL`, `--backend-url`.

Related repos exist for the website and CLI; this monorepo is the platform
itself. The project is early (alpha); prefer small, focused changes.

### Repo layout (not product names)

- **`backend/`** - Go sources for the **panel** (`cmd/aelion-panel`)
- **`frontend/`** - dashboard source (Next.js; production export is embedded)
- **`daemon/`** - Go sources for **AEmon**
- **`shared/`** - shared TypeScript types and generated proto/mappers
- **`spec/`** - TypeSpec source of truth for enums, schema, proto, OpenAPI, mappers

## Prerequisites

- Node.js 22+ (24+ recommended) - frontend and shared workspaces
- Corepack + Yarn 4 (`packageManager` is pinned in root `package.json`)
- Go 1.26+ - backend and daemon
- Docker (optional local deps: Postgres, Redis, MinIO)

## Commands

Run from the **repo root** unless noted.

### Setup

```sh
corepack enable
yarn install
```

### Dev

```sh
yarn dev:panel        # Go panel (cmd/aelion-panel, :8080)
yarn dev:ui           # Next.js HMR on port 3000 (rewrites /api /rpc to :8080)
yarn dev:daemon       # Go daemon (cmd/aelion-daemon)
```

Local infrastructure:

```sh
cd docker && docker compose -f docker-compose.local.yml up -d
```

Env: prefer root `.env`; copy from the repo-root file `.env.example`.
Package-local `.env` files can override. Browser-facing vars need the
`NEXT_PUBLIC_` prefix.

### Build / quality

```sh
yarn build            # shared + frontend export + aelion-panel + daemon binaries
yarn build:panel      # Next export → embed → go build aelion-panel
yarn lint             # frontend ESLint + Go backend/daemon lint
yarn typecheck        # shared + frontend TS + Go compile check
yarn test             # Go backend unit tests (quick)
yarn test:all         # shared/frontend Vitest + Go backend + daemon tests
yarn test:changed     # Vitest tests related to uncommitted TS changes
yarn test:coverage
yarn ci               # hygiene + shared build + typecheck + test:coverage + build
yarn ci:full          # same as ci, plus lint
yarn scan             # fallow quality scan (TS/JS)
```

### Backend (Go)

```sh
cd backend
go build ./...
go test ./...
go test -tags=integration ./...   # needs Postgres + Redis
```

`yarn build:shared` compiles committed generated sources; it does not re-run codegen.

### Codegen (TypeSpec → proto / OpenAPI / mappers)

```sh
yarn codegen                    # spec → proto/OpenAPI/mappers → buf → sqlc (does NOT rewrite SQL)
yarn codegen:baseline           # rare: rewrite 00001_init.sql from spec/models (migration squash only)
yarn check:repo-hygiene         # fails if generated outputs are stale vs spec/
```

Edit `spec/types/*.tsp`, `spec/services/*.tsp`, or `spec/rest/*.tsp`, then run `yarn codegen`.

**Schema changes:** update `spec/models/*.tsp` to the desired end state, then add a hand-written
incremental goose migration under `backend/internal/store/migrations/` (`00002+`).
**Never** edit `00001_init.sql` for day-to-day work. Regenerate it only via `yarn codegen:baseline`
when squashing migrations into a new baseline, then delete superseded `00002+` files.

**FORBIDDEN - never hand-edit TypeSpec / sqlc outputs** (agents included):

- `openapi/**`
- `proto/**`
- `backend/internal/store/migrations/00001_init.sql` (use `yarn codegen:baseline` only when squashing)
- `shared/src/generated/**`
- `backend/gen/**`, `daemon/gen/**`
- `backend/internal/generated/mappers/**`
- `backend/internal/store/db/**` (sqlc-generated Go)

sqlc **queries** (`backend/internal/store/queries/`) and incremental goose migrations (`00002+`) are hand-edited.

### Proto / daemon

```sh
yarn proto:install-plugins    # once per machine (local Go protoc plugins)
yarn proto:lint               # buf lint (proto is generated from spec/)
yarn lint:daemon
yarn fmt:daemon
yarn test:daemon
```

## Architecture

```
Browser
    │  HTTPS (or HTTP in dev): UI, /api, /rpc
    ▼
Panel (`aelion-panel`, :80/:443 prod, :8080 dev)
    ├─ internal/httpapi/routes/   thin HTTP handlers
    ├─ internal/services/         business logic (preferred)
    ├─ internal/rpc/              Connect-RPC (panel + DaemonService)
    ├─ internal/ui/               embedded dashboard export
    ├─ internal/store/            sqlc queries + goose migrations
    ├─ internal/jobs/             River job workers
    └─ internal/httpapi/respond/  JSON envelope helpers

AEmon (`aelion-daemon`, outbound client on each node)
    └─ Connect-RPC session to panel /rpc (HTTP/2 h2c or TLS)

Spec (TypeSpec, source of truth)
    ├─ types/*.tsp, services/*.tsp  → proto/
    ├─ models/*.tsp                 → desired schema (baseline via yarn codegen:baseline only)
    ├─ rest/*.tsp                   → openapi/
    └─ emitters/mappers/            → TS + Go enum mappers
Goose migrations
    ├─ 00001_init.sql               → frozen baseline (do not hand-edit)
    └─ 00002+                       → incremental schema changes (hand-written)

Shared (@aelion/shared)
    ├─ types, live-status helpers
    └─ generated proto + mappers (do not hand-edit)
```

**Ports (important):**

| Port | Role |
|------|------|
| 80 / 443 | Product: panel UI, `/api`, `/rpc` (browsers and daemons) |
| 8080 | Dev panel (`yarn dev:panel`) |
| 3000 | Next.js HMR only (`yarn dev:ui`) |

Compose images and production proxy notes: [docker/README.md](./docker/README.md).

**Yarn workspaces:** `shared`, `frontend`. Backend and daemon are Go modules and are
**not** Yarn workspaces.

## Key technology choices

| Layer | Choice |
| ----- | ------ |
| Monorepo | Yarn 4 workspaces (shared, frontend) + Go backend + Go daemon |
| Definitions | TypeSpec (`spec/`) → proto, OpenAPI, mappers via `yarn codegen`; SQL baseline via `yarn codegen:baseline` only |
| Backend | Go, chi, pgx + sqlc, goose, River (Postgres jobs), Redis (required) |
| RPC | Connect-RPC + protobuf (generated from `spec/services/*.tsp`) |
| Frontend | Next.js App Router, React 19, Tailwind CSS 4, shadcn/ui |
| State / data | TanStack Query, Zustand |
| Daemon | Go, Connect-RPC client |
| Tests | Vitest (shared/frontend), Playwright (frontend e2e), Go tests |
| Quality | ESLint (TS), golangci-lint (Go), fallow, `check:repo-hygiene` |

## Development guidelines

- Target branch for day-to-day work is **`devel`** (not `master`).
- Coding standards live in the [code conventions](./docs/CODE_CONVENTIONS.md)
  document - prefer that over inventing parallel patterns.
- After making changes, always explore whether tests exist for the touched
  behavior. If none are present, weigh writing appropriate ones (unit,
  integration, or daemon tests as fits the change). If tests already exist,
  update them when behavior or contracts change. Skip only when the change is
  purely docs/config with no testable logic, or when coverage would be
  low-value noise. Write tests the way this repo wants them - assert real
  outcomes and contracts, follow local patterns in nearby suites - not to
  pad coverage, soft green CI, or paper over incomplete behavior.
- Keep HTTP route handlers thin; put non-trivial logic in
  `internal/services/` packages. Use `internal/httpapi/respond` helpers for
  JSON envelopes and `internal/audit` for audit logging.
- Wire / OpenAPI changes: edit `spec/` then `yarn codegen`. Schema deltas: update
  `spec/models/` and add incremental goose `00002+` migrations - **never** hand-edit
  `openapi/`, `proto/`, or `00001_init.sql` (baseline only via `yarn codegen:baseline`).
- Distinguish **desired status** (DB) vs **live status**
  (`computeServerLiveStatus` in `@aelion/shared`; backend wraps in
  `internal/services/servers/livestatus`). UI should show live status
  except for provisioning/error badges.
- Servers with `managementType: 'group'` are ephemeral; do not treat them as
  durable storage.
- Proto Messages are for Connect-RPC; REST/forms use string enums / `Rest*`
  types. Convert via shared helpers. Prefer not
  putting proto Messages in React form state.
- Prefer not committing secrets, local notes, or machine-specific tooling
  (`.cursor/`, `.claude/`, prompt dumps). Project-level `AGENTS.md` /
  `CLAUDE.md` are intentional exceptions.
- Prefer clear names over noise comments; comment only complex logic or
  non-obvious decisions.
- Use Conventional Commits
  ([commit message format](./docs/COMMIT_MESSAGE_FORMAT.md)).
  Keep PRs focused; update docs when behavior, APIs, schema, env, or UI change.
- Product/version constants are authored in `spec/project.tsp` and generated into
  `shared/src/project.ts` and `backend/internal/project/project_gen.go` via
  `yarn spec:generate` - prefer not hardcoding version strings elsewhere.
  `VERSION` is the panel version; daemon version lives only in
  `daemon/internal/version/version.go`. `SUPPORTED_DAEMON_VERSIONS` defines the
  accepted daemon version range (`min`/`max`); set `pinned` (or setting
  `daemon.pinnedVersion`) for an exact-version lockdown that overrides the range.
- Tailwind v4: prefer `bg-linear-to-*` over `bg-gradient-to-*`.

## Pointers

| Doc | Purpose |
| --- | ------- |
| [Contributing](./docs/CONTRIBUTING.md) | Setup, branch flow, required checks |
| [Code conventions](./docs/CODE_CONVENTIONS.md) | Full coding standards |
| [Commit message format](./docs/COMMIT_MESSAGE_FORMAT.md) | Commit message style |
| [docker/README.md](./docker/README.md) | Ports, images, compose matrix |
| `spec/types/*.tsp`, `spec/services/*.tsp` | Proto source of truth |
| `spec/models/*.tsp` | Desired Postgres schema (baseline via `yarn codegen:baseline`) |
| `spec/rest/*.tsp` | OpenAPI REST contract source |
| `spec/emitters/mappers/` | TS + Go enum mapper generators |
| `openapi/openapi.yaml` | Committed OpenAPI output |
| `backend/internal/store/migrations/00001_init.sql` | Frozen goose baseline (not rewritten by default codegen) |
| `.env.example` (repo root) | Environment contract |
