import { parse, stringify, LosslessNumber } from 'lossless-json';

export const NATIVE_DB_OPERATIONS = {
  REDIS_SET: 'set',
  REDIS_SAVE: 'save',
  REDIS_CREATE_KEY: 'create_key',
  REDIS_DELETE: 'delete',
  REDIS_DELETE_KEYS: 'delete_keys',
  ES_INDEX: 'index_document',
  ES_UPDATE: 'update_document',
  ES_DELETE: 'delete_document',
  ES_CREATE_INDEX: 'create_index',
  ES_DELETE_INDEX: 'delete_index',
  ES_REFRESH_INDEX: 'refresh_index'
};

export function defaultElasticsearchQuery(size = 20, from = 0) {
  return JSON.stringify({ query: { match_all: {} }, from, size }, null, 2);
}

export function buildRedisSetPayload(value, ttlSeconds) {
  const payload = { type: 'string', value: String(value ?? '') };
  const ttl = Number(ttlSeconds);
  if (Number.isFinite(ttl) && ttl > 0) {
    payload.ttlSeconds = ttl;
  }
  return JSON.stringify(payload);
}

export function createRedisEditorState(content) {
  const parsed = parseNativeResourceContent(content);
  const type = parsed.type || 'unknown';
  return {
    type,
    value: parsed.value ?? '',
    fields: Object.entries(parsed.fields || {}).map(([field, value]) => ({ field, value: String(value ?? '') })),
    items: [...(parsed.items || [])].map((item) => String(item ?? '')),
    members: [...(parsed.members || [])].map((member) => String(member ?? '')),
    entries: (parsed.entries || []).map((entry) => ({
      member: String(entry?.member ?? ''),
      score: Number(entry?.score ?? 0)
    })),
    ttlSeconds: parsed.ttlSeconds ?? -1,
    truncated: Boolean(parsed.truncated),
    length: parsed.length
  };
}

export function buildRedisSavePayload(state, ttlInput) {
  const payload = { type: state.type };
  switch (state.type) {
    case 'json':
      return JSON.stringify({ type: 'json', value: state.value });
    case 'string':
      if (state.ttlSeconds != null) {
        payload.existing = true;
        if (state.ttlSeconds >= 0 && String(ttlInput) === String(state.ttlSeconds)) {
          payload.keepTTL = true;
        }
      }
      payload.value = state.value ?? '';
      break;
    case 'hash':
      payload.fields = Object.fromEntries(
        (state.fields || [])
          .filter((row) => String(row.field || '').trim())
          .map((row) => [String(row.field).trim(), String(row.value ?? '')])
      );
      break;
    case 'list':
      payload.items = (state.items || []).map((item) => String(item ?? ''));
      break;
    case 'set':
      payload.members = (state.members || []).map((member) => String(member ?? '')).filter(Boolean);
      break;
    case 'zset':
      payload.entries = (state.entries || [])
        .filter((entry) => String(entry.member || '').trim())
        .map((entry) => ({ member: String(entry.member).trim(), score: Number(entry.score ?? 0) }));
      break;
    default:
      throw new Error(`不支持的 Redis 类型: ${state.type}`);
  }
  const ttl = Number(ttlInput);
  if (!payload.keepTTL && Number.isFinite(ttl) && ttl > 0) {
    payload.ttlSeconds = ttl;
  }
  return JSON.stringify(payload);
}

export function buildRedisDeleteKeysPayload(keys) {
  return JSON.stringify({ keys: (keys || []).map((key) => String(key ?? '')).filter(Boolean) });
}

export function buildRedisCLIQuery(command, { readOnly = false } = {}) {
  return JSON.stringify({
    mode: 'cli',
    command: String(command || '').trim(),
    readOnly: Boolean(readOnly)
  });
}

// 分页和统计值仍可做普通数字运算，长整数与小数保留原始记法直到回写。
export function parsePreciseJSON(text) {
  return parse(text, null, token => {
    const value = Number(token);
    return Number.isSafeInteger(value) && String(value) === token ? value : new LosslessNumber(token);
  });
}

export function buildElasticsearchDevToolsQuery(method, path, body) {
  const payload = {
    method: String(method || 'GET').toUpperCase(),
    path: String(path || '').trim()
  };
  if (body != null && String(body).trim() !== '') {
    const text = String(body).trim();
    payload.body = parsePreciseJSON(text);
  }
  return stringify(payload);
}

export const ES_MAX_FROM = 400;

export function prepareElasticsearchPage(baseQuery, from, size, time = null) {
  const parsed = parsePreciseJSON(baseQuery);
  if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object' || parsed instanceof LosslessNumber ||
    Object.keys(parsed).some(key => key.toLowerCase() === 'path')) {
    throw new Error('请输入查询 DSL 对象，HTTP 请求请使用 Dev Tools');
  }
  if (!Number.isInteger(from) || from < 0 || from > ES_MAX_FROM || !Number.isInteger(size) || size < 1 || size > 100) {
    throw new Error('起始位置需为 0 至 400，每页 1 至 100 条');
  }
  parsed.from = from;
  parsed.size = size;
  if (time?.range) {
    const field = time.field.trim();
    if (!field) throw new Error('请输入时间字段名');
    const filter = { range: { [field]: { gte: 'now-' + time.range, lte: 'now' } } };
    parsed.query = { bool: { must: [parsed.query || { match_all: {} }], filter: [filter] } };
  }
  return parsed;
}

