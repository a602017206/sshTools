import test from 'node:test';
import assert from 'node:assert/strict';
import { redisLines, recordCommand, redisEditorContext, redisSuggestions, describeCommand, renderRedisReply } from '../src/lib/redisConsole.js';
import { runSeries, esPaths, esHint } from '../src/lib/operationSeries.js';
import { nextKafkaOffset, partitionHealth } from '../src/lib/messageDebug.js';
import { filterLogLines } from '../src/lib/dockerLogs.js';
import { tunnelDiagnostics } from '../src/lib/tunnelRules.js';

test('队列顺序执行，失败不影响后续，停止时保留已完成结果', async () => {
  const calls = [];
  let last;
  const results = await runSeries([1,2,3,4], async item => {
    calls.push(item);
    if (item === 2) throw new Error('失败详情');
    return String(item);
  }, rows => {last = rows;}, () => calls.length === 3);
  assert.deepEqual(calls,[1,2,3]);
  assert.deepEqual(last.map(r => r.state), ['success','error','success','skipped']);
  assert.equal(results[1].text,'失败详情');
  assert.equal(results[2].text,'3');
  assert.ok(results[0].ms >= 0);
});

test('ES 按当前索引提示路径和读写用途', () => {
  const paths = esPaths([{name:'orders'}]);
  assert.ok(paths.includes('/orders/_mapping') && paths.includes('/_cluster/health'));
  assert.match(esHint('GET','/orders/_search?size=12'),/查询文档/);
  assert.match(esHint('PUT','/orders/_doc/a'),/修改/);
});

test('Kafka 位点按十进制精确前进并检查同步状态', () => {
  assert.equal(nextKafkaOffset([{offset:'2'},{offset:'9223372036854775806'}]),'9223372036854775807');
  assert.equal(nextKafkaOffset([{offset:'9223372036854775807'}]),'');
  assert.equal(nextKafkaOffset([]),'');
  assert.equal(partitionHealth({leader:-1}),'无 Leader');
  assert.equal(partitionHealth({leader:0,replicas:[0,2],isr:[2,0]}),'同步正常');
  assert.equal(partitionHealth({leader:0,replicas:[0,2],isr:[0]}),'副本未同步');
});

test('容器日志上下文合并相邻区间，区分大小写和级别', () => {
  const log = 'pre\nWARN Foo\nwarn foo\nx\ny\nz\nWARN foo\nDEBUG';
  assert.deepEqual(filterLogLines(log,'foo','warn',1,true),{
    text:'WARN Foo\nwarn foo\nx\n···\nz\nWARN foo\nDEBUG',count:2
  });
  assert.equal(filterLogLines(log,'foo','warn',1).count,3);
  assert.equal(filterLogLines(log,'','debug').text,'DEBUG');
});

test('隧道冲突按监听侧区分，包含通配地址和错误提示', () => {
  const row = (id,kind,listen_host,error) => ({rule:{id,name:id,kind,listen_port:8000,listen_host},error});
  const warnings = tunnelDiagnostics([row('a','local','0.0.0.0'),row('b','socks5','127.0.0.1'),
    row('c','remote','127.0.0.1','address already in use')]);
  assert.match(warnings.get('a').join(' '),/所有接口/);
  assert.match(warnings.get('b')[0],/「a」冲突/);
  assert.equal(warnings.get('c').length,1);
  assert.match(warnings.get('c')[0],/服务器端口 8000/);
});

test('CLI 按行拆分，保留空值、JSON、分号和逗号，未知命令需要确认', () => {
  const cmd = `SET "a  b" '{"tag":"foo, bar;#"}'`;
  const rows = redisLines(' # 注释\r\n\n'+cmd+'\r\nGET "a  b"\nECHO ""\nFOO');
  assert.equal(rows[0].command,cmd);
  assert.deepEqual(rows.map(r=>r.write),[true,false,false,true]);
  assert.throws(()=>redisLines('PING\n'.repeat(51)),/50/);
  assert.equal(describeCommand('  xRange key - +').label,'XRANGE');
  assert.ok(redisSuggestions('hg',[]).some(o=>o.label==='HGET'));
  assert.equal(redisSuggestions('GET a',[{name:'a b'}])[0].apply,'"a b"');
  assert.ok(redisSuggestions('SCAN 0 ',[]).some(o=>o.label==='COUNT'));
  assert.equal(redisSuggestions('SET foo ',[{name:'abc'}]).length,0);
});

test('CLI 历史去重、隔离逻辑库，敏感命令不进入历史或助手上下文', () => {
  const text = 'AUTH private\n  HELLO 3 AUTH a b\nACL SETUSER demo\nGET key';
  let history = [];
  assert.throws(() => redisLines(text),/整批未执行/);
  assert.throws(() => redisLines('select 3\nDEL key'),/整批未执行/);
  for (const line of text.split('\n')) history = recordCommand(history,'0',redisLines(line)[0]);
  const get = redisLines('GET key')[0];
  history = recordCommand(history,'1',get);
  history = recordCommand(history,'0',get);
  assert.deepEqual(history,[{database:'0',command:'GET key'},{database:'1',command:'GET key'}]);
  assert.equal(redisEditorContext(text),'GET key');
  for (let i=0;i<110;i++) history = recordCommand(history,'1',redisLines('GET '+i)[0]);
  assert.equal(history.length,100);
});

test('CLI 结果区分不存在和空字符串，精确显示整数', () => {
  assert.equal(renderRedisReply('{"result":null}'),'(nil)');
  assert.equal(renderRedisReply('{"result":""}'),'""');
  assert.equal(renderRedisReply('{"result":9223372036854775807}'),'9223372036854775807');
  assert.equal(renderRedisReply('{"result":"plain"}'),'plain');
});
