#!/usr/bin/env node

import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { extractEnums } from "../../lib/enum-extract.mjs";
import { renderTsMappers } from "../../lib/mapper-render-ts.mjs";
import { renderGoMappers } from "../../lib/mapper-render-go.mjs";

const specDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const repoRoot = path.resolve(specDir, "..");
const typesDir = path.join(specDir, "types");

const tsOutput = path.join(repoRoot, "shared/src/generated/mappers.ts");
const goOutput = path.join(repoRoot, "backend/internal/generated/mappers/mappers.go");

const enums = await extractEnums(typesDir);

fs.mkdirSync(path.dirname(tsOutput), { recursive: true });
fs.mkdirSync(path.dirname(goOutput), { recursive: true });
fs.writeFileSync(tsOutput, renderTsMappers(enums));
fs.writeFileSync(goOutput, renderGoMappers(enums, repoRoot));
execFileSync("gofmt", ["-s", "-w", goOutput], { stdio: "inherit" });

const annotated = enums.filter((e) => !e.defaultMapped).map((e) => e.name);
const defaulted = enums.filter((e) => e.defaultMapped).map((e) => e.name);

console.log("Generated enum mappers:");
console.log(`- ${path.relative(repoRoot, tsOutput)}`);
console.log(`- ${path.relative(repoRoot, goOutput)}`);
console.log(`  ${enums.length} enums (${annotated.length} annotated, ${defaulted.length} default-mapped)`);
if (defaulted.length) {
  console.log(`  Default-mapped: ${defaulted.join(", ")}`);
}
