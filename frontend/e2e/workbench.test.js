// 在内存中编译真实的生产前端。每个场景使用独立存储和模拟 Wails 接口，不访问已保存的资产。
import { after, before, test } from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';
import { build } from 'vite';

let browser;
const assets = new Map();
const origin = 'http://workbench.invalid';

before(async () => {
  const result = await build({ logLevel: 'error', build: { write: false } });
  for (const file of result.output) {
    assets.set('/' + file.fileName, file.type === 'asset' ? Buffer.from(file.source) : file.code);
  }
  const executablePath = process.env.CHROME_PATH;
  browser = await chromium.launch(executablePath ? { executablePath } : { channel: 'chrome' });
});
after(async () => browser?.close());

function scenario(name, run) {
  test(name, { timeout: 60000 }, async (t) => {
    const p = await browser.newPage({ viewport: { width: 1360, height: 790 }, serviceWorkers: 'block' });
    t.after(() => p.context().close());
    const errors = [];
    p.on('pageerror', (error) => errors.push(error.message));
    p.setDefaultTimeout(6000);
    await p.context().route('**/*', (route) => {
      const url = new URL(route.request().url());
      if (url.origin !== origin) return route.abort();
      const path = url.pathname === '/' ? '/index.html' : url.pathname;
      if (path === '/icon.svg') return route.fulfill({ status: 204 });
      if (!assets.has(path)) {
        errors.push('缺少资源 ' + path);
        return route.abort();
      }
      const types = {
        html: 'text/html; charset=utf-8',
        js: 'text/javascript',
        css: 'text/css',
        svg: 'image/svg+xml',
      };
      return route.fulfill({
        body: assets.get(path),
        contentType: types[path.split('.').pop()] || 'application/octet-stream',
      });
    });
    const start = () => p.goto(origin, { waitUntil: 'domcontentloaded' });
    const click = (name) => p.getByRole('button', { name, exact: true }).last().click();
    await run(p, start, click);
    assert.deepEqual(errors, []);
  });
}

async function mockTerminals(p) {
  await p.addInitScript(() => {
    const events = {};
    window.calls = [];
    window.locals = [];
    window.go = {
      main: {
        App: {
          GetSettings: async () => ({ theme_mode: 'light', sidebar_width: 245 }),
          GetConnections: async () => [
            { id: 'ssh', type: 'ssh', name: '应用服务器', host: 'dev.example', username: 'demo', port: 22 },
          ],
          GetAssets: async () => [],
          ConnectLocalShell: async (id) => {
            window.locals.push(id);
            events['local:output:' + id]?.(btoa('dev@server ~ $ '));
          },
          ResizeLocalShell: async () => {},
          SendLocalShellData: async (id, cmd) => window.calls.push([id, cmd]),
        },
      },
    };
    window.runtime = {
      EventsOnMultiple: (name, fn) => {
        events[name] = fn;
        return () => {};
      },
      EventsOff: () => {},
    };
  });
}

scenario('SSH 分屏聚焦、命令收藏及手动填入', async (p, start, click) => {
  await mockTerminals(p);
  await start();
  await p.getByText('SSH 工作台').first().waitFor();
  await click('命令提示');
  await p.getByPlaceholder('搜索用途、命令或工具名…').fill('信号');
  assert(await p.getByText('系统信号列表').isVisible());
  await p.keyboard.press('Escape');
  await click('＋ 本地终端');
  await p.waitForFunction(() => window.locals.length === 1);
  await click('再开一个');
  await p.waitForFunction(() => window.locals.length === 2);
  await p.getByLabel('选择分屏会话').selectOption({ index: 1 });
  await p.locator('.split-grip').waitFor();
  await p.locator('.second-pane').click();
  await click('命令提示');
  await p.getByLabel('命令系统').selectOption('Linux');
  const port = p.getByLabel('端口', { exact: true });
  await port.fill('3306');
  await click('收藏 查看端口占用');
  await click('收藏');
  await click('填入终端');
  await p.waitForFunction(() => window.calls.length === 1);
  assert.deepEqual(await p.evaluate(() => calls), [
    [await p.evaluate(() => locals[0]), "ss -lntup 'sport = :3306'"],
  ]);
  await click('上下排列');
  await click('退出分屏');
  await p.evaluate(() =>
    window.dispatchEvent(new CustomEvent('app:appearance-updated', { detail: { hide_ops_commands: true } })),
  );
  assert.equal(await p.locator('.command-trigger').count(), 0);
});

