# Code Conventions & Standards

This document outlines the coding standards, patterns, and conventions used throughout the Aelion Cloud project.

Product names (panel, AEmon, node) are defined in [AGENTS.md](./AGENTS.md#terminology-use-these-names). In this file, `backend/` and `frontend/` mean **source trees**, not shipped services.

---

## Table of Contents

1. [Architecture Principles](#architecture-principles)
2. [Backend Standards](#backend-standards)
3. [Frontend Standards](#frontend-standards)
4. [Shared Standards](#shared-standards)
5. [Allowed Exceptions](#allowed-exceptions)

---

## Architecture Principles

### Database Workflow

**Current design**: The Go backend uses goose SQL migrations and sqlc-generated queries against PostgreSQL.

**Schema:**
- `backend/internal/store/migrations/` - goose migrations (applied at backend startup)
- `backend/internal/store/queries/` - sqlc query sources
- `backend/internal/store/db/` - generated sqlc code (do not hand-edit)

**Workflow:**
```bash
cd backend
# 1. Add or edit a goose migration in internal/store/migrations/
# 2. Add or edit queries in internal/store/queries/
sqlc generate
go test ./...
```

**Important**: Runtime behavior must match the checked-in migrations and queries. There is no ORM layer - use sqlc `Queries` methods from `internal/store`.

---

### Separation of Concerns

**Primary Rule**: Always separate business logic from HTTP request handling.

#### Service Layer Pattern (Required for Complex Logic)

**When to Use:**
- Route files exceeding ~400 lines
- Business logic that could be reused
- Complex operations with multiple database calls
- Logic that benefits from unit testing in isolation
- Any non-trivial data transformations or validations

**Pattern (Go backend):**
```go
// Service layer (internal/services/example/crud.go)
func (s *Service) FindByID(ctx context.Context, id string) (Row, error) {
    row, err := s.q.GetExample(ctx, id)
    if errors.Is(err, pgx.ErrNoRows) {
        return Row{}, ErrNotFound
    }
    return row, err
}

// Route handler (internal/httpapi/routes/example.go)
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
    row, err := h.svc.FindByID(r.Context(), chi.URLParam(r, "id"))
    if errors.Is(err, example.ErrNotFound) {
        respond.NotFound(w, "Example")
        return
    }
    respond.Success(w, mapToREST(row))
}
```

**Benefits:**
- Better testability (service functions can be unit tested)
- Code reusability across different endpoints
- Easier maintenance and refactoring
- Clear separation between HTTP layer and business logic
- Reduced route file sizes

---

## Backend Standards (Go)

The backend lives in `backend/` as a Go module (`github.com/Aelion-Solutions/aelion-cloud/backend`).

### Layout

| Path | Role |
| --- | --- |
| `cmd/aelion-panel/` | Main entrypoint (`aelion-backend` is a thin alias) |
| `internal/httpapi/routes/` | chi HTTP handlers (thin) |
| `internal/httpapi/respond/` | Standard JSON envelopes |
| `internal/services/` | Business logic (preferred home for non-trivial code) |
| `internal/rpc/` | Connect-RPC panel + daemon services |
| `internal/store/` | pgx pool, sqlc queries, goose migrations |
| `internal/jobs/` | River job client and workers |
| `internal/audit/` | Centralized audit logging |
| `internal/auth/` | JWT, CSRF, permission middleware |
| `internal/config/` | Environment loading (single source of truth) |
| `internal/log/` | Structured logging (`log/slog`) |

### Server desired status vs live status

**Desired status** (`servers.status` in Postgres) is operator/daemon intent: what the control plane last asked for or what the daemon reported via `serverStatusChanged`. Writers: user actions, daemon events, and desired-sync on node connect (autostart + orphan stop only).

**Live status** is computed at read time in `internal/services/servers/livestatus` using the same rules as `computeServerLiveStatus` in `@aelion/shared`. API responses expose it as `liveStatus`; the UI should display live status, not raw desired status, except for provisioning/error badges.

Do not reconcile desired status on every heartbeat or infer crashes from heartbeat absence - the daemon emits `CRASHED`/`STOPPED`/`RUNNING` transitions; live status already surfaces offline/crashed/starting for display.

### Game Server Groups (ephemeral only)

**Game Server Groups** are ephemeral capacity fleets (lobbies, mini-games, temp game instances). Every group member is `managementType: 'group'`:

- Created only by the scaler from the group template
- Disk wiped on daemon shutdown; DB rows purged on node offline / scale-down / drain
- Not for durable worlds - Survival/Creative/SMP/hubs that must keep disk stay **standalone**

Organization of standalone servers (and of groups themselves) uses **tags** (custom name + color labels), not group membership. Do not assign standalone servers into groups.

On node disconnect, deferred purge runs from group lifecycle code; reconnect cancels it. On daemon reconnect, ephemeral servers on still-offline nodes are purged before desired-sync. On node connect, desired-sync invokes orphan cleanup so local directories for deleted DB rows are removed.

### 1. Audit logging (required)

**Rule**: Use `internal/audit.Logger` - never insert into `audit_logs` directly from routes.

```go
audit.FromRequest(r, userID, username, "create", "servers", serverID, map[string]any{
    "serverName": name,
})
```

Background jobs without `*http.Request` use `audit.Log(audit.Entry{...})`. Writes are asynchronous and must not block the request path.

### 2. API response helpers (required)

**Rule**: Use `internal/httpapi/respond` for panel REST JSON (`Success`, `Created`, `OK`, `NotFound`, `ValidationError`, `Error`, …).

Envelopes match the historical TypeScript shape: `{ success, data }` and `{ success: false, error: { code, message, details? } }`.

### 3. Route handlers vs services

Keep handlers in `internal/httpapi/routes` thin: parse input, read auth context, call `internal/services` or sqlc, map enums to REST wire strings, `respond.*` + audit.

### 4. Database (sqlc + goose)

- Schema: `internal/store/migrations/` (goose, applied at startup)
- Queries: `internal/store/queries/*.sql` → `sqlc generate` → `internal/store/db/`
- Postgres enums use SCREAMING proto names; convert at REST boundaries (`internal/protomap`, shared helpers).

### 5. Jobs (River)

Background work runs through River (`internal/jobs/`). Job rows in `jobs` link to `river_job_id` for execution tracking.

### 6. Logging

Use `internal/log` (`log/slog`). Do not use `fmt.Println` in production paths.

### 7. Environment variables

Read configuration only through `internal/config` - not `os.Getenv` in routes or services.

### 8. Auth middleware

Apply auth middleware before permission checks. See `internal/auth/middleware.go` and `internal/auth/permissions.go`.

### 9. Error handling

Return `respond.*` from handlers; log unexpected failures with context; do not leak internal details in production responses.

---

## Frontend Standards

### 1. Version & Constants

**Rule**: SINGLE SOURCE OF TRUTH - Panel version, product names, legal info, and defaults are authored in `spec/project.tsp` and generated into `shared/src/project.ts` via `yarn spec:generate`.

**Import:**
```typescript
import { VERSION, PRODUCT_NAME_SHORT, DEFAULT_COLORS, DEFAULT_UI } from '@aelion/shared';
// Or from frontend convenience export:
import { VERSION } from '@/lib/constants';
```

**Available Defaults:**
- `DEFAULT_COLORS` - Primary, secondary, accent colors
- `DEFAULT_UI` - Layout preferences, theme settings
- `DEFAULT_SECURITY` - Password policies, session timeouts
- `DEFAULT_SERVER` - Server configuration defaults

**FORBIDDEN:**
```typescript
// ❌ DO NOT duplicate version/name/description/color strings
const version = '1.0.0';
const productName = 'Aelion Cloud';
```

---

### 2. Styling: Tailwind v4 + SASS brand layer (hybrid)

**Architecture:**
- **SASS** owns design tokens, theme colors, animations, and dashboard chrome: `frontend/src/styles/` (`_tokens.scss`, `_theme.scss`, `_base.scss`, `_animations.scss`, `_chrome.scss`, entry `index.scss`).
- **Tailwind** owns component layout utilities. Entry: `frontend/src/app/globals.css` (`@import "tailwindcss"` + `@theme inline` bridge).
- Root layout imports both: `@/styles/index.scss` then `./globals.css`.

**Rules:**
- Use Tailwind v4 syntax for gradients: `bg-linear-to-*` (NOT `bg-gradient-to-*`)
- Prefer standard utility classes over arbitrary values: `w-10` instead of `w-[40px]`
- Use shorthand data attributes: `data-placeholder:` (NOT `data-[placeholder]:`)
- Prefer shell primitives (`PanelShell`, `MetricStrip`, `PageHeader`, `DataTableFrame`) over ad-hoc cards for dashboard density

**Data tables:**
- Always use `@/components/ui/table` (dense ops defaults: compact header, `text-xs` cells, subtle row hover)
- Frame list tables with `DataTableFrame` or `PanelShell` + `PanelBody className="p-0"`
- Nested tables inside an existing panel use `ae-panel overflow-hidden` - avoid double borders
- Do not hand-roll `<table>` markup in product UI; do not re-add row `hover:bg-*` (primitive already hovers)

**Color usage (product UI):**
| Allowed | Forbidden in new product UI code |
|---------|----------------------------------|
| Semantic tokens: `bg-primary`, `text-muted-foreground`, `border-border`, `text-success`, `text-warning`, `text-destructive`, `text-accent` | Raw palette: `text-blue-500`, `bg-green-100`, `text-amber-600`, `bg-slate-900`, … |
| CSS vars from theme / admin `BrandingStyles` | Hardcoded `#hex` / `rgb()` in JSX `className` (except intentional brand assets / loader block art) |

Admin branding (`BrandingStyles`) overrides `--primary`, `--accent`, and status vars at runtime - keep using semantic classes so customization continues to work.

**Chrome / density helpers (SASS):**
- `.ae-chrome-sidebar`, `.ae-chrome-main__content` - layout gutters and nav density
- `.ae-panel` - light bordered panel (used by `PanelShell`)
- `.ae-metric-strip` - compact KPI row (used by `MetricStrip`)
- `.ae-page` / `.ae-page__title` - page title density

**Logo Component:**
```tsx
import { AelionLogo } from '@/components/aelion-logo';

// Variants: 'full', 'icon', 'text'
<AelionLogo variant="full" className="h-8" />
```

---

### 3. Component Organization

**Structure:**
```
frontend/src/components/
├── ui/                     # shadcn/ui components (DO NOT EDIT directly)
├── layout/                 # Layout components (sidebar chrome)
├── dialogs/                # CRUD dialogs for entities
└── ...                     # Other shared components
```

**Page with Tabs Pattern:**
```
frontend/src/app/(dashboard)/mypage/
├── page.tsx              # Main page with Tabs wrapper (< 500 lines)
└── _components/          # Tab content components
    ├── index.ts          # Barrel export
    ├── overview-tab.tsx
    ├── settings-tab.tsx
    └── data-tab.tsx
```

---

### 4. State Management (Zustand)

**Stores Location:** `frontend/src/stores/`

**Available Stores:**
| Store | Purpose |
|-------|---------|
| `auth.ts` | Authentication state, user info, tokens |
| `branding.ts` | Site branding (logo, colors, name) |
| `ui-layout.ts` | Sidebar compact (icon rail) preference |
| `recent-servers.ts` | Last five opened servers (localStorage; per user) |
| `ui-preferences.ts` | List view modes and filters (localStorage; device-local, not synced) |
| `connection.ts` | Backend connection status |
| `runtime-settings.ts` | Runtime configuration |
| `unsaved-changes.ts` | Tracks unsaved form changes |
| `client-health.ts` | Client-side health metrics |

Detail tabs on server/node pages use `sessionStorage` via `useSessionTab` (session-only; cleared when the browser tab closes).

---

## Shared Standards

### 1. TypeScript

**Rules:**
- Strict mode enabled
- No `any` types (use `unknown` and type guards)
- All function parameters and return types must be typed
- Use interfaces for object shapes, types for unions/intersections

**Pattern:**
```typescript
// ✅ Good
interface User {
  id: string;
  username: string;
  role: Role;
}

function getUser(id: string): Promise<User | null> {
  // ...
}

// ❌ Bad
function getUser(id): any {
  // ...
}
```

---

### 2. Type Definitions

**Location:** `shared/src/types/`

**Rules:**
- Put canonical request/response and domain contracts in `@aelion/shared` when they are reused across packages.
- Keep backend-only database mapper, log query, and service helper shapes local to the backend service that owns them.
- For dynamic JSON or sqlc row payloads, prefer `unknown` plus small runtime guards or explicit interfaces instead of `any`.

**Available Types:**
- `api.ts` - API request/response types
- `user.ts` - User types
- `server.ts` - Server types
- `node.ts` - Node types
- `group.ts` - Group types
- `template.ts` - Template types
- `daemon.ts` - Daemon types
- `audit.ts` - Audit log types
- `file.ts` - File types
- `logs.ts` - Log types

---

### 3. Imports

**Go backend/daemon:** use module paths under `github.com/Aelion-Solutions/aelion-cloud/...`.

**TypeScript (frontend/shared):** use `.js` extensions for ESM imports in shared when required by `moduleResolution`.

**Use path aliases in frontend:**
```typescript
// ✅ Correct
import { api } from '@/lib/api';
import { Button } from '@/components/ui/button';

// ❌ Avoid relative paths when possible
import { api } from '../../../lib/api';
```

---

## Allowed Exceptions

This section documents intentional deviations from standard patterns with their rationale.

### Backend: Non-envelope HTTP responses

**Standard rule**: Panel REST JSON MUST use `internal/httpapi/respond`.

**Documented exceptions:**

- **Public health** (`internal/httpapi/routes/health.go`) - minimal JSON for load balancers; no auth, no DB.
- **File export** (`internal/httpapi/routes/logs.go`) - sets `Content-Disposition` for browser downloads.

---

## Version Updates

**Process:**
1. Edit `version` in `spec/project.tsp` (inside `globals`)
2. Run `yarn spec:generate` then `yarn sync-versions`
2. Run `yarn sync-versions` to update all package.json files
3. Commit changes with message: `chore: bump version to X.Y.Z`

---

## Code Quality Metrics

**Targets:**
| Metric | Target | Enforcement |
|--------|--------|-------------|
| TypeScript Compilation | 0 errors | CI/CD blocking |
| Test Pass Rate | 100% | CI/CD blocking |
| Route File Size | < 400 lines | Manual review (use service layer) |
| Code Coverage | > 80% | CI/CD warning |
| Audit Logging Coverage | 100% for write operations | Manual review |

---

## Testing Standards

**Framework**: Vitest (shared, frontend); Go `testing` + testify (backend, daemon)

**Backend tests** live next to packages (`*_test.go`) and under `backend/internal/.../integration_test.go` with the `integration` build tag.
If none cover the change, weigh adding appropriate ones. If tests already
exist, update them when contracts or outcomes change. Prefer focused coverage
over noise; skip for pure docs/config with no testable logic.

**Quality over CI theater:** Tests exist to lock in the behavior we care about,
not to satisfy a gate. Follow nearby suite patterns; assert concrete outcomes
and error contracts (`success` / `code` / meaningful data), not vague
“defined” checks or mocks that only prove the test harness ran. Do not add
coverage-padding cases, brittle implementation spies, or weak assertions just
to green CI or raise a percentage. If the right test is hard, fix testability
or document why - do not ship a fake test.

**Test structure (TypeScript):**
```
frontend/tests/
shared/tests/
```

**Test structure (Go):**
```
backend/internal/**/**/*_test.go
backend/internal/**/**/integration_test.go  # -tags=integration
daemon/**/**/*_test.go
```

**Pattern:**
```typescript
import { describe, it, expect, beforeEach } from 'vitest';

describe('ExampleService', () => {
  beforeEach(() => {
    // Setup
  });

  it('should return data when found', async () => {
    const result = await exampleService.findById('123');
    expect(result.success).toBe(true);
    expect(result.data).toBeDefined();
  });

  it('should return error when not found', async () => {
    const result = await exampleService.findById('nonexistent');
    expect(result.success).toBe(false);
    expect(result.code).toBe('NOT_FOUND');
  });
});
```

---

## Comments & Documentation

**Philosophy**: Code should be self-documenting through clear naming. Use comments sparingly.

**When to Use Comments:**
- ✅ Complex algorithms that aren't immediately obvious
- ✅ Business logic explanations
- ✅ Documented exceptions (like those in this file)
- ✅ JSDoc for public APIs/utilities
- ✅ Security considerations
- ✅ Performance optimizations

**When NOT to Use Comments:**
- ❌ Repeating what the code does
- ❌ Outdated comments (worse than no comments)
- ❌ Commented-out code (use git history instead)
- ❌ Obvious statements

**Example:**
```typescript
// ❌ Bad: Obvious, redundant
// row, err := q.GetUser(ctx, id)

// ✅ Good: Explains why/business logic
// CRITICAL: Cache user for 5min to reduce DB load during high traffic.
// Refresh interval based on session timeout (15min) analysis.
const cachedUser = userCache.get(id);
if (cachedUser) return cachedUser;
```

---

## Security Best Practices

1. **Input Validation**: Validate user input at HTTP boundaries (Go handlers + shared REST types; frontend forms)
2. **Authentication**: Auth middleware on protected backend routes
3. **Authorization**: Permission checks via `internal/auth`
4. **SQL Injection**: sqlc parameterized queries only (never string-concatenate SQL)
5. **XSS**: Frontend automatically escapes JSX output
6. **CSRF**: httpOnly cookies + CSRF middleware for mutating panel routes
7. **Rate Limiting**: Redis-backed rate limiting in the Go backend
8. **Secrets**: NEVER commit secrets - use environment variables via `internal/config`
9. **Audit Logging**: Log user actions that modify data via `internal/audit`
10. **Error Messages**: Don't expose internal details to clients

---

## Git Commit Messages

**Format:**
```
<type>(<scope>): <subject>

<body>

<footer>
```

**Types:**
- `feat`: New feature
- `fix`: Bug fix
- `docs`: Documentation changes
- `style`: Code style changes (formatting, no logic change)
- `refactor`: Code refactoring
- `perf`: Performance improvements
- `test`: Test additions/changes
- `chore`: Maintenance tasks (dependencies, build, etc.)

**Example:**
```
feat(audit): centralize audit logging with utilities

- Create auditFromRequest() helper for route handlers (1 line vs 11)
- Create createAuditLog() for background operations
- Refactor all routes to use new utilities
- Add 5 missing audit logs in roles.ts

Closes #123
```

---

## Server Lifecycle Rules

### Group Servers Are Always Ephemeral

Servers with `managementType: 'group'` (scaler-created Game Server Group members) are **always temporary**. They must be treated as disposable at every layer:

- **Daemon shutdown**: Ephemeral server directories are deleted from disk during graceful shutdown **while the RPC session is still connected**, so STOPPED status events reach the panel before disconnect. Standalone server data is preserved across restarts. Queued start failures emit ERROR (with reason) so the panel cannot stay stuck on STARTING after an ACK'd start against a missing jar.
- **Backend purge**: On node disconnect, the backend schedules `purgeEphemeralGroupServersOnNode` to remove DB records for group servers. Reconnect start failures in desired-sync mark the server ERROR (not sticky STARTING) so the group healer can replace them.
- **On-disk metadata**: `.aelion-server.json` stores `managementType` so the daemon can identify ephemeral servers without backend connectivity.
- **No static members**: Standalone servers cannot be assigned to groups; use tags for organization.
- **Provisioning cache**: Group server provisioning uses a golden image cache (`data/cache/group-images/`) keyed by `software+version+templateId+templateChecksum`. Identical provisions copy from cache instead of re-downloading.
- **Never persist runtime data**: Group servers should not store irreplaceable data. World saves, logs, and player data are discarded on cleanup.

---

## References

- **Contributing / setup**: [`CONTRIBUTING.md`](./CONTRIBUTING.md)
- **AI agent orientation**: [`AGENTS.md`](../AGENTS.md) (commands, architecture overview; follows this document for standards)
- **Proto / REST / DB enums**: `spec/` (`types/`, `services/`, `models/`, `rest/`) plus `yarn codegen`
- **Database schema**: `backend/internal/store/migrations/` (`00001_init.sql` baseline + `00002+` incrementals)
- **API Types**: `shared/src/types/`

---

**Last Updated**: July 29, 2026  
**Maintained By**: Development Team  
**Questions?** Refer to the current project documentation and development workflow notes.
