const online = () => one('.endpoint i.online');
const stopping = () => one('.console-actions button','停止重连');
async function multiRoute() {
  await sshForm('QA-Jump',cfg.LINK,false,'tester',false);
  await openAsset('QA-Jump');
  await click(await get('button','拒绝连接'));
  await wait(retry,'未信任主机应阻止登录');
  await click(retry());
  await click(await get('button','信任并保存'));
  await wait(online,'入口首次登录');
  await closeSSH('QA-Jump');
  log('首次拒绝、重新核对并保存指纹通过');

  await openForm('SSH');
  await fill('#connection-name','QA-Middle');
  await fill('#connection-host','qa-middle');
  await fill('#connection-username','tester');
  await fill('#connection-password',cfg.SSH_PASSWORD);
  await choose('#ssh-jump','QA-Jump');
  const box=one('#connection-password').closest('form').querySelector('input[type=checkbox].w-3\\.5');
  if (!box.checked) await click(box);
  await save();
  await openForm('SSH');
  await fill('#connection-name','QA-Protected');
  await fill('#connection-host','qa-target');
  await choose('#ssh-jump','QA-Middle');
  await until('QA-Jump → QA-Middle → qa-target',dlg());
  await click(await get('#ssh-auto-reconnect'));
  await formButton('SSH 密钥');
  await formButton('选择文件');
  await wait(() => one('#ssh-key-path')?.value, '选择目标私钥');
  await fill('#connection-username','tester');
  await fill('#ssh-key-passphrase',cfg.KEY_SECRET);
  await save();
  await openAsset('QA-Protected');
  await passphrase(cfg.KEY_SECRET);
  await wait(online,'双跳目标登录',20000);
  await sleep(900);
  await terminal('echo $$ >> /home/tester/work/shells; echo once > /home/tester/work/once');
  log('双跳密码、目标密钥及主机指纹复用通过');
  await fault('down');
  await wait(stopping,'断线后启动自动重连');
  await sleep(3100);
  check(stopping() && !online(), '离线等待重试');
  await fault('normal');
  await wait(online,'恢复网络后自动登录',20000);
  await sleep(900);
  check(all('.session-tab').length===1, '自动重连创建重复标签');
  await terminal('echo $$ >> /home/tester/work/shells; echo restored > /home/tester/work/retry');
  log('首次重试失败，退避并在原标签自动重连通过');
  await fault('down');
  await click(await wait(stopping,'停止自动重连'));
  await fault('normal');
  await sleep(2600);
  check(retry() && !online(), '取消重连后仍发起登录');
  await loginAgain();
  await fault('down');
  await wait(stopping,'再次进入重连');
  await fault('rotated');
  await wait(retry,'换钥后自动重连应停止',11000);
  check(!one('.ssh-fingerprint') && !online(), '自动重连不能放行未知身份');
  await click(retry());
  await passphrase(cfg.KEY_SECRET);
  const mismatch=await get('[aria-label="主机指纹已变化，连接已阻止"]');
  check(all('code',mismatch).length===2 && one('button','更新指纹并断开',mismatch)?.disabled, '更换主机密钥须重新核对');
  await btn('拒绝连接',mismatch);
  await wait(()=>retry() && all('.session-tab').length===1,'手动拒绝变化指纹');
  await fault('normal');
  await loginAgain();
  log('停止自动重连、入口突然换钥双重拦截及原密钥恢复通过');
}
async function resumeLarge(upload) {
  const direction = upload ? '上传' : '下载';
  await click(await title('传输任务'));
  const panel = await get('[role="dialog"][aria-label="传输任务"]');
  const name = () => one('[title="大文件.bin"]', undefined, panel);
  const progress = () => parseFloat(one('[style*="width:"][class*="transition-all"]',undefined,panel)?.style.width);
  await btn(/^进行中/, panel);
  await wait(() => progress() > 3 && progress() < 95, direction + '出现进度', 30000);
  async function resume() {
    const button = await wait(() => one('button','继续传输',panel), direction + '可继续', 12000);
    check(textOf(name().parentElement).includes('已暂停'), '显示断点');
    await wait(() => !button.disabled, '恢复到原连接');
    await click(button);
    await wait(() => one('[title="暂停传输"]', undefined, panel) && Number(name()?.dataset.resumedAt)>0, '从非零偏移继续', 15000);
    const offset = Number(name().dataset.resumedAt);
    log(direction + '从 ' + offset + ' 字节继续');
    return offset;
  }
  await click(await title('暂停传输',panel));
  let offset = await resume();
  if (upload) {
    await wait(() => progress()>offset/268435456*100+4, '续传后进度增加', 30000);
    await fault('down');
    await wait(stopping,'传输中断线');
    await fault('normal');
    await wait(online,'原标签恢复网络',20000);
    const next = await resume();
    check(next>offset, '第二次断点应递增');
    offset = next;
  }
  await wait(() => !one('[title="取消传输"]',undefined,panel), direction+'完成', 210000);
  await btn(/^历史/,panel);
  check(textOf(name().parentElement).includes('完成') && Number(name().dataset.resumedAt)===offset, direction+'续传完成');
  await click(one('button[aria-label="关闭"]',undefined,panel));
}
await multiRoute();
await dock('文件');
await pathTo('/home/tester/work');
await file('start.txt');
await fileTool('上传文件（可多选）');
await resumeLarge(true);
check(textOf(await get('.file-manager__path-text')).includes('work'), '断线恢复后应保持原 SFTP 目录');
await click(one('input', undefined, await file('大文件.bin')));
await fileTool('下载选中文件（不含文件夹）');
await resumeLarge(false);
log('双跳 SFTP 暂停、传输时断线和恢复、双向续传通过');
async function discardPaused(upload) {
  if (upload) {
    await fileTool('上传文件（可多选）');
    await formButton('覆盖');
  } else {
    const box=one('input', undefined, await file('大文件.bin'));
    if (!box.checked) await click(box);
    await fileTool('下载选中文件（不含文件夹）');
  }
  await click(await title('传输任务'));
  const panel=await get('[role="dialog"][aria-label="传输任务"]');
  await btn(/^进行中/,panel);
  await wait(()=>parseFloat(one('[style*="width:"][class*="transition-all"]',undefined,panel)?.style.width)>2,'取消前有进度',15000);
  await click(await title('暂停传输',panel));
  await click(await title('取消并删除断点',panel));
  await wait(()=>textOf(one('[title="大文件.bin"]',undefined,panel)?.parentElement).includes('已取消'),'取消并移除暂存件');
  await click(one('button[aria-label="关闭"]',undefined,panel));
}
await discardPaused(false);
await discardPaused(true);
log('双向覆盖时暂停再取消通过');
await terminal('echo done > /home/tester/work/logout-ok; exit');
await wait(()=>!getTab('QA-Protected'),'正常退出不重连');