scenario('MySQL 跨库查询、变量批次、当前语句、表格与选库失败', async (p, start, click) => {
  await p.addInitScript(() => {
    const asset = {
      id: 'mysql',
      type: 'database',
      name: '测试连接',
      user: 'test',
      host: 'example.invalid',
      port: 3306,
      metadata: { domain: 'database', db_type: 'mysql', database: '' },
      tags: [],
    };
    window.calls = [];
    window.opened = [];
    window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} };
    window.go = {
      main: {
        App: {
          GetSettings: async () => ({ theme_mode: 'light', sidebar_width: 260 }),
          GetConnections: async () => [asset],
          GetConnection: async () => asset,
          GetAssets: async () => [],
          HasPassword: async () => true,
          GetPassword: async () => 'test',
          TestDatabaseConnectionWithOptions: async () => {},
          ConnectDatabaseWithOptions: async (id) => {
            window.dbid = id;
          },
          ListDatabases: async () => ['demo', 'backup'],
          ListDatabaseObjects: async () => ['player'],
          ListDatabaseTablesInDatabase: async () => ['player'],
          GetTableSchemaInSchema: async () => ({ columns: [{ name: 'id', type: 'int' }] }),
          OpenDatabaseQuerySession: async (id, db, schema) => {
            opened.push([id, db, schema]);
            if (db === 'denied') throw '未能切换到数据库';
            return 'query-' + opened.length;
          },
          ExecuteDatabaseQuery: async (id, sql) => {
            calls.push([id, sql]);
            if (id === dbid && !sql.includes('demo')) throw 'No database selected';
            return JSON.stringify(
              sql.startsWith('SET') ? { affected: 0 } : { columns: ['id'], rows: [['77']] },
            );
          },
          CloseDatabase: async () => {},
        },
      },
    };
  });
  await start();
  await p.locator('.ops-group-row').first().click();
  await p.locator('.ops-asset-row').filter({ hasText: '测试连接' }).first().dblclick();
  await p.waitForFunction(() => window.dbid);
  const dispatch = async (name, opts) =>
    p.evaluate(
      ([name, opts]) =>
        window.dispatchEvent(
          new CustomEvent('database:' + name, { detail: { sessionId: dbid, schemaName: '', ...opts } }),
        ),
      [name, opts],
    );
  const editor = p.locator('.terminal-wrapper.active .cm-content').last();
  const run = async () =>
    p.locator('.terminal-wrapper.active').getByRole('button', { name: '运行', exact: true }).last().click();
  const check = async (n) => {
    await p.waitForFunction((n) => calls.filter((c) => c[0].startsWith('query-')).length >= n, n);
    return p.evaluate(() => [opened, calls.filter((c) => c[0].startsWith('query-'))]);
  };
  const sql =
    "SET @my_email = 'test@example.invalid';\nSELECT id INTO @my_id FROM player WHERE email = @my_email LIMIT 1;\nSELECT @my_id;";
  await dispatch('new-query', { databaseName: 'demo', initialQuery: sql });
  await editor.waitFor();
  await run();
  let [opened, calls] = await check(3);
  assert.deepEqual(opened, [['db-mysql', 'demo', '']]);
  assert.deepEqual(
    calls.map((c) => c[0]),
    ['query-1', 'query-1', 'query-1'],
  );
  assert.deepEqual(
    calls.map((c) => c[1]),
    sql
      .split(';')
      .slice(0, 3)
      .map((s) => s.trim()),
  );
  assert.equal(await p.locator('nav[aria-label="SQL 执行结果"]:visible button').count(), 3);
  await editor.locator('.cm-line').nth(1).click();
  await p
    .locator('.terminal-wrapper.active')
    .getByRole('button', { name: '运行当前语句', exact: true })
    .click();
  [opened, calls] = await check(4);
  assert.equal(calls[3][0], 'query-1');
  assert.match(calls[3][1], /^SELECT id INTO/);

  await p.locator('.terminal-wrapper.active').getByRole('button', { name: '查询库' }).click();
  await p.getByLabel('收藏名称').fill('按邮箱查找');
  await p.getByText('收藏当前 SQL', { exact: false }).click();
  await p.getByText('按邮箱查找', { exact: true }).waitFor();
  await p.getByText('在新查询中打开').click();
  await p.waitForFunction(() => document.querySelectorAll('.cm-content').length === 2);
  assert.equal(await p.evaluate(() => window.calls.length), 4);
  assert.equal(await p.evaluate(() => window.opened.length), 1);
  await editor.click();
  await p.keyboard.press('ControlOrMeta+a');
  await p.keyboard.insertText('SELECT 99;');
  await p.locator('.terminal-wrapper.active').getByRole('button', { name: '查询库' }).click();
  await p.getByRole('button', { name: /^收藏 · 1/ }).click();
  await click('更新收藏');
  await click('确认更新');
  await p.locator('.library pre').getByText('SELECT 99;', { exact: true }).waitFor();
  assert.equal(await p.evaluate(() => window.calls.length), 4);
  await p.keyboard.press('Escape');
  await dispatch('new-query', { databaseName: 'backup', initialQuery: 'SELECT DATABASE();' });
  await p.getByText('测试连接 / backup', { exact: true }).waitFor();
  await run();
  [opened, calls] = await check(5);
  assert.deepEqual(opened[1], ['db-mysql', 'backup', '']);
  assert.equal(calls[4][0], 'query-2');

  await dispatch('table-select', { databaseName: 'demo', tableName: 'player' });
  await p.locator('.terminal-wrapper.active').getByRole('button', { name: '编辑 SQL', exact: true }).click();
  await editor.click();
  await p.keyboard.press('ControlOrMeta+a');
  await p.keyboard.insertText('SELECT id FROM player;');
  await run();
  [opened, calls] = await check(6);
  assert.deepEqual(opened[2], ['db-mysql', 'demo', '']);
  assert.equal(calls[5][0], 'query-3');
  assert.match(calls[5][1], /^SELECT id FROM player/);

  const write =
    'INSERT INTO example (id) WITH RECURSIVE seq AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM seq WHERE n < 3) SELECT n FROM seq;';
  await dispatch('new-query', { databaseName: 'demo', initialQuery: sql + '\n' + write });
  await editor.locator('.cm-line').last().waitFor();
  await editor.click();
  await p.keyboard.press('ControlOrMeta+a');
  await run();
  [opened, calls] = await check(10);
  assert.equal(calls[9][1], write.slice(0, -1));
  assert.equal(calls[9][0], 'query-4');
  await dispatch('new-query', { databaseName: 'denied', initialQuery: sql });
  await p.getByText('测试连接 / denied', { exact: true }).waitFor();
  await run();
  await p
    .locator('.terminal-wrapper.active')
    .getByText(/未能切换到数据库/)
    .first()
    .waitFor();
  assert.equal((await check(10))[1].length, 10);
});

