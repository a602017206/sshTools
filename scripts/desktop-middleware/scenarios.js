const project = cfg.MIDDLEWARE;
const ports = { redis: 16379, elasticsearch: 19200, kafka: 19092, rabbitmq: 15673 };
const byLabel = (name, root) => get('[aria-label="' + name + '"]', undefined, root);
const input = async (name, value, root) => fill(await byLabel(name, root), value);
const dialog = () => one('.ops-dialog-root');
const active = () => one('.terminal-wrapper.active');
const shown = (s, root = active()) => root?.innerText.includes(s);
const until = (s, root) => wait(() => shown(s, root), s);
async function connect(kind, savePassword = true, scram = kind === 'kafka' && !savePassword) {
  const credential = kind === 'kafka' ? cfg.KAFKA_PASSWORD : cfg.RABBIT_PASSWORD;
  const name = 'UI-' + kind + (scram ? '-scram' : '') + (savePassword ? '' : '-prompt');
  await click(await get('[title="添加连接"]'));
  if (kind === 'docker') await click(await get('.ops-dialog-root span', 'Docker'));
  else {
    if (!one('#database-type')) await click(await get('.ops-dialog-root span', '数据库'));
    await fill('#database-type', kind);
    check(one('#database-type').value === kind, '选择服务');
    await fill('#connection-host', '127.0.0.1');
    await fill('#connection-port', scram ? 19093 : ports[kind]);
    if (kind === 'rabbitmq' || scram) {
      await btn('密码', dialog());
      await fill('#connection-username', 'workbench');
      await fill('#connection-password', credential);
      const box = one('#connection-password').closest('form').querySelector('input[type=checkbox].w-3\\.5');
      check(box, '保存密码选项');
      if (box.checked !== savePassword) await click(box);
      check(box.checked === savePassword, '验证密码保存选择');
    } else {
      if (kind === 'redis' || kind === 'elasticsearch') check(one('#connection-password'), '默认密码模式');
      await btn('无', dialog());
      check(!one('#connection-password'), '无认证隐藏密码');
    }
  }
  await fill('#connection-name', name);
  await btn('测试连接', dialog());
  await wait(() => body().includes('连接成功') || body().includes('连接失败'), '连接验证', 12000);
  check(body().includes('连接成功'), '测试连接');
  await btn('添加连接', dialog());
  await wait(() => !one('#connection-name'), '保存连接');
  if (!one('span', name)) await click(await get('.ops-group-row'));
  await click(await get('span', name), 'dblclick');
  if (!savePassword) {
    await fill('.ops-dialog-root input[type=password]', credential);
    await btn('确定', dialog());
    await get('.ops-dialog-root', /是否保存密码/);
    await btn('取消', dialog());
    await wait(
      () =>
        shown(project) &&
        shown(kind === 'kafka' ? 'Kafka' : 'RabbitMQ') &&
        one('.session-tab', new RegExp(name)),
      '使用本次输入密码连接'
    );
  }
  await sleep(850);
  log(kind + ' 连接成功');
}

const button = (name) => btn(name, active());
const tab = async (name) => click(await get('.session-tab', new RegExp('UI-' + name)));
async function editor(text, root = active()) {
  const cm = await get('.cm-content', undefined, root);
  cm.focus();
  const range = document.createRange();
  range.selectNodeContents(cm);
  getSelection().removeAllRanges();
  getSelection().addRange(range);
  check(document.execCommand('insertText', false, text), '编辑器写入');
  await sleep(190);
}
async function selectFirstLine(expected, action) {
  // 补全浮层关闭后 WebKit 可能仍在重建行节点。只选中当前编辑器里确切的第一行文本。
  const cm = await get('.cm-content', undefined, active());
  await wait(() => {
    const selection = getSelection();
    if (selection.toString() === expected && one('button', action, active())) return true;
    const line = cm.querySelector('.cm-line');
    if (!line || line.textContent !== expected) return false;
    const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
    const first = walker.nextNode();
    if (!first) return false;
    let last = first;
    while (walker.nextNode()) last = walker.currentNode;
    cm.focus();
    selection.setBaseAndExtent(first, 0, last, last.length);
    return false;
  }, '选中第一行 ' + expected + ' · ' + cm.innerText.slice(0, 100));
}