export function buildElasticsearchPagedQuery(baseQuery, from, size, time = null) {
  return stringify(prepareElasticsearchPage(baseQuery, from, size, time), null, 2);
}

export function canPageElasticsearch(result, from, size) {
  if (!result || size <= 0 || from + size > ES_MAX_FROM || result.hits?.length !== size) return false;
  const total = result.total;
  const exact = typeof total === 'number' ? total : total?.relation === 'eq' ? total.value : null;
  return exact == null || from + size < exact;
}

export function redisInspectorState(content) {
  const state = createRedisEditorState(content);
  return {
    type: state.type,
    editable: ['string', 'json', 'hash', 'list', 'set', 'zset'].includes(state.type),
    value: state.value,
    ttlSeconds: state.ttlSeconds,
    truncated: state.truncated,
    length: state.length
  };
}

export function canSaveRedisEditor(state) {
  if (!state) return false;
  if (!['string', 'json', 'hash', 'list', 'set', 'zset'].includes(state.type)) return false;
  if (state.truncated) return false;
  if (state.type === 'json') {
    try { JSON.parse(state.value); } catch { return false; }
  }
  return true;
}

export function buildElasticsearchDocumentPayload(id, document, operation = NATIVE_DB_OPERATIONS.ES_INDEX) {
  let parsedDocument = document;
  if (typeof document === 'string') {
    parsedDocument = parsePreciseJSON(document);
  }
  const payload = { document: parsedDocument };
  if (id) {
    payload.id = id;
  }
  if (operation === NATIVE_DB_OPERATIONS.ES_DELETE) {
    return JSON.stringify({ id });
  }
  return stringify(payload);
}

export function parseNativeResourceContent(content) {
  try {
    return JSON.parse(content || '{}');
  } catch {
    return {};
  }
}

export function parseElasticsearchQueryHits(content) {
  const parsed = typeof content === 'string' ? parsePreciseJSON(content) : content;
  const hits = Array.isArray(parsed.hits) ? parsed.hits : [];
  return hits.map((hit) => {
    const source = typeof hit === 'string' ? parsePreciseJSON(hit) : hit;
    const id = source?._id || source?.id || '';
    const document = source?._source ?? source?.document ?? source;
    return { id, raw: source, document };
  });
}

export function parseNativeResourcePage(page) {
  return {
    items: Array.isArray(page?.items) ? page.items : (Array.isArray(page?.Items) ? page.Items : []),
    nextCursor: String(page?.nextCursor ?? page?.NextCursor ?? '0'),
    hasMore: Boolean(page?.hasMore ?? page?.HasMore),
    truncated: Boolean(page?.truncated ?? page?.Truncated)
  };
}

export function formatMutationMessage(result) {
  if (!result) return '';
  return result.summary || result.Summary || '操作已完成';
}

export function redisDatabaseOptions(databases) {
  return (databases || []).map((item) => ({
    value: String(item.name),
    label: `DB ${item.name}`
  }));
}

export function filterNativeResources(resources, searchTerm) {
  const keyword = String(searchTerm || '').trim().toLowerCase();
  if (!keyword) return resources || [];
  return (resources || []).filter((resource) => String(resource?.name || '').toLowerCase().includes(keyword));
}

export function parseElasticsearchClusterOverview(content) {
  const parsed = parseNativeResourceContent(content);
  return {
    clusterName: parsed.clusterName || '',
    version: parsed.version || '',
    health: parsed.health || 'unknown',
    nodeCount: Number(parsed.nodeCount ?? parsed.numberOfNodes ?? 0) || 0,
    dataNodeCount: Number(parsed.numberOfDataNodes ?? 0) || 0,
    activeShards: Number(parsed.activeShards ?? 0) || 0,
    unassignedShards: Number(parsed.unassignedShards ?? 0) || 0,
    nodes: Array.isArray(parsed.nodes) ? parsed.nodes : []
  };
}

export function parseElasticsearchIndexMetadata(content) {
  const parsed = parseNativeResourceContent(content);
  const stats = parsed.stats || {};
  return {
    health: stats.health || 'unknown',
    status: stats.status || '',
    docsCount: stats.docsCount || '0',
    docsDeleted: stats.docsDeleted || '0',
    storeSize: stats.storeSize || '-',
    priStoreSize: stats.priStoreSize || '-',
    primaries: stats.primaries || '-',
    replicas: stats.replicas || '-',
    mapping: parsed.mapping || {}
  };
}

export function buildNativeMutationArtifact(operation, parent, name, payload, summary = '') {
  return {
    type: 'native_mutation',
    summary: summary || `${operation} ${name || ''}`.trim(),
    content: JSON.stringify({ operation, parent: parent || '', name: name || '', payload: payload || '{}' }),
    destructive: /delete|flush|drop/i.test(String(operation || ''))
  };
}

export function parseNativeMutationArtifact(content) {
  let parsed;
  try { parsed = parsePreciseJSON(content) || {}; }
  catch { parsed = {}; }
  return {
    operation: String(parsed.operation || '').trim(),
    parent: String(parsed.parent || ''),
    name: String(parsed.name || ''),
    payload: typeof parsed.payload === 'string' ? parsed.payload : stringify(parsed.payload || {})
  };
}