scenario('容器完整 ID、重试、过期响应、环境变量遮盖和日志', async (p, start, click) => {
  await p.addInitScript(() => {
    const asset = {
      id: 'dock',
      type: 'docker',
      name: '测试容器',
      tags: [],
      metadata: { domain: 'docker', transport: 'ssh', ssh_connection_id: 'test-ssh' },
    };
    const row = (prefix, suffix, Name) => ({
      ID: prefix,
      FullID: prefix + suffix.repeat(52),
      Name,
      Image: 'nginx',
      Status: 'Up About a minute',
      Created: 1700000000,
    });
    const a = row('f7b8c94ba30a', '1', 'beautiful_pike'),
      b = row('f7b8c94ba30a', '2', 'api');
    window.rows = [a, b];
    window.calls = [];
    window.mode = 'ok';
    window.go = {
      main: {
        App: {
          GetSettings: async () => ({ theme_mode: 'light', sidebar_width: 260 }),
          GetConnections: async () => [asset],
          GetConnection: async () => asset,
          GetAssets: async () => [],
          HasPassword: async () => false,
          ConnectDocker: async () => {},
          ListDockerContainers: async (s, all) => {
            calls.push(['list', all]);
            return rows.slice();
          },
          GetDockerContainerLogs: async (s, id) => {
            calls.push(['logs', id]);
            return 'log text';
          },
          InspectDockerContainer: async (s, id) => {
            calls.push(['inspect', id]);
            const missing =
              'docker: inspect container failed: 404 Not Found: {"message":"No such container: ' + id + '"}';
            if (mode === 'gone') {
              window.rows = [];
              throw missing;
            }
            if (mode === 'replace') {
              window.rows = [row(a.ID, '3', a.Name), b];
              throw missing;
            }
            if (mode === 'transient') {
              window.mode = 'ok';
              throw missing;
            }
            if (mode === 'denied') throw '403 Forbidden';
            if (mode === 'delay') {
              window.mode = 'ok';
              await new Promise((res, rej) => {
                window.rejectOld = () => rej(missing);
              });
            }
            const entry = rows.find((r) => r.FullID === id);
            if (!entry) throw missing;
            return {
              ...entry,
              Status: 'running',
              State: 'running',
              NetworkMode: 'bridge',
              Health: 'unhealthy',
              RestartCount: 4,
              MemoryLimit: 1073741824,
              NanoCPUs: 500000000,
              Env: ['API_KEY=maskedValue', 'LANG=zh_CN'],
            };
          },
        },
      },
    };
    window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} };
  });
  await start();
  await p.getByText('默认分组', { exact: true }).first().click();
  await p.locator('.ops-asset-row').filter({ hasText: '测试容器' }).first().dblclick();
  const row = (name) => p.locator('.docker-table tbody tr').filter({ hasText: name });
  const a = row('beautiful_pike'),
    b = row('api');
  const ready = async (name) => {
    await p.locator('.docker-kv').first().waitFor();
    assert.equal(await p.locator('.docker-detail-name').textContent(), name);
  };
  const mode = (m) =>
    p.evaluate((m) => {
      window.mode = m;
      window.calls = [];
    }, m);
  const calls = () => p.evaluate(() => window.calls);
  await a.locator('.docker-more').click();
  await p.getByText('详情', { exact: true }).last().click();
  await ready('beautiful_pike');
  assert.deepEqual(await calls(), [
    ['list', true],
    ['inspect', 'f7b8c94ba30a' + '1'.repeat(52)],
  ]);
  await b.click();
  await ready('api');

  assert.match(await p.locator('.docker-detail').innerText(), /1024 MiB/);
  await p.getByText(/环境变量（/).click();
  await p.getByLabel('筛选变量名').fill('api');
  assert.equal(await p.getByText('API_KEY=maskedValue').count(), 0);
  assert.equal(await p.getByText('API_KEY=••••••').count(), 1);
  await p.getByLabel('显示值').check();
  await p.getByText('API_KEY=maskedValue').waitFor();
  await p.getByLabel('显示值').uncheck();

  await mode('transient');
  await a.click();
  await ready('beautiful_pike');
  assert.deepEqual(
    (await calls()).map((r) => r[0]),
    ['inspect', 'list', 'inspect'],
  );
  await mode('denied');
  await b.click();
  await p
    .getByText(/403 Forbidden/)
    .first()
    .waitFor();
  assert.equal(await p.getByText(/403 Forbidden/).count(), 1);
  assert.equal((await calls()).length, 1);
  assert.equal(await p.locator('.docker-detail-name').textContent(), 'api');
  await mode('ok');
  await p.getByText('重新加载详情').click();
  await ready('api');

  await mode('delay');
  await a.click();
  await p.waitForFunction(() => !!window.rejectOld);
  await b.click();
  await ready('api');
  await p.evaluate(() => window.rejectOld());
  await ready('api');
  assert.equal((await calls()).length, 2);
  await mode('replace');
  await a.click();
  await p.locator('.docker-notice').waitFor();
  assert.equal(await p.locator('.docker-detail-name').count(), 0);
  assert.deepEqual(
    (await calls()).map((r) => r[0]),
    ['inspect', 'list'],
  );
  await mode('ok');
  await a.click();
  await ready('beautiful_pike');
  assert.equal((await calls())[0][1], 'f7b8c94ba30a' + '3'.repeat(52));

  await mode('delay');
  await b.click();
  await p.waitForFunction(() => window.mode === 'ok');
  await b.click();
  await ready('api');
  await p.evaluate(() => window.rejectOld());
  await p.locator('.docker-detail-tab').filter({ hasText: '日志' }).click();
  await p.getByText('log text', { exact: true }).waitFor();
  assert.deepEqual(
    await calls(),
    ['inspect', 'inspect', 'logs'].map((method) => [method, 'f7b8c94ba30a' + '2'.repeat(52)]),
  );

  await mode('gone');
  await b.click();
  await p.getByText('没有容器', { exact: true }).waitFor();
  assert.match(await p.locator('.docker-notice').textContent(), /api 已不存在/);
  assert.equal(await p.locator('.docker-detail-name').count(), 0);
});

