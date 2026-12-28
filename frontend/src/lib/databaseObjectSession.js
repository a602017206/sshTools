import { initialSchemaName, usesPostgresDatabaseSession } from './jdbcProducts.js';

// 对象列表只保留表名，不能把多个模式中的同名表合成一项。
// 此默认值会显示在对象栏，不用于库节点直接打开的 SQL 编辑器。
export function objectSchema(type, selected) {
  return selected || (usesPostgresDatabaseSession(type) ? 'public' : initialSchemaName(type));
}

// PostgreSQL 系列无法通过 SQL 限定跨库表名。按操作借用短连接，
// 不复用可能正在执行事务的 SQL 编辑器，也不在失败时回退到主库。
export async function withObjectSession(api, asset, sessionId, database, schema, run) {
  const type = (asset?.metadata?.db_type || asset?.dbType || '').toLowerCase();
  if (!usesPostgresDatabaseSession(type) || !database || asset?.metadata?.database === database) {
    return run(sessionId);
  }
  const id = await api.OpenDatabaseQuerySession(sessionId, database, schema);
  if (!id || id === sessionId) throw new Error('无法创建独立数据库会话');
  try {
    return await run(id);
  } finally {
    try {
      await api.CloseDatabase(id);
    } catch (error) {
      console.warn('关闭跨库操作会话失败', error);
    }
  }
}
