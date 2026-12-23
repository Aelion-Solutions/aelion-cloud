# Aelion dashboard (`frontend/`)

Next.js source for the panel UI. Production builds are a **static export** embedded in `aelion-panel` via `yarn build:panel`. There is no product Node SSR / `next start` path.

Local `yarn dev:ui` is HMR only - the panel process still serves `/api` and `/rpc`.

## Run It

From repo root:

```bash
yarn dev:ui
```

From this package:

```bash
yarn dev
```

Default local URL: `http://localhost:3000` (rewrites `/api` and `/rpc` to `http://localhost:8080` when `NEXT_PUBLIC_API_URL` is unset).

If you run the local Caddy overlay with a custom hostname such as `aelion.localhost`, Next.js dev HMR only works when that hostname is allowed at startup. This package reads `LOCAL_DEV_DOMAIN`, `PANEL_UI_URL`, and `FRONTEND_URL` from the repo root `.env` for `allowedDevOrigins`, so restart `yarn dev:ui` after changing those values.

## Checks

```bash
yarn lint
yarn lint:fix
yarn typecheck
yarn test:run
yarn build
```

From the repo root: `yarn lint:frontend`, `yarn typecheck`, `yarn test:all`, `yarn build:panel`.

## Notes

- Uses Next.js 16, React 19, TailwindCSS v4, shadcn/ui, and TanStack Query.
- Shared constants and types come from `@aelion/shared`.
- Reads shared env values from the repo root `.env`.
- `frontend/.env` or `frontend/.env.local` can override root values when needed.
- For HTTPS local testing behind Caddy, set `LOCAL_DEV_DOMAIN` and keep `PANEL_UI_URL` (or `FRONTEND_URL`) aligned with that origin.
- Browser-exposed variables must still use the `NEXT_PUBLIC_` prefix.
- Long dialogs should keep scroll inside dialog body, not page.
- Unit tests are Vitest under `frontend/tests/`. Playwright specs live in `frontend/tests/e2e/`.

## Related Docs

- Root `README.md` for repo-level setup
- `docs/CONTRIBUTING.md` for workflow
- `docker/README.md` for product ports (80/443) vs this HMR port
