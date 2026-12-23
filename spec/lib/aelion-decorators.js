/** Metadata-only decorators for REST/DB mapping layers and SQL schema generation. */

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $rest(_ctx, _target, _value) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $db(_ctx, _target, _value) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $oneof(_ctx, _target, _name) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $table(_ctx, _target, _name) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $section(_ctx, _target, _title) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $comment(_ctx, _target, _text) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $column(_ctx, _target, _name) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $pgType(_ctx, _target, _type) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $pk(_ctx, _target) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $fk(_ctx, _target, _refTable, _refColumn, _onDelete) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $unique(_ctx, _target) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $notNull(_ctx, _target) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $default(_ctx, _target, _expression) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $identity(_ctx, _target) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $updatedAt(_ctx, _target) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $index(_ctx, _target, _name, ..._columns) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $partialIndex(_ctx, _target, _name, _columns, _whereClause) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $tableUnique(_ctx, _target, ..._columns) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $sqlAfter(_ctx, _target, _sql) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $pgEnum(_ctx, _target, _name) {}

/** @param {import("@typespec/compiler").DecoratorContext} _ctx */
/** @param {unknown} _target */
export function $pgValue(_ctx, _target, _value) {}

export const $decorators = {
  Aelion: {
    rest: $rest,
    db: $db,
    oneof: $oneof,
    table: $table,
    section: $section,
    comment: $comment,
    column: $column,
    pgType: $pgType,
    pk: $pk,
    fk: $fk,
    unique: $unique,
    notNull: $notNull,
    default: $default,
    identity: $identity,
    updatedAt: $updatedAt,
    index: $index,
    partialIndex: $partialIndex,
    tableUnique: $tableUnique,
    sqlAfter: $sqlAfter,
    pgEnum: $pgEnum,
    pgValue: $pgValue,
  },
};
