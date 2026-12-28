import test from 'node:test';
import assert from 'node:assert/strict';
import { clusterSnapshot, number, topicRows, health, lagTotals, visibleLag } from '../src/lib/kafkaMonitor.js';

const partition = { id: 0, leader: 0, replicas: [0, 1], isr: [0, 1], end: '9007199254740993' };
function raw(sampledAt, ...topics) {
  return { cluster: 'cluster', sampledAt, brokers: [{ id: 0 }, { id: 1 }], topics, groups: [] };
}
function topic(p = {}, name = 'Orders') {
  return { name, uid: 'alpha', partitions: [{ ...partition, ...p }] };
}

test('按可比较分区计算实际时间增速，大位点先求差，重建、回退、缺失时不显示假零', () => {
  const start = clusterSnapshot(raw(1000, topic()));
  assert.equal(start.rate, null);
  assert.equal(number(start.topics[0].end), '9,007,199,254,740,993');
  const next = topic({ end: '9007199254740996' });
  assert.equal(clusterSnapshot(raw(3000, next), start).rate, 1.5);
  assert.equal(clusterSnapshot(raw(3000, topic()), start).rate, 0);
  for (const changed of [
    raw(1000, next), raw(3000, topic({ end: '1' })), raw(3000, topic({ end: undefined })),
    raw(3000, { ...next, uid: 'changed' }), raw(3000, topic({ id: 2 })),
    raw(3000, next, topic({}, 'new')), { ...raw(3000, next), cluster: 'other' }
  ]) assert.equal(clusterSnapshot(changed, start).rate, null);
  assert.throws(() => clusterSnapshot({}), /元数据/);
});

test('分区健康、Broker 分布及组合筛选区分离线、未同步和未知', () => {
  assert.equal(health(partition), 'ok');
  assert.equal(health({ ...partition, isr: [] }), 'reduced');
  assert.equal(health({ ...partition, isr: null }), 'unknown');
  assert.equal(health({ ...partition, offline: [1] }), 'reduced');
  assert.equal(health({ ...partition, leader: -1 }), 'offline');
  const s = clusterSnapshot(raw(1000, topic(), topic({ isr: [0] }, 'Orders-DLQ'),
    topic({ leader: -1, replicas: [1], isr: [] }, 'events')));
  assert.deepEqual([s.affected, s.offline, s.reduced, s.partitions], [2, 1, 2, 3]);
  assert.deepEqual(s.brokers.map(b => [b.leaders, b.replicas, b.synced]), [[2, 2, 2], [0, 3, 1]]);
  assert.deepEqual(topicRows(s.topics, ' ORDERS ', true, 0, 'name').map(t => t.name), ['Orders-DLQ']);
  assert.equal(topicRows(s.topics, '', false, 1, 'health').at(-1).name, 'Orders');
});

test('消费积压按十进制精确求和排序，未提交不计入，零位点仍有效', () => {
  const rows = [
    { topic: 'x', partition: 0, lag: '9007199254740992', commit: '0', client: 'app-03' },
    { topic: 'x', partition: 1, lag: '9007199254740993', commit: '1', host: 'web' },
    { topic: 'y', partition: 2 }, { topic: 'z', partition: 3, commit: '2', lag: '0' }
  ];
  assert.equal(lagTotals(rows).total, 18014398509481985n);
  assert.equal(lagTotals(rows).unknown, 1);
  assert.equal(lagTotals([]).total, null);
  assert.deepEqual(visibleLag(rows, '', 'lag'), [rows[1], rows[0]]);
  assert.deepEqual(visibleLag(rows, '', 'issue'), [rows[2]]);
  assert.deepEqual(visibleLag(rows, 'APP-', 'all'), [rows[0]]);
});
