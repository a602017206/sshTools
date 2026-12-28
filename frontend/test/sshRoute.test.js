import test from 'node:test';
import assert from 'node:assert/strict';
import { jumpPath, jumpOptionsFor } from '../src/lib/sshRoute.js';

const asset = (id, jump) => ({ id, type: 'ssh', metadata: { jump_connection_id: jump } });
test('多跳路径从入口到最近一跳展示，编辑时排除自身和后代', () => {
  const items = [asset('a'),asset('b','a'),asset('c','b'),asset('missing','x')];
  assert.deepEqual(jumpPath(items,'c').map(x => x.id), ['a','b','c']);
  assert.deepEqual(jumpOptionsFor(items,'b'),[items[0]]);
  assert.throws(() => jumpPath(items, 'missing'), /不可用/);
});
test('多跳路由拒绝循环和超过八跳的引用', () => {
  assert.throws(() => jumpPath([asset('a','b'),asset('b','a')],'b'),/循环/);
  const path = Array.from({length:9}, (_,i)=>asset(String(i+1),i ? String(i) : ''));
  assert.equal(jumpPath(path,'8').length,8);
  assert.throws(()=>jumpPath(path,'9'), /八台/);
});
