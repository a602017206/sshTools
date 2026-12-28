import { isAnalyticalDatabase, sqlDialect } from './jdbcProducts.js';
import { buildQualifiedTableName, quoteTextLiteral } from './tableQueryBuilder.js';

function dialect(type) {
  return ['kingbase', 'opengauss'].includes(type) ? 'postgresql' : sqlDialect(type);
}

function quote(id, type) {
  const mark = dialect(type) === 'mysql' ? '`' : '"';
  return mark + String(id).replaceAll(mark, mark + mark) + mark;
}

export function indexListSQL({ databaseType, databaseName, schemaName, tableName }) {
  if (isAnalyticalDatabase(databaseType)) return '';
  const type = dialect(databaseType);
  const literal = text => quoteTextLiteral(text, type);
  const table = literal(tableName);
  switch (type) {
    case 'mysql':
      return `SELECT INDEX_NAME, NON_UNIQUE = 0, INDEX_NAME = 'PRIMARY', INDEX_TYPE,
        COALESCE(COLUMN_NAME, '(表达式)'), COLLATION, INDEX_NAME = 'PRIMARY'
        FROM information_schema.statistics
        WHERE TABLE_SCHEMA = ${databaseName ? literal(databaseName) : 'DATABASE()'} AND TABLE_NAME = ${table}
        ORDER BY INDEX_NAME, SEQ_IN_INDEX`;
    case 'postgresql': {
      // openGauss 6 不支持关联的 LATERAL 函数，按服务端最大键数生成序号。
      const positions = databaseType === 'opengauss'
        ? "JOIN generate_series(1, current_setting('max_index_keys')::int) k(pos) ON k.pos <= x.indnatts"
        : 'CROSS JOIN LATERAL generate_series(1, x.indnatts) k(pos)';
      return `SELECT i.relname, x.indisunique, x.indisprimary, a.amname,
        pg_get_indexdef(x.indexrelid, k.pos, true),
        CASE WHEN (x.indoption[k.pos - 1] & 1) = 1 THEN 'D' ELSE 'A' END, c.oid IS NOT NULL, n.nspname
        FROM pg_catalog.pg_index x JOIN pg_class t ON t.oid=x.indrelid
        JOIN pg_namespace n ON n.oid=t.relnamespace JOIN pg_class i ON i.oid=x.indexrelid
        JOIN pg_am a ON a.oid=i.relam
        LEFT JOIN pg_constraint c ON c.conindid=x.indexrelid AND c.conrelid=t.oid
        ${positions}
        WHERE t.relname=${table} AND n.nspname=${schemaName ? literal(schemaName) : 'current_schema()'}
        ORDER BY i.relname,k.pos`;
    }
    case 'sqlite':
      return `SELECT il.name, il."unique", il.origin='pk', 'BTREE', COALESCE(ix.name,'(表达式)'),
        CASE ix."desc" WHEN 1 THEN 'D' ELSE 'A' END, il.origin!='c'
        FROM pragma_index_list(${table},'main') il JOIN pragma_index_xinfo(il.name,'main') ix ON ix."key"=1
        ORDER BY il.name,ix.seqno`;
    case 'duckdb':
      return `SELECT index_name, is_unique, is_primary, 'ART', expressions, '', is_primary, schema_name
        FROM duckdb_indexes() WHERE database_name=current_database() AND schema_name=${literal(schemaName || 'main')}
        AND table_name=${table} ORDER BY index_name`;
    case 'oracle':
      return `SELECT i.index_name, CASE WHEN i.uniqueness='UNIQUE' THEN 1 ELSE 0 END,
        CASE WHEN k.constraint_type='P' THEN 1 ELSE 0 END, i.index_type, c.column_name, c.descend,
        CASE WHEN k.constraint_name IS NULL THEN 0 ELSE 1 END, i.owner
        FROM all_indexes i JOIN all_ind_columns c ON c.index_owner=i.owner AND c.index_name=i.index_name
        LEFT JOIN all_constraints k ON k.index_owner=i.owner AND k.index_name=i.index_name
        WHERE i.table_owner=${schemaName ? literal(schemaName) : 'USER'} AND i.table_name=${table}
        ORDER BY i.index_name,c.column_position`;
    default: return '';
  }
}

const yes = value => ['1', 'true', 't', 'yes'].includes(String(value).toLowerCase());

export function parseIndexes(rows = []) {
  const indexes = new Map();
  for (const [name, unique, primary, method, column, direction, protectedIndex, owner] of rows) {
    if (!name) continue;
    if (!indexes.has(name)) indexes.set(name, {
      name, unique: yes(unique), primary: yes(primary), method, owner,
      locked: yes(primary) || yes(protectedIndex), columns: []
    });
    const order = ['D', 'DESC'].includes(direction) ? ' DESC' : '';
    indexes.get(name).columns.push(column + order);
  }
  return [...indexes.values()].sort((a, b) => Number(b.primary) - Number(a.primary) || a.name.localeCompare(b.name));
}

export function indexStatement(scope, index, dropping = false) {
  const { databaseType, schemaName } = scope;
  if (!indexListSQL(scope) || !index.name.trim() || !scope.tableName) return '';
  const type = dialect(databaseType);
  const name = quote(index.name, type);
  const table = buildQualifiedTableName(scope);
  if (dropping) {
    if (index.locked || index.primary) return '';
    if (type === 'mysql') return 'DROP INDEX ' + name + ' ON ' + table + ';';
    const owner = index.owner || schemaName || (['sqlite','duckdb'].includes(type) ? 'main' : '');
    return 'DROP INDEX ' + (owner ? quote(owner, type) + '.' : '') + name + ';';
  }
  const names = index.columns.map(col => col.name);
  if (!names.length || names.some(col => !col) || new Set(names).size !== names.length) return '';
  const columns = index.columns.map(col => quote(col.name, type) + (col.desc && type !== 'duckdb' ? ' DESC' : ''));
  const on = type === 'sqlite' ? quote(scope.tableName, type) : table;
  const prefix = type === 'sqlite' ? '"main".' : type === 'oracle' && schemaName ? quote(schemaName, type) + '.' : '';
  return 'CREATE ' + (index.unique ? 'UNIQUE ' : '') + 'INDEX ' + prefix + name + ' ON ' + on + ' (' + columns.join(', ') + ');';
}
