import test from 'node:test';
import assert from 'node:assert/strict';
import {
  scanRequests, currentRequest, prepareRequests, requestText, formatRequests,
  requestSuggestions, needsConfirmation
} from '../src/lib/elasticsearchConsole.js';

const script = [
  '# health','get _cluster/health','','// order lookup','POST /orders/_search?size=4',
  '{', '  "query":{"term":{"id":9223372036854775807}},',
  '  "tag":"GET /a # // b", "scale":1.2300','}', 'HEAD /orders/_mapping'
].join('\n');

test('按请求头分段，支持紧邻请求、注释、多行 JSON 和无前导斜线的路径', () => {
  const items = prepareRequests(script);
  assert.deepEqual(items.map(i=>i.title),['GET /_cluster/health','POST /orders/_search?size=4','HEAD /orders/_mapping']);
  assert.match(items[1].query,/9223372036854775807/);
  assert.match(items[1].query,/1\.2300/);
  assert.equal(JSON.parse(items[1].query).body.tag,'GET /a # // b');
  assert.equal(prepareRequests(script.replaceAll('\n','\r\n')).length,3);
});

test('光标定位到请求体、行尾或最后一行，其他草稿报错不影响当前请求', () => {
  const source = script+'\nGET /unfinished/_search\n{';
  const blocks = scanRequests(source);
  for (const pos of [script.indexOf('POST'),script.indexOf('tag'),script.indexOf('\nHEAD')]) {
    assert.equal(currentRequest(blocks,pos).method,'POST');
    assert.equal(prepareRequests(source,{head:pos},true)[0].title,'POST /orders/_search?size=4');
  }
  assert.equal(currentRequest(blocks,script.length).method,'HEAD');
  assert.throws(()=>prepareRequests(source,{head:0},true),/光标/);
  assert.throws(()=>prepareRequests(source),/第 12 行/);
});

test('选区只运行完整请求，拒绝半个请求和只有空白的选区', () => {
  const from = script.indexOf('POST');
  assert.equal(prepareRequests(script,{from,to:script.length}).length,2);
  assert.equal(prepareRequests(script,{from,to:script.indexOf('HEAD')}).length,1);
  assert.throws(()=>prepareRequests(script,{from,to:script.indexOf('\n{')}),/完整/);
  assert.throws(()=>prepareRequests(script,{from:from+1,to:script.length}),/完整/);
  assert.throws(()=>prepareRequests(script,{from:0,to:4}),/请求/);
});

test('格式化只修改选中请求，保留注释、长整数和小数原文', () => {
  const from = script.indexOf('POST'), to = script.indexOf('HEAD');
  const edits = formatRequests(script,{from,to});
  assert.equal(edits.length,1);
  const [edit] = edits;
  assert.equal(edit.from,from);
  assert.match(edit.insert,/\n    "term": \{\n      "id": 9223372036854775807/);
  assert.match(edit.insert,/"scale": 1\.2300/);
  const all = formatRequests(script).reverse().reduce((s,c)=>s.slice(0,c.from)+c.insert+s.slice(c.to),script);
  assert.match(all,/^# health\nGET \/_cluster\/health\n\n\/\/ order lookup\nPOST/);
  assert.equal(requestText(prepareRequests('GET /_nodes')[0]),'GET /_nodes');
});

test('禁止外部地址、无效方法、错误正文及超量批次，写入需确认', () => {
  for(const bad of ['GET https://example.org','GET //example.org','DELETE /orders','bad','POST /a/_search\n{"x":}','# empty','GET /_nodes\n'.repeat(31)]) {
    assert.throws(()=>prepareRequests(bad));
  }
  assert.equal(prepareRequests(script).some(needsConfirmation),false);
  for(const text of ['PUT /orders/_doc/1\n{}','POST /orders/_refresh','POST /orders/_doc/_search\n{}']) {
    assert.ok(prepareRequests(text).some(needsConfirmation));
  }
});

test('补全按 HTTP 方法、索引路径、查询参数、DSL 和映射字段区分', async () => {
  const names = [];
  const options = async text => (await requestSuggestions(text,text.length,true,[{name:'orders'}],async name=>{
    names.push(name);
    return [{name:'order.id',type:'long'}];
  })).options;
  assert.ok((await options('po')).some(o=>o.label==='POST'));
  assert.ok((await options('GET /ord')).some(o=>o.label==='/orders/_search'));
  assert.ok((await options('GET /orders/_search?si')).some(o=>o.label==='size'));
  assert.ok((await options('GET /orders/_search\n{"qu')).some(o=>o.label==='query'));
  assert.ok((await options('GET /orders/_search\n{"query":{"term":{"ord')).some(o=>o.label==='order.id'));
  assert.ok(names.includes('orders'));
});

test('多行属性补全不误报为 HTTP 方法，数组中的字段不追加冒号', async () => {
  async function complete(fragment) {
    const text = 'GET /logs/_search\n' + fragment;
    const result = await requestSuggestions(text,text.length,false,[{name:'logs'}],async () => [{name:'标题',type:'text'}]);
    return result.options;
  }
  assert.equal((await complete('{\n  qu')).find(o=>o.label==='query').apply,'"query": ');
  assert.equal((await complete('{"_source":["id", "标')).find(o=>o.label==='标题').apply,'标题"');
  assert.equal((await complete('{"query":{"term":{"标')).find(o=>o.label==='标题').apply,'标题": ');
});

test('请求尾空格仍属于当前请求，换行的 JSON 常量不会被分成另一条请求', () => {
  const source = 'GET /logs/_search\n{"track_total_hits":\ntrue\n}   ';
  assert.equal(prepareRequests(source,{head:source.length},true).length,1);
  assert.equal(scanRequests(source).length,1);
});
