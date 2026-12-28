import test from 'node:test';
import assert from 'node:assert/strict';
import { streamPage, streamPayload, formatIdle } from '../src/lib/redisStream.js';

test('Stream 稀疏搜索按完整消息 ID 续读，仅请求剩余条数', async () => {
  const params = {type:'messages', oldest:true, cursor:'', search:'* ?', count:2};
  const calls = [];
  const cursors = ['18446744073709551610-9', '18446744073709551611-0', '18446744073709551612-0'];
  const query = async payload => {
    const index = calls.length;
    calls.push(payload);
    return {total:800,scanned:40,items:index ? [{id:payload.cursor}] : [],next:cursors[index]};
  };
  const progress = [];
  const page = await streamPage(query, params, () => true, count => progress.push(count));
  assert.deepEqual(calls.map(c => c.count), [2,2,1]);
  assert.deepEqual(calls.map(c => c.cursor), ['',...cursors.slice(0,2)]);
  assert.ok(calls.every(c => c.search === '* ?' && c.oldest));
  assert.deepEqual(progress,[40,80,120]);
  assert.equal(page.next,cursors[2]);
  assert.deepEqual(page.items.map(v => v.id),cursors.slice(0,2));
});

test('过时请求丢弃，重复游标报错，待确认列表保留组和消费者筛选', async () => {
  const params = {type:'pending', group:'g', consumer:'中文 1', count:10, cursor:'1-0'};
  const query = async payload => {
    assert.deepEqual(payload, params);
    return {items:[],next:'1-0'};
  };
  assert.equal(await streamPage(query,params,() => false,assert.fail),null);
  await assert.rejects(streamPage(query,params,() => true,assert.fail),/分页/);
});

test('消息写入保留重复字段、空值、空格和 JSON 大整数', () => {
  const fields = [{name:' body ',value:''},{name:' body ',value:'{"n":9223372036854775807}'}];
  assert.deepEqual(streamPayload({action:'add',id:''},fields),{action:'add',id:'*',fields});
  assert.throws(() => streamPayload({action:'add',id:'*'},[{name:'',value:'x'}]),/字段/);
});

test('确认与转交参数分开，转交检查目标及最短空闲时间', () => {
  const original = {group:'G',consumer:'A',id:'200-2'};
  assert.deepEqual(streamPayload({...original,action:'ack'}),{...original,action:'ack'});
  const claim = {...original,action:'claim',target:'B'};
  assert.equal(streamPayload(claim,[],'60').minIdle,60000);
  assert.equal(streamPayload(claim,[],'0').minIdle,0);
  assert.throws(() => streamPayload(claim,[],'-1'),/秒/);
  assert.throws(() => streamPayload({...claim,target:'A'},[],'0'),/消费者/);
  assert.equal(formatIdle(62500),'1 分钟');
});