async function mockServices(p, start) {
  await p.addInitScript(() => {
    const assets = [
      ['memcached', 11211, 'cache'],
      ['opensearch', 9200, 'search'],
      ['elasticsearch', 9200, 'search'],
      ['redis', 6379, 'cache'],
      ['rabbitmq', 5672, 'mq'],
      ['kafka', 9092, 'mq'],
      ['rocketmq', 9876, 'mq'],
      ['keydb', 6379, 'cache'],
      ['valkey', 6379, 'cache'],
    ].map(([id, port, domain]) => ({
      id,
      type: 'database',
      name: 'test-' + id,
      user: '',
      host: 'example.invalid',
      port,
      auth_type: 'none',
      metadata: { domain, db_type: id },
      tags: [],
    }));
    const sessions = {};
    window.calls = [];
    const queues = Array.from({ length: 45 }, (_, i) => ({
      name: 'orders-' + i,
      messages: i,
      messages_ready: i,
      consumers: i === 2 ? null : 2,
      node: 'local',
      state: 'running',
      type: 'quorum',
    }));
    window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} };
    window.go = {
      main: {
        App: {
          GetSettings: async () => ({ theme_mode: 'light', sidebar_width: 260 }),
          GetConnections: async () => assets,
          GetConnection: async (id) => assets.find((a) => a.id === id),
          GetAssets: async () => [],
          HasPassword: async () => false,
          GetPassword: async () => '',
          TestNativeDatabaseConnection: async () => {},
          ConnectNativeDatabase: async (id, h, port, u, p, t) => {
            sessions[id] = t;
          },
          ListNativeDatabaseChildResources: async (id, db) => [{ name: 'sample-key', key_type: 'string' }],
          ListNativeDatabaseResources: async (id) =>
            (
              ({
                valkey: ['0'],
                redis: ['0'],
                elasticsearch: ['logs-1'],
                keydb: ['0'],
                memcached: ['get_hits=30', 'get_misses=10', 'curr_items=5', 'bytes=33', 'limit_maxbytes=100'],
                rabbitmq: ['orders-0'],
                kafka: ['events'],
                rocketmq: ['events'],
                opensearch: ['logs-1'],
              })[sessions[id]] || []
            ).map((name) => ({ name })),
          DescribeNativeDatabaseResource: async (id, pr, name) => ({
            summary: name + ' 详情',
            content: JSON.stringify({
              partitions: [{ id: 0 }, { id: 1 }],
              queues: [
                { brokerName: 'a', queueId: 0 },
                { brokerName: 'b', queueId: 1 },
              ],
            }),
          }),
          DescribeNativeDatabaseSession: async (id) => {
            if (sessions[id] === 'rabbitmq') window.reads = (window.reads || 0) + 1;
            if (window.rejectNext) {
              window.rejectNext = false;
              throw new Error('管理接口暂不可用');
            }
            if (sessions[id] === 'redis') {
              const info = [
                '# Server', 'redis_version:7.4.1', 'role:master', 'run_id:demo', 'uptime_in_days:42',
                'connected_clients:126', 'blocked_clients:0', 'maxclients:10000',
                'used_memory:1837045600', 'used_memory_peak:2278465000', 'maxmemory:4294967296',
                'maxmemory_policy:allkeys-lru', 'instantaneous_ops_per_sec:12480', 'total_commands_processed:38721236',
                'instantaneous_input_kbps:426.5', 'instantaneous_output_kbps:837.6', 'mem_fragmentation_ratio:1.23',
                'evicted_keys:23', 'keyspace_hits:623164', 'keyspace_misses:17163', 'expired_keys:29401',
                'rdb_last_bgsave_status:ok', 'aof_enabled:1', 'aof_last_write_status:ok', 'connected_slaves:1',
                'slave0:ip=cache-02.internal,port=6379,state=online,offset=510,lag=0',
                '# Keyspace', 'db0:keys=324816,expires=145400,avg_ttl=340560',
                'db1:keys=172600,expires=28129,avg_ttl=24810', 'db3:keys=94301,expires=0,avg_ttl=0'
              ].join('\r\n');
              return { content: JSON.stringify({ info }) };
            }
            if (sessions[id] === 'elasticsearch') {
              return { content: JSON.stringify({
                clusterName: 'search-prod', version: '8.17.10', health: 'yellow', numberOfNodes: 3, numberOfDataNodes: 3,
                activeShards: 46, activePrimaryShards: 24, unassignedShards: 2, initializingShards: 0, relocatingShards: 0,
                nodes: [1,2,3].map(i => ({
                  name:'search-0'+i, ip:'10.0.0.'+i, master:i===1?'*':'-', 'node.role':'dim', 'disk.avail':(420-i*46)+'gb',
                  'heap.percent':String(29+i*12), 'ram.percent':String(60+i*6), cpu:String(12+i*7), version:'8.17.10'
                }))
              }) };
            }
            if (sessions[id] === 'kafka') {
              window.samples = (window.samples || 0) + 1;
              const topics = ['events','billing.pending','customer.changes','order.completed','payment.receipts','shipping.tracking','user.activity'].map((name, i) => ({
                name, uid: name,
                partitions: Array.from({length: i === 0 ? 2 : i*2+2}, (_, j) => ({
                  id:j, leader:(j+i)%3+1, replicas:[1,2,3], isr:i===1 && !j ? [1,2] : [1,2,3],
                  start:'0', end:String(28930*(i+1)+j+window.samples*(i+1))
                }))
              }));
              return {content: JSON.stringify({cluster:'L3df6uyvTyyynkMcCl9qjg',controller:1,sampledAt:1700000000000+15000*window.samples,
                groupError: window.partial ? '无法访问全部消费组' : '',
                offsetError: window.partial ? '仅返回部分位点' : '',
                brokers:[1,2,3].map(id => ({id,address:'kafka-0'+id+'.internal:9092'})),
                topics,groups:[{name:'order-processor',state:'Empty',coordinator:2}]})};
            }
            return { content: JSON.stringify(sessions[id] === 'rabbitmq' ? queues : { status: 'green' }) };
          },
          ExecuteNativeDatabaseQuery: async (id, pr, k, q) => {
            calls.push([sessions[id], k, q]);
            if (sessions[id]==='kafka' && pr==='kafka-group' && q==='lag') {
              return {content:JSON.stringify({name:k, state:'Empty', coordinator:2, members:0,
                rows:[{topic:'events',partition:1,commit:'9007199254740993',end:'9007199254740995',lag:'2'},
                  {topic:'events',partition:0,end:'0'}]})};
            }
            if (q === 'gets')
              return {
                content: JSON.stringify({
                  found: true,
                  token: '1234567890123456789',
                  value: '数据',
                  flags: 63,
                  binary: false,
                }),
              };
            if (sessions[id] === 'redis') {
              const { command } = JSON.parse(q);
              if (command === 'GET unavailable') throw Error('暂时不可用');
              return { content: JSON.stringify({ result: command === 'PING' ? 'PONG' : 77 }) };
            }
            if (sessions[id] === 'elasticsearch') {
              if (pr === 'shards') return { content: JSON.stringify(Array.from({length:48}, (_,i) => ({
                index:'logs-'+(1+Math.floor(i/6)), shard:String(Math.floor(i/2)%3), prirep:i%2?'r':'p',
                state:i===1||i===7?'UNASSIGNED':'STARTED', node:i===1||i===7?null:'search-0'+(1+i%3),
                docs:i===1||i===7?null:'321642', store:i===1||i===7?null:'420mb',
                'unassigned.reason':i===1||i===7?'NODE_LEFT':null
              }))) };
              if (pr === 'allocation') return {content:JSON.stringify({allocate_explanation:'缺少候选节点'})};
              const path = JSON.parse(q).path;
              if (path.startsWith('/_nodes/stats/')) {
                window.metricStep = (window.metricStep || 0) + 1;
                const n = window.metricStep;
                return {content:JSON.stringify({body:{nodes:{a:{indices:{indexing:{index_total:n*2},search:{query_total:n*6}}}}}})};
              }
              return { content: JSON.stringify({ status: 200, body: { path } }) };
            }
            if (sessions[id] === 'opensearch') {
              const path = JSON.parse(q).path || '';
              return {
                content: JSON.stringify({
                  status: 200,
                  body: path.includes('thread_pool')
                    ? [{ node_name: 'node-b', name: 'write', queue: '7', rejected: 3 }]
                    : [{ alias: 'logs-write', index: 'logs-1', is_write_index: 'true' }],
                }),
              };
            }
            throw Error('Unexpected query');
          },
          MutateNativeDatabaseResource: async (id, pr, key, op, value) => {
            calls.push([op, key, JSON.parse(value)]);
            return { summary: '缓存已更新' };
          },
        },
      },
    };
  });
  await start();
  await p.locator('.ops-group-row').first().click();
  const open = async (id) => {
    await p
      .locator('.ops-asset-row')
      .filter({ hasText: 'test-' + id })
      .first()
      .dblclick();
  };
  return open;
}

