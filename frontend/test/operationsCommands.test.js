import assert from 'node:assert/strict';
import test from 'node:test';
import { operationsCommands, commandSystems, commandPreview, initialCommandSystem } from '../src/lib/operationsCommands.js';

test('内置操作按平台和用途检索，收藏不跨平台', () => {
  assert.equal(initialCommandSystem(false, 'MacIntel'), 'Linux');
  assert.equal(initialCommandSystem(true, 'MacIntel'), 'macOS');
  assert.equal(initialCommandSystem(true, 'Win32'), 'PowerShell');
  for (const system of Object.keys(commandSystems)) {
    const entries = operationsCommands(system);
    assert.equal(new Set(entries.map(item => item.id)).size, entries.length);
    for (const item of entries) {
      const command = commandPreview(item, item.parameter?.example);
      assert.ok(command);
      assert.doesNotMatch(command, /[\r\n]|\{n\}/);
    }
    for (const keyword of ['端口', '硬件型号', '显卡']) assert.ok(operationsCommands(system, '', keyword).length);
  }
  assert.equal(operationsCommands('Linux', '进程', '系统信号')[0].command, 'kill -l');
  assert.equal(operationsCommands('Linux', '收藏', 'GPU', ['Linux/gpu']).length, 1);
  assert.equal(operationsCommands('macOS', '收藏', '', ['Linux/gpu']).length, 0);
});

test('端口和 PID 只能是有效范围内的数字，禁止自动提交或注入控制符', () => {
  const port = operationsCommands('Linux')[0];
  assert.equal(commandPreview(port, '08080'), "ss -lntup 'sport = :8080'");
  assert.ok(commandPreview(port, '65535'));
  for (const value of ['','0','-2','65536','1e3','22; id','22\n','3\r','4\x1b']) {
    assert.equal(commandPreview(port, value), '');
  }
  assert.equal(commandPreview({ command: 'foo\n' }), '');
  assert.equal(commandPreview(operationsCommands('Linux', '', '进程信号掩码')[0], '0'), '');
});
