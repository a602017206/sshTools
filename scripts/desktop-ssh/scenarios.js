const active = () => one('.terminal-wrapper.active');
const dlg = () => one('.ops-dialog-root');
const title = (s, root) => get('[title="' + s + '"]', undefined, root);
const textOf = (el) => el?.innerText?.replace(/\s+/g, ' ') || '';
const until = (s, root = document.body) => wait(() => textOf(root).includes(s), s, 12000);
const openForm = async (type) => {
  await click(await title('添加连接'));
  await get('#connection-name');
  await click(await get('.ops-dialog-root span', type));
};
const formButton = (s) => btn(s, dlg());
async function testAsset() {
  await formButton('测试连接');
  await wait(() => {
    const pin = one('.ssh-fingerprint');
    if (pin && !pin.dataset.accepted) {
      check(/^SHA256:/.test(pin.innerText), '指纹格式');
      pin.dataset.accepted = 'yes';
      one('button','信任并保存',pin.closest('[role="dialog"]')).click();
    }
    return /连接成功|连接失败|请输入密码|请填写用户名/.test(textOf(dlg())) && !one('button', '测试中...');
  }, '测试连接', 24000);
  check(textOf(dlg()).includes('连接成功'), '测试连接失败');
}
async function save(test = true) {
  if (test) {
    await testAsset();
  }
  await formButton('添加连接');
  await wait(() => !one('#connection-name'), '保存资产');
}
async function sshForm(name, port, key = false, user = 'tester', test = true) {
  await openForm('SSH');
  await fill('#connection-name', name);
  await fill('#connection-host', '127.0.0.1');
  await fill('#connection-port', port);
  if (key) {
    await formButton('SSH 密钥');
    await formButton('选择文件');
    await wait(() => one('#ssh-key-path')?.value, '私钥文件');
    check(one('#connection-username'), 'SSH 密钥应可填写用户名');
  } else {
    await fill('#connection-password', cfg.SSH_PASSWORD);
    const box = one('#connection-password').closest('form').querySelector('input[type=checkbox].w-3\\.5');
    if (!box.checked) await click(box);
  }
  await fill('#connection-username', user);
  await save(test);
}
async function openAsset(name) {
  if (!one('span', name)) await click(await get('.ops-group-row'));
  await click(await get('span', name), 'dblclick');
}
async function terminal(cmd) {
  const t = await get('.xterm-helper-textarea', undefined, active());
  t.focus();
  t.value = cmd;
  t.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: cmd }));
  t.dispatchEvent(
    new KeyboardEvent('keydown', {
      key: 'Enter',
      keyCode: 13,
      which: 13,
      code: 'Enter',
      bubbles: true,
      cancelable: true,
    }),
  );
  await sleep(450);
}
async function desktopSSH() {
  await sshForm('QA-Pass', cfg.SSH_PORT);
  await openAsset('QA-Pass');
  await get('.endpoint.online,.endpoint i.online');
  await sleep(650);
  await terminal('echo session-one > /home/tester/terminal-ok');
  log('SSH 密码登录完成');
  await sshForm('QA-Key', cfg.SSH_PORT, true);
  await openAsset('QA-Key');
  await get('input[placeholder*="Passphrase"]');
  await formButton('确定');
  await wait(() => all('.session-tab').length === 2, '密钥会话');
  await get('[aria-label="选择分屏会话"]');
  await sleep(700);
  await terminal('echo session-two > /home/tester/key-ok');
  log('SSH 密钥登录完成');
}
const choose = async (selector, s) => {
  const el = await get(selector);
  const opt = await wait(() => Array.from(el.options).find((o) => o.text.includes(s)), s);
  await fill(el, opt.value);
};
const dock = async (s) => {
  const b = one('.dock-tabs button', s);
  if (b) await click(b);
  else await click(await title(s));
  await get('.dock-tabs button.active', s);
};
async function toolsCase() {
  await choose('[aria-label="选择分屏会话"]', 'QA-Pass');
  await btn('上下排列');
  await get('.terminal-content-area.comparing.vertical');
  await btn('左右排列');
  await btn('退出分屏');
  await btn(/^批量执行/);
  await fill('#batch-command-input', 'echo batch-ready-$$ >> /home/tester/batch.log');
  await formButton('清空');
  await formButton('全选');
  await formButton('发送到 2 个页签');
  await until('已发送到 2 个页签', dlg());
  await formButton('关闭');
  log('分屏与批量命令通过');
  await dock('性能');
  const live = await get('[aria-label="实时性能查询"]');
  if (live.checked) await click(live);
  await click(await title('手动刷新一次'));
  await sleep(900);
  await sleep(700);
  await get('.session-tool-dock', /Alpine Linux/);
  log('监控读取真实系统信息通过');
  await click(live);
  await sleep(350);
  await click(live);
  await dock('会话日志');
  const logs = await get('.session-log-panel');
  await btn('刷新', logs);
  await get('.log-list li');
  await btn('导出', logs);
  await fill('.session-log-panel input', 'batch-ready');
  await btn('搜索', logs);
  await get('.hit-list pre', /batch-ready/);
  log('会话日志搜索导出通过');
  await dock('文件');
}

