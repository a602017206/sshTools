import { isNativeDatabaseType } from './nativeDatabaseTypes.js';

const workspaceByType = {
  redis: {
    title: 'Redis 键空间',
    resourceLabel: '逻辑库',
    childLabel: '键',
    description: '选择逻辑库后浏览键；支持 string/hash/list/set/zset 预览与编辑。',
    dbSelector: 'dropdown',
    canExpand: false,
    canDescribe: true,
    canWrite: true,
    canDelete: true
  },
  mongodb: {
    title: 'MongoDB 数据库',
    resourceLabel: '数据库',
    childLabel: '集合',
    description: '按数据库和集合筛选、排序和维护文档。',
    canExpand: true, canQuery: true, canWrite: true, canDelete: true
  },
  elasticsearch: {
    title: 'Elasticsearch 索引',
    resourceLabel: '索引',
    childLabel: '',
    description: '检索文档、管理索引和模板，支持 DSL 及模板模拟。',
    canExpand: false,
    canDescribe: true,
    canQuery: true,
    canWrite: true,
    canDelete: true,
    canSearchResources: true,
    canResizeInspector: true,
    showSessionOverview: true
  },
  memcached: {
    title: 'Memcached 缓存',
    resourceLabel: '统计项',
    childLabel: '',
    description: '查看统计，按完整键名读取、新增、修改和删除文本缓存。',
    canQuery: true, canWrite: true, canDelete: true,
    canExpand: false
  },
  cassandra: {
    title: 'Cassandra 键空间',
    resourceLabel: '键空间',
    childLabel: '表',
    description: '展开键空间可浏览其中的表；当前为只读浏览。',
    canExpand: true
  },
  couchbase: {
    title: 'Couchbase Bucket',
    resourceLabel: 'Bucket',
    childLabel: '集合',
    description: '展开 Bucket 可浏览 Scope 与集合；当前为只读浏览。',
    canExpand: true
  },
  influxdb: {
    title: 'InfluxDB Bucket',
    resourceLabel: 'Bucket',
    childLabel: '',
    description: '当前可浏览 Bucket；数据查询与编辑尚未提供。',
    canExpand: false
  },
  neo4j: {
    title: 'Neo4j 数据库',
    resourceLabel: '数据库',
    childLabel: '',
    description: '当前可浏览数据库；图查询与编辑尚未提供。',
    canExpand: false
  },
  kafka: {
    title: 'Kafka',
    resourceLabel: 'Topic',
    childLabel: '',
    description: '监控集群与消费积压，按分区和位点调试消息。',
    canExpand: false,
    canDescribe: true,
    canQuery: true,
    canWrite: true,
    canSearchResources: true
  },
  rocketmq: {
    title: 'RocketMQ Topic',
    resourceLabel: 'Topic',
    childLabel: '',
    description: '按 Broker 和队列调试消息，支持本地模拟与真实收发。',
    canExpand: false,
    canDescribe: true,
    canQuery: true,
    canWrite: true,
    canSearchResources: true
  },
  rabbitmq: {
    title: 'RabbitMQ 队列',
    resourceLabel: 'Queue',
    childLabel: '',
    description: '支持本地模拟、消息投递与重新入队取样。',
    canExpand: false,
    canDescribe: true,
    canQuery: true,
    canWrite: true,
    canSearchResources: true
  }
};

const fallbackWorkspace = {
  title: '原生数据库资源',
  resourceLabel: '资源',
  childLabel: '',
  description: '当前为只读资源浏览。',
  canExpand: false,
  canDescribe: false
};

export function nativeDatabaseWorkspace(databaseType) {
  const type = String(databaseType || '').toLowerCase();
  if (type === 'opensearch') return { ...workspaceByType.elasticsearch, title: 'OpenSearch 索引' };
  if (type === 'keydb' || type === 'valkey') return { ...workspaceByType.redis, title: (type === 'keydb' ? 'KeyDB' : 'Valkey') + ' 键空间' };
  return workspaceByType[type] || fallbackWorkspace;
}

/** @returns {'mongodb'|'memcached'|'redis'|'elasticsearch'|'kafka'|'generic'} */
export function resolveNativeWorkspaceKind(databaseType) {
  const type = String(databaseType || '').toLowerCase();
  if (type === 'mongodb') return 'mongodb';
  if (['redis', 'keydb', 'valkey'].includes(type)) return 'redis';
  if (type === 'memcached') return 'memcached';
  if (type === 'elasticsearch' || type === 'opensearch') return 'elasticsearch';
  if (type === 'kafka' || type === 'rocketmq' || type === 'rabbitmq') return 'kafka';
  return 'generic';
}

/** 会话标签文案：原生类型用工作区标题，避免一律写成「数据库」。 */
export function databaseSessionTabLabel(asset) {
  const name = String(asset?.name || '').trim() || '连接';
  const dbType = String(asset?.metadata?.db_type || asset?.dbType || asset?.db_type || '').toLowerCase();
  if (isNativeDatabaseType(dbType)) {
    return `${name} · ${nativeDatabaseWorkspace(dbType).title}`;
  }
  return `${name} · 数据库`;
}
