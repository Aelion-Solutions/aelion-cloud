/**
 * Aelion mapping-layer annotations for generated mappers and SQL schema (Phase 4+).
 * Proto/OpenAPI emitters ignore DB-specific decorators.
 */
import "./aelion-decorators.js";

using TypeSpec.Reflection;

namespace Aelion;

extern dec rest(target: unknown, value: string);
extern dec db(target: unknown, value: string);

/**
 * Marks message fields that the protobuf emitter emits as siblings but must be
 * wrapped in a proto `oneof` block post-emit (emitter lacks inline oneof).
 */
extern dec oneof(target: unknown, name: string);

// ---- Postgres schema (spec/models) ----

/** Marks a model as a Postgres table. */
extern dec table(target: Model, name: string);

/** Section header comment emitted before the table. */
extern dec section(target: Model, title: string);

/** Inline SQL comment before the table definition. */
extern dec comment(target: Model, text: string);

/** Postgres column name override (defaults to property name). */
extern dec column(target: ModelProperty, name?: string);

/** Explicit Postgres column type (e.g. text, timestamptz, jsonb, server_status). */
extern dec pgType(target: ModelProperty, type: string);

/** Primary key column. */
extern dec pk(target: ModelProperty);

/** Foreign key: referenced table, column, ON DELETE action. */
extern dec fk(target: ModelProperty, refTable: string, refColumn: string, onDelete: string);

/** Column-level UNIQUE constraint. */
extern dec unique(target: ModelProperty);

/** NOT NULL constraint (also implied for required scalar properties). */
extern dec notNull(target: ModelProperty);

/** Column DEFAULT expression (raw SQL, e.g. now(), '[]', false). */
extern dec default(target: ModelProperty, expression: string);

/** GENERATED ALWAYS AS IDENTITY primary key. */
extern dec identity(target: ModelProperty);

/** Enables set_updated_at trigger on this table for the column. */
extern dec updatedAt(target: ModelProperty);

/** Table-level index: name followed by column names. */
extern dec index(target: Model, name: string, ...columns: string[]);

/** Partial index: name, column list (comma-separated), WHERE clause. */
extern dec partialIndex(target: Model, name: string, columns: string, whereClause: string);

/** Table-level UNIQUE constraint on one or more columns. */
extern dec tableUnique(target: Model, ...columns: string[]);

/** Raw SQL emitted after the table (indexes, constraints not expressible inline). */
extern dec sqlAfter(target: Model, sql: string);

/** Marks a TypeSpec enum as a Postgres enum type. */
extern dec pgEnum(target: Enum, name: string);

/** Postgres enum member wire value. */
extern dec pgValue(target: EnumMember, value: string);
