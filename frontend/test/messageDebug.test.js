import assert from 'node:assert/strict';
import test from 'node:test';
import { createLocalQueue, messagePayload, messageQuery, messageRoutes } from '../src/lib/messageDebug.js';
import { nativeDatabaseWorkspace } from '../src/lib/nativeDatabaseWorkspace.js';

test('三种消息队列都提供收发操作，路由参数按协议区分', () => {
  for (const type of ['kafka', 'rabbitmq', 'rocketmq']) {
    const workspace = nativeDatabaseWorkspace(type);
    assert.equal(workspace.canQuery && workspace.canWrite, true);
  }
  assert.deepEqual(messageRoutes('kafka', { partitions: [{ id: 0 }] })[0].route, { partition: 0 });
  const routes = messageRoutes('rocketmq', { queues: [{ brokerName: 'east', queueId: 1 }, { brokerName: 'west', queueId: 1 }] });
  assert.notDeepEqual(routes[0].route, routes[1].route);
  assert.deepEqual(messageQuery('rabbitmq', {}, 'latest', '10', 5), { limit: 5, requeue: true });
  const offset = '9223372036854775806';
  assert.equal(messageQuery('kafka', { partition: 1 }, 'offset', offset, 1).offset, offset);
  assert.throws(() => messageQuery('rocketmq', {}, 'offset', '-1', 1));
  assert.throws(() => messageQuery('kafka', {}, 'latest', '', 51));
});

test('模拟消费遵循发送顺序，按会话和目标隔离并限制容量', () => {
  const a = createLocalQueue();
  const b = createLocalQueue();
  a.send('q1', 'kafka', { value: '一' });
  a.send('q1', 'kafka', { value: '二' });
  a.send('q2', 'rabbitmq', { key: 'order', value: 'three' });
  assert.deepEqual(b.consume('q1', 2), []);
  const [first] = a.consume('q1', 1);
  assert.equal(first.value, '一');
  assert.equal(first.bytes, 3);
  assert.equal(a.count('q1'), 1);
  assert.equal(a.consume('q2', 1)[0].id, 'order');
  assert.equal(a.consume('q1', 1)[0].value, '二');
  assert.equal(a.count('q1'), 0);
  for (let i = 0; i < 100; i++) a.send('q', 'kafka', { value: 'a' });
  assert.throws(() => a.send('q2', 'kafka', { value: 'b' }));
});

test('消息体遵循 UTF-8 字节限制，JSON 和消息头在调用前校验', () => {
  const fields = { key: 'x', value: '{"n":9007199254740993}', format: 'JSON', headers: '{"a":"b"}', tag: 'pay' };
  assert.deepEqual(messagePayload('kafka', { partition: 0 }, fields), { partition: 0, key: 'x', value: fields.value, headers: { a: 'b' } });
  assert.equal(messagePayload('rocketmq', {}, fields).tag, 'pay');
  for (const patch of [{ value: '{' }, { value: '测'.repeat(90000) }, { headers: '{"x":1}' }, { headers: '[]' }]) {
    assert.throws(() => messagePayload('rabbitmq', {}, { ...fields, ...patch }));
  }
});
