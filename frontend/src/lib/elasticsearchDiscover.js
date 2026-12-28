import { stringify, LosslessNumber } from 'lossless-json';
import { prepareElasticsearchPage, parsePreciseJSON } from './nativeDatabaseOperations.js';

const numeric = new Set(['byte', 'short', 'integer', 'long', 'unsigned_long', 'float', 'half_float', 'scaled_float', 'double']);
const dates = new Set(['date', 'date_nanos']);
const exact = new Set(['keyword', 'constant_keyword', 'wildcard', 'ip', 'boolean', 'version', ...numeric]);
export const operators = {
  eq: '等于', not: '不等于', match: '匹配文本', exists: '存在', missing: '不存在',
  gte: '大于等于', lt: '小于', period: '时间段'
};

export function discoverFields(mapping) {
  const fields = [];
  function visit(properties, prefix = '', nested = false, subfield = false) {
    for (const [key, def] of Object.entries(properties || {})) {
      const name = prefix + key;
      const type = def.type || 'object';
      const inNested = nested || type === 'nested';
      if (!['object', 'nested'].includes(type)) {
        const filterable = !inNested && def.index !== false;
        const aggregatable = !inNested && def.doc_values !== false;
        const ops = ['exists', 'missing'];
        if (['text', 'match_only_text', 'search_as_you_type'].includes(type)) ops.unshift('match');
        if (exact.has(type) || dates.has(type)) ops.unshift('eq', 'not');
        if (numeric.has(type) || dates.has(type)) ops.push('gte', 'lt');
        fields.push({
          name, type, ops, filterable, source: !subfield && type !== 'alias',
          date: aggregatable && dates.has(type), terms: aggregatable && exact.has(type)
        });
      }
      if (def.enabled !== false) visit(def.properties, name + '.', inNested);
      visit(def.fields, name + '.', inNested, true);
    }
  }
  visit(mapping?.mappings?.properties);
  return fields.sort((a, b) => a.name.localeCompare(b.name));
}

export function filterClause({ field, type, op, value, end }) {
  if (typeof field !== 'string' || !field.trim()) throw new Error('请选择筛选字段');
  if (op === 'exists' || op === 'missing') return { exists: { field } };
  if (op === 'period') {
    if (!Number.isSafeInteger(value) || !Number.isSafeInteger(end) || end <= value) throw new Error('时间段无效');
    return { range: { [field]: { gte: value, lt: end, format: 'epoch_millis' } } };
  }
  if (typeof value !== 'string' || !value.length) throw new Error('请输入筛选值');
  let typed = value;
  if (numeric.has(type)) {
    try { typed = parsePreciseJSON(value); } catch { throw new Error('请输入有效数字'); }
    if (typeof typed !== 'number' && !(typed instanceof LosslessNumber)) throw new Error('请输入有效数字');
  } else if (type === 'boolean') {
    if (value !== 'true' && value !== 'false') throw new Error('请选择布尔值');
    typed = value === 'true';
  }
  if (op === 'gte' || op === 'lt') return { range: { [field]: { [op]: typed } } };
  if (op === 'match') return { match: { [field]: typed } };
  if (op === 'eq' || op === 'not') return { term: { [field]: typed } };
  throw new Error('不支持的筛选方式');
}

export function emptyDiscoverView() {
  return { filters: [], columns: [], timeline: '', terms: '', termsType: '' };
}

// 列选择只影响本地展示，不应让已有结果失效。
export function discoverConditions(text, range, timeField, size, view) {
  return JSON.stringify([text, range, timeField, size, view.filters, view.timeline, view.terms, view.search, view.byId]);
}

export function buildDiscoverRequest(text, from, size, time, view) {
  const request = prepareElasticsearchPage(text, from, size, time);
  const filter = [], excluded = [];
  if (view.search?.trim()) {
    filter.push(view.byId
      ? { ids: { values: [view.search] } }
      : { multi_match: { query: view.search.trim(), lenient: true } });
  }
  for (const item of view.filters) {
    (['not', 'missing'].includes(item.op) ? excluded : filter).push(filterClause(item));
  }
  if (filter.length || excluded.length) {
    const bool = {};
    if ('query' in request) bool.must = [request.query];
    if (filter.length) bool.filter = filter;
    if (excluded.length) bool.must_not = excluded;
    request.query = { bool };
  }
  const chart = {};
  if (view.timeline || view.terms) {
    if ('post_filter' in request) throw new Error('post_filter 不影响聚合，请移至 query.bool.filter 或关闭图表');
    const key = 'aggregations' in request ? 'aggregations' : 'aggs';
    const aggs = request[key] ??= {};
    if (typeof aggs !== 'object' || Array.isArray(aggs) || aggs instanceof LosslessNumber) throw new Error('聚合定义必须是对象');
    function add(name, spec) {
      while (Object.hasOwn(aggs, name)) name += '_';
      aggs[name] = spec;
      return name;
    }
    if (view.timeline) {
      const field = view.timeline;
      chart.trend = { field, key: add('discover_time', { auto_date_histogram: { field, buckets: 36 } }) };
    }
    if (view.terms) {
      const field = view.terms;
      chart.top = { field, type: view.termsType, key: add('discover_top', { terms: { field, size: 5 } }) };
    }
  }
  return { body: stringify(request, null, 2), chart };
}