async function extraAuth() {
  await connect('kafka', true, true);
  await messages(false);
  log('Kafka 保存密码、SCRAM 认证发送和读取通过');
  for (const kind of ['rabbitmq', 'kafka']) {
    await connect(kind, false);
    await button(kind === 'kafka' ? 'Topic 详情' : '队列详情');
    await until(kind === 'kafka' ? '查看分区' : '消费者');
    log(kind + ' 不保存密码、重新输入与资源详情通过');
  }
}

async function esCase() {
  const ix = project + '-' + Date.now().toString(36);
  const dlg = () => one('.db-form');
  await button('新建索引');
  await fill('.db-form label input', ix);
  await editor('{"settings":{"number_of_shards":1,"number_of_replicas":0}}', dlg());
  await btn('创建索引', dlg());
  await until('索引已创建');
  await button('写入文档');
  await fill('input[placeholder=留空自动生成]', 'qa-one');
  await editor('{bad}', dlg());
  await btn('覆盖写入', dlg());
  await get('.db-form [role=alert]');
  await editor('{"title":"first","n":1}', dlg());
  await btn('覆盖写入', dlg());
  await until('文档已写入');
  const refresh = async () => {
    await button('索引管理');
    await button('刷新索引');
    await until('索引已刷新');
    await button('Discover');
  };
  await refresh();
  await button('执行查询');
  const hit = () => get('.results summary', /qa-one/);
  await click(await hit());
  await button('编辑');
  await editor('{"title":"edited"}', dlg());
  await btn('部分更新', dlg());
  await until('文档已更新');
  await refresh();
  await input('索引搜索方式', 'id');
  await input('索引搜索内容', 'qa-one');
  await button('搜索索引');
  const saved = await hit();
  check(saved.innerText.includes('edited') && saved.innerText.includes('1'), '部分更新回读');
  await input('搜索本页文档', 'no-match');
  await until('本页没有匹配的文档');
  await input('搜索本页文档', '');
  await button('原始响应');
  await until('_source');
  await button('文档列表');
  log('ES 新建索引、文档写入、部分更新、检索与原始响应通过');
  await button('索引管理');
  await input('搜索字段', 'title');
  await get('.fields td', 'title');
  await button('分词测试');
  await input('测试文本', 'Search Tool');
  await btn('开始分词');
  await get('.tokens code', 'search');
  await click(await get('.ops-dialog-root [aria-label=关闭]'));
  await button('集群监控');
  await get('button.node-row');
  await input('搜索分片', ix);
  await get('td button', ix);
  await button('刷新指标');
  await button('性能趋势');
  await get('.kf-ticks button:not(.gap)');
  check(!one('.instance-monitor .db-note'), '节点计数与趋势');
  await click(await get('button.node-row'));
  await get('td button', ix);
  await button('索引别名');
  await sleep(190);
  check(!one('[role=alert]'), '别名');
  await button('线程池');
  await sleep(250);
  await get('tbody tr');
  log('ES 映射、分词、分片和监控通过');
  await button('Dev Tools');
  await editor('GET /_cluster/health\n\nGET /' + ix + '/_mapping');
  const results = () => all('.series details pre', active());
  await button('运行全部');
  await wait(() => results().length === 2 && results()[1].textContent.includes('title'), '批量请求结果');
  check(results()[0].textContent.includes('cluster_name'), '集群状态');
  await button('运行当前请求');
  await wait(() => results().length === 1 && results()[0].textContent.includes('title'), '当前请求');
  await button('加入队列');
  await button('按顺序执行');
  await until('title');
  await editor('PUT /' + ix + '-cancel\n{}');
  await button('运行全部');
  await btn('取消');
  await editor('POST /' + ix + '/_search\n{"query":{"match_all":{}}}');
  await button('格式化');
  await button('运行全部');
  await wait(() => results()[0]?.textContent.includes('edited'), '格式化查询');
  log('ES Dev Tools 多请求、当前请求、历史与队列通过');

  await editor('GET /_cl');
  await button('补全');
  await get('.cm-completionLabel', /_cluster/);
  (await byLabel('ES 请求编辑器')).dispatchEvent(new KeyboardEvent('keydown',
    {key:'Escape', code:'Escape', bubbles:true, cancelable:true}));
  await wait(() => !one('.cm-completionLabel', undefined, active()), '收起补全');
  await editor('GET /_cluster/health\nGET /' + ix + '/_mapping');
  await selectFirstLine('GET /_cluster/health', '运行选区');
  await button('运行选区');
  await wait(() => results().length === 1 && results()[0].textContent.includes('cluster_name'), '选区执行');
  check((await byLabel('本次会话历史')).options.length >= 3, '请求历史');
  await editor(
    Array.from(
      { length: 11 },
      (_, i) => 'PUT /' + ix + '/_doc/qa-' + i + '\n' + JSON.stringify({ n: i + 2, title: 'more' })
    ).join('\n')
  );
  await button('运行全部');
  await btn('确认发送');
  await wait(
    () => results().length === 11 && results().every((x) => x.textContent.includes('created')),
    '批量写入 11 个文档',
    14000
  );
  await refresh();
  await input('索引搜索方式', 'text');
  await input('索引搜索内容', '');
  await input('每页条数', 10);
  await button('执行查询');
  await until('12 条命中');
  await button('下一页');
  await wait(() => all('.results summary').length === 2, '第二页');
  await button('上一页');
  await wait(() => all('.results summary').length === 10, '第一页');
  await button('添加筛选');
  await fill('.db-form label select', 'n');
  await fill(all('.db-form label select')[1], 'eq');
  await fill('[placeholder=输入字段值]', '1');
  await btn('应用并查询');
  await until('1 条命中');
  await hit();
  await button('图表设置');
  await fill(all('.db-form select')[1], 'n');
  await btn('应用并查询');
  await get('button.term');
  await button('显示列');
  await input('查找映射字段', 'title');
  await click(await get('.db-form input[type=checkbox]'));
  await btn('应用列设置');
  await get('.results .heading', /title/);
  await button('保存查询');
  await fill('.db-form label input', 'qa-search');
  await btn('保存到本机');
  await btn('载入', dialog());
  await button('已保存查询');
  await btn('删除', dialog());
  await btn('确认删除', dialog());
  await wait(() => !shown('qa-search', dialog()), '删除本地查询');
  await click(await get('.ops-dialog-root [aria-label=关闭]'));
  log('ES 选区执行、补全、批量写入、分页、筛选、图表、显示列和保存查询通过');
  await button('模板管理');
  await button('新建模板');
  await input('模板名称', ix + '-template');
  await editor(
    JSON.stringify({ index_patterns: [ix + '-events-*'], template: { settings: { number_of_shards: 1 } } })
  );
  await button('模拟模板');
  await until('模拟结果');
  await button('保存模板');
  await btn('确认保存');
  await get('[role=status]', /模板/);
  log('ES 模板模拟及保存通过');
  await button('Discover');
  await button('执行查询');
  await click(await hit());
  await btn('删除', one('.results'));
  await btn('删除', dialog());
  await until('文档已删除');
  await refresh();
  await button('执行查询');
  await until('0 条命中');
  await button('索引管理');
  await button('删除索引');
  await btn('删除', dialog());
  await until('索引已删除');
}
const redisPanel = () => one('.native-database-panel__content');
const redisBtn = (t) => btn(t, redisPanel());
const pickKey = async (kind) => {
  await click(await byLabel('desktop:' + kind));
};
async function jsonEdit(key, updated) {
  await click(await byLabel('编辑 ' + key));
  await input('节点值', updated);
  await btn('应用修改');
  await wait(() => !one('[aria-label=节点值]'), '提交 JSON 节点');
}
async function redisCase() {
  await button('实例概览');
  await get('.kf-stat', /使用内存/);
  check(!one('[role=alert]'), '实例概览');
  await button('性能趋势');
  await button('刷新指标');
  await wait(() => all('.kf-ticks button:not(.gap)', active()).length >= 2, 'Redis 操作采样');
  await input('搜索逻辑库', 'db1');
  await button('浏览键 →');
  await wait(() => one('[aria-label="逻辑库"]')?.value === '1', '从监控页切换逻辑库');
  await button('列表');
  await pickKey('other');
  check((await byLabel('值')).value === 'second-db', '逻辑库');
  await input('逻辑库', '0');
  await button('树形');
  await button('全部展开');
  await get('button.folder', /desktop/);
  await input('按类型筛选', 'hash');
  await byLabel('desktop:hash');
  check(all('button.leaf').length === 1, '类型过滤');
  await input('按类型筛选', '');
  await button('列表');
  await input('过滤已加载的键', 'zset');
  await byLabel('desktop:zset');
  check(all('button.leaf').length === 1, '键名过滤');
  await input('过滤已加载的键', '');
  await fill('[placeholder="user:*"]', 'desktop:*');
  await button('扫描');
  log('Redis 概览、逻辑库、树形、类型筛选与 MATCH 通过');
  await button('新建键');
  const form = await get('.native-database-panel__modal-card');
  const [key, value, ttl] = all('input', form);
  const name = 'desktop:object' + Date.now();
  await fill(key, name);
  await fill(value, '{"note":"hello","n":9007199254740993}');
  await fill(ttl, '300');
  await btn('创建', form);
  await click(await byLabel(name));
  await jsonEdit('note', 'changed');
  await button('1 小时');
  await button('保存');
  await wait(() => !one('.draft'), '保存');
  await pickKey('list');
  await click(await byLabel(name));
  await button('原文');
  const stored = (await byLabel('值')).value;
  check(stored.includes('changed') && stored.includes('9007199254740993'), 'JSON 精度和修改 ' + stored);
  await button('删除键');
  await btn('删除', dialog());
  await wait(() => !one('[aria-label="' + name + '"]'), '删除键');
  log('Redis 字符串 JSON 树、长整数、TTL 与删除通过');
  await redisCollections();
  await redisStream();
  await redisCli();
}
async function redisCollections() {
  for (const kind of ['hash', 'list', 'set', 'zset']) {
    await pickKey(kind);
    const root = redisPanel();
    const row = () => one('table tbody tr', /unique-/, root);
    const search = async (s) => {
      await fill(one('input[type=search]', undefined, root), s);
      await redisBtn('搜索');
    };
    const save = async () => {
      await btn('保存', dialog());
      await wait(() => !dialog(), '保存集合项');
    };
    await byLabel(kind.toUpperCase() + ' 内容');
    await redisBtn('下一页');
    await until('第 2 页');
    await redisBtn('上一页');
    await until('第 1 页');
    await search('entry-19');
    await get('table tbody tr', /entry-19/, root);
    await redisBtn('清除条件');
    await redisBtn(/新增/);
    if (kind === 'hash') await input('Hash 字段名', 'note');
    if (kind === 'zset') await input('分数', '99');
    await input('值', '{"msg":"unique-new"}', dialog());
    await save();
    await search('unique-new');
    await btn('编辑', await wait(row, kind + ' 新增'));
    await jsonEdit('msg', 'unique-changed');
    if (kind === 'zset') await input('分数', '101');
    await save();
    await search('unique-changed');
    const updated = await wait(row, kind + ' 修改');
    check(updated.innerText.includes('unique-changed'), kind + ' 修改后内容');
    await btn('删除', updated);
    await btn('确认删除', dialog());
    await wait(() => !dialog() && !row(), kind + ' 删除');
    await redisBtn('设置过期时间');
    await btn('1 小时', dialog());
    await save();
    log('Redis ' + kind + ' 搜索、翻页、单项增改删、JSON 和过期时间通过');
  }
}
async function redisStream() {
  await pickKey('stream');
  const table = (name) => byLabel(name + '列表');
  const confirm = async (label) => {
    await btn(label, dialog());
    await wait(() => !one('.stream-form'), 'Stream ' + label);
  };
  await redisBtn('下一页');
  await until('第 2 页');
  await redisBtn('上一页');
  await input('消息顺序', 'asc');
  await input('搜索 Stream 消息', 'entry-17');
  await redisBtn('搜索');
  await get('table.messages tbody tr', /entry-17/);
  await redisBtn('清除条件');
  await redisBtn('＋ 新增消息');
  await input('字段值 1', '{"payload":"stream-json"}');
  await confirm('新增消息');
  const added = await get('table.messages tr', /stream-json/);
  await btn('查看', added);
  await byLabel('搜索 JSON 字段或值', dialog());
  await btn('关闭详情', dialog());
  await btn('删除', added);
  await confirm('确认删除');
  await until('共 25 条消息');
  log('Redis Stream 搜索、分页、排序、JSON 查看和消息增删通过');
  await redisBtn('消费组');
  await redisBtn('＋ 新建消费组');
  await fill('.stream-form label input', 'tempgroup');
  await confirm('新建消费组');
  const group = await get('tr', /tempgroup/, await table('消费组'));
  await btn('设置位置', group);
  await fill('.stream-form label select', '0-0');
  await confirm('设置投递位置');
  await btn('删除', await get('tr', /tempgroup/, await table('消费组')));
  await confirm('确认删除');
  await redisBtn('消费者');
  await input('选择消费组', 'workers');
  await redisBtn('＋ 新建消费者');
  await fill('.stream-form label input', 'receiver');
  await confirm('新建消费者');
  await get('tr', /receiver/, await table('消费者'));
  await redisBtn('待确认消息');
  await get('tr', /old/, await table('待确认'));
  await redisBtn('转交');
  await fill('.stream-form label input', '0');
  await confirm('转交消息');
  const claimed = await get('tr', /receiver/, await table('待确认'));
  await btn('确认', claimed);
  await confirm('确认消息');
  await until('没有待确认消息');
  await redisBtn('消费者');
  await btn('删除', await get('tr', /receiver/, await table('消费者')));
  await confirm('确认删除');
  await until('1 个消费者');
  log('Redis Stream 消费组、投递位置、消费者、待确认转交与确认通过');
}
async function redisCli() {
  await button('CLI');
  await editor('PING\nGET desktop:list\nDBSIZE');
  await button('执行全部');
  const replies = () => all('.series details pre', active()).map((el) => el.textContent);
  await wait(() => replies().length === 3, 'CLI 结果分组');
  check(
    replies()[0].includes('PONG') && replies()[1].includes('WRONGTYPE') && /\d/.test(replies()[2]),
    '单条失败后继续 ' + replies()
  );
  await button('历史记录');
  await input('搜索历史命令', 'dbs');
  await get('button', 'DBSIZE');
  await button('历史记录');
  await editor('SET desktop:cli value\nGET desktop:cli');
  await button('执行全部');
  await btn('取消');
  await button('执行全部');
  await btn('确认执行');
  await wait(() => replies().length === 2 && replies()[1].includes('value'), 'CLI 写入');
  await button('执行当前行');
  await wait(() => replies().length === 1 && replies()[0].includes('value'), 'CLI 当前行');
  await editor('PING\nDBSIZE');
  await selectFirstLine('PING', '执行选区');
  await button('执行选区');
  await wait(() => replies().length === 1 && replies()[0].includes('PONG'), 'CLI 选区');
  await editor('SET desktop:cli forbidden');
  await button('只读执行');
  await wait(() => replies()[0]?.includes('只读'), '只读模式拒绝写入');
  await editor('GE');
  await button('补全');
  await get('.cm-completionLabel', 'GET');
  log('Redis CLI 多条、错误恢复、历史、确认写入和补全通过');
}
async function messages(rabbit) {
  const partition = async (id) => {
    const menu = await byLabel('分区');
    const order = Array.from(menu.options, (o) => o.text);
    check(order.join(',') === '分区 0,分区 1', '分区顺序 ' + order);
    await fill(menu, menu.options[order.indexOf('分区 ' + id)].value);
    check(menu.selectedOptions[0].text === '分区 ' + id, '分区未切换');
  };
  await until(project);
  await button(rabbit ? '队列详情' : 'Topic 详情');
  if (rabbit) {
    await until('消费者');
    await button('队列监控');
    await input('搜索队列监控', project);
    await get('[aria-label="队列监控"]', new RegExp(project));
    await button('刷新指标');
  } else
    await wait(
      () => all('button', active()).filter((b) => b.innerText === '查看分区').length === 2,
      '双分区'
    );
  await button('发送消息');
  await input('消息体', '模拟正文');
  await button('模拟发送');
  await until('模拟消息已入队');
  await button('消费消息');
  await button('预览队首');
  await get('.records summary', /模拟正文/);
  await button('模拟消费');
  await until('待消费 0');
  await button('真实集群');
  await button('发送消息');
  const id = 'desktop-' + Date.now(),
    record = JSON.stringify({ payload: id });
  if (!rabbit) {
    await partition(0);
    await input('消息体', '仅分区0');
    await partition(1);
    check(!(await byLabel('消息体')).value, '分区草稿');
  }
  await input('消息体', record);
  await fill('input[placeholder=可选]', id);
  await click(await get('summary', /Headers/));
  await input('Headers', '{');
  await button('发送到集群');
  await get('[role=alert]');
  await input('Headers', '{"trace":"qa-header"}');
  await button('发送到集群');
  await btn('取消');
  check((await byLabel('消息体')).value === record, '取消发送保留草稿');
  await button('发送到集群');
  await btn('确认发送');
  await until('已发送');
  await button('消费消息');
  const sample = async () => {
    await button('取样并放回');
    await btn('确认取样');
  };
  if (rabbit) await sample();
  else await button('拉取消息');
  const sent = await get('.records summary', new RegExp(id));
  await click(sent);
  await get('.records pre', /qa-header/);
  await button('JSON 树');
  await button('返回文本');
  await input('过滤消息', id);
  check(all('.records summary').length === 1, '实发记录数');
  await input('过滤消息', '');
  if (rabbit) {
    await sample();
    await click(await get('.records summary', new RegExp(id)));
    await until('重新投递');
  } else {
    const start = active().querySelector('option[value="earliest"]').parentElement;
    await fill(start, 'earliest');
    await fill(one('input[type=number]', undefined, active()), 1);
    await button('拉取消息');
    await get('.records summary', /中文0/);
    await button('拉取下一批');
    await get('.records summary', /中文1/);
    await button('上一批');
    await get('.records summary', /中文0/);
    await button('下一批');
    await fill(start, 'offset');
    await input('Offset', '2');
    await button('拉取消息');
    await get('.records summary', /中文2/);
    await partition(0);
    await fill(start, 'offset');
    await input('Offset', '1');
    await button('拉取消息');
    await get('.records summary', /已截断/);
  }
  log((rabbit ? 'RabbitMQ' : 'Kafka') + ' 实际发送、确认、重读与消息过滤通过');
}
async function kafkaCluster() {
  await until(project);
  await wait(() => all('.kf-node', active()).length === 3, '三台 Broker');
  await wait(() => all('.kf-cell.ok', active()).length === 2, '两个健康分区');
  check(all('.kf-stat strong', active()).map(n => n.innerText).join(',') === '3,1,2,0,1', '节点、业务主题、分区、未同步和消费组指标');
  await get('.kf-table td', /6\s*\/\s*6/);
  const node = await get('.kf-node');
  await click(node);
  check(node.getAttribute('aria-pressed') === 'true', '按 Broker 筛选');
  await click(node);
  await messages(false);
  await button('集群监控');
  await until(project);
  await button('写入趋势');
  await get('.kf-ticks button');
  await button('消费组');
  await until(project + '-check');
  await until('存在积压');
  check(one('.kf-summary strong').innerText === '3', '实测已知积压为 3');
  await input('积压筛选','lag');
  await button('定位消息');
  await get('.kf-read-info', /同步正常/);
  check((await byLabel('Offset')).value === '1', '按提交位点定位');
  check((await byLabel('分区')).selectedOptions[0].text === '分区 1', '定位分区 1');
  await button('拉取消息');
  await get('.records summary', /中文1/);
  log('Kafka 三节点、分区同步、写入趋势和积压定位通过');
}
const monitors = { elasticsearch: esCase, redis: redisCase };
const cases = cfg.KAFKA_ONLY === '1' ? { kafka: kafkaCluster } :
  cfg.MONITORS === '1' ? monitors :
  cfg.MONITORS ? { [cfg.MONITORS]: monitors[cfg.MONITORS] } : {
  docker: dockerCase,
  elasticsearch: esCase,
  redis: redisCase,
  kafka: () => messages(false),
  rabbitmq: () => messages(true),
};
const failed = [];
for (const [kind, run] of Object.entries(cases)) {
  try {
    await connect(kind);
    await run();
    log(kind + ' 通过');
  } catch (e) {
    log(kind + ' ' + e + ' ' + e.stack);
    failed.push(kind);
    if (one('button', '取消', dialog())) await btn('取消', dialog());
  }
}
if (failed.length) throw Error('失败 ' + failed.join(','));
if (!cfg.KAFKA_ONLY && !cfg.MONITORS) await extraAuth();
