import test from 'node:test';
import assert from 'node:assert/strict';
import { redisSnapshot, esPoint, metric, bytes, percent, shardRows, addPoint } from '../src/lib/instanceMonitor.js';

test('实例指标保留实际零值，未配置或缺失不计算占比', () => {
  for (const value of [null, undefined, ' ', '-', false, -1, NaN]) assert.equal(metric(value), null);
  assert.equal(bytes(0), '0 B');
  assert.equal(bytes(2**30), '1 GiB');
  assert.equal(bytes(null), '—');
  assert.equal(percent(null, 10), null);
  assert.equal(percent(0, 100), 0);
  assert.equal(percent(10, 0), null);
  assert.equal(percent(120, 100), 100);
  assert.throws(() => redisSnapshot({info:'not available'}), /INFO/);
  const d = redisSnapshot({info:'maxmemory:0\nused_memory:70\nkeyspace_hits:0\nkeyspace_misses:0\n# Keyspace\n'});
  assert.equal(d.memory, null);
  assert.equal(d.hitPercent, null);
  assert.equal(d.keys, 0);
  assert.equal(redisSnapshot({info:'role:master'}).keys, null);
});

test('Redis 监控区分当前实例、复制与集群槽位', () => {
  const d = redisSnapshot({
    info: ['maxmemory:100','used_memory:86','blocked_clients:2','cluster_enabled:1','db3:keys=20,expires=12',
      'db0:keys=150,expires=0','slave0:ip=cache,port=6500,state=online,offset=641,lag=1',
      'keyspace_hits:256','keyspace_misses:256','aof_enabled:1','aof_last_write_status:err'].join('\r\n'),
    cluster_info: 'cluster_state:ok\r\ncluster_slots_ok:16384\r\n',
    cluster_nodes: 'id1 cache:6379@16379 myself,master - 0 6 1 connected 0-16383\nid2 rep:6379@16379 slave,fail id1 0 0 2 disconnected'
  });
  assert.equal(d.hitPercent, 50);
  assert.equal(d.keys, 170);
  assert.equal(d.replicas[0].ip, 'cache');
  assert.equal(d.cluster.cluster_slots_ok, '16384');
  assert.equal(d.nodes[0].self, true);
  assert.equal(d.nodes[0].slots, '0-16383');
  assert.equal(d.nodes[1].parent, 'id1');
  assert.equal(d.nodes[1].problem, true);
  assert.equal(d.warnings.length, 4);
});

test('ES 按节点分别求差，变化、回退或数据不全时重新采样', () => {
  const node = (a, b) => ({indices:{indexing:{index_total:a}, search:{query_total:b}}});
  const overview = {clusterId:'a', nodes:[{cpu:'30','heap.percent':'-'},{cpu:'9','heap.percent':'82'}]};
  const first = esPoint({nodes:{x:node(1,1), y:node(2,3)}},overview,null,1000);
  assert.equal(first.writes,null);
  assert.equal(first.heap,82);
  assert.equal(first.cpu,30);
  const next = nodes => esPoint({nodes},overview,first,3000);
  const sample = next({y:node(4,4),x:node(1,2)});
  assert.equal(sample.writes,1);
  assert.equal(sample.searches,1);
  assert.equal(next({x:node(0,2),y:node(5,6)}).writes,null);
  assert.equal(next({x:node(1,2),z:node(5,6)}).writes,null);
  assert.equal(next({x:node(1,2)}).writes,null);
  assert.equal(next({x:node(1,2),y:node(5,null)}).searches,null);
  assert.equal(esPoint(null,overview,first,3000).writes,null);
  assert.equal(addPoint(Array(40).fill(first),sample).length,40);
});

test('节点、分片状态和原因支持组合筛选', () => {
  const rows = [{index:'a',node:'n1',state:'STARTED'}, {index:'b',node:'n2',state:'INITIALIZING'},
    {index:'b',node:null,state:'UNASSIGNED','unassigned.reason':'NODE_LEFT'}];
  assert.deepEqual(shardRows(rows,'attention','b',''),rows.slice(1));
  assert.deepEqual(shardRows(rows,'UNASSIGNED','left',''),[rows[2]]);
  assert.deepEqual(shardRows(rows,'','B','n2'),[rows[1]]);
});