// auto_date_histogram 默认按 UTC 划分，月和年不能折算为固定毫秒数。
export function bucketEnd(start, interval) {
  const match = /^(\d+)([smhdMy])$/.exec(interval);
  if (!match || !Number.isSafeInteger(start)) return null;
  const n = Number(match[1]);
  const unit = match[2];
  const date = new Date(start);
  if (unit === 'M') return date.setUTCMonth(date.getUTCMonth() + n);
  if (unit === 'y') return date.setUTCFullYear(date.getUTCFullYear() + n);
  return start + n * { s: 1000, m: 60000, h: 3600000, d: 86400000 }[unit];
}

export function columnText(document, field) {
  function read(obj, path) {
    if (obj == null || !path) return obj;
    if (Array.isArray(obj)) return obj.map(item => read(item, path)).filter(item => item !== undefined);
    if (typeof obj !== 'object' || obj instanceof LosslessNumber) return undefined;
    if (Object.hasOwn(obj, path)) return obj[path];
    const dot = path.indexOf('.');
    if (dot < 0 || !Object.hasOwn(obj, path.slice(0, dot))) return undefined;
    return read(obj[path.slice(0, dot)], path.slice(dot + 1));
  }
  const value = read(document, field);
  return value === undefined ? '—' : typeof value === 'string' ? value : stringify(value);
}

export function savedSearchKey(connection, index) {
  const id = connection?.id || [connection?.name, connection?.host, connection?.port];
  return 'sshtools.es.search.v1:' + JSON.stringify([id, index]);
}

export function savedSearch(name, draft) {
  const { text, range, timeField, size, view } = draft;
  if (typeof name !== 'string' || !name.trim() || name.length > 64) throw new Error('查询名称应为 1 至 64 个字符');
  if (typeof text !== 'string' || !['', '15m', '1h', '24h', '7d'].includes(range) ||
    typeof timeField !== 'string' || ![10, 20, 50, 100].includes(size) ||
    (view?.search != null && typeof view.search !== 'string') || (view?.byId != null && typeof view.byId !== 'boolean') ||
    !Array.isArray(view?.filters) || !Array.isArray(view.columns) || view.columns.length > 8 || view.columns.some(c => typeof c !== 'string') ||
    [view.timeline, view.terms, view.termsType].some(v => typeof v !== 'string')) {
    throw new Error('无法读取查询配置');
  }
  buildDiscoverRequest(text, 0, size, { range, field: timeField }, view);
  return { name: name.trim(), text, range, timeField, size, view };
}

// 数组和未映射对象只展示原值，避免对嵌套文档构造错误的 term 条件。
export function documentRows(document, fields) {
  const mapping = new Map(fields.filter(f => f.source).map(f => [f.name, f]));
  const rows = [];
  function visit(obj, prefix) {
    for (const [key, value] of Object.entries(obj)) {
      const name = prefix + key;
      const scalar = value !== null && (typeof value !== 'object' || value instanceof LosslessNumber);
      if (!scalar && value && !Array.isArray(value) && Object.keys(value).length) {
        visit(value, name + '.');
        continue;
      }
      const field = mapping.get(name);
      const text = typeof value === 'string' ? value : stringify(value);
      const ops = scalar && text && field?.filterable
        ? field.ops.filter(op => ['eq', 'not', 'match'].includes(op)) : [];
      rows.push({ name, text, type: field?.type || '', ops });
    }
  }
  visit(document, '');
  return rows;
}

export function searchPage(hits, query) {
  const needle = query.trim().toLowerCase();
  return needle ? hits.filter(hit => String(hit.id).toLowerCase().includes(needle)
    || stringify(hit.document).toLowerCase().includes(needle)) : hits;
}
