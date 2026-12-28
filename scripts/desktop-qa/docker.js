async function dockerCase(image = 'redis') {
  const probe = project + '-probe-1',
    tty = project + '-tty-1';
  const row = (name = probe) => one('.docker-table tbody tr', new RegExp(name));
  const menu = async (label, name = probe) => {
    const target = await wait(() => row(name), '定位探针');
    const id = name === tty ? cfg.TTY_ID : cfg.PROBE_ID;
    check(/^[a-f0-9]{64}$/.test(id) && target.innerText.includes(id.slice(0, 12)), '探针 ID 不符');
    await click(one('.docker-more', undefined, target));
    await click(await get('.docker-menu-item', label));
  };
  await input('容器排序', 'name');
  await fill('.docker-search', probe);
  await wait(() => all('.docker-table tbody tr').length === 1, '搜索容器');
  await menu('详情');
  await get('.docker-kv', new RegExp(cfg.PROBE_ID.slice(0, 12)));
  check(one('.docker-detail-name', probe), '详情标题');
  await click(await get('summary', /环境变量/));
  await input('筛选变量名', 'PATH');
  await get('.docker-detail-list li', /PATH=•/);
  await button('刷新详情');
  await click(await get('.docker-detail-tab', '日志'));
  const line = async (text) => get('.docker-detail pre', text);
  await line(/qa-stdout/);
  await line(/qa-stderr/);
  await input('搜索日志内容', 'qa-stderr');
  await get('.docker-logs-bar', /匹配 [1-9][0-9]* 行/);
  await input('搜索日志内容', '');
  const follow = one('.docker-logs-follow input');
  if (!follow.checked) await click(follow);
  await button('暂停显示');
  await until('显示已暂停');
  await button('恢复实时');
  await click(follow);
  await button('刷新日志');
  await line(/qa-stdout/);
  await fill('.docker-search', tty);
  await btn('日志', await get('.docker-table tbody tr', new RegExp(tty)));
  await line(/终端日志 tty-log/);
  log('Docker 详情、搜索、变量脱敏、日志跟流和 TTY 日志通过');
  for (const [kind, term] of [
    ['镜像', image],
    ['网络', project + '_default'],
    ['卷', project + '_probe'],
  ]) {
    await click(await get('.docker-resource-tab', kind));
    await fill('.docker-search', term);
    await click(await get('.docker-table tbody tr', new RegExp(term)));
    await get('.docker-res-kv');
    check(!one('.docker-res-detail [role=alert]'), kind + '详情');
  }
  log('Docker 镜像、网络、卷搜索与详情通过');
  await click(await get('.docker-resource-tab', '容器'));
  await fill('.docker-search', tty);
  await menu('停止', tty);
  await wait(
    () => row(tty)?.innerText.includes('Exited') && !one('.docker-more', undefined, row(tty)).disabled,
    '停止 TTY 探针',
    20000,
  );
  await menu('删除', tty);
  const force = await get('.docker-force input');
  check(dialog()?.innerText.includes('「' + tty + '」') && !force.checked, '核对 TTY 探针删除目标');
  await btn('删除', dialog());
  await get('.docker-notice', new RegExp(tty + ' 已删除'));
  await wait(() => !row(tty), '移除 TTY 探针');
  log('Docker 已停止的临时 TTY 探针删除通过');
  await fill('.docker-search', probe);
  await menu('删除');
  await btn('取消');
  check(row(), '取消删除');
  for (const action of ['重启', '停止', '启动']) {
    await menu(action);
    await wait(() => one('.docker-notice', new RegExp(action)), '容器' + action, 20000);
    await wait(
      () =>
        row() &&
        (action === '停止' ? /Exited/ : /Up /).test(row().innerText) &&
        !one('.docker-more', undefined, row()).disabled,
      '状态更新',
      10000,
    );
  }
  log('Docker 重启、停止、启动、取消删除通过');
  await menu('Exec');
  const terminal = await get('.xterm-helper-textarea');
  await sleep(800);
  terminal.focus();
  const command = 'echo exec-ok > /tmp/aha-marker';
  terminal.value = command;
  terminal.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: command }));
  terminal.dispatchEvent(
    new KeyboardEvent('keydown', {
      key: 'Enter',
      keyCode: 13,
      which: 13,
      code: 'Enter',
      bubbles: true,
      cancelable: true,
    }),
  );
  await sleep(550);
  await tab('docker');
  await get('.docker-search');
}
