# TypeSpec DB models (`spec/models/`)

Postgres schema source of truth for Aelion Cloud. Table and enum definitions here
are compiled by `spec/emitters/sql/generate.mjs` into
`backend/internal/store/migrations/00001_init.sql`.

## Layout

| File | Tables |
|------|--------|
| `enums.tsp` | All `CREATE TYPE … AS ENUM` definitions (`@Aelion.pgEnum`) |
| `system.tsp` | `system_settings`, `setup_state`, `drain_operations` |
| `users.tsp` | RBAC, users, tokens, API keys |
| `nodes.tsp` | Nodes and related resource/security/hardware/config tables |
| `templates.tsp` | Templates and node sync state |
| `groups.tsp` | `server_groups` |
| `servers.tsp` | Servers, ports, relations, members, console logs, snapshots |
| `logs.tsp` | Audit and system logs |
| `jobs.tsp` | User-facing job history (River execution is separate) |
| `client_health.tsp` | Client health telemetry |

## Annotations

See `spec/lib/aelion.tsp` for the full decorator set. Key ones:

- `@Aelion.table("name")` - marks a model as a Postgres table
- `@Aelion.pgType("…")` - column type (including enum type names)
- `@Aelion.pk`, `@Aelion.fk(…)`, `@Aelion.unique`, `@Aelion.index(…)`
- `@Aelion.updatedAt` - emits `set_updated_at` trigger for the table
- `@Aelion.partialIndex(…)` - partial indexes (e.g. `jobs.message_id`)

## Proto vs DB enums

Proto-aligned enums live in `spec/types/*.tsp` with `@Aelion.db` wire values.
Postgres enums are defined explicitly in `enums.tsp` with `@Aelion.pgValue` because
pg wire forms differ (e.g. `UNSPECIFIED` vs proto default mappings) and the DB has
extra values not in proto (`job_type` offsite/log/email kinds, `server_port_kind`).

## Regenerate

```sh
yarn codegen          # full pipeline including sqlc
yarn spec:generate    # TypeSpec emitters only
```

Do not hand-edit `00001_init.sql`; change the models and re-run codegen.
