import test from 'node:test';
import assert from 'node:assert/strict';
import { redisDirectory, parseRedisInfo } from '../src/lib/redisBrowser.js';
import { parsePreciseJSON } from '../src/lib/nativeDatabaseOperations.js';
import {
  discoverFields, documentRows, buildDiscoverRequest, emptyDiscoverView,
  discoverConditions, searchPage, savedSearch
} from '../src/lib/elasticsearchDiscover.js';
import { createLocalQueue, filterMessages, formatMessage, messageKind } from '../src/lib/messageDebug.js';
import { sortContainers, containerGroup } from '../src/lib/dockerWorkspace.js';
import { filterLogLines } from '../src/lib/dockerLogs.js';
import { filterRules, ruleState, tunnelChanges, tunnelDestination, tunnelListenAddress } from '../src/lib/tunnelRules.js';

test('前缀浏览不重写完整键名，保留空格、连续分隔符及同名叶子', () => {
  const keys = ['a:', 'a::1', 'a:b:X ', 'a:b:y', 'a:z', 'A:B:x', ' b'].map(name => ({ name }));
  const dir = redisDirectory(keys, 'a:', '', true);
  assert.equal(dir.count, 4);
  assert.deepEqual(dir.items, [keys[4]]);
  assert.deepEqual(Object.fromEntries(dir.groups), { 'a::': 1, 'a:b:': 2 });
  assert.deepEqual(redisDirectory(keys, '', 'x ', false).items, [keys[2]]);
  assert.deepEqual(redisDirectory(keys, 'a:b:', 'x', true).items, [keys[2]]);
  assert.ok(redisDirectory(keys, '', '', true).items.includes(keys[0]));
});

test('实例指标按实际 INFO 解析，不把无访问记录显示为零命中', () => {
  const snapshot = parseRedisInfo('# Server\r\nkeyspace_hits:3\r\nkeyspace_misses:1\r\ndb4:keys=13,expires=2,avg_ttl=3000,subexpiry=0\r\n');
  assert.equal(snapshot.hitRate, '75.0%');
  assert.deepEqual(snapshot.databases, [{ id:'4', keys:13, expires:2, ttl:3000 }]);
  assert.equal(parseRedisInfo('keyspace_hits:0\nkeyspace_misses:0').hitRate, '—');
  assert.throws(() => parseRedisInfo(null));
});

test('索引关键词、文档 ID 和原始 DSL 一起执行，保存与条件失效使用相同参数', () => {
  const text = '{"query":{"term":{"active":true}}}';
  const view = { ...emptyDiscoverView(), search:'订单 01' };
  const before = discoverConditions(text, '', '', 20, view);
  const request = () => JSON.parse(buildDiscoverRequest(text, 0, 20, null, view).body).query.bool;
  assert.deepEqual(request().must, [JSON.parse(text).query]);
  assert.equal(request().filter[0].multi_match.query, view.search);
  view.byId = true;
  assert.notEqual(discoverConditions(text, '', '', 20, view), before);
  assert.deepEqual(request().filter, [{ ids:{ values:['订单 01'] } }]);
  const draft = { text, view, size:20, range:'', timeField:'ts' };
  assert.deepEqual(savedSearch('检索', draft).view, view);
  assert.throws(() => savedSearch('检索', { ...draft, view:{ ...view, search:1 } }));
});

test('文档下钻保留大整数，数组、未索引和嵌套字段不可直接筛选', () => {
  const fields = discoverFields({ mappings: { properties: {
    id:{ type:'long' }, tags:{ type:'keyword' }, note:{ type:'text', index:false },
    child:{ type:'nested', properties:{ field:{ type:'keyword' } } }, flag:{ type:'boolean' }
  } } });
  const document = parsePreciseJSON('{"id":9223372036854775807,"tags":["abc"],"note":"memo","child":{"field":"t"},"flag":false}');
  const rows = documentRows(document, fields);
  const [id] = rows;
  assert.deepEqual(id.ops, ['eq','not']);
  assert.equal(rows.at(-1).text, 'false');
  assert.ok(rows.slice(1, 4).every(row => !row.ops.length));
  const view = { ...emptyDiscoverView(), filters:[{ field:id.name, type:id.type, value:id.text, op:'eq' }] };
  assert.match(buildDiscoverRequest('{}', 0, 20, null, view).body, /9223372036854775807/);
  const hits = [{ id:'doc-AB', document }];
  for (const keyword of ['doc-ab','9223372036854775807','ABC']) assert.deepEqual(searchPage(hits,keyword), hits);
  assert.deepEqual(searchPage(hits,'not here'), []);
});

