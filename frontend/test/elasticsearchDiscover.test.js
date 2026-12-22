import test from 'node:test';
import assert from 'node:assert/strict';
import {
  discoverFields, discoverConditions, filterClause, buildDiscoverRequest, emptyDiscoverView,
  bucketEnd, columnText, savedSearchKey, savedSearch
} from '../src/lib/elasticsearchDiscover.js';
import { parsePreciseJSON, buildElasticsearchPagedQuery } from '../src/lib/nativeDatabaseOperations.js';

test('按 Mapping 推断可用字段，区分全文、多字段、对象与 nested', () => {
  const list = discoverFields({ mappings: { properties: {
    name: { type: 'text', fields: { exact: { type: 'keyword' } } },
    time: { type: 'date_nanos' }, detail: { properties: { price: { type: 'double' } } },
    items: { type: 'nested', properties: { category: { type: 'keyword' } } },
    legacy: { type: 'keyword', doc_values: false },
    opaque: { enabled: false, properties: { k: { type: 'keyword' } } }
  } } });
  const byName = Object.fromEntries(list.map(f => [f.name, f]));
  assert.equal(byName.name.ops[0], 'match');
  assert.equal(byName.name.terms, false);
  assert.equal(byName['name.exact'].source, false);
  assert.equal(byName['name.exact'].terms, true);
  assert.equal(byName['detail.price'].source, true);
  assert.equal(byName['items.category'].filterable, false);
  assert.equal(byName['items.category'].terms, false);
  assert.equal(byName.time.date, true);
  assert.equal(byName.legacy.terms, false);
  assert.equal(byName['opaque.k'], undefined);
  assert.deepEqual(discoverFields(undefined), []);
});

test('结构化筛选保留数值、布尔与字符串类型并拒绝无效输入', () => {
  const filter = { field: 'value', type: 'integer', op: 'gte', value: '0' };
  assert.deepEqual(filterClause(filter), { range: { value: { gte: 0 } } });
  for (const value of ['NaN', 'null', 'true', '"123"', '[]', '{}', '']) assert.throws(() => filterClause({ ...filter, value }));
  assert.deepEqual(filterClause({ ...filter, type: 'keyword', op: 'eq', value: '0007' }), { term: { value: '0007' } });
  assert.deepEqual(filterClause({ ...filter, type: 'boolean', op: 'not', value: 'false' }), { term: { value: false } });
  assert.deepEqual(filterClause({ ...filter, type: 'text', op: 'match', value: '你好' }), { match: { value: '你好' } });
  assert.throws(() => filterClause({ ...filter, type: 'boolean', value: '123' }));
  assert.throws(() => filterClause({ field: 'time', op: 'period', value: 1, end: 1 }));
});

test('时间范围、筛选和聚合保留已有 DSL，长整数在翻页时不丢失', () => {
  const text = '{"query":{"match":{"title":"hello"}},"aggregations":{"discover_time":{"max":{"field":"ts"}}},"sort":["price"]}';
  const view = { ...emptyDiscoverView(), timeline: 'ts', terms: 'status', termsType: 'keyword', filters: [
    { field: 'id', type: 'long', op: 'eq', value: '9007199254740993' },
    { field: 'test', type: 'boolean', op: 'not', value: 'true' },
    { field: 'hidden', op: 'missing' },
    { field: 'ts', op: 'period', value: 1000, end: 2000 }
  ] };
  const { body, chart } = buildDiscoverRequest(text, 0, 20, { field:'ts', range:'1h' }, view);
  const parsed = JSON.parse(body);
  assert.equal(parsed.query.bool.must[0].bool.must[0].match.title, 'hello');
  assert.equal(parsed.query.bool.must[0].bool.filter[0].range.ts.gte, 'now-1h');
  assert.deepEqual(parsed.query.bool.must_not, [{ term: { test: true } }, { exists: { field: 'hidden' } }]);
  assert.deepEqual(parsed.query.bool.filter[1].range.ts, { gte: 1000, lt: 2000, format: 'epoch_millis' });
  assert.equal(parsed.aggregations.discover_time.max.field, 'ts');
  assert.equal(parsed.aggregations[chart.trend.key].auto_date_histogram.field, 'ts');
  assert.equal(parsed.aggregations[chart.top.key].terms.field, 'status');
  const next = buildElasticsearchPagedQuery(body, 20, 20);
  assert.equal(JSON.parse(next).from, 20);
  assert.match(next, /9007199254740993/);
  assert.deepEqual(JSON.parse(next).aggregations, parsed.aggregations);
  assert.deepEqual(parsed.sort, ['price']);
  assert.equal(parsed.aggs, undefined);
});

