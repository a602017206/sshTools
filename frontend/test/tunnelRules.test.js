import { test } from 'node:test';
import assert from 'node:assert/strict';

import {
  buildTunnelRulesPayload,
  newTunnelRule,
  ruleNeedsTarget,
  tunnelListenAddress,
  tunnelRuleStatusText,
  tunnelRulesFromAsset,
  tunnelStatusText,
  validateTunnelRules
} from '../src/lib/tunnelRules.js';

test('新增默认规则按类型给出合理初始值', () => {
  const local = newTunnelRule('local');
  assert.equal(local.kind, 'local');
  assert.equal(local.listen_host, '127.0.0.1');
  assert.equal(local.target_host, '127.0.0.1');
  assert.ok(local.id.length > 0);

  const socks = newTunnelRule('socks5');
  assert.equal(socks.target_host, '');
  assert.equal(ruleNeedsTarget('socks5'), false);
  assert.equal(ruleNeedsTarget('remote'), true);
});

test('合法规则通过校验', () => {
  const rules = [
    { id: 'a', kind: 'local', name: '数据库', listen_host: '127.0.0.1', listen_port: '13306', target_host: '127.0.0.1', target_port: '3306' },
    { id: 'b', kind: 'socks5', name: '代理', listen_host: '127.0.0.1', listen_port: '1080', target_host: '', target_port: '' }
  ];
  assert.equal(validateTunnelRules(rules), '');
});

test('校验拒绝空集合、越界端口、缺字段与重复监听', () => {
  assert.match(validateTunnelRules([]), /至少需要一条/);

  const base = { id: 'a', kind: 'local', name: 'x', listen_host: '127.0.0.1', listen_port: '13306', target_host: '127.0.0.1', target_port: '3306' };
  assert.match(validateTunnelRules([{ ...base, listen_port: '70000' }]), /监听端口/);
  assert.match(validateTunnelRules([{ ...base, listen_port: '0' }]), /监听端口/);
  assert.match(validateTunnelRules([{ ...base, name: '  ' }]), /缺少名称/);
  assert.match(validateTunnelRules([{ ...base, target_host: '' }]), /缺少目标地址/);
  assert.match(validateTunnelRules([{ ...base, target_port: '' }]), /目标端口/);
  assert.match(
    validateTunnelRules([base, { ...base, id: 'b', kind: 'socks5', name: '代理', target_host: '', target_port: '' }]),
    /监听地址重复/
  );
});

test('保存负载把端口转成数字且 SOCKS5 不带目标', () => {
  const payload = buildTunnelRulesPayload([
    { id: 'a', kind: 'local', name: ' 数据库 ', listen_host: '127.0.0.1', listen_port: '13306', target_host: '127.0.0.1', target_port: '3306' },
    { id: 'b', kind: 'socks5', name: '代理', listen_host: '127.0.0.1', listen_port: '1080', target_host: '1.2.3.4', target_port: '80' }
  ]);
  assert.equal(payload[0].listen_port, 13306);
  assert.equal(payload[0].name, '数据库');
  assert.equal(payload[1].target_host, '');
  assert.equal(payload[1].target_port, 0);
});

test('编辑回填把数字端口转成字符串', () => {
  const rules = tunnelRulesFromAsset({
    tunnel_rules: [{ id: 'a', kind: 'socks5', name: '代理', listen_host: '127.0.0.1', listen_port: 1080 }]
  });
  assert.equal(rules.length, 1);
  assert.equal(rules[0].listen_port, '1080');
  assert.equal(rules[0].target_port, '');
});

test('状态文案区分未运行、运行与连接中断', () => {
  assert.equal(tunnelStatusText(null), '未获取到状态');
  assert.equal(tunnelStatusText({ running: false }), '未运行');
  assert.equal(
    tunnelStatusText({ running: true, connected: true, rules: [{ running: true }, { running: false }] }),
    '运行中 · 1/2 条规则在转发'
  );
  assert.equal(tunnelStatusText({ running: true, connected: false, rules: [] }), '连接中断 · 0/0 条规则在转发');
});

test('规则状态与监听地址展示', () => {
  assert.equal(tunnelRuleStatusText({ running: true }), '转发中');
  assert.equal(tunnelRuleStatusText({ running: false }), '已停止');
  assert.equal(tunnelRuleStatusText({ running: false, error: '端口被占用' }), '错误：端口被占用');
  assert.equal(tunnelListenAddress({ listen_host: '127.0.0.1', listen_port: 13306 }), '127.0.0.1:13306');
  assert.equal(tunnelListenAddress({ listen_port: 1080 }), '127.0.0.1:1080');
});