async function replaceConsole(p, input) {
  await p.locator('.terminal-wrapper.active .cm-content').last().click();
  await p.keyboard.press('ControlOrMeta+a');
  await p.keyboard.insertText(input);
}

scenario('Redis 实例监控、按需采样和逻辑库跳转', async (p, start, click) => {
  const open = await mockServices(p, start);
  await open('redis');
  await click('实例概览');
  const desk = p.locator('.instance-monitor');
  await desk.getByText('12,480', { exact:true }).waitFor();
  await p.getByLabel('监控自动刷新').selectOption({ index:0 });
  await click('性能趋势');
  await desk.locator('.kf-ticks button').first().waitFor();
  await p.evaluate(() => window.rejectNext = true);
  await click('刷新指标');
  await desk.getByText(/已保留上次快照/).waitFor();
  await click('刷新指标');
  assert.equal(await desk.locator('.kf-ticks button').count(), 2);
  await click('已设过期');
  await p.getByLabel('搜索逻辑库').fill('db1');
  await click('DB 1');
  assert.equal(await p.getByLabel('逻辑库', { exact:true }).inputValue(), '1');
  assert.deepEqual(await p.evaluate(() => window.calls), []);
});

scenario('ES 集群监控、节点筛选和分配诊断', async (p, start, click) => {
  const open = await mockServices(p, start);
  await open('elasticsearch');
  await click('集群监控');
  const desk = p.locator('.instance-monitor');
  await desk.locator('button.node-row').first().waitFor();
  await p.getByLabel('监控自动刷新').selectOption({ index:0 });
  await click('刷新指标');
  await click('性能趋势');
  await desk.locator('.kf-ticks button').first().waitFor();
  await desk.locator('button.node-row').first().click();
  assert.equal(await desk.locator('.kf-topics tbody tr').count(), 16);
  await desk.locator('.kf-stat').nth(2).click();
  assert.equal(await desk.locator('.kf-topics tbody tr').count(), 2);
  await p.getByLabel('搜索分片').fill('logs-1');
  await click('分配诊断');
  await p.getByText('缺少候选节点', { exact:true }).waitFor();
});

