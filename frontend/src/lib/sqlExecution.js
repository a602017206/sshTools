// 关键字只用于结果文案。是否有结果集以驱动返回的列为准。
export function sqlVerb(sql) {
  const statement = sql.replace(/^(?:\s+|--[^\r\n]*|\/\*[\s\S]*?\*\/)+/, '');
  return statement.match(/^[a-z]+/i)?.[0].toUpperCase() || 'SQL';
}

export function sqlExecutionMessage(sql, result) {
  const verb = sqlVerb(sql);
  const success = `${verb} 执行成功`;
  if (result.columns?.length) return `${success} · 返回 ${result.rows?.length ?? 0} 行`;

  const count = result.affected;
  const ddl = ['CREATE', 'ALTER', 'DROP', 'TRUNCATE', 'RENAME', 'COMMENT'].includes(verb);
  if (!ddl && Number.isSafeInteger(count) && count >= 0) return `${success} · 影响 ${count} 行`;
  return success;
}
