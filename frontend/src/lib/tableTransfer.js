import { initialDatabaseName, initialSchemaName, sqlDialect, isAnalyticalDatabase } from './jdbcProducts.js';
import { buildQualifiedTableName, buildTableBrowseSQL } from './tableQueryBuilder.js';

export const maxRows = 5000;
export const productOf = asset => (asset?.metadata?.db_type || asset?.dbType || '').toLowerCase();
export const keyColumn = col => !!(col.is_primary_key || col.isPrimaryKey || col.primary_key);
export const binaryColumn = type => /^(?:.*BLOB|BYTEA|BINARY|VARBINARY|LONGVARBINARY)$/i.test(type);
export const canTransferTo = product => !isAnalyticalDatabase(product) &&
  ['mysql', 'postgresql', 'kingbase', 'opengauss', 'sqlite', 'duckdb'].includes(sqlDialect(product));

export function transferScope(asset, sessionId, database, schema, table) {
  const product = productOf(asset);
  const current = initialDatabaseName(product, asset?.metadata?.database);
  if (['postgresql', 'kingbase', 'opengauss'].includes(sqlDialect(product)) && database && current && current !== database) {
    throw new Error('请先直接连接 ' + database + ' 再传输，避免访问当前连接的同名表。');
  }
  return { sessionId, product, database: database || current, schema: schema || initialSchemaName(product), table };
}

export function transferName(scope) {
  return buildQualifiedTableName({ databaseType: scope.product, databaseName: scope.database, schemaName: scope.schema, tableName: scope.table });
}

export async function loadTransferTable(api, scope) {
  if (!scope.table) throw new Error('请先选择表');
  const sql = buildTableBrowseSQL({ fromSQL: transferName(scope), databaseType: scope.product, limit: maxRows + 1 });
  const data = JSON.parse(await api.ExecuteDatabaseQuery(scope.sessionId, sql));
  if (!data.columns?.length || !Array.isArray(data.rows)) throw new Error('未返回表数据');
  if (data.rows.length > maxRows) throw new Error(scope.table + ' 超过 5,000 行，未截断或写入。请使用查询结果分批导出，或选择较小的表。');
  return data;
}

function columnIndex(columns, name) {
  const exact = columns.indexOf(name);
  if (exact !== -1) return exact;
  const lower = name.toLowerCase();
  const matches = columns.filter(value => value.toLowerCase() === lower);
  return matches.length === 1 ? columns.indexOf(matches[0]) : -1;
}

export function autoMapping(source, target) {
  return target.map(({ name, type }) => binaryColumn(type) ? -1 : columnIndex(source, name));
}

export function mappingSourceMetadata(columns, fields) {
  const names = fields.map(field => field.name);
  const entries = [];
  for (const name of columns) {
    const field = fields[columnIndex(names, name)];
    if (field?.description) entries.push([name, field]);
  }
  return Object.fromEntries(entries);
}

export async function loadSourceMetadata(api, scope, columns) {
  try {
    const meta = await api.GetTableSchemaInSchema(scope.sessionId, scope.database, scope.schema, scope.table);
    return mappingSourceMetadata(columns, meta.columns || []);
  } catch {
    // 来源列说明仅辅助搜索，缺少元数据权限时仍允许同步。
    return {};
  }
}

export function selectColumns(data, indices) {
  if (data.rows.length > maxRows) throw new Error('一次最多传输 5,000 行，请缩小范围');
  if (indices.some(i => !Number.isInteger(i) || i < 0 || i >= data.columns.length)) throw new Error('字段映射已失效，请重新选择');
  const columns = indices.map(i => data.columns[i]);
  if (!columns.length) throw new Error('请至少选择一列');
  if (new Set(columns).size !== columns.length) throw new Error('列名重复，请在查询中指定不同的别名');
  return { columns, rows: data.rows.map(row => indices.map(i => row[i] == null ? null : String(row[i]))) };
}

export function compareRows(source, metadata, mapping, target, mode) {
  if (!['append','insert','update','merge'].includes(mode)) throw new Error('未知的写入方式');
  if (mapping.length !== metadata.length) throw new Error('目标字段已变更，请重新映射');
  const fields = metadata.filter((_, i) => mapping[i] >= 0);
  const indices = mapping.filter(i => i >= 0);
  if (!fields.length) throw new Error('请至少映射一个字段');
  if (new Set(indices).size !== indices.length) throw new Error('同一个来源字段只能映射一次');
  const keys = metadata.filter(keyColumn).map(col => col.name);
  const columns = fields.map(col => col.name);
  const keyIndices = keys.map(key => columns.indexOf(key));
  const append = mode === 'append';
  if (!append && (!keys.length || keyIndices.includes(-1))) throw new Error('比对需要完整映射目标表的主键');
  if (mode !== 'update') {
    const missing = metadata.find((col, i) => mapping[i] < 0 && !col.nullable && !col.has_default && !keyColumn(col));
    if (missing) throw new Error('请映射必填字段 ' + missing.name);
  }
  const idFor = row => {
    const values = keyIndices.map(i => row[i]);
    if (values.some(v => v == null)) throw new Error('主键中含有 NULL，无法比对');
    return JSON.stringify(values);
  };
  const destination = new Map();
  if (!append) {
    const targetIndices = columns.map(name => target.columns.indexOf(name));
    if (targetIndices.includes(-1)) throw new Error('目标表结构已变更，请返回重新加载');
    for (const row of selectColumns(target, targetIndices).rows) {
      const id = idFor(row);
      if (destination.has(id)) throw new Error('目标主键重复，无法唯一定位');
      destination.set(id, row);
    }
  }
  const seen = new Set();
  const counts = { insert: 0, update: 0, skip: 0 };
  const rows = selectColumns(source, indices).rows.map((values, index) => {
    const number = index + 1;
    const id = append ? null : idFor(values);
    if (!append && seen.has(id)) throw new Error('源数据第 ' + number + ' 行主键重复，请先处理重复记录');
    seen.add(id);
    const before = destination.get(id);
    let action = 'insert';
    let reason = '';
    if (before) {
      if (mode === 'insert') reason = '目标已存在';
      else if (values.every((v, i) => v === before[i])) reason = '内容相同';
      else action = 'update';
    } else if (mode === 'update') reason = '目标不存在';
    if (reason) action = 'skip';
    const invalid = fields.find((col, i) => !col.nullable && values[i] == null);
    if (!reason && invalid) throw new Error('源数据第 ' + number + ' 行的 ' + invalid.name + ' 不能为空');
    counts[action]++;
    return { number, action, reason, values, before, selected: action !== 'skip' };
  });
  return { columns, keys, rows, counts };
}

export function selectedChanges(scope, plan) {
  const rows = plan.rows.filter(row => row.selected && row.action !== 'skip')
    .map(({ number, values, before }) => ({ number, values, before }));
  if (!rows.length) throw new Error('请先选择要写入的行');
  const { database, table, schema, product } = scope;
  return { database, table, schema, product, columns: plan.columns, keys: plan.keys, rows };
}
