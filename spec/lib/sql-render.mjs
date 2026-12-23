/**
 * Render extracted schema metadata as a goose migration SQL file.
 */

/**
 * @typedef {Object} ForeignKeyDef
 * @property {string} table
 * @property {string} column
 * @property {string} onDelete
 */

/**
 * @typedef {Object} ColumnDef
 * @property {string} name
 * @property {string} pgType
 * @property {boolean} notNull
 * @property {boolean} primaryKey
 * @property {boolean} unique
 * @property {boolean} identity
 * @property {boolean} updatedAt
 * @property {string} [defaultExpr]
 * @property {ForeignKeyDef} [foreignKey]
 */

/**
 * @typedef {Object} IndexDef
 * @property {string} name
 * @property {string[]} columns
 * @property {string} [where]
 */

/**
 * @typedef {Object} TableDef
 * @property {string} name
 * @property {string} [section]
 * @property {string} [comment]
 * @property {ColumnDef[]} columns
 * @property {IndexDef[]} indexes
 * @property {string[][]} tableUniques
 * @property {string} [sqlAfter]
 * @property {boolean} hasUpdatedAtTrigger
 */

const HEADER = `-- +goose Up
-- Aelion Cloud - fresh Go-backend schema (pre-release reset; no data migration).
-- Generated from spec/models/*.tsp - do not edit by hand.
-- Regenerate: yarn codegen (or yarn spec:generate)
-- snake_case columns, native enums, jsonb instead of JSON-in-text, legacy fields dropped.
`;

const SET_UPDATED_AT = `-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd`;

/**
 * @param {{ enums: Array<{ pgName: string, values: string[], comment?: string }>, tables: TableDef[] }} schema
 */
export function renderMigration(schema) {
  const lines = [HEADER, "", SET_UPDATED_AT, ""];

  // Enums section
  lines.push("-- ==================== ENUMS (proto-aligned SCREAMING names) ====================", "");
  for (const enumDef of schema.enums) {
    if (enumDef.comment) {
      for (const commentLine of enumDef.comment.split("\n")) {
        lines.push(`-- ${commentLine}`);
      }
    }
    const values = enumDef.values.map((v) => `'${v}'`).join(",");
    lines.push(`CREATE TYPE ${enumDef.pgName} AS ENUM (${values});`);
  }
  lines.push("");

  let lastSection = "";
  for (const table of schema.tables) {
    if (table.section && table.section !== lastSection) {
      lines.push(`-- ==================== ${table.section} ====================`, "");
      lastSection = table.section;
    }
    if (table.comment) {
      for (const commentLine of table.comment.split("\n")) {
        lines.push(`-- ${commentLine}`);
      }
    }

    lines.push(`CREATE TABLE ${table.name} (`);
    const colLines = [];
    for (const col of table.columns) {
      let def = `  ${col.name.padEnd(20)} ${renderColumnType(col)}`;
      if (col.notNull && !col.primaryKey && !col.identity) {
        def += " NOT NULL";
      }
      if (col.defaultExpr !== undefined) {
        def += ` DEFAULT ${col.defaultExpr}`;
      }
      if (col.unique && !col.primaryKey) {
        def += " UNIQUE";
      }
      if (col.foreignKey) {
        const { table: refTable, column: refColumn, onDelete } = col.foreignKey;
        def += ` REFERENCES ${refTable}(${refColumn}) ON DELETE ${onDelete}`;
      }
      colLines.push(def);
    }
    for (const uniqueCols of table.tableUniques) {
      colLines.push(`  UNIQUE (${uniqueCols.join(", ")})`);
    }
    lines.push(colLines.join(",\n"));
    lines.push(");");

    for (const idx of table.indexes) {
      if (idx.where) {
        lines.push(
          `CREATE INDEX ${idx.name} ON ${table.name} (${idx.columns.join(", ")}) ${idx.where};`,
        );
      } else {
        lines.push(`CREATE INDEX ${idx.name} ON ${table.name} (${idx.columns.join(", ")});`);
      }
    }

    if (table.hasUpdatedAtTrigger) {
      lines.push(
        `CREATE TRIGGER trg_${table.name}_updated BEFORE UPDATE ON ${table.name} FOR EACH ROW EXECUTE FUNCTION set_updated_at();`,
      );
    }

    if (table.sqlAfter) {
      lines.push(table.sqlAfter);
    }

    lines.push("");
  }

  // Goose Down
  const tableNames = schema.tables.map((t) => t.name).reverse();
  const enumNames = schema.enums.map((e) => e.pgName).reverse();

  lines.push("-- +goose Down");
  lines.push(
    `DROP TABLE IF EXISTS ${tableNames.join(", ")} CASCADE;`,
  );
  lines.push(
    `DROP TYPE IF EXISTS ${enumNames.join(", ")} CASCADE;`,
  );
  lines.push("DROP FUNCTION IF EXISTS set_updated_at();");
  lines.push("");

  return lines.join("\n");
}

/**
 * @param {ColumnDef} col
 */
function renderColumnType(col) {
  if (col.identity) {
    return `${col.pgType} GENERATED ALWAYS AS IDENTITY PRIMARY KEY`;
  }
  if (col.primaryKey) {
    return `${col.pgType} PRIMARY KEY`;
  }
  return col.pgType;
}

/**
 * Normalize SQL for comparison (collapse whitespace, trim lines).
 * @param {string} sql
 */
export function normalizeSql(sql) {
  return sql
    .replace(/\r\n/g, "\n")
    .split("\n")
    .map((line) => line.trimEnd())
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim()
    .concat("\n");
}