scenario('Redis CLI 单条失败后继续、结果分开、历史过滤、取消写入', async (p, start, click) => {
  const open = await mockServices(p, start);
  await open('redis');
  await click('CLI');
  await replaceConsole(p, 'PING\nGET unavailable\nDBSIZE');
  await p.evaluate(() => (window.calls.length = 0));
  await click('执行全部');
  const results = p.locator('.series details pre');
  await results.nth(2).waitFor();
  const replies = await results.allTextContents();
  assert.equal(replies[0], 'PONG');
  assert.match(replies[1], /暂时不可用/);
  assert.equal(replies[2], '77');
  assert.deepEqual(await p.evaluate(() => calls.map((row) => JSON.parse(row[2]).readOnly)), [
    true,
    true,
    true,
  ]);
  await click('历史记录');
  await p.getByLabel('搜索历史命令').fill('dbs');
  await p.getByRole('button', { name: 'DBSIZE', exact: true }).waitFor();
  await click('历史记录');
  await replaceConsole(p, 'SET sample-key "新值"');
  await click('执行全部');
  await p.getByText('确认执行 Redis 命令', { exact: true }).waitFor();
  await click('取消');
  assert.equal(await p.evaluate(() => calls.length), 3);
});

scenario('Elasticsearch Dev Tools 批量请求、当前请求与写入取消', async (p, start, click) => {
  const open = await mockServices(p, start);
  await open('elasticsearch');
  await click('Dev Tools');
  await replaceConsole(p, 'GET /_cluster/health\n\nGET /logs-1/_mapping');
  await p.evaluate(() => (window.calls.length = 0));
  await click('运行全部');
  const results = p.locator('.series details pre');
  await results.nth(1).waitFor();
  assert.match(await results.first().innerText(), /_cluster\/health/);
  assert.match(await results.nth(1).innerText(), /logs-1\/_mapping/);
  await click('运行当前请求');
  await p.waitForFunction(() => calls.length === 3);
  assert.deepEqual(await p.evaluate(() => calls.map((row) => JSON.parse(row[2]).path)), [
    '/_cluster/health',
    '/logs-1/_mapping',
    '/logs-1/_mapping',
  ]);
  await replaceConsole(p, 'PUT /logs-qa\n{}');
  await click('运行全部');
  await p.getByText('确认发送请求', { exact: true }).waitFor();
  await click('取消');
  assert.equal(await p.evaluate(() => calls.length), 3);
});

