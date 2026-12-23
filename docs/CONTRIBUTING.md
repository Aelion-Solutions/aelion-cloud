# Contributing to Aelion Cloud

Keep changes small. Keep docs current. Keep commit history readable. Always sign commits with GPG.

## Before You Start

- Use Node.js 22+ (24+ recommended) for `frontend` / `shared` workspaces.
- Install Go 1.26+ for panel (`backend/`) and AEmon (`daemon/`) work.
- Enable Corepack, then install with `yarn install`.
- Do not commit secrets, local notes, generated tokens, or local tooling scratch files.

## GitHub Flow

- Use the GitHub issue templates for bugs and feature requests.
- Open pull requests with a short summary, test notes, and screenshots when UI changes.
- Keep one pull request focused on one problem.

## Setup

```bash
corepack enable
yarn install
```

Run what you need:

```bash
yarn dev:panel      # panel on :8080
yarn dev:ui         # Next HMR on :3000 (optional; panel can serve embedded UI)
yarn dev:daemon     # AEmon
```

## Workflow

1. Branch from `devel` (active development branch).
2. Make focused changes.
3. Update docs for anything user-facing, architectural, or operational.
4. Run checks for area you touched.
5. Open pull request targeting `devel` with a plain-language summary.

When changes are tested and ready for stable integration, open a pull request from `devel` into `master`.
`master` is the RC line. Stable releases are cut from `master` only. Nightlies publish from `devel`, RCs from `master`.
`master` / `main` and release branches must require the `ci-complete` check and must never allow merge with failing CI (see Branch protection below).

## CI gates

All workflows run on GitHub-hosted **`ubuntu-latest`** runners, including pull requests from external forks.

Node.js **24** is primary on every gate. The full stable gate (`main` / `master` / `release/**` / `release-please/**`) also runs one **Node 22** compat test job and one Node 22 build.

Required status check: **`ci-complete`**.

- **PRs / pushes targeting `devel`**: path filters run only the checks relevant to your changes. Any change under a package (source or tests) schedules that package's full test suite. Docs-only / unrelated paths skip the heavy jobs. TypeSpec (`spec/`) changes run hygiene/codegen like proto.
- **PRs / pushes to `main`, `master`, and `release/**` / `release-please/**`**: always the full gate - all quality, all test blocks, all builds - on Node **24 and 22**.

### Path filters (devel)

- Daemon-only changes skip frontend/backend lint and typecheck.
- Frontend-only changes skip daemon/backend.
- Proto / TypeSpec / shared source / lockfile / CI workflow changes fan out to the full matrix.
- Backend / frontend / daemon changes run only that package’s full suite.
- Shared test-only changes run only the shared block.
- Shared source changes fan out everything.
- Test-only PRs (no matching source) skip build.
- Ordinary `scripts/` edits do not fan out the full matrix.

### PR labels

The labeler workflow applies labels automatically; they are informational only.

| Label | When applied |
| --- | --- |
| `area:*` | Touches that area’s source/config |
| `type:test` | Any test / vitest config change |
| `test:backend` / `test:frontend` / `test:shared` / `test:daemon` | Touches that module’s **tests** (not source-only edits) |

### Branch protection

Protect `devel`, `master` / `main`, and release branches so merges cannot land without a green gate:

1. **Settings → Branches → Branch protection rules** (or **Rulesets**).
2. Require a pull request before merging.
3. Require status checks to pass: add **`ci-complete`** (exact job name).
4. Do **not** allow bypassing required checks for admins on `master` / `main` / release lines.
5. Optionally require linear history / conversation resolution.

`devel` can use the same `ci-complete` required check so path-filtered PRs still cannot merge red.

### CodeQL

Default setup may show red when GitHub-hosted minutes / spending limit are exhausted. Those checks are **not** required and do not block merge (`ci-complete` + `commitlint` only).

Optional: Settings → Code security → Code scanning → Disable Default setup to stop the noise. Do not re-enable it unless you have spare hosted minutes (or GHAS + a working advanced workflow).

## Required Checks

Run from repo root:

```bash
yarn lint
yarn typecheck
yarn test:all
yarn build
```

Quick feedback during development:

```bash
yarn test                  # Go panel unit tests (fast)
yarn test:changed          # Vitest: tests related to uncommitted TS changes
yarn test:coverage         # full coverage report
```

