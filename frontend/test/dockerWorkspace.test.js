import test from 'node:test';
import assert from 'node:assert/strict';
import {
  clampDockerDetailWidth,
  containerKey,
  containerSearchText,
  inspectContainerWithRefresh,
  DEFAULT_DOCKER_DETAIL_WIDTH,
  dockerTransportLabel,
  dockerTransportOf,
  filterContainersByQuery,
  formatContainerCreated,
  isContainerRunning,
  MAX_DOCKER_DETAIL_WIDTH,
  MIN_DOCKER_DETAIL_WIDTH,
  usedCliFallback,
  visibleContainers
} from '../src/lib/dockerWorkspace.js';

test('完整 ID 区分短前缀相同的行，兼容旧列表和完整 ID 搜索', () => {
  const ID = 'f7b8c94ba30a';
  const a = { ID, FullID: ID + 'a'.repeat(52) };
  const b = { ID, FullID: ID + 'b'.repeat(52) };
  assert.equal(containerKey(a), a.FullID);
  assert.notEqual(containerKey(a), containerKey(b));
  assert.equal(containerKey({ id: ID }), ID);
  assert.deepEqual(filterContainersByQuery([a, b], b.FullID), [b]);
});

test('详情 404 时只对仍在列表里的原 ID 重试一次', async () => {
  const missing = 'docker: inspect container failed: 404 Not Found: {"message":"No such container: abc"}';
  const calls = [];
  const inspect = async id => {
    calls.push(id);
    if (calls.length === 1) throw missing;
    return { Name: 'web' };
  };
  const refresh = async () => [{ FullID: 'abc', Status: 'Exited (0)' }];
  const result = await inspectContainerWithRefresh('abc', inspect, refresh, () => true);
  assert.equal(result.Name, 'web');
  assert.deepEqual(calls, ['abc', 'abc']);
  let attempts = 0;
  await assert.rejects(inspectContainerWithRefresh('abc', async () => {
    attempts++;
    throw new Error(missing);
  }, refresh, () => true), /No such container/);
  assert.equal(attempts, 2);
});

test('原容器消失后不跟随同名新实例，刷新失败不误判删除', async () => {
  let attempts = 0;
  const inspect = async () => {
    attempts++;
    throw new Error('docker: Error: No such object: old');
  };
  for (const list of [[], [{ Name: 'web', FullID: 'new' }]]) {
    assert.equal(await inspectContainerWithRefresh('old', inspect, async () => list, () => true), null);
  }
  await assert.rejects(inspectContainerWithRefresh('old', inspect, async () => undefined, () => true), /No such object/);
  assert.equal(attempts, 3);
});

test('无关错误和过期的详情请求不触发自动重试', async () => {
  for (const msg of ['403 Forbidden', '404 page not found', 'connection refused']) {
    await assert.rejects(inspectContainerWithRefresh('x', async () => { throw new Error(msg); },
      () => assert.fail('不应刷新'), () => true), { message: msg });
  }
  let current = true;
  let attempts = 0;
  await assert.rejects(inspectContainerWithRefresh('x', async () => {
    attempts++;
    throw new Error('No such container: x');
  }, async () => {
    current = false;
    return [{ ID: 'x' }];
  }, () => current), /No such container/);
  assert.equal(attempts, 1);
});

test('dockerTransportOf 读取 metadata 并有合理回退', () => {
  assert.equal(dockerTransportOf({ metadata: { transport: 'SSH' } }), 'ssh');
  assert.equal(dockerTransportOf({ metadata: { ssh_connection_id: 'x' } }), 'ssh');
  assert.equal(dockerTransportOf({ host: '10.0.0.1' }), 'tcp');
  assert.equal(dockerTransportOf({}), 'local');
  assert.equal(dockerTransportLabel({ metadata: { transport: 'tcp' } }), 'TCP');
});

test('isContainerRunning / visibleContainers', () => {
  const list = [
    { ID: 'a', Status: 'Up 2 hours' },
    { ID: 'b', Status: 'Exited (0) 3 days ago' }
  ];
  assert.equal(isContainerRunning(list[0]), true);
  assert.equal(isContainerRunning(list[1]), false);
  assert.deepEqual(visibleContainers(list, true).map((c) => c.ID), ['a']);
  assert.equal(visibleContainers(list, false).length, 2);
});

