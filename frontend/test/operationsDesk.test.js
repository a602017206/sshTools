import test from 'node:test';
import assert from 'node:assert/strict';
import { dockerDiagnostics, dockerEnvironment } from '../src/lib/dockerWorkspace.js';
import { cacheStats, validMemcachedKey } from '../src/lib/memcached.js';
import { metricRows, metricViews } from '../src/lib/serviceMetrics.js';
import { tunnelClientAddress, tunnelClientExamples } from '../src/lib/tunnelRules.js';
import { resolveNativeWorkspaceKind } from '../src/lib/nativeDatabaseWorkspace.js';
import { jdbcDriverId, initialSchemaName, usesEditorQuerySession } from '../src/lib/jdbcProducts.js';
import { canTransferTo } from '../src/lib/tableTransfer.js';

test('产品按协议打开对应工作区，新增 JDBC 产品沿用驱动和选库', () => {
  for (const product of ['valkey', 'keydb']) assert.equal(resolveNativeWorkspaceKind(product), 'redis');
  assert.equal(resolveNativeWorkspaceKind('opensearch'), 'elasticsearch');
  assert.equal(resolveNativeWorkspaceKind('memcached'), 'memcached');
  assert.equal(resolveNativeWorkspaceKind('rabbitmq'), 'kafka');
  for (const type of ['greenplum','timescaledb']) {
    assert.equal(jdbcDriverId(type), 'postgresql');
    assert.equal(initialSchemaName(type), 'public');
    assert.equal(usesEditorQuerySession(type, 'db', 'audit'), true);
  }
  assert.equal(canTransferTo('greenplum'), false);
  assert.equal(canTransferTo('timescaledb'), true);
  assert.equal(jdbcDriverId('percona'), 'mysql');
  for (const type of ['percona','tidb','oceanbase','mariadb']) {
    assert.equal(usesEditorQuerySession(type, 'db', ''), true);
  }
});

test('Memcached 统计缺项、零分母与多字节键边界', () => {
  assert.equal(cacheStats([]).usage, '—');
  const stats = (...keys) => cacheStats(keys.map(name => ({name})));
  assert.equal(stats('get_hits=0','get_misses=0').hitRate, '—');
  assert.equal(stats('get_hits=7','get_misses=3').hitRate, '70.0%');
  assert.equal(stats('bytes=5','limit_maxbytes=20').usage, '25.0%');
  assert.equal(validMemcachedKey('键'.repeat(83)+'a'), true);
  for (const key of ['', ' ', '键'.repeat(84), 'bad\nkey', 'ab\x7f']) assert.equal(validMemcachedKey(key), false);
});

test('快照按数值排序后未知项排末尾，按产品过滤且保留原顺序', () => {
  const rows = [{name:'x',messages_ready:null},{name:'y',messages_ready:2},{name:'z',messages_ready:13}];
  assert.deepEqual(metricRows(metricViews.queues,rows,'',false,'messages_ready',true).map(r=>r.name), ['z','y','x']);
  assert.deepEqual(metricRows(metricViews.queues,rows,'Y',true,'messages_ready',false), [rows[1]]);
  assert.equal(rows[0].name, 'x');
  assert.equal(metricViews.aliases.attention({is_write_index:'false'}), false);
  assert.equal(metricViews.aliases.attention({is_write_index:true}), true);
  assert.equal(metricViews.pools.attention({rejected:'2'}), true);
});

test('容器诊断不泄露环境、命令或无效时间，区分运行和退出', () => {
  const data = {State:'exited',ExitCode:137,OOMKilled:true,MemoryLimit:1073741824,NanoCPUs:500000000,Env:['API_KEY=secret'],Cmd:['secret'],FinishedAt:'0001-01-01T00:00:00Z'};
  const report = Object.fromEntries(dockerDiagnostics(data));
  assert.equal(report['退出码'],'137');
  assert.equal(report['内存上限'],'1024 MiB');
  assert.equal(report['CPU 配额'],'0.5 核');
  assert.equal(report['最近退出'],undefined);
  assert.doesNotMatch(JSON.stringify(report), /secret/);
  assert.equal(Object.fromEntries(dockerDiagnostics({...data,State:'running'}))['退出码'], undefined);
  assert.deepEqual(dockerEnvironment(data.Env,'api',false),['API_KEY=••••••']);
  assert.deepEqual(dockerEnvironment(data.Env,'secret',false),[]);
  assert.deepEqual(dockerEnvironment(data.Env,'key',true),data.Env);
});

test('隧道示例按转发方向和实际目标端口生成，通配监听映射到本机回环', () => {
  const ssh = {host:'server.test',user:'demo',port:2222,password:'private'};
  const rule = {kind:'local',listen_host:'0.0.0.0',listen_port:13306,target_host:'db',target_port:3306};
  const commands = overrides => Object.fromEntries(tunnelClientExamples({...rule,...overrides},ssh));
  assert.equal(tunnelClientAddress(rule),'127.0.0.1:13306');
  assert.match(commands().MySQL,/127.0.0.1 -P 13306/);
  assert.match(commands()['OpenSSH 转发'],/-L '0.0.0.0:13306:db:3306' demo@server.test/);
  assert.doesNotMatch(JSON.stringify(commands()),/private/);
  assert.match(commands({kind:'remote'})['OpenSSH 转发'],/-R /);
  const socks = commands({kind:'socks5',listen_host:'::'});
  assert.equal(socks['SOCKS5 代理'],'socks5h://[::1]:13306');
  assert.match(socks['OpenSSH 转发'],/-D /);
  assert.equal(commands({target_host:'bad;other'})['OpenSSH 转发'],undefined);
  assert.deepEqual(commands({listen_port:'1e2'}),{});
  assert.deepEqual(commands({listen_host:'-oBad'}),{});
});