scenario('Kafka 集群监控、权限降级、异常筛选和消费位点定位',async(p,start,click) => {
  const open = await mockServices(p,start);
  await open('kafka');
  await p.locator('.kf-node').first().waitFor();
  assert.equal(await p.locator('.kf-node').count(),3);
  await p.getByLabel('集群自动刷新').selectOption({index:0});
  await click('仅看异常');
  assert.equal(await p.locator('.kf-topic-name').count(),1);
  await p.evaluate(()=>window.rejectNext=true);
  await click('刷新指标');
  await p.getByText(/已保留上次快照/).waitFor();
  await p.evaluate(() => window.partial = true);
  await click('刷新指标');
  await p.getByText(/无法访问全部消费组/).waitFor();
  await p.getByText(/仅返回部分位点/).waitFor();
  assert.equal(await p.locator('.kf-node').count(), 3);
  await p.evaluate(() => window.partial = false);
  await click('刷新指标');
  await click('写入趋势');
  await p.locator('.kf-ticks button').first().waitFor();
  await p.locator('.kf-cell.reduced').first().click();
  assert.equal(await p.getByLabel('分区',{exact:true}).locator('option:checked').innerText(),'分区 0');
  await click('消费组');
  await p.getByText(/存在积压/).waitFor();
  await p.locator('.kf-groups aside button.current').click();
  await p.getByLabel('积压筛选').selectOption('lag');
  await click('定位消息');
  assert.equal(await p.getByLabel('Offset',{exact:true}).inputValue(),'9007199254740993');
  assert.equal(await p.getByLabel('分区',{exact:true}).locator('option:checked').innerText(),'分区 1');
  assert.deepEqual(await p.evaluate(()=>window.calls),[['kafka','order-processor','lag']]);
});

for (const product of ['kafka', 'rocketmq']) {
  scenario(product + ' 模拟收发、分区草稿隔离、取消真实发送', async (p, start, click) => {
    const open = await mockServices(p, start);
    await open(product);
    if (product === 'kafka') await click('消费消息');
    const route = p.getByLabel(product === 'kafka' ? '分区' : 'Broker / 队列', { exact: true });
    await route.waitFor();
    await click('发送消息');
    const body = p.getByLabel('消息体', { exact: true });
    await body.fill('仅首个分区');
    await route.selectOption({ index: 1 });
    assert.equal(await body.inputValue(), '');
    await route.selectOption({ index: 0 });
    assert.equal(await body.inputValue(), '仅首个分区');
    await click('模拟发送');
    await click('消费消息');
    await click('模拟消费');
    await p.getByText('仅首个分区', { exact: true }).first().waitFor();
    await click('发送消息');
    await click('真实集群');
    assert.equal(await body.inputValue(), '');
    await body.fill('取消发送');
    await click('发送到集群');
    await p.getByText('确认真实发送', { exact: true }).waitFor();
    await click('取消');
    assert.equal(await body.inputValue(), '取消发送');
    assert.deepEqual(await p.evaluate(() => window.calls), []);
  });
}

