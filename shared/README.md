# Aelion Shared
This package contains shared TypeScript types, constants, and utilities for the dashboard (`frontend/`) and anything else that imports `@aelion/shared`. The Go panel and AEmon use generated protobuf/sqlc code, not this TypeScript package.

It includes REST request/response types, Connect-RPC/proto types, configuration schemas, and other structures that need to stay consistent.

## Usage
Import types or constants from `@aelion/shared`. For example:

```typescript
import { ServerStatus, UpdateGroupRequest } from '@aelion/shared/types';
```

## Development
The shared package is built automatically as part of the overall build process for the monorepo. However, if you want to build it separately during development, you can run the following command from the repo root:

```bash
yarn build:shared
```

This compiles the TypeScript in the shared package. It does **not** re-run
protobuf codegen - generated sources under
`src/generated/` are committed. After changing `proto/`, run
`yarn proto:install-plugins` (once) and `yarn proto:generate`, then rebuild.

Build output belongs in `dist/` only.

- Keep `src/` TypeScript-only.
- Do not commit generated `.js`, `.d.ts`, or source map files under `shared/src/`.
- If editor resolution looks wrong after changing shared types, rebuild the package instead of patching generated files by hand.

