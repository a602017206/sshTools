import { buildInsertSQL, quoteIdentifier } from './tableDataMutations.js';
import { sqlDialect } from './jdbcProducts.js';
import { maxRows, selectColumns } from './tableTransfer.js';

export const scriptDialects = { mysql: 'MySQL', postgresql: 'PostgreSQL', sqlite: 'SQLite', duckdb: 'DuckDB' };

export function preferredScriptDialect(source) {
  const dialect = sqlDialect(source);
  return Object.hasOwn(scriptDialects, dialect) ? dialect : 'postgresql';
}

// 库或 Schema 与表名分开引用。查询结果不隐式沿用原表作为插入目标。
export function createInsertScript(data, indices, target) {
  const { dialect, namespace, table } = target;
  if (!Object.hasOwn(scriptDialects, dialect)) throw new Error('请选择目标方言');
  if (!table.trim()) throw new Error('请填写脚本目标表名');
  const result = selectColumns(data, [...indices].sort((a, b) => a - b));
  if (!result.rows.length) throw new Error('没有可导出的记录');
  if (result.columns.some(name => !name.trim()) || [namespace, table, ...result.columns].some(name => /[\0\r\n]/.test(name))) {
    throw new Error('请检查库、表和字段名，名称不能为空或包含控制字符');
  }
  const tableSQL = [namespace, table].filter(Boolean).map(name => quoteIdentifier(name, dialect)).join('.');
  const base = { databaseType: dialect, table: tableSQL, columns: result.columns };
  const encoder = new TextEncoder();
  const statements = [];
  let size = 0;
  for (const row of result.rows) {
    if (row.some(value => value?.includes('\0'))) throw new Error('脚本不支持包含 NUL 字符的数据');
    const sql = buildInsertSQL({ ...base, row });
    size += encoder.encode(sql).length + 1;
    if (size > 8 * 1024 * 1024) throw new Error('脚本超过 8 MiB，请减少字段或记录');
    statements.push(sql);
  }
  return statements.join('\n') + '\n';
}

export function previewInsert(data, indices, target) {
  if (!indices.length) return { error: '请至少选择一列' };
  if (data.rows.length > maxRows) return { error: '一次最多传输 5,000 行' };
  try {
    const sql = createInsertScript({ ...data, rows: data.rows.slice(0, 1) }, indices, target);
    return { sql: sql.length > 3000 ? sql.slice(0, 3000) + '…' : sql };
  } catch (error) {
    return { error: error.message };
  }
}
