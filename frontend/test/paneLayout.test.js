import test from 'node:test';
import assert from 'node:assert/strict';
import { get } from 'svelte/store';

let instance = 0;
const restart = () => import(`../src/stores.js?layout=${++instance}`);

function storage(t, ui = {}) {
  const entries = new Map([['ssh-tools-ui-config', JSON.stringify(ui)]]);
  globalThis.window = {};
  globalThis.localStorage = {
    getItem: key => entries.get(key) ?? null,
    setItem: (key, value) => entries.set(key, value)
  };
  t.after(() => {
    delete globalThis.window;
    delete globalThis.localStorage;
  });
  return () => JSON.parse(entries.get('ssh-tools-ui-config'));
}

test('优先恢复本地资产栏，异步设置不覆盖用户的拖动和复位', async t => {
  storage(t, {sidebarWidth:'306', rightPanelWidth:390});
  let app = await restart();
  app.restoreSidebarWidth(260);
  assert.equal(get(app.sidebarWidthStore), 306);
  assert.equal(get(app.rightPanelWidthStore), 390);
  app.setSidebarWidth(260);
  app = await restart();
  app.restoreSidebarWidth(306);
  assert.equal(get(app.sidebarWidthStore), 260);
});

test('本地宽度无效时才采用后端初值，先拖动则忽略迟到的设置', async t => {
  storage(t, {sidebarWidth:'bad',rightPanelWidth:-1});
  let app = await restart();
  app.restoreSidebarWidth(315);
  assert.equal(get(app.sidebarWidthStore), 315);
  assert.equal(get(app.rightPanelWidthStore), 320);
  localStorage.setItem('ssh-tools-ui-config', '{}');
  app = await restart();
  app.setSidebarWidth(332);
  app.restoreSidebarWidth(290);
  assert.equal(get(app.sidebarWidthStore), 332);
});

test('同类标签即时同步，独立分栏重启后保留，复位只删除当前尺寸', async t => {
  const read = storage(t);
  const {paneSize} = await restart();
  const es = paneSize('esIndices',224,172,420);
  const seen = [];
  const unsub = paneSize('esIndices',224,172,420).subscribe(v => seen.push(v));
  es.set(302);
  unsub();
  assert.deepEqual(seen, [224,302]);
  const sql = paneSize('querySql',null,100,1200);
  sql.set(335);
  assert.equal(get(paneSize('kafkaTopics',224,172,420)), 224);
  const app = await restart();
  assert.equal(get(app.paneSize('esIndices',224,172,420)),302);
  const restored = app.paneSize('querySql',null,100,1200);
  assert.equal(get(restored),335);
  restored.set(null);
  assert.deepEqual(read().paneSizes,{esIndices:302});
  assert.equal(get((await restart()).paneSize('querySql',null,100,1200)),null);
});

test('异常尺寸回退，存储拒绝写入时本次运行仍可调整', async t => {
  storage(t,{paneSizes:{querySql:'broken',dockerDetail:9999}});
  localStorage.setItem = () => { throw new Error('不可用'); };
  const {paneSize} = await restart();
  assert.equal(get(paneSize('querySql',null,100,1200)),null);
  const docker = paneSize('dockerDetail',420,320,720);
  assert.equal(get(docker),420);
  docker.set(501);
  assert.equal(get(docker),501);
});

test('侧栏选择隧道后保留筛选，重启后恢复隧道列表', async t => {
  const saved = storage(t);
  const app = await restart();
  app.setActiveDomain('tunnel');
  assert.equal(get(app.uiStore).activeDomain, 'tunnel');
  assert.equal(saved().activeDomain, 'tunnel');
  const reloaded = await restart();
  assert.equal(get(reloaded.uiStore).activeDomain, 'tunnel');
  reloaded.setActiveDomain('unknown');
  assert.equal(get(reloaded.uiStore).activeDomain, 'all');
});