scenario('Memcached 草稿、CAS 更新与兼容键空间', async (p, start, click) => {
  const open = await mockServices(p, start);
  await open('memcached');
  await p.getByText('75.0%').waitFor();
  const key = p.getByLabel('完整键名'),
    value = p.getByLabel('缓存值', { exact: true });
  await key.fill('order:1');
  await click('读取');
  await value.fill('新值');
  await key.fill('order:2');
  await click('读取');
  await click('取消');
  await click('返回 order:1');
  assert.equal(await value.inputValue(), '新值');
  await p.getByLabel('过期秒数', { exact: true }).fill('60');
  await click('保存修改');
  await click('确认写入');
  await p.getByText('缓存已更新').waitFor();
  assert.deepEqual(await p.evaluate(() => calls[1]), [
    'cas',
    'order:1',
    { value: '新值', ttl: 60, token: '1234567890123456789', flags: 63 },
  ]);
  for (const [id, name] of [
    ['valkey', 'Valkey'],
    ['keydb', 'KeyDB'],
  ]) {
    await open(id);
    const pane = p.getByLabel(name + ' 键空间', { exact: true }).first();
    await pane.waitFor();
    await pane.getByText('sample-key', { exact: true }).first().waitFor();
    assert.equal(await pane.getByRole('alert').count(), 0);
  }
  await p.setViewportSize({ width: 980, height: 650 });
  assert.equal(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
});

scenario('OpenSearch 指标、RabbitMQ 草稿、失败恢复与后台暂停', async (p, start, click) => {
  const open = await mockServices(p, start);
  await open('opensearch');
  await click('索引别名');
  await p.getByText('logs-write').waitFor();
  await click('线程池');
  await p.getByText('node-b').waitFor();
  await open('rabbitmq');
  await click('发送消息');
  const body = p.getByLabel('消息体', { exact: true });
  await body.fill('模拟消息');
  await click('真实集群');
  assert.equal(await body.inputValue(), '');
  await body.fill('真实草稿');
  await click('本地模拟');
  assert.equal(await body.inputValue(), '模拟消息');
  await click('真实集群');
  assert.equal(await body.inputValue(), '真实草稿');
  await click('队列监控');
  await p.getByText('orders-44', { exact: true }).waitFor();
  assert.equal(await p.getByText('本地模拟').count(), 0);
  await p.getByRole('button', { name: '下一页', exact: true }).last().click();
  const monitor = p.getByLabel('队列监控', { exact: true });
  await monitor.getByText('orders-4', { exact: true }).waitFor();
  await click('刷新指标');
  await p.waitForFunction(() => window.reads === 2);
  await monitor.getByText('orders-4', { exact: true }).waitFor();
  await p.getByLabel('搜索队列监控').fill('orders-42');
  await p.clock.install();
  await monitor.getByLabel('指标自动刷新').selectOption('5');
  await p.clock.fastForward(5100);
  await p.waitForFunction(() => window.reads === 3);
  await p.locator('.session-tab').filter({ hasText: 'test-opensearch' }).click();
  await p.clock.fastForward(5100);
  assert.equal(await p.evaluate(() => window.reads), 3);
  await p.locator('.session-tab').filter({ hasText: 'test-rabbitmq' }).click();
  await monitor.getByLabel('指标自动刷新').selectOption('0');
  await p.clock.fastForward(5100);
  assert.equal(await p.evaluate(() => window.reads), 3);
  await p.evaluate(() => (window.rejectNext = true));
  await monitor.getByRole('button', { name: '刷新指标' }).click();
  await monitor.getByText(/保留上次快照/).waitFor();
  await click('orders-42');
  await p.getByText('orders-42 详情').waitFor();
  assert.equal(await p.evaluate(() => calls.some((row) => row[0] === 'rabbitmq')), false);
});

scenario('隧道指南仅生成连接示例，窄窗下可用', async (p, start, click) => {
  await p.addInitScript(() => {
    const rule = {
      id: 'r1',
      name: '主库',
      kind: 'local',
      listen_host: '127.0.0.1',
      listen_port: 15432,
      target_host: 'localhost',
      target_port: 5432,
    };
    const asset = {
      id: 'tun',
      type: 'tunnel',
      metadata: { domain: 'tunnel', server_connection_id: 'host' },
      tags: [],
      auth_type: 'none',
      name: '测试隧道',
      tunnel_rules: [rule],
    };
    window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} };
    window.startCalls = 0;
    window.go = {
      main: {
        App: {
          GetSettings: async () => ({ theme_mode: 'dark', sidebar_width: 260 }),
          GetAssets: async () => [],
          GetConnections: async () => [
            asset,
            { type: 'ssh', id: 'host', host: 'localhost', port: 22, name: '测试主机', user: 'demo' },
          ],
          GetConnection: async () => asset,
          GetTunnelStatus: async (id) => ({
            id,
            connected: false,
            running: false,
            rules: [{ rule, running: false }],
          }),
          StartTunnel: async () => {
            window.startCalls++;
          },
        },
      },
    };
  });
  await start();
  await p.getByRole('button', { name: '隧道', exact: true }).first().click();
  await click('使用指南');

  assert.match(await p.locator('.client-guide').innerText(), /psql -h 127.0.0.1 -p 15432/);
  assert.match(
    await p.locator('.client-guide').innerText(),
    /-L '127.0.0.1:15432:localhost:5432' demo@localhost/,
  );

  await p.setViewportSize({ width: 990, height: 670 });
  assert.ok(await p.locator('.tunnel-workspace').evaluate((el) => el.scrollWidth <= el.clientWidth));

  assert.equal(await p.evaluate(() => window.startCalls), 0);
});
scenario('命令参数清空后禁用复制，避免误用示例端口', async (p, start, click) => {
  await mockTerminals(p);
  await start();
  await click('命令提示');
  await p.getByLabel('命令系统').selectOption('Linux');
  const port = p.getByLabel('端口', { exact: true });
  await port.fill('3306');
  await port.fill('');
  const row = p.locator('article').filter({ hasText: '查看端口占用' });
  assert.ok(await row.getByRole('button', { name: '复制', exact: true }).isDisabled(), await row.innerText());
});
