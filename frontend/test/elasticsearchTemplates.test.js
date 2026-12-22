import test from 'node:test';
import assert from 'node:assert/strict';
import { templateList, inspectTemplate, prettyJson, defaultTemplate, templateKinds } from '../src/lib/elasticsearchTemplates.js';
import { buildElasticsearchPagedQuery, canPageElasticsearch, buildElasticsearchDevToolsQuery, buildRedisDeleteKeysPayload,
  buildElasticsearchDocumentPayload, parseElasticsearchQueryHits } from '../src/lib/nativeDatabaseOperations.js';
import { applyNativeArtifactToElasticsearch } from '../src/lib/nativeCopilotApply.js';

test('模板列表兼容组合、组件及旧版响应', () => {
  assert.equal(templateList('index_template', '{"index_templates":[{"name":"a","index_template":{"index_patterns":["app-*"]}}]}')[0].hint, 'app-*');
  assert.equal(templateList('component_template', '{"component_templates":[{"name":"b","component_template":{"version":3}}]}')[0].hint, 'v3');
  assert.deepEqual(templateList('template', '{"events":{"index_patterns":["event-*"]}}'), [{ name: 'events', hint: 'event-*' }]);
  assert.deepEqual(templateList('index_template', '{}'), []);
  assert.ok(inspectTemplate('component_template', '{"template":{},"index_patterns":"x"}').error);
  for (const kind of Object.keys(templateKinds)) {
    assert.ok(inspectTemplate(kind, defaultTemplate(kind)).data);
    for (const text of ['null', '[]', '{}', '{', '{"template":[],"index_patterns":[""]}']) {
      assert.ok(inspectTemplate(kind, text).error);
    }
  }
});

test('长整型与高精度数值在请求、翻页、命中编辑及提案回填中保持原值', () => {
  const value = '{"id":9007199254740993,"ratio":1.234567890123456789,"name":"9007199254740993"}';
  const query = '{"query":{"term":' + value + '}}';
  const first = buildElasticsearchPagedQuery(query, 0, 10);
  const next = buildElasticsearchPagedQuery(first, 10, 10);
  const dev = buildElasticsearchDevToolsQuery('POST', '/test/_search', query);
  const [hit] = parseElasticsearchQueryHits('{"hits":[{"_id":"x","_source":' + value + '}]}');
  const artifact = applyNativeArtifactToElasticsearch({
    type: 'native_mutation', content: '{"operation":"index_document","payload":{"document":' + value + '}}'
  });
  for (const text of [first, next, dev, artifact.esDocumentBody,
    buildElasticsearchDocumentPayload('x', hit.document), buildElasticsearchDocumentPayload('x', value)]) {
    assert.ok(text.replace(/\s/g, '').includes(value), text);
  }
});

test('模板格式化保留转义、字符串空格、长整型及空对象', () => {
  const data = '{"a":["{ x , : }",{},[],{"z":"a\\\"b"}],"n":9007199254740993,"precise":1.200e-10}';
  const output = prettyJson(data);
  assert.deepEqual(JSON.parse(output), JSON.parse(data));
  assert.ok(output.includes('9007199254740993'));
  assert.ok(output.includes('1.200e-10'));
  assert.equal(prettyJson(output), output);
});

test('无效 DSL 不执行，时间过滤保留原查询和聚合，分页遵守后端上限', () => {
  for (const text of ['{', 'null', '[]', '{"path":"/a/_search"}']) {
    assert.throws(() => buildElasticsearchPagedQuery(text, 0, 20));
  }
  assert.throws(() => buildElasticsearchDevToolsQuery('GET', '/_search', '{'));
  assert.throws(() => buildElasticsearchPagedQuery('{}', 401, 20));
  const data = { query: { term: { status: 'ok' } }, aggs: { users: { terms: { field: 'id' } } } };
  const request = JSON.parse(buildElasticsearchPagedQuery(JSON.stringify(data), 20, 10, { field: 'time', range: '1h' }));
  assert.deepEqual(request.query.bool.must, [data.query]);
  assert.deepEqual(request.aggs, data.aggs);
  assert.equal(request.query.bool.filter[0].range.time.gte, 'now-1h');
  assert.equal(canPageElasticsearch({ hits: [1, 2], total: { value: 2, relation: 'eq' } }, 0, 2), false);
  assert.equal(canPageElasticsearch({ hits: [1, 2], total: { value: 2, relation: 'gte' } }, 0, 2), true);
  assert.equal(canPageElasticsearch({ hits: [1, 2], total: 1000 }, 400, 2), false);
});

test('批量删除保留 Redis 键名首尾空格', () => {
  assert.deepEqual(JSON.parse(buildRedisDeleteKeysPayload([' user ', 'user'])).keys, [' user ', 'user']);
});
