import { typeAcceptsLength } from './columnTypeOptions.js';
import { quoteTextLiteral, buildQualifiedTableName } from './tableQueryBuilder.js';

export function canSetLength(dialect, type) {
  if (dialect === 'sqlite') return false;
  if (['postgresql', 'kingbase', 'opengauss', 'duckdb'].includes(dialect) && /^(?:BIGINT|INT|SMALLINT|INTEGER)$/i.test(type)) return false;
  return typeAcceptsLength(type);
}

export function hydrateFields(columns, dialect) {
  return columns.map(col => {
    const type = String(col.type || 'VARCHAR').toUpperCase();
    const precision = /^(NUMERIC|NUMBER|DECIMAL)$/.test(type) && col.decimal_digits > 0;
    const length = col.column_size > 0 && col.column_size < 10000000 && canSetLength(dialect, type)
      ? String(col.column_size) + (precision ? ',' + col.decimal_digits : '') : '';
    let value = col.has_default ? String(col.default_value ?? '') : '';
    if (dialect === 'mysql' && col.has_default && /CHAR|TEXT|ENUM|SET/.test(type) && !/^'.*'$/s.test(value)) {
      value = quoteTextLiteral(value, dialect);
    }
    return { _originalName: col.name, name: col.name, type, length, nullable: !!col.nullable,
      primary: !!(col.is_primary_key || col.primary_key || col.isPrimaryKey), defaultValue: value, comment: col.description || '' };
  });
}

// MODIFY / CHANGE 会重写整列。仅在可完整表达原定义时允许用字段网格修改。
export function guardedMySQLFields(fields, ddl) {
  const lines = String(ddl || '').split('\n').map(line => line.trim());
  return fields.map(field => {
    const prefix = '`' + field.name.replaceAll('`', '``') + '` ';
    const line = lines.find(text => text.startsWith(prefix))?.slice(prefix.length);
    const guarded = !line || /\b(?:AUTO_INCREMENT|UNSIGNED|ZEROFILL|COLLATE|GENERATED|INVISIBLE|ENUM|SET|CHARACTER SET|ON UPDATE)\b|\b(?:DATETIME|TIMESTAMP|TIME|FLOAT|DOUBLE)\s*\(|\bDEFAULT\s*\(/i.test(line)
      || (!field.comment && /\bCOMMENT\s*'/i.test(line));
    return { ...field, guarded };
  });
}

export function primaryConstraintSQL(scope) {
  const isPg = ['postgresql','kingbase','opengauss'].includes(scope.databaseType);
  if (!isPg) return '';
  const table = buildQualifiedTableName(scope);
  return "SELECT conname FROM pg_catalog.pg_constraint WHERE contype='p' AND conrelid=" + quoteTextLiteral(table, scope.databaseType) + "::regclass";
}

export function validateDesign(name, fields, originals, dialect) {
  if (!name.trim()) return '请填写表名';
  if (name !== name.trim()) return '请去掉表名两端的空格';
  if (!fields.length) return '至少保留一个字段';
  const primary = originals.filter(f => f.primary);
  if (primary.some(key => !fields.some(f => f._originalName === key.name))) return '请先解除主键约束并保存，再移除字段';
  if (primary.length && ['postgresql', 'kingbase', 'opengauss'].includes(dialect) && !primary[0].constraintName &&
      fields.some(f => !!f.primary !== primary.some(key => key.name === f._originalName))) {
    return '未能读取原主键约束名，不能安全替换主键';
  }
  const identity = fields.filter(field => field.autoIncrement);
  if (identity.length && (identity.length > 1 || dialect !== 'mysql' || !identity[0].primary ||
      fields.find(field => field.primary) !== identity[0] || !/^(?:BIGINT|INT|SMALLINT|MEDIUMINT|TINYINT)$/i.test(identity[0].type) ||
      identity[0].defaultValue.trim())) return '自增列须是主键首列、整数类型且不带默认值';
  const names = new Set();
  for (const field of fields) {
    const key = field.name.trim().toLowerCase();
    if (!key) return '有未命名字段，请填写字段名或移除空行';
    if (names.has(key)) return '字段名重复 · ' + field.name;
    names.add(key);
    if (field.name !== field.name.trim()) return '请去掉字段名两端的空格';
    if (field.primary && field.nullable && !field._originalName) return field.name + ' 是主键，必须非空';
    if (field.length && !/^[1-9]\d*(?:,\d+)?$/.test(field.length)) return field.name + ' 长度或精度格式无效';
    const [precision, scale] = field.length.split(',').map(Number);
    if (scale !== undefined && (!/^(NUMBER|NUMERIC|DECIMAL)$/i.test(field.type) || scale > precision)) return field.name + ' 小数位数无效';
    const original = originals.find(col => col.name === field._originalName);
    if (field.defaultValue !== original?.defaultValue && /;|--|\/\*/.test(field.defaultValue)) return '默认值只能填写单个 SQL 表达式';
    if (dialect === 'mysql' && ['VARCHAR','CHAR','VARBINARY'].includes(field.type) && !field.length && (!original || original.type !== field.type || original.length)) return field.name + ' 需要指定长度';
    if (originals.some(col => col.name === field.name && col !== original)) return '字段名与已有字段冲突，请分次保存重命名操作';
  }
  return '';
}

export function columnComments(scope, fields) {
  if (!['postgresql', 'kingbase', 'opengauss', 'oracle'].includes(scope.databaseType)) return [];
  const table = buildQualifiedTableName(scope);
  return fields.filter(f => f.comment?.trim()).map(f =>
    'COMMENT ON COLUMN ' + table + '."' + f.name.replaceAll('"', '""') + '" IS ' + quoteTextLiteral(f.comment, scope.databaseType) + ';');
}