async function closeSSH(name) {
  const target = getTab(name);
  check(target, '待关闭会话 ' + name);
  await click(one('button', undefined, target));
  await formButton('取消');
  check(target.isConnected, '取消关闭');
  await click(one('button', undefined, target));
  await formButton('确定关闭');
  await wait(() => !target.isConnected, '关闭会话 ' + name);
}
const dialog = dlg;
const project = cfg.MIDDLEWARE;
const input = (s, v) => fill('[aria-label="' + s + '"]', v);
const button = (s) => btn(s, active());
const tab = (name) => click(getTab(name));
const getTab = (name) => one('.session-tab', new RegExp(name));
async function engine() {
  await sshForm('QA-Engine', cfg.ENGINE_PORT, true, cfg.ENGINE_USER);
  await openForm('Docker');
  await fill('#connection-name', 'QA-docker');
  await btn('SSH', (await get('button', '本机', dlg())).parentElement);
  await choose('#docker-ssh-connection', 'QA-Engine');
  await save();
  await openAsset('QA-docker');
  await get('.docker-search');
  await dockerCase('alpine');
  log('SSH Docker 已返回桌面');
}
const row = (name) => one('[aria-label="选择 ' + name + '"]')?.closest('[data-file-row]');
const file = (name) => wait(() => row(name), '文件 ' + name, 9500);
const fileTool = async (s) => click(await title(s, one('.session-tool-dock')));
async function pathTo(path) {
  await click(await get('.file-manager__path-text'));
  await fill('.file-manager__path-input', path);
  one('.file-manager__path-input').dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }),
  );
  await wait(() => textOf(one('.file-manager__path-text')).includes(path.split('/').pop()), '路径 ' + path);
  await sleep(200);
}
async function menu(name, op, more = false) {
  const target = name ? await file(name) : one('[data-file-row]').parentElement;
  await click(target, 'contextmenu');
  if (more) await btn(/^更多/);
  await click(await get('.file-manager__menu-label', op));
}
async function ask(value, confirm) {
  await fill('.ops-dialog-root input', value);
  await formButton(confirm);
  await wait(() => !dlg(), confirm + '完成');
  await sleep(230);
}
async function icon(name, label) {
  await click(await file(name), 'contextmenu');
  await click(await get('.file-manager__menu-icon[title="' + label + '"]'));
}
async function editJSON() {
  await menu('数据.json', '在线编辑');
  const cm = await get('.remote-text-editor__host .cm-content');
  cm.focus();
  check(document.execCommand('insertText', false, '{"label":"编辑成功","count":12}'), '编辑输入');
  await get('.remote-text-editor__dirty', '未保存');
  await formButton('格式化');
  await formButton('撤销');
  await formButton('重做');
  await click(await get('.remote-text-editor__save'));
  await until('已保存到服务器', dlg());
  await click(await get('.ops-dialog-header button'));
  await menu('数据.json', '在线编辑');
  await get('.remote-text-editor__host .cm-content', /编辑成功/);
  await click(await get('.ops-dialog-header button'));
}
async function filesCase() {
  await dock('文件');
  await pathTo('/home/tester/work');
  await file('sample.txt');
  const dir = 'round-' + Date.now();
  await menu(null, '新建文件夹', true);
  await ask(dir, '创建');
  await click(await file(dir), 'dblclick');
  await wait(() => textOf(one('.file-manager__path-text')).includes(dir), '进入目录');
  await get('[data-file-row]');
  await menu(null, '新建文件', true);
  await ask('new.json', '创建');
  await menu('new.json', '重命名');
  await ask('数据.json', '重命名');
  await editJSON();
  await menu('数据.json', '修改权限', true);
  await ask('640', '修改');
  log('SFTP 新增、改名、编辑、格式化、撤销重做、重读与权限完成 ' + dir);
  await icon('数据.json', '复制');
  await icon('数据.json', '粘贴');
  await file('数据 copy.json');
  await menu('数据 copy.json', '删除');
  await formButton('取消');
  await file('数据 copy.json');
  await fileTool('上传文件（可多选）');
  await file('上传 file.txt');
  await file('blob.bin');
  await fileTool('上传文件（可多选）');
  await get('.ops-dialog-root button', '取消');
  await formButton('取消');
  await get('.ops-dialog-root button', '重命名');
  await formButton('重命名');
  await wait(() => !dlg(), '第二项重命名上传');
  await wait(() => row('blob copy.bin') || row('上传 file copy.txt'), '保留两份文件');
  await fileTool('上传文件夹');
  await file('folder');
  await icon('数据 copy.json', '剪切');
  await icon('folder', '粘贴');
  await wait(() => !row('数据 copy.json'), '剪切移动');
  await btn('取消全选');
  for (const n of ['blob.bin', '上传 file.txt']) await click(one('input', undefined, await file(n)));
  await fileTool('下载选中文件（不含文件夹）');
  await sleep(900);
  await btn('取消全选');
  await click(await file('folder'), 'dblclick');
  await menu('数据 copy.json', '删除');
  await formButton('删除');
  await wait(() => !row('数据 copy.json'), '删除完成');
  await pathTo('/home/tester/work/' + dir);
  await fileTool('模糊搜索文件夹');
  await fill('input[placeholder="搜索文件夹名称..."]', 'nested');
  await click(await get('.session-tool-dock button', /nested/));
  await file('实际内容.txt');
  await fileTool('路径历史');
  await get('input[placeholder="搜索历史..."]');
  await fill('input[placeholder="搜索历史..."]', dir);
  await fileTool('路径历史');
  log('SFTP 复制剪切、上传冲突取消、上传目录、多选下载、删除、搜索与历史通过');
}
const mode = (s) => btn(s, one('.mode-switch'));
const tunnel = () => one('.tunnel-workspace');
async function checkForward(action) {
  const reply = new Promise((resolve) => window.runtime.EventsOnce('qa-checked', resolve));
  window.runtime.EventsEmit('qa-check', action);
  const message = await Promise.race([reply, new Promise((r) => setTimeout(() => r('转发验证超时'), 16000))]);
  check(message === 'ok', action + ' ' + message);
}
async function tunnelCase() {
  await mode('隧道');
  await get('.tunnel-list');
  await btn(/新建隧道/);
  await fill('#connection-name', 'QA-Tunnel');
  await choose('#tunnel-server', 'QA-Pass');
  await formButton('检查配置');
  await until('缺少名称', dlg());
  const routes = [
    ['local', 'LOCAL', 18321],
    ['remote', 'REMOTE', cfg.BACK],
    ['socks5', 'SOCKS'],
    ['local', 'RETURN', 18322],
    ['local', 'BLOCKED', 18321],
  ];
  for (const [i, [kind, name, dst]] of routes.entries()) {
    if (i) await formButton('新增规则');
    const nameBox = all('input[placeholder="例如：数据库"]')[i];
    const fields = nameBox.closest('.grid').parentElement;
    await fill(one('select', undefined, fields), kind);
    await fill(nameBox, name);
    await fill(one('[placeholder="13306"]', undefined, fields), name === 'REMOTE' ? 18322 : cfg[name]);
    if (dst) await fill(one('[placeholder="3306"]', undefined, fields), dst);
  }
  await formButton('检查配置');
  await until('配置检查成功', dlg());
  await save(false);
  if (!tunnel()) await btn(/QA-Tunnel/, await get('.tunnel-list'));
  await get('.tunnel-workspace');
  await btn('启动隧道', tunnel());
  await get('.tunnel-workspace .status.failed');
  await checkForward('release');
  await btn(/重试可见异常/, tunnel());
  await formButton('确认重试');
  await until('恢复 1 条', tunnel());
  await wait(() => all('.tunnel-workspace .status.running').length === 5, '转发启动');
  await checkForward('up');
  await mode('SSH 会话');
  await closeSSH('QA-Key');
  await closeSSH('QA-Pass');
  await checkForward('up');
  await mode('隧道');
  await get('.tunnel-workspace .status.running');
  log('本地、远程、SOCKS5 实际 HTTP 校验及端口占用重试通过');
  await input('搜索转发规则', 'LOCAL');
  check(all('.tunnel-workspace article').length === 1, '转发搜索');
  await btn('使用指南', tunnel());
  await get('.client-guide', /ssh/);
  await btn('停止', tunnel());
  await get('.tunnel-workspace .status', '已停止');
  await checkForward('paused');
  await btn('启动', tunnel());
  await get('.tunnel-workspace .status.running');
  await input('搜索转发规则', '');
  await input('转发类型', 'socks5');
  check(all('.tunnel-workspace article').length === 1, '转发分类');
  await input('转发类型', '');
  await click(await get('.tunnel-workspace details summary'));
  await input('搜索状态记录', 'LOCAL');
  await btn('清空记录', tunnel());
  await click(one('button', undefined, getTab('QA-Tunnel')));
  await get('.tunnel-list');
  await checkForward('up');
  await btn(/QA-Tunnel/, one('.tunnel-list'));
  await get('.tunnel-workspace .status.running');
  await btn('停止隧道', tunnel());
  await get('.tunnel-workspace button', '启动隧道');
  await checkForward('down');
  log('隧道筛选、指南、单条启停、关闭标签保留、全部停止释放通过');
}
const wallCard = (name) => one('.asset-card', new RegExp(name));
async function wallCase() {
  await sshForm('QA-Standby', cfg.SSH_PORT);
  await sshForm('QA-Offline', cfg.OFFLINE, false, 'tester', false);
  const count = all('.session-tab').length;
  await mode('状态墙');
  await btn('编辑看板', await get('.live-actions'));
  for (const name of ['QA-Pass', 'QA-Standby', 'QA-Offline']) {
    await btn('加入看板', await get('.add-row', new RegExp(name)));
    await wait(() => wallCard(name), '加入看板');
  }
  const bound = wallCard('QA-Pass');
  for (const metric of ['磁盘', '负载', '进程数', '网络', '运行时间']) await btn(metric, bound);
  await btn('完成', one('.live-actions'));
  await btn('立即刷新', one('.live-actions'));
  await until('已连接', bound);
  await until('在线', wallCard('QA-Standby'));
  await until('离线', wallCard('QA-Offline'));
  await wait(() => all('.metric-line', bound).length === 7, '七种会话指标 ' + textOf(bound), 12000);
  await btn('关闭探活', wallCard('QA-Standby'));
  await until('已关闭探活', wallCard('QA-Standby'));
  await btn('开启探活', wallCard('QA-Standby'));
  await btn('立即刷新', one('.live-actions'));
  await until('在线', wallCard('QA-Standby'));
  await btn('编辑看板', one('.live-actions'));
  await btn('移出看板', wallCard('QA-Offline'));
  await get('.add-row', /QA-Offline/);
  await btn('完成', one('.live-actions'));
  log('状态墙编辑、在线、已连接、离线、暂停探活和指标通过');
  await click(one('.asset-main', undefined, wallCard('QA-Pass')));
  await get('.mode-switch button.active', 'SSH 会话');
  await sleep(850);
  check(count === all('.session-tab').length, '点击已连接卡片错误地新建会话');
  await get('.session-tab--active', /QA-Pass/);
  await terminal('echo existing > /home/tester/from-wall');
  await mode('状态墙');
  await click(await get('[title="连接 QA-Standby"]'));
  await wait(() => all('.session-tab').length === count + 1, '连接未登录的在线卡片');
  await get('.session-tab--active', /QA-Standby/);
  await get('.endpoint i.online');
  await closeSSH('QA-Standby');
  log('状态墙跳回会话与新连接通过');
}
if (!cfg.LINK) {
  await desktopSSH();
  await toolsCase();
  await filesCase();
  await wallCase();
  await engine();
  await tunnelCase();
}
