# Code Conventions & Standards

Coding standards, architectural patterns, and automated guardrails for the Aelion Cloud monorepo.

Product terminology (**Panel**, **AEmon**, **Node**, **Dashboard / UI**) is defined in [`AGENTS.md`](../AGENTS.md#terminology-use-these-names). Throughout this document, `backend/`, `daemon/`, `frontend/`, `shared/`, and `spec/` refer to **source trees**, not separate shipped services.

---

## Table of Contents

1. [Architecture Principles](#architecture-principles)
2. [Backend & Daemon Standards (Go)](#backend--daemon-standards-go)
3. [Frontend Standards (Aelion Vantage)](#frontend-standards-aelion-vantage)
4. [Shared & TypeSpec Standards](#shared--typespec-standards)
5. [Testing & Quality Standards](#testing--quality-standards)
6. [Security Practices](#security-practices)
7. [Allowed Exceptions](#allowed-exceptions)
8. [Version Updates](#version-updates)

---

## Architecture Principles

### Single Source of Truth (`spec/`)

Domain enums, protobuf messages, Connect-RPC services, OpenAPI REST contracts, and product/version metadata are defined once in **TypeSpec** (`spec/`):

- `spec/types/*.tsp` and `spec/services/*.tsp` → protobuf definitions + Go/TS stubs (`yarn codegen`)
- `spec/rest/*.tsp` → `openapi/openapi.{yaml,json}`
- `spec/models/*.tsp` → desired PostgreSQL schema (evolved via incremental goose migrations)
- `spec/project.tsp` → `shared/src/project.ts` and `backend/internal/project/project_gen.go`

Never hand-edit generated files. After modifying `spec/`, run `yarn codegen && yarn build:shared && yarn check:repo-hygiene`.

### Separation of Concerns

Keep transport layers thin and isolate business logic in dedicated service packages:

- Put non-trivial queries, orchestration, validation, and state transitions in `backend/internal/services/`.
- Keep HTTP route files in `backend/internal/httpapi/routes/` under ~400 lines.
- Separate RPC/wire proto messages from REST JSON payloads and React form state.

```go
// Service layer: backend/internal/services/example/crud.go
func (s *Service) FindByID(ctx context.Context, id string) (db.Example, error) {
    row, err := s.q.GetExample(ctx, id)
    if errors.Is(err, pgx.ErrNoRows) {
        return db.Example{}, ErrNotFound
    }
    return row, err
}

// Route handler: backend/internal/httpapi/routes/example.go
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
    row, err := h.svc.FindByID(r.Context(), chi.URLParam(r, "id"))
    if errors.Is(err, example.ErrNotFound) {
        respond.NotFound(w, "Example")
        return
    }
    if err != nil {
        respond.InternalError(w, "Failed to load example")
        return
    }
    respond.Success(w, mapToREST(row))
}
```

### Desired Status vs Live Status

- **Desired status** (`servers.status` in Postgres) records operator or daemon intent (user actions, daemon `serverStatusChanged` events, and node-connect desired-sync).
- **Live status** is computed at read time in `backend/internal/services/servers/livestatus` using the same rules as `computeServerLiveStatus` in `@aelion/shared`.
- REST responses expose `liveStatus`; UI components must render live status rather than raw desired status (except provisioning/error badges).
- Do not overwrite desired status on heartbeats or infer crashes from missing heartbeats — AEmon explicitly emits `CRASHED`, `STOPPED`, and `RUNNING` transitions.

### Ephemeral Game Server Groups

Servers with `managementType: 'group'` (auto-scaler members) are **strictly ephemeral**:

- Created exclusively by the scaler from the group's template; never assign standalone servers into groups (use **tags** to organize standalone servers and groups).
- On graceful AEmon shutdown, ephemeral server directories are wiped **while the RPC session is still connected** so `STOPPED` transitions reach the panel before disconnect.
- On node disconnect, the panel schedules deferred purge of ephemeral DB rows (cancelled if the node reconnects in time); on reconnect, orphan cleanup deletes local directories for purged DB rows.
- For the same 90 seconds after a disconnect or a panel start (`nodes.ReconnectGrace`), the scaler counts `RUNNING` members of an offline node as capacity. It replaces them only if the node is still gone afterwards. The grace also starts when a panel takes over the scaler lease, and members on nodes whose panel doesn't answer still count while the node's `last_heartbeat` is recent.
- With several panels, `nodes.Manager` reaches the nodes of the others through `internal/rpc/panelrelay` (Redis). `IsNodeConnected`, `GetConnection` and `RequestNodeControl` cover all panels. What they know about other panels' nodes can be a few seconds old: call `RefreshPeers` after reading servers from the database and before stopping or deleting one that looks dead.
- `.aelion-server.json` on disk records `managementType` so AEmon recognizes ephemeral servers without panel connectivity.
- Provisioning copies from the golden image cache (`<cache>/grim/`) keyed by `software+version+templateId+templateChecksum` (plus the custom JAR URL when set). Members get a full copy, so AEmon prunes the cache by size and age (`GROUP_IMAGE_CACHE_*`) without affecting running servers.
- Queued start failures emit `ERROR` with a reason rather than leaving instances stuck in `STARTING`.

---

## Backend & Daemon Standards (Go)

Go modules (`go 1.26`) live in `backend/`, `daemon/`, and `pkg/updater/` under `github.com/Aelion-Solutions/aelion-cloud/...`.

### Panel Layout (`backend/`)

| Path | Responsibility |
| --- | --- |
| `cmd/aelion-panel/` | Main binary entrypoint (`aelion-backend` is a thin alias) |
| `internal/httpapi/routes/` | Thin `chi` HTTP route handlers |
| `internal/httpapi/respond/` | Standard JSON response envelopes |
| `internal/services/` | Domain and orchestration services |
| `internal/rpc/` | Connect-RPC panel and `DaemonService` handlers |
| `internal/ui/` | Embedded static dashboard export |
| `internal/store/` | `pgx` pool, `sqlc` queries (`queries/`), generated `db/`, goose `migrations/` |
| `internal/jobs/` | River job client and workers |
| `internal/audit/` | Asynchronous audit logger |
| `internal/auth/` | JWT, API keys, CSRF, and RBAC permission middleware |
| `internal/config/` | Environment configuration (single source of truth) |
| `internal/log/` | Structured logging via `log/slog` |

### Daemon Layout (`daemon/`)

- Entrypoints: `cmd/aelion-daemon/` (AEmon node agent) and `cmd/daemonctl/` (local operator utility).
- Connects **outbound** to the panel's `/rpc` endpoint over Connect-RPC (HTTP/2 `h2c` or TLS) using `AELION_PANEL_URL` / `aelion-daemon register --panel-url`.
- Owns local process supervision, console streaming, golden image caching, template sync, snapshot archives, and loopback Aero control calls.
- Daemon version is defined solely in `daemon/internal/version/version.go`; panel compatibility bounds live in `SUPPORTED_DAEMON_VERSIONS` (`spec/project.tsp`).

### Required Go Rules

1. **Audit logging (`internal/audit`)**: Every mutating route must log through `audit.FromRequest(...)` (or `audit.Log(...)` for background jobs). Never insert into `audit_logs` directly.
2. **Response envelopes (`internal/httpapi/respond`)**: Return standard envelopes `{ success: true, data }` / `{ success: false, error: { code, message, details? } }` via `respond.Success`, `respond.Created`, `respond.NotFound`, `respond.ValidationError`, etc.
3. **Database (`sqlc` + `goose`)**: No ORM. Author parameterized queries in `internal/store/queries/*.sql` and incremental migrations in `internal/store/migrations/00002+`, then run `sqlc generate`. Convert SCREAMING Postgres/proto enums at REST boundaries via `internal/protomap`.
4. **Background jobs (River)**: Queue async work via `internal/jobs/` and link `jobs` rows to `river_job_id`.
5. **Structured logging (`internal/log`)**: Use `log/slog` with structured fields. Do not use `fmt.Println` in production code.
6. **Configuration (`internal/config`)**: Read environment variables only in `internal/config` (and daemon config loaders), never with scattered `os.Getenv` calls in handlers or services.
7. **Auth & CSRF**: Apply authentication middleware before permission checks (`internal/auth/middleware.go`, `internal/auth/permissions.go`). Mutating browser routes enforce CSRF protection.
8. **Lint & format**: Run `yarn lint:backend`, `yarn lint:daemon`, `yarn fmt:backend`, and `yarn fmt:daemon` (`golangci-lint` + `gofmt`).

---

## Frontend Standards (Aelion Vantage)

The dashboard (`frontend/`) is a statically exported Next.js 16 + React 19 application embedded into `aelion-panel`. All UI code follows the **Aelion Vantage** design system.

### 1. Version & Product Constants

Never hardcode version strings, product names, or default palette constants. Import them from `@aelion/shared` (generated from `spec/project.tsp`) or `@/lib/constants`:

```typescript
import { VERSION, PRODUCT_NAME_SHORT, DEFAULT_COLORS, DEFAULT_UI } from '@aelion/shared';
```

### 2. Aelion Vantage `@/ui` Component Library

All reusable UI components live under `frontend/src/ui/` and are re-exported from the single public barrel **`@/ui`** (`frontend/src/ui/index.ts`). Legacy `@/components/ui`, `@/components/shell`, `@/components/overview`, and `@/styles/*` directories have been removed and are blocked by ESLint.

```text
frontend/src/ui/
├── index.ts          # Public barrel (`import { ... } from '@/ui'`)
├── tokens.css        # Canonical --ae-* design tokens (Light, Dark, High-Contrast, Console)
├── vantage.css       # Sightline, status-line, console well, focus rings, reduced-motion
├── primitives/       # Atomic controls & indicators
├── deck/             # Split-Horizon application shell & navigation chrome
├── data/             # Operational ledgers, telemetry charts & detail layouts
├── console/          # Live console instrument
├── overlays/         # Modals, drawers, menus, popovers & inline toasts
└── feedback/         # Alerts, notices, progress meters & skeletons
```

| Layer | Exported Components (`@/ui`) |
| --- | --- |
| **`primitives/`** | `ActionButton`, `Avatar` (`AvatarImage`, `AvatarFallback`), `CheckboxControl`, `Divider`, `Field`, `TextAreaField`, `InputOTP` (`InputOTPGroup`, `InputOTPSlot`, `InputOTPSeparator`), `Keycap`, `PlayerHead`, `ResourceSlider`, `SelectField`, `Sightline`, `StatusMark`, `SwitchControl`, `Tag`, `Tooltip` / `VantageTooltip`, `VantageIcon` |
| **`deck/`** | `VantageDeck` (`VantageDeckProvider`, `ContextRailSlot`, `useContextRail`), `HorizonBar`, `ContextRail`, `PageBand`, `VigilCapsule`, `MobileDock`, `MobileNavSheet`, `CommandDialog` (`CommandInput`, `CommandList`, `CommandGroup`, `CommandItem`, `CommandPlayerItem`, `CommandEmpty`, `CommandSeparator`, `CommandShortcut`) |
| **`data/`** | `LedgerTable`, `AllocationLedger`, `TelemetryStage`, `SplitDetail`, `KeyValueRow`, `EmptyView` |
| **`console/`** | `ConsoleViewport`, `ConsoleToolbar`, `ConsolePresenceStrip`, `ConsolePrompt` |
| **`overlays/`** | `VantageModal`, `VantageDrawer`, `ConfirmModal`, `InlineToast`, `DropdownMenu*`, `Popover*` |
| **`feedback/`** | `VigilStrip`, `InlineNotice`, `ProgressMeter`, `SkeletonBlock` |

**Composition rules:**
- Always import Vantage primitives from `@/ui` (never deep-import internal files across layers unless authoring inside `src/ui/`).
- Use `LedgerTable` for operational tables rather than hand-rolled `<table>` markup.
- Wrap Lucide icons in `VantageIcon` (fixed 20px alignment box, `1.5px` stroke weight) so icon spacing and optical weight stay uniform.
- Use `Sightline` / `.ae-status-line` for active and row status indicators instead of redundant pulsing status dots.

### 3. Canonical `--ae-*` Design Tokens (`tokens.css`)

Root layout (`frontend/src/app/layout.tsx`) imports `@/ui/tokens.css`, `@/ui/vantage.css`, and `./globals.css` in that order. `globals.css` bridges canonical `--ae-*` variables into Tailwind v4 via `@theme inline` (`bg-ae-surface`, `text-ae-ink`, `border-ae-border-subtle`, `text-ae-live`, etc.).

| Token Group | Canonical Variables | Usage & Discipline |
| --- | --- | --- |
| **Surfaces** | `--ae-bg-recessed`, `--ae-bg-canvas`, `--ae-bg-surface`, `--ae-bg-elevated`, `--ae-bg-hover`, `--ae-bg-overlay`, `--ae-bg-chrome` | Neutral Obsidian (dark) and Chalk-Slate (light) layering |
| **Ink** | `--ae-text-primary`, `--ae-text-secondary`, `--ae-text-muted`, `--ae-text-placeholder` | WCAG 2.1 AA/AAA verified contrast across light, dark, and `prefers-contrast: more` |
| **Borders & Elevation** | `--ae-border-subtle`, `--ae-border-control`, `--ae-border-control-hover`, `--ae-shadow-control` | Hairline structural dividers and crisp control outlines |
| **Primary Action** | `--ae-action-primary-bg`, `--ae-action-primary-hover`, `--ae-action-primary-active`, `--ae-action-primary-fg` | Quiet neutral ink buttons — do not paint primary buttons with brand accent |
| **Brand Accent (Quarantined)** | `--ae-accent`, `--ae-accent-hover`, `--ae-accent-fg`, `--ae-accent-soft`, `--ae-accent-soft-fg` | Aelion Iris kept under **< 2% viewport budget** (focus rings, sightlines, active markers, subtle soft highlights) |
| **Semantic Status** | `--ae-status-live*`, `--ae-status-warn*`, `--ae-status-fault*`, `--ae-status-active*` | Operational health, warnings, destructive actions, and active transitions |
| **Console Instrument** | `--ae-bg-console`, `--ae-bg-console-header`, `--ae-console-{bg,surface,presence,chip,border,text,ts,info,warn,err,ok}` | Harmonized Chalk Slate in light mode, Obsidian in dark mode, or opt-in dark console inside light mode via `[data-console-theme="dark"]` |
| **Radii & Spacing** | `--ae-radius-{lg,md,seg,sm,xs,full}` (`16→12→10→6→4→9999px`), `--ae-space-{0..16}` (4px grid) | Nested radii match container hierarchy; all spacing stays on the 4px grid |
| **Motion & Focus** | `--ae-ease` (`cubic-bezier(0.22, 1, 0.36, 1)`), `--ae-duration-{fast,base,slow}` (`140ms`/`200ms`/`320ms`), `--ae-focus-{width,offset}` | Single easing curve; full collapse under `prefers-reduced-motion: reduce`; translucent chrome falls back under `prefers-reduced-transparency: reduce` |

Use Tailwind v4 syntax (`bg-linear-to-*`, `data-placeholder:`, standard spacing utilities) and canonical `--ae-*` / `@theme inline` classes. Never hardcode `#hex`, `rgb()`, or raw Tailwind palette hues (`bg-blue-500`, `text-slate-400`, etc.) in product UI.

### 4. Typography Contract (Barlow + IBM Plex Mono)

Loaded via `next/font/google` in `frontend/src/app/layout.tsx` and bound to `--ae-font-sans` and `--ae-font-mono`:

- **UI Font (`--ae-font-sans`):** **Barlow** for all navigation, headings, tables, buttons, forms, and body copy.
- **Console & Code Font (`--ae-font-mono`):** **IBM Plex Mono** strictly for live console streams, commands, code editors, file paths, IDs, keycaps, and tabular numeric telemetry (`font-mono tabular-nums`).
- **Type Scale (`rem` only for 200% browser zoom):** `--ae-type-display` (`2rem`), `--ae-type-title` (`1.5rem`), `--ae-type-hero` (`1.75rem`), `--ae-type-section` (`1rem`), `--ae-type-body` (`0.875rem`), `--ae-type-compact` (`0.8125rem`), `--ae-type-console` (`0.8125rem` / `1.25rem` leading), `--ae-type-meta` (`0.75rem`), `--ae-type-kbd` (`0.6875rem`).
- **Weight Discipline:** Use only weights **`400`** (regular), **`500`** (`font-medium`), and **`600`** (`font-semibold`). Bold weights (`700`/`800`/`900`) are forbidden in UI code.
- **Copy Discipline:** Use **sentence case** everywhere. All-caps labels and wide letter-spacing (`uppercase`, `tracking-wider`, `tracking-widest`) are forbidden.

### 5. Automated UI Guardrails (ESLint `vantage/*` & Stylelint)

`yarn lint:frontend` runs both ESLint (`frontend/eslint.config.mjs`) and Stylelint (`stylelint.config.js`). Every guardrail below is an **error** in CI:

**ESLint rules (`frontend/eslint/vantage-rules.mjs`, enforced on `frontend/src/**/*.{ts,tsx}`):**

| Rule | Enforces |
| --- | --- |
| `vantage/no-transition-all` | Disallows `transition-all`; specify explicit properties (e.g. `transition-[color,background-color,border-color,opacity]`). |
| `vantage/no-bold-headings` | Disallows `font-bold`, `font-extrabold`, `font-black`, and `font-[700\|800\|900]`; use `font-medium` or `font-semibold`. |
| `vantage/no-uppercase-tracked` | Disallows `uppercase` and `tracking-wide\|wider\|widest` utility tokens (descriptive prose like `"uppercase letters"` is permitted). |
| `vantage/no-hardcoded-tailwind-hues` | Disallows raw Tailwind color palette classes (`bg-slate-900`, `text-emerald-500`, etc.); use `--ae-*` semantic tokens. |
| `no-restricted-imports` | Blocks purged legacy imports (`@/components/ui*`, `@/components/shell*`, `@/components/overview*`, `@/styles/*`). |

**Stylelint rules (`stylelint.config.js`, enforced on `frontend/src/**/*.{css,scss}`):**

- Uses `stylelint-config-standard-scss` with Tailwind v4 at-rules enabled (`@theme`, `@custom-variant`, `@layer`, `@utility`, etc.).
- Inside `frontend/src/ui/**/*.css`:
  - Custom properties must match `^(?:ae|font-ae)-[a-z0-9-]+$`.
  - Disallows `transition: all`, `font-weight: 700|800|900|bold|bolder`, and `text-transform: uppercase`.

### 6. Feature Component Organization & State

```text
frontend/src/
├── ui/                           # Aelion Vantage design system (`@/ui`)
├── components/                   # Domain/product components (dialogs/, file-browser/, layout/, tags/, docs/)
├── stores/                       # Zustand client state stores
├── hooks/                        # Shared React hooks & TanStack Query wrappers
└── app/(dashboard)/<route>/
    ├── page.tsx                  # Route entry (< 500 lines)
    └── _components/              # Route-local tab/panel modules
```

**Zustand stores (`frontend/src/stores/`):**

| Store | Scope |
| --- | --- |
| `auth.ts` | Authenticated session state, user profile, permissions |
| `branding.ts` | Site branding configuration (logo, custom colors, product name) |
| `ui-layout.ts` | Layout preferences (rail/shell state) |
| `ui-preferences.ts` | Device-local list view modes, filters, and console theme (`localStorage`) |
| `recent-servers.ts` | Recently opened servers per user (`localStorage`) |
| `connection.ts` | Panel connectivity state |
| `runtime-settings.ts` | Runtime panel settings |
| `unsaved-changes.ts` | Unsaved form guard tracking |
| `client-health.ts` | Client-side health telemetry |

Use TanStack Query for server state and `useSessionTab` (`sessionStorage`) for per-tab detail view selection.

---

## Shared & TypeSpec Standards

### TypeScript Rules (`shared/`, `frontend/`)

- Strict mode enabled (`tsconfig.base.json`).
- No `any` — use `unknown` plus explicit type guards or narrowed interfaces.
- Annotate exported function parameters and return types.
- Prefer `interface` for object shapes and `type` for unions/intersections.
- Use path aliases (`@/ui`, `@/lib/api`, `@aelion/shared`) rather than deep relative traversals.

### Type Locations (`shared/src/types/`)

Place cross-package REST and domain contracts in `@aelion/shared` (`api.ts`, `user.ts`, `server.ts`, `node.ts`, `group.ts`, `template.ts`, `daemon.ts`, `audit.ts`, `file.ts`, `logs.ts`). Keep backend-only SQL mapper helpers inside `backend/internal/`.

After changing `shared/src/` or running `yarn codegen`, run `yarn build:shared` so compiled outputs are up to date for downstream typecheck and tests.

---

## Testing & Quality Standards

| Metric | Standard | Enforcement |
| --- | --- | --- |
| TypeScript compilation | 0 errors | CI blocking (`yarn typecheck`) |
| ESLint (`vantage/*`) & Stylelint | 0 errors | CI blocking (`yarn lint:frontend`) |
| Go lint (`golangci-lint`) | 0 errors | CI blocking (`yarn lint:backend`, `yarn lint:daemon`) |
| Test pass rate | 100% | CI blocking (`yarn test:all`) |
| Vitest coverage (`frontend/`, `shared/`) | **>= 90%** | Quality gate & `yarn test:coverage` |
| Route handler file size | < 400 lines | Code review (extract to `internal/services/`) |
| Audit logging for write routes | 100% | Code review (`internal/audit`) |

### Test Philosophy

Tests exist to lock in real behavior, contracts, and edge cases — not to game a metric:

- **Frontend & Shared (`Vitest` + Testing Library + `jsdom`):** Live under `frontend/tests/` and `shared/tests/`. Test accessible roles, rendered states, error handling, and user interactions. Target **>= 90%** coverage on new and modified modules without padding coverage with tautological assertions.
- **Go (`testing` + `testify`):** Co-located `*_test.go` files in `backend/`, `daemon/`, and `pkg/updater/`, plus `-tags=integration` suites where PostgreSQL/Redis behavior is under test.
- **E2E (`Playwright`):** End-to-end flows under `frontend/tests/e2e/` (`yarn workspace @aelion/frontend test:e2e`).

---

## Security Practices

1. **Boundary validation:** Validate all inputs at HTTP/RPC handlers and frontend forms.
2. **Authentication & RBAC:** Protect routes via `internal/auth` middleware and explicit permission checks.
3. **Parameterized SQL:** Use `sqlc` queries exclusively — never interpolate SQL strings.
4. **CSRF & cookies:** Enforce httpOnly session cookies and CSRF tokens on mutating panel routes.
5. **Rate limiting:** Apply Redis-backed rate limits on auth and sensitive endpoints.
6. **Secrets hygiene:** Never commit secrets, tokens, or `.env` values; load via `internal/config`.
7. **Audit trail:** Record every state-changing action via `internal/audit`.
8. **Safe error responses:** Log detailed errors server-side with `log/slog`; return sanitized error envelopes to clients.

---

## Allowed Exceptions

Intentional deviations from the rules above require documentation here:

1. **Backend — Non-envelope HTTP responses:**
   - `backend/internal/httpapi/routes/health.go`: minimal public JSON for load balancer health probes (no auth, no DB).
   - `backend/internal/httpapi/routes/logs.go`: raw file download response with `Content-Disposition`.
2. **Frontend — ANSI SGR terminal colors (`frontend/src/lib/ansi.ts`):**
   - Exempted from `vantage/no-hardcoded-tailwind-hues` in `frontend/eslint.config.mjs` because standard 16-color ANSI SGR escape sequences intentionally map terminal color codes to palette foreground utilities.

---

## Version Updates

1. Edit `version` inside `globals` in `spec/project.tsp`.
2. Run `yarn spec:generate && yarn sync-versions` to update `shared/src/project.ts`, `backend/internal/project/project_gen.go`, and workspace `package.json` files.
3. Run `yarn check:repo-hygiene` and commit with `chore: bump version to X.Y.Z`.

---

## References

- Contributing & CI workflow: [`CONTRIBUTING.md`](./CONTRIBUTING.md)
- Commit format & GPG signing: [`COMMIT_MESSAGE_FORMAT.md`](./COMMIT_MESSAGE_FORMAT.md)
- Repository overview & terminology: [`AGENTS.md`](../AGENTS.md)
