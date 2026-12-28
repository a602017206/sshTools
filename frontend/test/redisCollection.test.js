import test from 'node:test';
import assert from 'node:assert/strict';
import { readCollectionPage, collectionChange, isJsonContainer } from '../src/lib/redisCollection.js';
import { jsonTree, patchJson } from '../src/lib/redisJsonTree.js';

const response = (items, next) => ({ content:JSON.stringify({ items, total:789, scanned:128, next }) });
const request = { type:'hash', size:2, cursor:'', search:'* ?' };

test('稀疏搜索跨批次填满一页，原样传递游标和搜索词', async () => {
  const calls = [];
  const cursor = '18446744073709551615:23';
  const batches = [response([], cursor), response([{value:'a'}], '8'), response([{value:'b'}], '12:2')];
  const progress = [];
  const page = await readCollectionPage(async body => {
    calls.push(body);
    return batches.shift();
  }, request, () => true, n => progress.push(n));
  assert.deepEqual(calls.map(q => [q.cursor, q.count]), [['',2],[cursor,2],['8',1]]);
  assert.ok(calls.every(q => q.mode === 'collection' && q.type === 'hash' && q.search === '* ?'));
  assert.deepEqual(progress, [128,256,384]);
  assert.deepEqual(page, { items:[{value:'a'}, {value:'b'}], total:789, next:'12:2' });
});

test('取消后不处理过期响应，重复游标不无限请求', async () => {
  assert.equal(await readCollectionPage(async () => response([], '1'), request, () => false, assert.fail), null);
  await assert.rejects(readCollectionPage(async () => response([], '1'), request, () => true, () => {}), /分页响应/);
});

test('四种集合用同一个 JSON 草稿，只回传当前项和原始比较值', () => {
  const value = '{"n":9223372036854775807,"v":"old"}';
  const original = { index:54, field:' 名 ', score:'-1.2', value };
  const changed = patchJson(value, jsonTree(value).children[1], { action:'edit', key:'v', type:'boolean', value:'true' });
  assert.ok(isJsonContainer(value));
  assert.ok(isJsonContainer('  [1,2]'));
  assert.equal(isJsonContainer('{no}'), false);
  for (const type of ['hash','list','set','zset']) {
    const payload = collectionChange(type, 110, 'edit', original, {value:changed, field:' 新 ', score:'-3.25'});
    assert.equal(payload.original, original);
    assert.equal(payload.value, '{"n":9223372036854775807,"v":true}');
    assert.equal(payload.field, type === 'hash' ? ' 新 ' : undefined);
    assert.equal(payload.score, type === 'zset' ? '-3.25' : undefined);
    assert.deepEqual(collectionChange(type, 110, 'delete', original), {type, action:'delete', length:110, original});
  }
});

test('空成员、头部插入、非法分数、只读预览和键级 TTL', () => {
  const add = collectionChange('list', 5, 'add', null, {value:'',head:true});
  assert.deepEqual(add, {type:'list',action:'add',length:5,value:'',head:true});
  assert.throws(() => collectionChange('zset', 5, 'add', null, {value:'x',score:'NaN'}), /分数/);
  assert.throws(() => collectionChange('set', 5, 'delete', { readOnly:true }), /只读/);
  assert.throws(() => collectionChange('set', 5, 'ttl', null, {ttl:'-1'}), /过期时间/);
  assert.deepEqual(collectionChange('hash', 1, 'ttl', null, {ttl:''}), {type:'hash',action:'ttl',ttlSeconds:0});
});