test('isContainerRunning 识别 Inspect 形态的详情（State/Status 为 running）', () => {
  assert.equal(isContainerRunning({ ID: 'a', Name: 'web', State: 'running', Status: 'running' }), true);
  assert.equal(isContainerRunning({ State: 'Running' }), true);
  assert.equal(isContainerRunning({ State: 'exited', Status: 'exited' }), false);
  assert.equal(isContainerRunning({ State: 'paused', Status: 'paused' }), false);
  assert.equal(isContainerRunning({ State: 'restarting', Status: 'restarting' }), false);
  assert.equal(isContainerRunning(null), false);
});

test('formatContainerCreated 与 usedCliFallback', () => {
  assert.equal(formatContainerCreated(0), '-');
  assert.match(formatContainerCreated(1700000000), /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/);
  assert.equal(usedCliFallback([{ via: 'cli' }]), true);
  assert.equal(usedCliFallback([{}]), false);
});

test('clampDockerDetailWidth 默认与硬限', () => {
  assert.equal(DEFAULT_DOCKER_DETAIL_WIDTH, 420);
  assert.equal(MIN_DOCKER_DETAIL_WIDTH, 320);
  assert.equal(MAX_DOCKER_DETAIL_WIDTH, 720);
  assert.equal(clampDockerDetailWidth(Number.NaN, 1000), 420);
  assert.equal(clampDockerDetailWidth(200, 1000), 320);
  assert.equal(clampDockerDetailWidth(900, 2000), 720);
  assert.equal(clampDockerDetailWidth(500, 1000), 500);
});

test('clampDockerDetailWidth 受主区 55% 约束', () => {
  // 1000 * 0.55 = 550 → 900 硬夹 720 后再受 55% 约束
  assert.equal(clampDockerDetailWidth(900, 1000), 550);
  // 800 * 0.55 = 440 → 上限 440
  assert.equal(clampDockerDetailWidth(600, 800), 440);
  // 500 * 0.55 = 275 → 与 MIN 取大得 320，宽度 400 被夹到 320
  assert.equal(clampDockerDetailWidth(400, 500), 320);
  // mainWidth 无效时仅硬限
  assert.equal(clampDockerDetailWidth(600, 0), 600);
  assert.equal(clampDockerDetailWidth(600, Number.NaN), 600);
});

test('filterContainersByQuery 空串不过滤；大小写不敏感子串', () => {
  const list = [
    { ID: 'abc123def456', Name: 'web', Image: 'nginx:latest', Status: 'Up 1h', Ports: '80:80/tcp', Created: 1700000000 },
    { ID: 'fff111aaa222', Name: 'db', Image: 'postgres:15', Status: 'Exited (0)', Ports: '', Created: 0 },
  ];
  assert.equal(filterContainersByQuery(list, '').length, 2);
  assert.equal(filterContainersByQuery(list, '  ').length, 2);
  assert.deepEqual(filterContainersByQuery(list, 'NGINX').map((c) => c.Name), ['web']);
  assert.deepEqual(filterContainersByQuery(list, 'exited').map((c) => c.Name), ['db']);
  assert.deepEqual(filterContainersByQuery(list, '80:80').map((c) => c.Name), ['web']);
  assert.deepEqual(filterContainersByQuery(list, 'abc123').map((c) => c.Name), ['web']);
  // Created 展示串可命中（与 formatContainerCreated 一致）
  const created = formatContainerCreated(1700000000);
  assert.deepEqual(filterContainersByQuery(list, created.slice(0, 10)).map((c) => c.Name), ['web']);
  assert.equal(filterContainersByQuery(list, 'no-such').length, 0);
  assert.ok(containerSearchText(list[0]).toLowerCase().includes('nginx'));
});

test('visibleContainers + filterContainersByQuery 组合：仅运行中再搜索', () => {
  const list = [
    { ID: 'a', Name: 'web', Status: 'Up 1h', Image: 'nginx' },
    { ID: 'b', Name: 'web-old', Status: 'Exited (0)', Image: 'nginx' },
  ];
  const running = visibleContainers(list, true);
  assert.deepEqual(filterContainersByQuery(running, 'nginx').map((c) => c.ID), ['a']);
  assert.deepEqual(filterContainersByQuery(running, 'web-old').map((c) => c.ID), []);
});
