#!/usr/bin/env node
/**
 * Bootstrap spec/types/*.tsp from hand-written proto sources (one-time / refresh).
 * Committed TypeSpec is the source of truth after Phase 2; this script is a helper.
 */

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { ENUM_ANNOTATIONS } from "./lib/enum-annotations.mjs";

const specDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(specDir, "..");
const protoTypesDir = path.join(repoRoot, "proto", "aelion", "cloud", "v2", "types");
const typesOutDir = path.join(specDir, "types");

const TYPE_FILES = fs
  .readdirSync(protoTypesDir)
  .filter((f) => f.endsWith(".proto"))
  .map((f) => f.replace(/\.proto$/, ""));

/** @type {Map<string, Set<string>>} */
const typesByFile = new Map();

function parseProtoFile(filePath) {
  const content = fs.readFileSync(filePath, "utf8");
  const enums = [];
  const messages = [];
  const imports = [];

  const importRe = /^import\s+"([^"]+)";/gm;
  let m;
  while ((m = importRe.exec(content)) !== null) {
    imports.push(m[1]);
  }

  const blockRe = /(enum|message)\s+(\w+)\s*\{/g;
  let block;
  while ((block = blockRe.exec(content)) !== null) {
    const kind = block[1];
    const name = block[2];
    const start = block.index + block[0].length;
    let depth = 1;
    let i = start;
    while (i < content.length && depth > 0) {
      if (content[i] === "{") depth++;
      if (content[i] === "}") depth--;
      i++;
    }
    const body = content.slice(start, i - 1);
    if (kind === "enum") {
      enums.push({ name, body, doc: extractLeadingDoc(content, block.index) });
    } else {
      messages.push(parseMessage(name, body, extractLeadingDoc(content, block.index)));
    }
  }

  return { imports, enums, messages };
}

function extractLeadingDoc(content, index) {
  const before = content.slice(0, index);
  const lines = before.split("\n");
  const docLines = [];
  for (let i = lines.length - 1; i >= 0; i--) {
    const line = lines[i].trimEnd();
    if (line.trim() === "") {
      if (docLines.length > 0) break;
      continue;
    }
    const comment = line.match(/^\s*\/\/\s?(.*)$/);
    if (comment) {
      docLines.unshift(comment[1]);
    } else {
      break;
    }
  }
  return docLines;
}

