#!/usr/bin/env node
/**
 * Orchestrate all TypeSpec-derived code generation.
 *
 * Steps:
 *   1. Project globals (spec/generate.mjs - custom extractor, no tsp emit)
 *   2. Proto emitter (spec/emit-proto.mjs)
 *   3. OpenAPI emitter (tsp compile via spec/tspconfig.yaml → openapi/)
 *   4. Mapper emitter (spec/emitters/mappers/)
 *
 * SQL baseline emission is NOT part of default generate. Use
 * `yarn codegen:baseline` only when squashing migrations into 00001_init.sql.
 */

import { execFileSync } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";

const specDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(specDir, "..");
const compilerRoot = path.resolve(
  path.dirname(fileURLToPath(import.meta.resolve("@typespec/compiler"))),
  "../..",
);
const tspCli = path.join(compilerRoot, "cmd/tsp.js");

function run(command, args, { cwd = repoRoot, label } = {}) {
  const display = label ?? `${command} ${args.join(" ")}`;
  console.log(`\n> ${display}`);
  execFileSync(command, args, { cwd, stdio: "inherit" });
}

console.log("=== Project globals ===");
run("node", [path.join(specDir, "generate.mjs")], { label: "node spec/generate.mjs" });

console.log("\n=== TypeSpec proto emitter (domain types + services) ===");
run("node", [path.join(specDir, "emit-proto.mjs")], { label: "node spec/emit-proto.mjs" });

console.log("\n=== TypeSpec OpenAPI emitter (REST contract) ===");
run(process.execPath, [tspCli, "compile", "."], {
  cwd: specDir,
  label: "tsp compile .",
});
run("node", [path.join(specDir, "emitters/openapi/sync.mjs")], {
  label: "node spec/emitters/openapi/sync.mjs",
});

console.log("\n=== Mapper emitter (TS + Go enum mappers) ===");
run("node", [path.join(specDir, "emitters/mappers/generate.mjs")], {
  label: "node spec/emitters/mappers/generate.mjs",
});

console.log("\nSpec generation complete.");
