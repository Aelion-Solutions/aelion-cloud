/**
 * Extract enum REST/DB mapping metadata from spec/types/*.tsp.
 */

import fs from "node:fs";
import path from "node:path";
import { compile, NodeHost, navigateProgram } from "@typespec/compiler";
import { ENUM_ANNOTATIONS } from "./enum-annotations.mjs";
import { getDecoratorString } from "./schema-extract.mjs";

/** @typedef {{ name: string, value: number, rest: string, db: string | null, protoMember: string, protoShort: string }} EnumMember */
/** @typedef {{ name: string, fileStem: string, members: EnumMember[], hasRest: boolean, hasDb: boolean, defaultMapped: boolean }} ExtractedEnum */

/** Protobuf / TypeSpec well-known enums imported by domain type files. */
const WELLKNOWN_ENUM_NAMES = new Set([
  "ArrayEncoding",
  "BytesKnownEncoding",
  "DateTimeKnownEncoding",
  "DurationKnownEncoding",
  "Lifecycle",
  "StreamMode",
]);

/**
 * @param {string} typesDir
 */
function buildEnumFileStemMap(typesDir) {
  /** @type {Map<string, string>} */
  const map = new Map();
  for (const file of fs.readdirSync(typesDir).filter((f) => f.endsWith(".tsp"))) {
    const stem = file.replace(/\.tsp$/, "");
    const content = fs.readFileSync(path.join(typesDir, file), "utf8");
    for (const match of content.matchAll(/\benum\s+([A-Z][A-Za-z0-9_]*)\s*\{/g)) {
      map.set(match[1], stem);
    }
  }
  map.set("FileCategory", "file");
  return map;
}

/**
 * @param {string} enumName
 * @param {Map<string, string>} enumFileStem
 */
function resolveFileStem(enumName, enumFileStem) {
  return enumFileStem.get(enumName) ?? "common";
}

/**
 * @param {string} enumName
 */
function enumMemberPrefix(enumName) {
  return `${enumName.replace(/([a-z])([A-Z])/g, "$1_$2").toUpperCase()}_`;
}

/**
 * @param {string} memberName
 * @param {string} prefix
 */
function memberSuffix(memberName, prefix) {
  if (memberName.startsWith(prefix)) {
    return memberName.slice(prefix.length);
  }
  return memberName;
}

/**
 * @param {string} suffix
 */
function suffixToRestDefault(suffix) {
  return suffix.toLowerCase();
}

/**
 * @param {string} suffix
 */
function suffixToDbDefault(suffix) {
  return suffix;
}

/**
 * @param {string} memberName
 * @param {string} enumName
 */
function toProtoShort(memberName, enumName) {
  const prefix = enumMemberPrefix(enumName);
  if (memberName.startsWith(prefix)) {
    const suffix = memberSuffix(memberName, prefix);
    return suffix;
  }
  return memberName;
}

/**
 * @param {import("@typespec/compiler").Enum} type
 * @param {string} fileStem
 * @returns {ExtractedEnum}
 */
function extractEnum(type, fileStem) {
  const enumName = type.name;
  const prefix = enumMemberPrefix(enumName);
  const annotationTable = ENUM_ANNOTATIONS[enumName] ?? {};
  let defaultMapped = false;

  /** @type {EnumMember[]} */
  const members = [];
  for (const member of type.members.values()) {
    const memberName = member.name;
    const value = typeof member.value === "number" ? member.value : Number(member.value);
    const annotated = annotationTable[memberName] ?? {};
    let rest = getDecoratorString(member.decorators, "rest") ?? annotated.rest;
    let db = getDecoratorString(member.decorators, "db") ?? annotated.db ?? null;
    const suffix = memberSuffix(memberName, prefix);

    if (!rest) {
      rest = suffixToRestDefault(suffix);
      defaultMapped = true;
    }
    if (!db && annotated.db !== undefined) {
      db = annotated.db;
    }
    if (!db && !annotated.db) {
      const fallbackDb = suffixToDbDefault(suffix);
      if (fallbackDb !== "UNSPECIFIED") {
        db = fallbackDb;
        defaultMapped = true;
      }
    }

    members.push({
      name: memberName,
      value,
      rest,
      db,
      protoMember: memberName,
      protoShort: toProtoShort(memberName, enumName),
    });
  }

  const inAnnotations = Boolean(ENUM_ANNOTATIONS[enumName]);
  const hasRest = members.some((m) => m.rest);
  const hasDb =
    inAnnotations && members.some((m) => m.db && m.db !== "none");

  return {
    name: enumName,
    fileStem,
    members,
    hasRest,
    hasDb,
    defaultMapped: defaultMapped && !inAnnotations,
  };
}

/**
 * @param {string} typesDir
 * @returns {Promise<ExtractedEnum[]>}
 */
export async function extractEnums(typesDir) {
  const enumFileStem = buildEnumFileStemMap(typesDir);
  const files = fs
    .readdirSync(typesDir)
    .filter((f) => f.endsWith(".tsp"))
    .sort();

  /** @type {ExtractedEnum[]} */
  const enums = [];

  for (const file of files) {
    const fileStem = file.replace(/\.tsp$/, "");
    const mainFile = path.join(typesDir, file);
    const program = await compile(NodeHost, mainFile, { noEmit: true }, undefined);
    const errors = program.diagnostics.filter((diag) => diag.severity === "error");
    if (errors.length > 0) {
      for (const diag of errors) {
        console.error(`${file}: ${diag.message}`);
      }
      throw new Error(`TypeSpec compile failed for ${file}`);
    }

    navigateProgram(program, {
      enum(type) {
        if (WELLKNOWN_ENUM_NAMES.has(type.name)) {
          return;
        }
        if (!enumFileStem.has(type.name)) {
          return;
        }
        enums.push(extractEnum(type, fileStem));
      },
    });
  }

  // Deduplicate by enum name (same enum should not appear twice).
  const byName = new Map();
  for (const item of enums) {
    byName.set(item.name, item);
  }
  const deduped = [...byName.values()];

  // Proto-only enums defined in annotations but missing from TypeSpec (e.g. FileCategory).
  for (const [enumName, memberMap] of Object.entries(ENUM_ANNOTATIONS)) {
    if (byName.has(enumName)) {
      continue;
    }
    const prefix = enumMemberPrefix(enumName);
    /** @type {EnumMember[]} */
    const members = Object.entries(memberMap).map(([memberName, mapping], index) => ({
      name: memberName,
      value: index,
      rest: mapping.rest ?? suffixToRestDefault(memberSuffix(memberName, prefix)),
      db: mapping.db ?? null,
      protoMember: memberName,
      protoShort: toProtoShort(memberName, enumName),
    }));
    const hasDb =
      Object.values(memberMap).some((m) => m.db && m.db !== "none");
    const item = {
      name: enumName,
      fileStem: resolveFileStem(enumName, enumFileStem),
      members,
      hasRest: true,
      hasDb,
      defaultMapped: false,
    };
    deduped.push(item);
    byName.set(enumName, item);
  }

  const result = [...byName.values()];
  result.sort((a, b) => a.name.localeCompare(b.name));
  return result;
}

/**
 * @param {string} enumName
 */
function guessFileStem(enumName) {
  return enumName.replace(/([a-z])([A-Z])/g, "$1_$2").toLowerCase().split("_")[0];
}

/**
 * @param {string} enumName
 */
export function toCamelCase(enumName) {
  return enumName.charAt(0).toLowerCase() + enumName.slice(1);
}

/**
 * @param {ExtractedEnum} enumDef
 */
export function unspecifiedMember(enumDef) {
  return (
    enumDef.members.find((m) => m.protoShort === "UNSPECIFIED") ??
    enumDef.members.find((m) => m.protoShort.endsWith("_UNSPECIFIED")) ??
    enumDef.members.find((m) => m.value === 0) ??
    enumDef.members[0]
  );
}

/**
 * @param {ExtractedEnum} enumDef
 */
export function restFallback(enumDef) {
  const u = unspecifiedMember(enumDef);
  return u?.rest ?? enumDef.members[0]?.rest ?? "";
}

/**
 * @param {ExtractedEnum} enumDef
 */
export function dbFallback(enumDef) {
  const u = unspecifiedMember(enumDef);
  return u?.db ?? enumDef.members[0]?.db ?? "";
}

/**
 * @param {ExtractedEnum} enumDef
 */
export function fromDbFallbackMember(enumDef) {
  const u = unspecifiedMember(enumDef);
  if (!u) {
    return enumDef.members[0];
  }
  const targetDb = u.db;
  if (!targetDb || targetDb === "none") {
    return u;
  }
  const match = enumDef.members.find((m) => m.db === targetDb && m.protoShort !== "UNSPECIFIED");
  return match ?? u;
}