function parseMessage(name, body, doc) {
  const reservations = [];
  const fields = [];
  const oneofBlocks = [];

  const lines = body.split("\n");
  let i = 0;
  while (i < lines.length) {
    const line = lines[i].trim();
    if (!line || line.startsWith("//")) {
      i++;
      continue;
    }
    if (line.startsWith("reserved ")) {
      const reserved = line.replace(/^reserved\s+/, "").replace(/;$/, "");
      if (reserved.includes(" to ")) {
        const [a, , b] = reserved.split(/\s+/);
        reservations.push([Number(a), Number(b)]);
      } else if (reserved.startsWith('"')) {
        reservations.push(reserved.replace(/"/g, ""));
      } else {
        for (const part of reserved.split(",")) {
          const n = part.trim();
          if (n) reservations.push(Number(n));
        }
      }
      i++;
      continue;
    }
    const oneofMatch = line.match(/^oneof\s+(\w+)\s*\{/);
    if (oneofMatch) {
      const oneofName = oneofMatch[1];
      i++;
      const oneofFields = [];
      while (i < lines.length) {
        const ol = lines[i].trim();
        if (ol === "}") break;
        if (ol && !ol.startsWith("//")) {
          oneofFields.push(parseFieldLine(ol));
        }
        i++;
      }
      oneofBlocks.push({ name: oneofName, fields: oneofFields });
      i++;
      continue;
    }
    fields.push(parseFieldLine(line));
    i++;
  }

  return { name, doc, reservations, fields, oneofBlocks };
}

function parseFieldLine(line) {
  const commentMatch = line.match(/\/\/\s*(.*)$/);
  const code = line.replace(/\/\/.*$/, "").trim().replace(/;$/, "");
  const mapMatch = code.match(/^map<([^,>]+),\s*([^>]+)>\s+(\w+)\s*=\s*(\d+)$/);
  if (mapMatch) {
    return {
      optional: false,
      repeated: false,
      type: `map<${mapMatch[1].trim()}, ${mapMatch[2].trim()}>`,
      name: mapMatch[3],
      index: Number(mapMatch[4]),
      doc: commentMatch?.[1]?.trim() ?? "",
    };
  }
  const match = code.match(/^(?:(optional|repeated)\s+)?([\w.]+)\s+(\w+)\s*=\s*(\d+)$/);
  if (!match) {
    throw new Error(`Could not parse field line: ${line}`);
  }
  const [, modifier, type, fieldName, index] = match;
  return {
    optional: modifier === "optional",
    repeated: modifier === "repeated",
    type,
    name: fieldName,
    index: Number(index),
    doc: commentMatch?.[1]?.trim() ?? "",
  };
}

function protoTypeToTsp(type, localTypes, fileImports) {
  if (type === "google.protobuf.Timestamp") return "Protobuf.WellKnown.Timestamp";
  if (type === "double") return "float64";
  if (type === "float") return "float32";
  if (["int32", "uint32", "sint32", "fixed32"].includes(type)) return "int32";
  if (["int64", "uint64", "sint64", "fixed64"].includes(type)) return "int64";
  if (type === "bool") return "boolean";
  if (type === "string" || type === "bytes") return type;

  const mapMatch = type.match(/^map<(.+),\s*(.+)>$/);
  if (mapMatch) {
    const key = protoTypeToTsp(mapMatch[1].trim(), localTypes, fileImports);
    const val = protoTypeToTsp(mapMatch[2].trim(), localTypes, fileImports);
    return `Protobuf.Map<${key}, ${val}>`;
  }

  const qualified = type.includes(".") ? type.split(".").pop() : type;
  if (localTypes.has(qualified)) return qualified;

  for (const imp of fileImports) {
    if (!imp.includes("/types/")) continue;
    const impFile = imp.match(/types\/(\w+)\.proto$/)?.[1];
    if (!impFile) continue;
    const externalTypes = typesByFile.get(impFile);
    if (externalTypes?.has(qualified)) return `Extern_${qualified}`;
  }

  return qualified;
}

function collectUsedExternalTypes(messages, enums, localTypes, fileImports) {
  const used = new Set();
  function visitType(type) {
    if (type === "google.protobuf.Timestamp") return;
    const mapMatch = type.match(/^map<(.+),\s*(.+)>$/);
    if (mapMatch) {
      visitType(mapMatch[1].trim());
      visitType(mapMatch[2].trim());
      return;
    }
    const qualified = type.includes(".") ? type.split(".").pop() : type;
    if (localTypes.has(qualified)) return;
    for (const imp of fileImports) {
      if (!imp.includes("/types/")) continue;
      const impFile = imp.match(/types\/(\w+)\.proto$/)?.[1];
      if (!impFile) continue;
      const externalTypes = typesByFile.get(impFile);
      if (externalTypes?.has(qualified)) used.add(`${impFile}:${qualified}`);
    }
  }
  for (const msg of messages) {
    for (const f of [...msg.fields, ...msg.oneofBlocks.flatMap((o) => o.fields)]) {
      visitType(f.type);
    }
  }
  return used;
}

function buildExternAliases(usedExternal) {
  const aliases = [];
  for (const key of usedExternal) {
    const [impFile, typeName] = key.split(":");
    aliases.push(
      `alias Extern_${typeName} = Extern<"aelion/cloud/v2/types/${impFile}.proto", "aelion.cloud.v2.${typeName}">;`,
    );
  }
  return aliases;
}

const RESERVED_PROPERTY_NAMES = new Set([
  "model",
  "error",
  "type",
  "namespace",
  "interface",
  "op",
  "using",
  "import",
  "enum",
  "union",
  "scalar",
  "void",
  "package",
  "message",
  "service",
]);

function formatPropertyName(name) {
  return RESERVED_PROPERTY_NAMES.has(name) ? `"${name}"` : name;
}

function formatEnumMember(enumName, memberName, value) {
  const annotations = ENUM_ANNOTATIONS[enumName]?.[memberName];
  const lines = [];
  if (annotations?.rest) lines.push(`  @Aelion.rest("${annotations.rest}")`);
  if (annotations?.db && annotations.db !== "none") lines.push(`  @Aelion.db("${annotations.db}")`);
  lines.push(`  ${memberName}: ${value},`);
  return lines.join("\n");
}

function emitEnum(enumDef) {
  const members = [];
  const memberRe = /(\w+)\s*=\s*(-?\d+)/g;
  let mm;
  while ((mm = memberRe.exec(enumDef.body)) !== null) {
    members.push(formatEnumMember(enumDef.name, mm[1], mm[2]));
  }
  const doc = enumDef.doc.length
    ? `/**\n${enumDef.doc.map((l) => ` * ${l}`).join("\n")}\n */\n`
    : "";
  return `${doc}enum ${enumDef.name} {\n${members.join("\n")}\n}`;
}

function emitMessage(msg, localTypes, fileImports) {
  const lines = [];
  if (msg.doc.length) {
    lines.push("/**");
    for (const l of msg.doc) lines.push(` * ${l}`);
    lines.push(" */");
  }

  const reserveArgs = [];
  for (const r of msg.reservations) {
    if (Array.isArray(r)) reserveArgs.push(`[${r[0]}, ${r[1]}]`);
    else if (typeof r === "string") reserveArgs.push(`"${r}"`);
    else reserveArgs.push(String(r));
  }
  if (reserveArgs.length) lines.push(`@reserve(${reserveArgs.join(", ")})`);

  const fieldLines = [];
  for (const f of msg.fields) {
    if (f.doc) fieldLines.push(`  /** ${f.doc} */`);
    const tspType = protoTypeToTsp(f.type, localTypes, fileImports);
    const optional = f.optional ? "?" : "";
    const repeated = f.repeated ? "[]" : "";
    fieldLines.push(`  @field(${f.index})`);
    fieldLines.push(`  ${formatPropertyName(f.name)}${optional}: ${tspType}${repeated};`);
  }

  for (const oneof of msg.oneofBlocks) {
    for (const f of oneof.fields) {
      if (f.doc) fieldLines.push(`  /** ${f.doc} */`);
      const tspType = protoTypeToTsp(f.type, localTypes, fileImports);
      fieldLines.push(`  @field(${f.index})`);
      fieldLines.push(`  @Aelion.oneof("${oneof.name}")`);
      fieldLines.push(`  ${formatPropertyName(f.name)}?: ${tspType};`);
    }
  }

  lines.push(`model ${msg.name} {`);
  lines.push(...fieldLines);
  lines.push("}");
  return lines.join("\n");
}

function toNamespaceName(fileName) {
  return fileName.replace(/_([a-z])/g, (_, c) => c.toUpperCase()).replace(/^./, (c) => c.toUpperCase());
}

function emitTypeFile(fileName) {
  const parsed = parseProtoFile(path.join(protoTypesDir, `${fileName}.proto`));
  const localTypes = new Set([
    ...parsed.enums.map((e) => e.name),
    ...parsed.messages.map((m) => m.name),
  ]);
  const externs = buildExternAliases(
    collectUsedExternalTypes(parsed.messages, parsed.enums, localTypes, parsed.imports),
  );
  const chunks = [
    `import "@typespec/protobuf";`,
    `import "../lib/aelion.tsp";`,
    ``,
    `using TypeSpec.Protobuf;`,
    `using Aelion;`,
    ``,
    `@package({ name: "aelion.cloud.v2" })`,
    `namespace ${toNamespaceName(fileName)} {`,
    ...(externs.length ? ["", ...externs, ""] : []),
    ...parsed.enums.map((e) => emitEnum(e)),
    ...parsed.messages.map((m) => emitMessage(m, localTypes, parsed.imports)),
    `}`,
  ];
  return `${chunks.join("\n")}\n`;
}

for (const fileName of TYPE_FILES) {
  const parsed = parseProtoFile(path.join(protoTypesDir, `${fileName}.proto`));
  typesByFile.set(
    fileName,
    new Set([...parsed.enums.map((e) => e.name), ...parsed.messages.map((m) => m.name)]),
  );
}

fs.mkdirSync(typesOutDir, { recursive: true });
for (const fileName of TYPE_FILES) {
  fs.writeFileSync(path.join(typesOutDir, `${fileName}.tsp`), emitTypeFile(fileName), "utf8");
  console.log(`Wrote types/${fileName}.tsp`);
}
