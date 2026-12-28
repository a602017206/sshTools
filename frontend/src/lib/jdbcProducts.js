// 产品类型保留在连接上，驱动安装与 SQL 方言分别映射。
export const jdbcProducts = [
  { value: 'percona', label: 'Percona Server for MySQL', port: '3306', category: 'relational', driver: 'mysql', badge: 'PS', color: '#cc5430' },
  { value: 'timescaledb', label: 'TimescaleDB', port: '5432', category: 'relational', driver: 'postgresql', database: 'postgres', badge: 'TS', color: '#296d8c', note: '选择已启用 TimescaleDB 扩展的数据库。' },
  { value: 'greenplum', label: 'Greenplum', port: '5432', category: 'analytics', driver: 'postgresql', database: 'postgres', badge: 'GP', color: '#238368', note: '请连接协调节点。' },
  { value: 'h2', label: 'H2', port: '9092', category: 'lightweight', badge: 'H2', color: '#2866aa' },
  { value: 'mariadb', label: 'MariaDB', port: '3306', category: 'relational', dialect: 'mysql', badge: 'Ma', color: '#206481' },
  { value: 'tidb', label: 'TiDB', port: '4000', category: 'domestic', driver: 'mysql', badge: 'Ti', color: '#b52b48' },
  { value: 'oceanbase', label: 'OceanBase', port: '2881', category: 'domestic', driver: 'mysql', note: '仅支持 MySQL 模式，用户名可包含租户名。', badge: 'OB', color: '#2269d6' },
  { value: 'cockroachdb', label: 'CockroachDB', port: '26257', category: 'relational', driver: 'postgresql', database: 'defaultdb', badge: 'Cr', color: '#5541b1' },
  { value: 'yugabytedb', label: 'YugabyteDB', port: '5433', category: 'relational', driver: 'postgresql', database: 'yugabyte', note: '使用 YSQL 接口。', badge: 'YB', color: '#bf481f' },
  { value: 'clickhouse', label: 'ClickHouse', port: '8123', category: 'analytics', database: 'default', note: '使用 HTTP 接口。', badge: 'CH', color: '#926309' },
  { value: 'doris', label: 'Apache Doris', port: '9030', category: 'analytics', driver: 'mysql', badge: 'Do', color: '#1765ad' },
  { value: 'starrocks', label: 'StarRocks', port: '9030', category: 'analytics', driver: 'mysql', badge: 'SR', color: '#197676' },
  { value: 'duckdb', label: 'DuckDB', port: '0', category: 'lightweight', badge: 'Du', color: '#665719' }
];

const byType = new Map(jdbcProducts.map(product => [product.value, product]));
const normalize = type => String(type || '').trim().toLowerCase();
export const jdbcProduct = type => byType.get(normalize(type));
export const jdbcDriverId = type => jdbcProduct(type)?.driver || normalize(type);
export const sqlDialect = type => jdbcProduct(type)?.dialect || jdbcDriverId(type);
export const isFileDatabase = type => ['sqlite', 'duckdb'].includes(normalize(type));
export const isAnalyticalDatabase = type => jdbcProduct(type)?.category === 'analytics';
export const databaseHasSchemas = type => !['mysql', 'sqlite', 'clickhouse'].includes(sqlDialect(type));
export const usesPostgresDatabaseSession = type =>
  ['postgresql', 'opengauss', 'kingbase', 'timescaledb', 'greenplum'].includes(normalize(type));
export const usesSchemaQuerySession = (type, schema) =>
  !!schema && (usesPostgresDatabaseSession(type) || normalize(type) === 'h2');
export const usesEditorQuerySession = (type, database, schema) =>
  usesSchemaQuerySession(type, schema) || (!!database?.trim() &&
    (usesPostgresDatabaseSession(type) || ['mysql', 'mariadb', 'percona', 'tidb', 'oceanbase'].includes(normalize(type))));

export function initialSchemaName(type) {
  if (normalize(type) === 'h2') return 'PUBLIC';
  if (normalize(type) === 'duckdb') return 'main';
  return jdbcDriverId(type) === 'postgresql' && jdbcProduct(type) ? 'public' : '';
}

export function initialDatabaseName(type, name) {
  if (normalize(type) === 'h2') return String(name || '').split(/[/\\:]/).pop().replace(/\.mv\.db$/, '').toUpperCase();
  if (isFileDatabase(type)) return 'main';
  return name || jdbcProduct(type)?.database || (normalize(type) === 'postgresql' ? 'postgres' : '');
}
