#!/usr/bin/env node
/**
 * Extract project globals from spec/project.tsp and render committed outputs.
 */

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { compile, NodeHost, serializeValueAsJson } from "@typespec/compiler";

const specDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(specDir, "..");
const genDir = path.join(specDir, "gen");
const projectJsonPath = path.join(genDir, "project.json");
const sharedProjectPath = path.join(repoRoot, "shared/src/project.ts");
const goProjectPath = path.join(repoRoot, "backend/internal/project/project_gen.go");

const GLOBALS_REFERENCE = "Aelion.Project.globals";

async function loadProjectGlobals() {
  const mainFile = path.join(specDir, "project.tsp");
  const program = await compile(NodeHost, mainFile, { noEmit: true }, undefined);

  const errors = program.diagnostics.filter((diag) => diag.severity === "error");
  if (errors.length > 0) {
    for (const diag of errors) {
      console.error(diag.message);
    }
    process.exit(1);
  }

  const [value, refDiagnostics] = program.resolveTypeOrValueReference(GLOBALS_REFERENCE);
  if (refDiagnostics.length > 0) {
    for (const diag of refDiagnostics) {
      console.error(diag.message);
    }
    process.exit(1);
  }

  if (!value || value.valueKind !== "ObjectValue") {
    console.error(`Could not resolve ${GLOBALS_REFERENCE} as an object value`);
    process.exit(1);
  }

  return serializeValueAsJson(program, value, value.type);
}

function quoteTs(value) {
  return JSON.stringify(value);
}

function indentBlock(text, spaces = 2) {
  const pad = " ".repeat(spaces);
  return text
    .split("\n")
    .map((line) => (line.length ? `${pad}${line}` : line))
    .join("\n");
}

function renderTsObject(value, depth = 0) {
  if (Array.isArray(value)) {
    if (value.length === 0) {
      return "[]";
    }
    const items = value.map((entry) => {
      if (typeof entry === "string") {
        return quoteTs(entry);
      }
      return renderTsObject(entry, depth + 1);
    });
    return `[${items.join(", ")}]`;
  }

  if (value && typeof value === "object") {
    const lines = Object.entries(value).map(([key, entry]) => {
      const rendered =
        typeof entry === "string" || typeof entry === "number" || typeof entry === "boolean"
          ? typeof entry === "string"
            ? quoteTs(entry)
            : String(entry)
          : renderTsObject(entry, depth + 1);
      return `${key}: ${rendered},`;
    });
    return `{\n${indentBlock(lines.join("\n"), depth * 2 + 2)}\n${" ".repeat(depth * 2)}}`;
  }

  return String(value);
}

function renderSharedProject(globals) {
  const header = `/**
 * GENERATED FILE - do not edit by hand.
 * Source: spec/project.tsp
 * Regenerate: yarn codegen (or yarn spec:generate)
 *
 * @module @aelion/shared/project
 */

`;

  const defaultUiTs = `export const DEFAULT_UI = {
  dateFormat: ${quoteTs(globals.defaultUi.dateFormat)} as const,
  timeZone: ${quoteTs(globals.defaultUi.timeZone)},
  defaultTheme: ${quoteTs(globals.defaultUi.defaultTheme)} as const,
  compactMode: ${globals.defaultUi.compactMode},
  showServerPreviews: ${globals.defaultUi.showServerPreviews},
  consoleLineLimit: ${globals.defaultUi.consoleLineLimit},
  refreshInterval: ${globals.defaultUi.refreshInterval},
} as const`;

  const body = [
    `export const VERSION = ${quoteTs(globals.version)}`,
    `export const VERSION_LABEL = ${quoteTs(globals.versionLabel)}`,
    `export const BUILD_ID = process.env.BUILD_ID || 'dev'`,
    "",
    `export const SUPPORTED_DAEMON_VERSIONS = ${renderTsObject(globals.supportedDaemonVersions)} as const`,
    "",
    `export const PRODUCT_NAME = ${quoteTs(globals.productName)}`,
    `export const PRODUCT_NAME_SHORT = ${quoteTs(globals.productNameShort)}`,
    `export const PRODUCT_CONSOLE = ${quoteTs(globals.productConsole)}`,
    `export const PRODUCT_TAGLINE = ${quoteTs(globals.productTagline)}`,
    `export const PRODUCT_DESCRIPTION = ${quoteTs(globals.productDescription)}`,
    `export const PRODUCT_SLOGAN = ${quoteTs(globals.productSlogan)}`,
    `export const PRODUCT_TAGLINE_MARKETING = ${quoteTs(globals.productTaglineMarketing)}`,
    `export const PACKAGE_NAME = ${quoteTs(globals.packageName)}`,
    "",
    `export const COMPANY = ${renderTsObject(globals.company)} as const`,
    "",
    `export const LICENSE = ${renderTsObject(globals.license)} as const`,
    "",
    `export const DEFAULT_COLORS = ${renderTsObject(globals.defaultColors)} as const`,
    "",
    defaultUiTs,
    "",
    `export const DEFAULT_SECURITY = ${renderTsObject(globals.defaultSecurity)} as const`,
    "",
    `export const DEFAULT_SERVER = ${renderTsObject(globals.defaultServer)} as const`,
    "",
    `export const EXTERNAL_ENDPOINTS = ${renderTsObject(globals.externalEndpoints)} as const`,
    "",
    `export const CREDITS = ${renderTsObject(globals.credits)} as const`,
    "",
  ].join("\n");

  return `${header}${body}`;
}

function renderGoProject(globals) {
  return `// Code generated by spec/generate.mjs from spec/project.tsp. DO NOT EDIT.
// Regenerate: yarn codegen (or yarn spec:generate)

package project

const (
\tVersion      = ${JSON.stringify(globals.version)}
\tVersionLabel = ${JSON.stringify(globals.versionLabel)}
)

type SupportedDaemonVersions struct {
\tMin    string
\tMax    string
\tPinned string
}

var DaemonVersions = SupportedDaemonVersions{
\tMin:    ${JSON.stringify(globals.supportedDaemonVersions.min)},
\tMax:    ${JSON.stringify(globals.supportedDaemonVersions.max)},
\tPinned: ${JSON.stringify(globals.supportedDaemonVersions.pinned)},
}

type DefaultColorPalette struct {
\tPrimary string
\tAccent  string
\tSuccess string
\tWarning string
\tDanger  string
}

var DefaultColors = DefaultColorPalette{
\tPrimary: ${JSON.stringify(globals.defaultColors.primary)},
\tAccent:  ${JSON.stringify(globals.defaultColors.accent)},
\tSuccess: ${JSON.stringify(globals.defaultColors.success)},
\tWarning: ${JSON.stringify(globals.defaultColors.warning)},
\tDanger:  ${JSON.stringify(globals.defaultColors.danger)},
}
`;
}

function writeFile(filePath, content) {
  fs.mkdirSync(path.dirname(filePath), { recursive: true });
  fs.writeFileSync(filePath, content);
}

const globals = await loadProjectGlobals();
writeFile(projectJsonPath, `${JSON.stringify(globals, null, 2)}\n`);
writeFile(sharedProjectPath, renderSharedProject(globals));
writeFile(goProjectPath, renderGoProject(globals));

console.log("Generated project globals:");
console.log(`- ${path.relative(repoRoot, projectJsonPath)}`);
console.log(`- ${path.relative(repoRoot, sharedProjectPath)}`);
console.log(`- ${path.relative(repoRoot, goProjectPath)}`);