test('预览不改变模拟队列的顺序和容量，也不跨目标', () => {
  const queue = createLocalQueue();
  for (const value of ['a','b']) queue.send('q1','kafka',{value});
  assert.deepEqual(queue.peek('q2',1), []);
  assert.equal(queue.peek('q1',1)[0].value, 'a');
  assert.equal(queue.count('q1'), 2);
  assert.deepEqual(queue.consume('q1',2).map(row=>row.value), ['a','b']);
});

test('检索消息头、位点与内容类型，格式化保留精度', () => {
  const json = '{"n":9007199254740993}';
  const rows = [
    {value:json, headers:[['Trace','abc']]}, {value:'{broken', offset:123},
    {value:json, truncated:true}, {value:'AA==', binary:true}
  ].map(row => ({...row, kind:messageKind(row)}));
  assert.deepEqual(filterMessages(rows,'trace','json'), [rows[0]]);
  assert.deepEqual(filterMessages(rows,'123','text'), [rows[1]]);
  assert.deepEqual(filterMessages(rows,'','preview'), rows.slice(2));
  assert.match(formatMessage(json),/9007199254740993/);
});

test('Docker 状态区分暂停和异常退出，支持正在运行但不健康的容器', () => {
  const states = ['Up 1h (Paused)', 'Up 1h (unhealthy)', 'Exited (0)', 'Exited (137)', 'Restarting (1)', 'Dead'];
  const rows = states.map((status,i) => ({ status, name:'web'+(10-i), created:i }));
  const select = id => rows.filter(row => containerGroup(row,id)).map(row => row.created);
  assert.deepEqual(select('paused'), [0]);
  assert.deepEqual(select('running'), [1]);
  assert.deepEqual(select('stopped'), [2,3,5]);
  assert.deepEqual(select('attention'), [1,3,4,5]);
  assert.equal(sortContainers(rows,'newest')[0].created,5);
  assert.equal(sortContainers(rows,'name')[0].name,'web5');
  assert.equal(rows[0].created,0);
});

test('容器日志可组合关键词和异常过滤，清除后保留原文', () => {
  const raw = 'OK pay\nERROR PAY\n登录失败\npanic: db';
  assert.deepEqual(filterLogLines(raw,'pay',true),{ text:'ERROR PAY', count:1 });
  assert.equal(filterLogLines(raw,'',true).count,3);
  assert.equal(filterLogLines(raw,'',false).text,raw);
});

test('隧道地址保留 IPv6 方括号，支持组合筛选，忽略重复快照', () => {
  const rule = { id:'a', name:'数据库', kind:'remote', listen_host:'::1', listen_port:8080, target_host:'[::2]', target_port:3000 };
  const row = { rule, running:false, error:'Already in use' };
  assert.equal(tunnelListenAddress(rule),'[::1]:8080');
  assert.equal(tunnelDestination(rule),'[::2]:3000');
  assert.equal(filterRules([row],'3000','local').length,0);
  assert.equal(filterRules([row],'already','remote').length,1);
  assert.equal(ruleState(row),'error');
  const first = { running:true, connected:true, rules:[row] };
  assert.deepEqual(tunnelChanges(null,first),[]);
  assert.deepEqual(tunnelChanges(first,structuredClone(first)),[]);
  assert.deepEqual(tunnelChanges(first,{...first,rules:[{rule,running:true}]}),['数据库 · 转发中']);
});
