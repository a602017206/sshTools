import { quoteTextLiteral } from './tableQueryBuilder.js';
import { sqlDialect } from './jdbcProducts.js';

export function quoteIdentifier(value, databaseType) {
  const quote = ['mysql', 'clickhouse'].includes(sqlDialect(databaseType)) ? '`' : '"';
  return `${quote}${String(value).replaceAll(quote, `${quote}${quote}`)}${quote}`;
}

function valueSQL(value, databaseType) {
  if (value === null || value === undefined) return 'NULL';
  if (typeof value === 'number' || typeof value === 'bigint') return String(value);
  if (typeof value === 'boolean') return value ? 'TRUE' : 'FALSE';
  return quoteTextLiteral(value, databaseType);
}

function equalityPredicate(column, value, databaseType) {
  const identifier = quoteIdentifier(column, databaseType);
  if (value === null || value === undefined) {
    return `${identifier} IS NULL`;
  }
  return `${identifier} = ${valueSQL(value, databaseType)}`;
}

function primaryWhere({ databaseType, columns, row, primaryKeys }) {
  const predicates = primaryKeys.map(key => {
    const index = columns.findIndex(column => String(column).toLowerCase() === String(key).toLowerCase());
    const column = columns[index];
    return index < 0 ? '' : equalityPredicate(column, row[index], databaseType);
  }).filter(Boolean);
  // 只读到组合主键的一部分时，不能用残缺条件更新或删除整组记录。
  if (primaryKeys.length) return predicates.length === primaryKeys.length ? predicates.join(' AND ') : '';
  const dialect = sqlDialect(databaseType);
  if (dialect === 'mysql') {
    return columns.map((column, index) => `${quoteIdentifier(column, databaseType)} <=> ${valueSQL(row[index], databaseType)}`).join(' AND ');
  }
  if (dialect === 'oracle' || dialect === 'dm') {
    return columns.map((column, index) => equalityPredicate(column, row[index], databaseType)).join(' AND ');
  }
  const operator = 'IS NOT DISTINCT FROM';
  return columns.map((column, index) => `${quoteIdentifier(column, databaseType)} ${operator} ${valueSQL(row[index], databaseType)}`).join(' AND ');
}

export function buildInsertSQL({ databaseType, table, columns, row }) {
  return `INSERT INTO ${table} (${columns.map(column => quoteIdentifier(column, databaseType)).join(', ')}) VALUES (${row.map(value => valueSQL(value, databaseType)).join(', ')});`;
}

export function buildInsertStatements(baseInput, rows = []) {
  return rows.map(row => buildInsertSQL({ ...baseInput, row })).filter(Boolean);
}

export function buildUpdateSQL({ databaseType, table, columns, row, primaryKeys, changes }) {
  const where = primaryWhere({ databaseType, columns, row, primaryKeys });
  const assignments = Object.entries(changes).map(([column, value]) => `${quoteIdentifier(column, databaseType)} = ${valueSQL(value, databaseType)}`);
  return where && assignments.length ? `UPDATE ${table} SET ${assignments.join(', ')} WHERE ${where};` : '';
}

export function buildDeleteSQL({ databaseType, table, columns, row, primaryKeys }) {
  const where = primaryWhere({ databaseType, columns, row, primaryKeys });
  return where ? `DELETE FROM ${table} WHERE ${where};` : '';
}

export function buildDeleteStatements(baseInput, rows = []) {
  return rows.map(row => buildDeleteSQL({ ...baseInput, row })).filter(Boolean);
}

export function buildBatchUpdateStatements(baseInput, rows = [], column, value) {
  if (!column) return [];
  const changes = { [column]: value };
  return rows.map(row => buildUpdateSQL({ ...baseInput, row, changes })).filter(Boolean);
}
