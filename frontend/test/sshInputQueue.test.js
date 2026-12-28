import test from 'node:test';
import assert from 'node:assert/strict';
import { createSSHInputQueue } from '../src/lib/sshInputQueue.js';

test('SSH 命令与回车同会话串行，其他会话不受阻塞', async () => {
  const enqueue = createSSHInputQueue();
  const calls = [];
  let resume;
  const gate = new Promise(resolve => { resume = resolve; });
  const a = enqueue('one', async () => { await gate; calls.push('cmd'); });
  const b = enqueue('one', () => calls.push('enter'));
  await enqueue('two', () => calls.push('other'));
  assert.deepEqual(calls, ['other']);
  resume();
  await Promise.all([a,b]);
  assert.deepEqual(calls, ['other','cmd','enter']);
});

test('发送失败后不重放队列内回车，后续输入可重新开始', async () => {
  const enqueue = createSSHInputQueue();
  const calls = [];
  const a = enqueue('one', () => { throw Error('offline'); });
  const b = enqueue('one', () => calls.push('enter'));
  await Promise.all([assert.rejects(a, /offline/), assert.rejects(b, /offline/)]);
  await enqueue('one', () => calls.push('retry'));
  assert.deepEqual(calls, ['retry']);
});