test('关闭图表时不附加聚合，拒绝令人误解的聚合组合', () => {
  const view = emptyDiscoverView();
  const text = '{"post_filter":{"term":{"status":"ok"}}}';
  const { body, chart } = buildDiscoverRequest(text, 0, 10, null, view);
  assert.equal(JSON.parse(body).aggs, undefined);
  assert.deepEqual(chart, {});
  view.timeline = 'timestamp';
  for (const q of [text, '{"aggs":[]}', '{"path":"/_cat/indices"}', '{"Path":"/_search"}', 'null']) {
    assert.throws(() => buildDiscoverRequest(q, 0, 10, null, view));
  }
});

test('改变显示列不影响结果状态，改变筛选或聚合时须重新执行', () => {
  const view = emptyDiscoverView();
  const snapshot = () => discoverConditions('{}', '1h', 'ts', 20, view);
  const initial = snapshot();
  view.columns = ['status'];
  assert.equal(snapshot(), initial);
  view.timeline = 'ts';
  assert.notEqual(snapshot(), initial);
  const chart = snapshot();
  view.filters.push({ field: 'status', op: 'exists' });
  assert.notEqual(snapshot(), chart);
});

test('直方图末桶按 UTC 的月份、年份或固定间隔求上界', () => {
  const feb = Date.UTC(2024, 1, 1);
  assert.equal(bucketEnd(feb, '1M'), Date.UTC(2024, 2, 1));
  assert.equal(bucketEnd(feb, '1y'), Date.UTC(2025, 1, 1));
  assert.equal(bucketEnd(feb, '30m'), feb + 1800000);
  assert.equal(bucketEnd(feb, 'bad'), null);
});

test('表格可读取数组、原生点号键与高精度值，不读取继承属性', () => {
  const doc = parsePreciseJSON('{"a":{"b":1},"a.b":2,"items":[{"price":1.234567890123456789},{"price":123}],"id":9007199254740993}');
  assert.equal(columnText(doc, 'a.b'), '2');
  assert.equal(columnText(doc, 'items.price'), '[1.234567890123456789,123]');
  assert.equal(columnText(doc, 'id'), '9007199254740993');
  assert.equal(columnText(doc, 'missing'), '—');
  assert.equal(columnText(doc, 'constructor'), '—');
});

test('本地查询按连接与索引分隔，只保存查询配置', () => {
  const config = { id: 'one', password: 'secret' };
  const key = savedSearchKey(config, 'orders');
  assert.notEqual(key, savedSearchKey(config, 'logs'));
  assert.notEqual(key, savedSearchKey({ id: 'two' }, 'orders'));
  assert.ok(!key.includes('secret'));
  const draft = { text: '{}', range: '7d', timeField: 'ts', size: 50, view: emptyDiscoverView() };
  const entry = savedSearch(' 活跃订单 ', { ...draft, results: ['a'], password: 'secret' });
  assert.deepEqual(entry, { name: '活跃订单', ...draft });
  assert.throws(() => savedSearch(' ', draft));
  assert.throws(() => savedSearch('a', { ...draft, text: '[]' }));
  assert.throws(() => savedSearch('a', { ...draft, view: null }));
});
