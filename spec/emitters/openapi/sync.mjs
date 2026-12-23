#!/usr/bin/env node
/**
 * Sync generated OpenAPI artifacts to repo-root openapi/ and patch version from project.json.
 */

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import * as yaml from "js-yaml";

const emitterDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(emitterDir, "../../..");
const emitterYaml = path.join(emitterDir, "openapi.yaml");
const projectJsonPath = path.join(repoRoot, "spec", "gen", "project.json");
const outDir = path.join(repoRoot, "openapi");
const outYaml = path.join(outDir, "openapi.yaml");
const outJson = path.join(outDir, "openapi.json");
const publicDir = path.join(repoRoot, "frontend", "public", "openapi");

function readProjectVersion() {
  const project = JSON.parse(fs.readFileSync(projectJsonPath, "utf8"));
  if (!project.version) {
    throw new Error("spec/gen/project.json is missing version");
  }
  return project.version;
}

function syncOpenApi() {
  if (!fs.existsSync(emitterYaml)) {
    throw new Error(`Missing OpenAPI emitter output: ${emitterYaml}`);
  }

  const version = readProjectVersion();
  let yamlText = fs.readFileSync(emitterYaml, "utf8");
  yamlText = yamlText.replace(
    /^(\s*version:\s*).+$/m,
    `$1${version}`,
  );

  const doc = yaml.load(yamlText);
  if (!doc || typeof doc !== "object") {
    throw new Error("Failed to parse generated OpenAPI YAML");
  }
  doc.info ??= {};
  doc.info.version = version;

  fs.mkdirSync(outDir, { recursive: true });
  fs.mkdirSync(publicDir, { recursive: true });
  const normalizedYaml = yaml.dump(doc, { lineWidth: 120, noRefs: true });
  fs.writeFileSync(emitterYaml, normalizedYaml);
  fs.writeFileSync(outYaml, normalizedYaml);
  fs.writeFileSync(outJson, `${JSON.stringify(doc, null, 2)}\n`);
  fs.writeFileSync(path.join(publicDir, "openapi.yaml"), normalizedYaml);
  fs.writeFileSync(path.join(publicDir, "openapi.json"), `${JSON.stringify(doc, null, 2)}\n`);
  console.log(`OpenAPI synced to ${path.relative(repoRoot, outYaml)} and ${path.relative(repoRoot, outJson)} (v${version})`);
}

syncOpenApi();