`yarn check:repo-hygiene` re-runs `yarn codegen` and fails if any generated file is out of sync with `spec/`. Run it before pushing when you touched TypeSpec sources or committed generated outputs.

CI on `devel` runs each scheduled package’s **full** suite (`test:coverage:only` / `go test ./...`). Stable gates always run every package.

Full CI simulation:

```bash
yarn ci                    # hygiene + build:shared + typecheck + test:coverage + build
yarn ci:full               # same + lint
```

## Editing definitions

Domain enums, protobuf wire types, OpenAPI REST shapes, and enum mappers are authored in **TypeSpec** under `spec/`. Postgres schema is modeled in `spec/models/` and applied via goose migrations.

| Edit here | Generates / effect |
| --- | --- |
| `spec/types/*.tsp` | `proto/aelion/cloud/v2/types/*.proto` |
| `spec/services/*.tsp` | `proto/aelion/cloud/v2/services/*.proto` |
| `spec/models/*.tsp` | Desired schema; baseline only via `yarn codegen:baseline` |
| `spec/rest/*.tsp` | `openapi/openapi.{yaml,json}` |
| `spec/project.tsp` | `shared/src/project.ts`, `backend/internal/project/project_gen.go` |
| `backend/internal/store/migrations/00002+` | Incremental goose schema changes (hand-written) |

After proto / OpenAPI / mapper `spec/` changes:

```bash
yarn codegen    # spec:generate → proto emit → OpenAPI → mappers → buf → sqlc
                # does NOT rewrite 00001_init.sql
```

**Schema changes (day-to-day):**

1. Update `spec/models/*.tsp` to the desired end-state schema.
2. Add an incremental goose file: `backend/internal/store/migrations/0000N_*.sql`.
3. Update sqlc queries if needed, then run `yarn codegen` (or `cd backend && sqlc generate`).

**Baseline squash (rare):** align `spec/models/` with the final schema, run `yarn codegen:baseline` to rewrite `00001_init.sql`, delete superseded `00002+` files, and reconcile databases.

**Do not** hand-edit generated files (agents included):

- `proto/aelion/cloud/v2/**/*.proto`
- `backend/internal/store/migrations/00001_init.sql` (use `yarn codegen:baseline` only when squashing)
- `shared/src/generated/**`
- `backend/gen/go/**`, `daemon/gen/go/**`
- `openapi/**`
- `backend/internal/generated/mappers/**`
- `backend/internal/store/db/**`

sqlc **queries** (`backend/internal/store/queries/*.sql`) and incremental goose migrations (`00002+`) are still edited manually.

Code quality scanning:

```bash
yarn scan                  # fallow dead-code, dupes, health, audit
```

## Documentation Rules

Documentation updates are required when you:

- add or change API routes
- change database schema
- add pages, components, settings, or jobs
- change auth or permissions
- change config or environment variables
- refactor structure in ways other developers need to understand

Common places:

- `README.md`
- `frontend/README.md`
- `backend/README.md`
- `docs/`
- `frontend/src/app/docs/` (user-facing in-app docs)

## Commit Messages

Use short Conventional Commit style messages.

See [`COMMIT_MESSAGE_FORMAT.md`](./COMMIT_MESSAGE_FORMAT.md) for examples.

## Pull Requests

Good pull requests include:

- what changed
- why it changed
- how it was tested
- screenshots if UI changed
- note about docs updated, if applicable

## Contributor License Agreement (CLA)

Aelion Cloud Community Edition is licensed under **AGPL-3.0-only** with the option of separate commercial / hosting licenses. By submitting a pull request, you agree to the terms in [`CLA.md`](../CLA.md) (you retain copyright to your contributions while granting Aelion Solutions permission to distribute them under both AGPL-3.0 and commercial licenses).

## Style Notes

- Prefer clear names over extra comments.
- Backend: keep `internal/httpapi/routes` handlers thin; put logic in `internal/services`.
- Backend: use `internal/httpapi/respond` for JSON envelopes and `internal/audit` for audit logs.
- Frontend/shared: follow existing ESLint and TypeScript patterns in nearby files.
- Do not rewrite unrelated code while fixing one thing.

## Need Help

If behavior is unclear, check existing patterns in nearby files before adding a new one.