#!/usr/bin/env node
/**
 * Baseline-only: rewrite backend/internal/store/migrations/00001_init.sql from
 * spec/models/*.tsp. Not part of default `yarn codegen`.
 *
 * Use only when squashing incremental goose migrations into a new baseline.
 * After running this, delete superseded 00002+ migration files and reconcile
 * existing databases (reset or goose baseline) as needed.
 */

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { extractSchema } from "../../lib/schema-extract.mjs";
import { renderMigration } from "../../lib/sql-render.mjs";

const specDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const repoRoot = path.resolve(specDir, "..");
const schemaEntry = path.join(specDir, "models", "schema.tsp");
const outputPath = path.join(
  repoRoot,
  "backend/internal/store/migrations/00001_init.sql",
);

console.warn(
  "WARNING: codegen:baseline rewrites 00001_init.sql for migration squash only.\n" +
    "Day-to-day schema changes belong in incremental goose files (00002+).\n" +
    "After this run, remove superseded 00002+ migrations and reconcile DBs.",
);

const schema = await extractSchema(schemaEntry);
const sql = renderMigration(schema);
fs.mkdirSync(path.dirname(outputPath), { recursive: true });
fs.writeFileSync(outputPath, sql);

console.log(`Generated Postgres baseline migration:`);
console.log(`- ${path.relative(repoRoot, outputPath)}`);
console.log(`  ${schema.enums.length} enum types, ${schema.tables.length} tables`);
