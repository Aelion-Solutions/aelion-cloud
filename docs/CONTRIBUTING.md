# Contributing to Aelion Cloud

Keep changes small, keep docs current, keep commit history readable, and sign every commit with GPG.

## Prerequisites

- **Node.js 22+** (**24+** recommended) for `shared/`, `frontend/`, and `spec/` workspaces
- **Corepack + Yarn 4** (`packageManager` is pinned in root `package.json`)
- **Go 1.26+** for panel (`backend/`), AEmon (`daemon/`), and `pkg/updater/`
- **Docker** (optional) for local PostgreSQL, Redis, and MinIO via `yarn dev:infra`
- **GPG** configured for signed commits (see [`COMMIT_MESSAGE_FORMAT.md`](./COMMIT_MESSAGE_FORMAT.md#gpg-signing))

Do not commit secrets, local notes, generated tokens, or machine-specific tooling scratch files.

## Setup

```bash
corepack enable
yarn install
```

Start local dependencies and only the services you need:

```bash
yarn dev:infra      # PostgreSQL, Redis, MinIO (docker/docker-compose.local.yml)
yarn dev:panel      # Go panel on :8080 (cmd/aelion-panel)
yarn dev:ui         # Next.js HMR on :3000 (optional; production panel embeds static export)
yarn dev:daemon     # AEmon node agent (cmd/aelion-daemon)
```

## Branch & Release Flow

1. Branch from **`devel`** (active development line).
2. Make focused changes scoped to one problem.
3. Add or update unit/integration tests for any behavior or contract change.
4. Update documentation for user-facing, architectural, API, or operational changes.
5. Run the local quality checks for every area you touched.
6. Push GPG-signed Conventional Commits and open a pull request targeting **`devel`**.

Integration into **`master`** (release candidate / stable line) happens via pull requests from `devel`:

- Nightly builds publish from `devel`.
- Release candidates and stable releases cut from `master` only.
- Pull requests must pass **`ci-complete`** and **`commitlint`**.

## CI Gates

All CI workflows run on GitHub-hosted `ubuntu-latest` runners, including pull requests from external forks. Node.js **24** is primary on every gate; full stable gates (`master` / `main` / `release/**` / `release-please/**`) also run a Node.js **22** compatibility test and build.

Required status checks: **`ci-complete`** and **`commitlint`**.

### Path Filtering on `devel`

- Daemon-only changes skip frontend and backend lint/typecheck.
- Frontend-only changes skip backend and daemon suites.
- Changes under `spec/`, `proto/`, `shared/src/`, lockfiles, or `.github/workflows/` fan out to the full matrix.
- Package source or test edits schedule that package's full suite (`vitest run --coverage` / `go test ./...`).
- Docs-only changes skip heavy build and test jobs.

### Automatic PR Labels

Informational labels are applied automatically by the labeler workflow:

| Label | Trigger |
| --- | --- |
| `area:*` | Touches that area's source or config |
| `type:test` | Any test or Vitest config change |
| `test:backend` / `test:frontend` / `test:shared` / `test:daemon` | Touches that module's test suite |

### Branch Protection

Protect `devel`, `master` / `main`, and release branches:

1. Open **Settings → Branches** (or **Rulesets**).
2. Require a pull request before merging.
3. Require status checks to pass: **`ci-complete`** and **`commitlint`**.
4. Disable admin bypass on `master` / `main` and release lines.
5. Optionally require linear history and conversation resolution.

## Required Checks

Run from the repository root:

```bash
yarn lint                  # frontend ESLint (incl. vantage/*) + Stylelint + Go backend/daemon lint
yarn typecheck             # shared + frontend tsc + Go build across pkg/updater, backend, daemon
yarn test:all              # build:shared + shared/frontend Vitest + Go updater/backend/daemon tests
yarn build                 # workspaces + panel binary + daemon binary
```

Targeted and coverage workflows:

```bash
yarn test                  # fast Go panel unit tests
yarn test:changed          # Vitest tests related to uncommitted TS changes
yarn test:coverage         # full coverage across shared, frontend, pkg/updater, backend, daemon
yarn coverage:report       # generate local HTML + terminal coverage summaries
yarn scan                  # fallow dead-code, duplication, and health scan
```

Full local CI simulation:

```bash
yarn check:repo-hygiene    # verifies blocked-file hygiene and codegen freshness vs spec/
yarn ci                    # hygiene + build:shared + typecheck + test:coverage + build
yarn ci:full               # same as yarn ci, plus yarn lint
```

### Testing & Coverage Standard

- **Frontend & Shared (Vitest):** Maintain **>= 90%** coverage on touched modules. Assert concrete contracts, rendered states, and error paths — never add padding tests or brittle implementation spies just to raise a number.
- **Backend, Daemon & Updater (Go):** Co-located `*_test.go` unit tests plus `-tags=integration` tests under `backend/internal/**` when PostgreSQL/Redis behavior changes. Generated packages (`gen/`, `internal/store/db/`, `internal/generated/`, `project_gen.go`) are excluded by `scripts/go-test-coverage.mjs`.

## TypeSpec, OpenAPI & Codegen

Domain enums, protobuf wire contracts, OpenAPI REST specs, and product/version metadata are authored in **TypeSpec** under `spec/`. PostgreSQL schema is modeled in `spec/models/` and evolved with incremental goose migrations.

| Author here | Generated / affected output |
| --- | --- |
| `spec/types/*.tsp` | `proto/aelion/cloud/v2/types/*.proto` |
| `spec/services/*.tsp` | `proto/aelion/cloud/v2/services/*.proto` |
| `spec/rest/*.tsp` | `openapi/openapi.{yaml,json}` |
| `spec/models/*.tsp` | Desired schema (baseline rewritten only via `yarn codegen:baseline`) |
| `spec/project.tsp` | `shared/src/project.ts`, `backend/internal/project/project_gen.go` |
| `backend/internal/store/migrations/00002+` | Incremental goose migrations (hand-written) |
| `backend/internal/store/queries/*.sql` | Hand-written sqlc query definitions |

After editing `spec/` or SQL queries:

```bash
yarn codegen               # spec:generate → proto emit → OpenAPI → mappers → buf → sqlc
yarn build:shared          # compile @aelion/shared outputs consumed by frontend/tests
yarn check:repo-hygiene    # verify no stale generated files remain
```

Note: `yarn build:shared` compiles committed generated sources; it does not re-run `yarn codegen`.

### Schema Changes

1. Update `spec/models/*.tsp` to reflect the desired end-state schema.
2. Add a hand-written incremental goose migration under `backend/internal/store/migrations/0000N_*.sql`.
3. Update `backend/internal/store/queries/*.sql` if needed and run `yarn codegen` (or `cd backend && sqlc generate`).

Only run `yarn codegen:baseline` during rare migration squashes when replacing `00001_init.sql` and removing superseded `00002+` files.

### Never Hand-Edit Generated Files

- `proto/aelion/cloud/v2/**/*.proto`
- `openapi/**`
- `shared/src/generated/**`, `shared/src/project.ts`
- `backend/gen/go/**`, `daemon/gen/go/**`
- `backend/internal/generated/mappers/**`, `backend/internal/project/project_gen.go`
- `backend/internal/store/db/**`
- `backend/internal/store/migrations/00001_init.sql` (except via `yarn codegen:baseline`)

## UI Changes (Aelion Vantage)

All dashboard interfaces use the **Aelion Vantage** component library (`@/ui`) and canonical `--ae-*` design tokens (`frontend/src/ui/tokens.css`). Before editing UI code, review the Vantage component, typography, token, ESLint `vantage/*`, and Stylelint rules in [`CODE_CONVENTIONS.md`](./CODE_CONVENTIONS.md#frontend-standards-aelion-vantage).

## Documentation Rules

Update relevant docs whenever you:

- add or modify API routes, RPC methods, or CLI/MCP integrations
- change database schema or migrations
- add or alter dashboard pages, `@/ui` primitives, settings, or background jobs
- change authentication, RBAC permissions, or security boundaries
- add or rename environment variables or deployment requirements

Common locations:

- `README.md` — product overview and quickstart
- `docs/` — contributor, conventions, and commit guidelines
- `frontend/src/app/docs/` — user-facing in-app documentation
- `docker/README.md` — container images, ports, and compose setup

## Commit Messages & Pull Requests

- Follow GPG-signed Conventional Commits as documented in [`COMMIT_MESSAGE_FORMAT.md`](./COMMIT_MESSAGE_FORMAT.md).
- Keep PRs focused on one problem and include:
  - what changed and why
  - verification commands run and test results
  - light/dark screenshots for visual UI changes
  - notes on any docs updated

## Contributor License Agreement (CLA)

Aelion Cloud Community Edition is licensed under **AGPL-3.0-only**, with separate commercial and hosting licenses offered by Aelion Solutions. By submitting a pull request, you agree to [`CLA.md`](../CLA.md): you retain copyright to your contributions while granting Aelion Solutions permission to distribute them under both AGPL-3.0 and commercial licenses.

## Quick Reference

- Coding standards & Vantage UI spec: [`CODE_CONVENTIONS.md`](./CODE_CONVENTIONS.md)
- Commit format & GPG signing: [`COMMIT_MESSAGE_FORMAT.md`](./COMMIT_MESSAGE_FORMAT.md)
- Repository architecture overview: [`AGENTS.md`](../AGENTS.md)
