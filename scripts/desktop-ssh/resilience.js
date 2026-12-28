async function fault(kind) {
  await new Promise((resolve) => {
    window.runtime.EventsOnce('qa-link-ready', resolve);
    window.runtime.EventsEmit('qa-link', kind);
  });
}

async function jumpAsset() {
  await sshForm('QA-Jump', cfg.LINK);
  await openForm('SSH');
  await fill('#connection-name', 'QA-Protected');
  await fill('#connection-host', 'qa-target');
  await fill('#connection-port', '22');
  await choose('#ssh-jump', 'QA-Jump');
  await formButton('SSH 密钥');
  await formButton('选择文件');
  await wait(() => one('#ssh-key-path')?.value, '选择受保护的私钥');
  await fill('#connection-username', 'tester');
  for (const secret of ['', 'invalid']) {
    await fill('#ssh-key-passphrase', secret);
    await formButton('测试连接');
    await wait(() => /连接失败/.test(textOf(dlg())) && !one('button', '测试中...'), '拒绝错误密钥口令');
  }
  await fill('#ssh-key-passphrase', cfg.KEY_SECRET);
  await save();
  log('跳板测试连接，空口令与错误口令拒绝，含空格和中文的密钥口令通过');
}

async function passphrase(value) {
  const field = await get('input[placeholder*="Passphrase"]');
  check(field.value === '' && field.type === 'password', '口令输入应清空并遮挡');
  if (value !== null) await fill(field, value);
  await formButton(value === null ? '取消' : '确定');
}
const retry = () => one('.console-actions button', '重新连接');
async function loginAgain() {
  await click(await wait(retry, '断线重试按钮'));
  await passphrase(cfg.KEY_SECRET);
  await wait(() => one('.endpoint i.online') && all('.session-tab').length === 1, '建立独立会话', 18000);
  await sleep(850);
}
async function jumpShell() {
  await openAsset('QA-Protected');
  await passphrase(null);
  check(!getTab('QA-Protected'), '口令取消不应创建会话');
  await openAsset('QA-Protected');
  await passphrase('invalid');
  await wait(retry, '登录失败保留重试入口');
  await loginAgain();
  log('错误口令、取消和重新输入口令登录通过');
  for (let n = 1; n <= 4; n++) await terminal('echo ' + n + ' >> /home/tester/work/ordered');
  await fault('slow');
  await terminal('cd /home/tester/work; echo $$ >>shells; echo slow >>events');
  await sleep(1000);
  check(one('.endpoint i.online'), '高延时会话误断开');
  await fault('stall');
  await terminal('echo stall >>events');
  await sleep(350);
  await fault('normal');
  await sleep(2700);
  check(one('.endpoint i.online'), '短暂停顿误断开');
  await fault('down');
  await wait(retry, '连接强制断流后保留会话');
  await click(retry());
  await passphrase(null);
  check(retry(), '取消后丢失重试入口');
  await click(retry());
  await passphrase(cfg.KEY_SECRET);
  await wait(() => retry() && all('.session-tab').length === 1 && !dlg(), '离线重试后应保留原会话', 9000);
  await fault('normal');
  await loginAgain();
  await terminal('cd /home/tester/work; echo $$ >>shells; echo restored >>events');
  log('延迟、短暂阻塞、断线、取消、离线重试与恢复连接通过');
  await fault('silent');
  const start = Date.now();
  await wait(retry, '静默断流保活超时', 48000);
  log('静默断流后检测耗时 ' + (Date.now() - start) + ' ms');
  await fault('normal');
  await loginAgain();
  await terminal('cd /home/tester/work; echo $$ >>shells; echo final >>events');
}
async function transferProgress(direction, expected, cancel = false) {
  const began = Date.now();
  await click(await title('传输任务'));
  const panel = await get('[role="dialog"][aria-label="传输任务"]');
  await btn(/^进行中/, panel);
  const bar = await wait(() => one('[style*="width:"][class*="transition-all"]', undefined, panel), '传输进度', 10000);
  await wait(() => parseFloat(bar.style.width)>0 && parseFloat(bar.style.width)<100, '中间进度');
  log(direction + '正在传输 ' + bar.style.width);
  if (cancel) await click(await title('取消传输', panel));
  await wait(() => !one('[title="取消传输"]', undefined, panel), '传输完成', 210000);
  await btn(/^历史/, panel);
  const names = all('[title="大文件.bin"]', panel);
  check(names.length === expected && textOf(names[0].parentElement).includes(cancel ? '已取消' : '完成'), direction + '历史记录');
  await click(one('button[aria-label="关闭"]', undefined, panel));
  log(direction + (cancel ? '取消生效 ' : '完成 ') + (Date.now() - began) + ' ms');
}
async function largeFile() {
  await dock('文件');
  await pathTo('/home/tester/work');
  await file('start.txt');
  await file('events');
  await fileTool('上传文件（可多选）');
  await transferProgress('256 MiB 上传', 1);
  await click(one('input', undefined, await file('大文件.bin')));
  await fileTool('下载选中文件（不含文件夹）');
  await transferProgress('256 MiB 下载', 2);
  const box = one('input', undefined, await file('大文件.bin'));
  if (!box.checked) await click(box);
  await fileTool('下载选中文件（不含文件夹）');
  await transferProgress('覆盖下载', 3, true);
  await fileTool('上传文件（可多选）');
  await formButton('覆盖');
  await transferProgress('覆盖上传', 4, true);
  await terminal('echo done >/home/tester/work/logout-ok; exit');
  await wait(() => !getTab('QA-Protected'), '正常退出不保留断线提示');
  log('大文件双向进度和正常退出通过');
}
if (cfg.MULTI !== '1') {
  await jumpAsset();
  await jumpShell();
  await largeFile();
}
