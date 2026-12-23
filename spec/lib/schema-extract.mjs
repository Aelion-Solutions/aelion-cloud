/**
 * Extract Postgres schema metadata from compiled TypeSpec DB models.
 */

import { compile, NodeHost, navigateProgram } from "@typespec/compiler";

/**
 * @param {import("@typespec/compiler").Decorator[]} decorators
 * @param {string} shortName
 * @returns {import("@typespec/compiler").Decorator | undefined}
 */
function findDecorator(decorators, shortName) {
  if (!decorators?.length) {
    return undefined;
  }
  return decorators.find((dec) => {
    const name = dec.decorator?.name ?? "";
    return name === shortName || name === `$${shortName}` || name.endsWith(`.${shortName}`);
  });
}

/**
 * @param {import("@typespec/compiler").Value} arg
 * @returns {string | undefined}
 */
function extractArgValue(arg) {
  if (!arg) {
    return undefined;
  }
  if (typeof arg.value === "string") {
    return arg.value;
  }
  if (arg.value && typeof arg.value === "object" && "value" in arg.value) {
    const inner = arg.value.value;
    if (typeof inner === "string") {
      return inner;
    }
  }
  if (arg.jsValue && typeof arg.jsValue === "object" && "value" in arg.jsValue) {
    const inner = arg.jsValue.value;
    if (typeof inner === "string") {
      return inner;
    }
  }
  if (arg.node?.kind === 32 && typeof arg.node.value === "string") {
    return arg.node.value;
  }
  if (arg.node?.text) {
    return arg.node.text.replace(/^["']|["']$/g, "");
  }
  return undefined;
}

/**
 * @param {import("@typespec/compiler").Decorator[]} decorators
 * @param {string} shortName
 * @returns {string | undefined}
 */
export function getDecoratorString(decorators, shortName) {
  const dec = findDecorator(decorators, shortName);
  if (!dec?.args?.length) {
    return undefined;
  }
  return extractArgValue(dec.args[0]);
}

/**
 * @param {import("@typespec/compiler").Decorator[]} decorators
 * @param {string} shortName
 * @returns {string[]}
 */
export function getDecoratorStringArgs(decorators, shortName) {
  const dec = findDecorator(decorators, shortName);
  if (!dec?.args?.length) {
    return [];
  }
  return dec.args.map((arg) => extractArgValue(arg) ?? "");
}

/**
 * @param {import("@typespec/compiler").Decorator[]} decorators
 * @param {string} shortName
 */
export function hasDecorator(decorators, shortName) {
  return findDecorator(decorators, shortName) !== undefined;
}

/**
 * @param {import("@typespec/compiler").Program} program
 * @param {string} mainFile
 */
export async function extractSchema(mainFile) {
  const program = await compile(NodeHost, mainFile, { noEmit: true }, undefined);

  const errors = program.diagnostics.filter((diag) => diag.severity === "error");
  if (errors.length > 0) {
    for (const diag of errors) {
      console.error(diag.message);
    }
    throw new Error(`TypeSpec compile failed with ${errors.length} error(s)`);
  }

  /** @type {Array<{ pgName: string, values: string[], comment?: string }>} */
  const enums = [];
  /** @type {Map<string, { pgName: string, values: string[], comment?: string }>} */
  const enumByPgName = new Map();

  /** @type {Array<import("./sql-render.mjs").TableDef>} */
  const tables = [];

  navigateProgram(program, {
    enum(type) {
      const pgName = getDecoratorString(type.decorators, "pgEnum");
      if (!pgName) {
        return;
      }
      const values = [];
      for (const member of type.members.values()) {
        const value = getDecoratorString(member.decorators, "pgValue");
        if (value) {
          values.push(value);
        }
      }
      const entry = { pgName, values };
      enums.push(entry);
      enumByPgName.set(pgName, entry);
    },
    model(type) {
      const tableName = getDecoratorString(type.decorators, "table");
      if (!tableName) {
        return;
      }

      /** @type {import("./sql-render.mjs").ColumnDef[]} */
      const columns = [];
      for (const [propName, prop] of type.properties) {
        const columnName = getDecoratorString(prop.decorators, "column") ?? propName;
        const pgType = getDecoratorString(prop.decorators, "pgType");
        const defaultExpr = getDecoratorString(prop.decorators, "default");
        const fkArgs = getDecoratorStringArgs(prop.decorators, "fk");

        columns.push({
          name: columnName,
          pgType: pgType ?? inferPgType(prop),
          notNull:
            hasDecorator(prop.decorators, "notNull") ||
            (!prop.optional && prop.type.kind !== "Union"),
          primaryKey: hasDecorator(prop.decorators, "pk"),
          unique: hasDecorator(prop.decorators, "unique"),
          identity: hasDecorator(prop.decorators, "identity"),
          updatedAt: hasDecorator(prop.decorators, "updatedAt"),
          defaultExpr,
          foreignKey:
            fkArgs.length >= 3
              ? { table: fkArgs[0], column: fkArgs[1], onDelete: fkArgs[2] }
              : undefined,
        });
      }

      const allIndexes = [];
      for (const dec of type.decorators ?? []) {
        const decName = dec.decorator?.name ?? "";
        if (decName.endsWith(".index") || decName === "$index") {
          const decArgs = dec.args.map((arg) => extractArgValue(arg) ?? "");
          if (decArgs.length >= 2) {
            allIndexes.push({ name: decArgs[0], columns: decArgs.slice(1) });
          }
        }
        if (decName.endsWith(".partialIndex") || decName === "$partialIndex") {
          const decArgs = dec.args.map((arg) => extractArgValue(arg) ?? "");
          if (decArgs.length >= 3) {
            allIndexes.push({
              name: decArgs[0],
              columns: decArgs[1].split(",").map((c) => c.trim()),
              where: decArgs[2],
            });
          }
        }
      }

      const tableUniques = [];
      for (const dec of type.decorators ?? []) {
        const decName = dec.decorator?.name ?? "";
        if (decName.endsWith(".tableUnique") || decName === "$tableUnique") {
          const decArgs = dec.args.map((arg) => extractArgValue(arg) ?? "");
          if (decArgs.length > 0) {
            tableUniques.push(decArgs);
          }
        }
      }

      tables.push({
        name: tableName,
        section: getDecoratorString(type.decorators, "section"),
        comment: getDecoratorString(type.decorators, "comment"),
        columns,
        indexes: allIndexes,
        tableUniques,
        sqlAfter: getDecoratorString(type.decorators, "sqlAfter"),
        hasUpdatedAtTrigger: columns.some((c) => c.updatedAt),
      });
    },
  });

  return { enums, tables };
}

/**
 * @param {import("@typespec/compiler").ModelProperty} prop
 */
function inferPgType(prop) {
  const explicit = getDecoratorString(prop.decorators, "pgType");
  if (explicit) {
    return explicit;
  }
  const type = prop.type;
  if (type.kind === "Scalar") {
    switch (type.name) {
      case "string":
        return "text";
      case "boolean":
        return "boolean";
      case "int32":
      case "integer":
        return "integer";
      case "int64":
        return "bigint";
      case "float32":
      case "float64":
        return "double precision";
      default:
        return "text";
    }
  }
  if (type.kind === "Enum") {
    const pgEnum = getDecoratorString(type.decorators, "pgEnum");
    if (pgEnum) {
      return pgEnum;
    }
  }
  return "text";
}
