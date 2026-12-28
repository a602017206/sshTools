/** SQL 草稿库仅生成预览和显式保存的文本，不持有连接、不执行 SQL。 */
import { sqlDialect } from './jdbcProducts.js';

const mysql = [
  ['连接信息', 'SELECT DATABASE(), CURRENT_USER(), VERSION(), CONNECTION_ID();'],
  ['活动连接', 'SHOW FULL PROCESSLIST;'],
  ['库表容量', 'SELECT table_name, table_rows, data_length, index_length\nFROM information_schema.tables\nWHERE table_schema = DATABASE()\nORDER BY data_length + index_length DESC;'],
  ['字符集与排序规则', "SHOW VARIABLES LIKE 'character_set%';\nSHOW VARIABLES LIKE 'collation%';"],
  ['事务状态', 'SELECT * FROM information_schema.innodb_trx ORDER BY trx_started;']
];
const pg = [
  ['连接信息', 'SELECT current_database(), current_schema(), current_user, version();'],
  ['活动连接', 'SELECT pid, usename, state, query_start, query\nFROM pg_stat_activity WHERE datname = current_database()\nORDER BY query_start DESC LIMIT 100;'],
  ['库表容量', 'SELECT schemaname, relname, pg_size_pretty(pg_total_relation_size(relid)) AS total_size\nFROM pg_stat_user_tables ORDER BY pg_total_relation_size(relid) DESC LIMIT 100;'],
  ['等待中的锁', 'SELECT pid, locktype, mode, relation FROM pg_locks WHERE NOT granted;']
];
const templates = {
  mysql, postgresql: pg, kingbase: pg, opengauss: pg,
  sqlite: [['数据库文件', 'PRAGMA database_list;'], ['表与索引', "SELECT type, name, sql FROM sqlite_master ORDER BY type, name;"]],
  oracle: [['当前用户', 'SELECT USER FROM dual;'], ['用户表', 'SELECT table_name, num_rows FROM user_tables ORDER BY table_name;']],
  dm: [['用户表', 'SELECT table_name FROM user_tables ORDER BY table_name;']],
  sqlserver: [['连接信息', 'SELECT DB_NAME(), SUSER_SNAME(), @@VERSION;'], ['表清单', 'SELECT name, create_date FROM sys.tables ORDER BY name;']],
  h2: [['当前库与模式', 'SELECT CURRENT_CATALOG, CURRENT_SCHEMA;'], ['表清单', 'SHOW TABLES;']],
  duckdb: [['数据库文件', 'PRAGMA database_list;'], ['表清单', 'SHOW TABLES;']],
  clickhouse: [['集群版本', 'SELECT currentDatabase(), version();'], ['当前查询', 'SELECT * FROM system.processes;']]
};

/** table 由工作区按方言引用，browse 为已有分页查询，禁止将未引用的输入拼入模板。 */
export function sqlTemplates(type, table, browse) {
  const dialect = sqlDialect(type);
  const items = [...(templates[dialect] || [])];
  if (type === 'timescaledb') items.unshift(['超表概览', 'SELECT * FROM timescaledb_information.hypertables;']);
  if (type === 'greenplum') items.unshift(['节点状态', 'SELECT content, role, status, hostname, port FROM gp_segment_configuration ORDER BY content;']);
  if (table) {
    items.unshift(['统计行数', 'SELECT COUNT(*) AS row_count FROM ' + table + ';']);
    if (browse) items.unshift(['浏览当前表', browse]);
    if (dialect === 'mysql') items.push(['查看表结构', 'SHOW CREATE TABLE ' + table + ';'], ['查看索引', 'SHOW INDEX FROM ' + table + ';']);
  }
  return items.map(([title, sql]) => ({ title, sql }));
}

/** 收藏按连接与库、模式隔离。仅用户主动保存的 SQL 在本机保留，禁止自动归档执行记录。 */
export function libraryKey(asset, type, database, schema) {
  return 'ssh-tools-sql-v1:' + JSON.stringify([asset, type, database || '', schema || '']);
}

export function readLibrary(key, storage = localStorage) {
  const data = JSON.parse(storage.getItem(key) || '[]');
  if (!Array.isArray(data) || data.some(item => typeof item?.title !== 'string' || typeof item?.sql !== 'string')) {
    throw new Error('本地查询库格式错误');
  }
  return data;
}

/** 按名称新增；发现重复标题或容量超限时保留原始草稿。 */
export function saveQuery(key, title, sql, storage = localStorage) {
  title = title.trim();
  if (!title || !sql.trim()) throw new Error('请填写名称并输入 SQL');
  if (title.length > 80 || sql.length > 100000) throw new Error('名称最多 80 字，SQL 最多 10 万字');
  const items = readLibrary(key, storage);
  if (items.some(item => item.title === title)) throw new Error('已有同名查询，请更换名称');
  if (items.length >= 100) throw new Error('当前库最多收藏 100 条，请先清理');
  const next = [{ title, sql }, ...items];
  storage.setItem(key, JSON.stringify(next));
  return next;
}

/** 仅在用户确认后更新，核对旧版本以免覆盖另一窗口的保存。 */
export function updateQuery(key, item, sql, storage = localStorage) {
  if (!sql.trim() || sql.length > 100000) throw new Error('请输入 1 至 10 万字的 SQL');
  const items = readLibrary(key, storage);
  const index = items.findIndex(row => row.title === item.title && row.sql === item.sql);
  if (index < 0) throw new Error('收藏已被修改或删除，请重新打开查询库');
  items[index] = { title: item.title, sql };
  storage.setItem(key, JSON.stringify(items));
  return items;
}

export function removeQuery(key, item, storage = localStorage) {
  const next = readLibrary(key, storage).filter(row => row.title !== item.title || row.sql !== item.sql);
  storage.setItem(key, JSON.stringify(next));
  return next;
}
