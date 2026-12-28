const engines = [
  ['postgresql', 'postgres', 'postgres', cfg.DB_SECRET],
  ['kingbase', 'test', 'system', cfg.KB_SECRET],
  ['opengauss', 'postgres', 'qatester', cfg.OG_SECRET],
  ['mongodb', 'workqa', 'qa', cfg.DB_SECRET]
];
async function connect([kind, db, user, secret]) {
  const name = 'Test-' + kind;
  log('连接 ' + kind);
  for (const item of all('.ops-asset-expand[aria-expanded="true"]')) await click(item);
  await click(await get('[title="添加连接"]'));
  if (!one('#database-type')) await click(await get('.ops-dialog-root span', '数据库'));
  await fill('#database-type', kind);
  check(one('#database-type').value === kind, '库类型 ' + kind);
  await fill('#connection-name', name);
  await fill('#connection-host', '127.0.0.1');
  await fill('#connection-port', cfg[kind.toUpperCase() + '_PORT']);
  if (kind === 'mongodb') await btn('密码', one('.ops-dialog-root'));
  await fill('#connection-username', user);
  await fill('#connection-password', secret);
  await fill('#database-name', db);
  if (kind === 'mongodb') await fill('#mongo-source', 'admin');
  const box = one('#connection-password').closest('form').querySelector('input[type=checkbox].w-3\\.5');
  if (box && !box.checked) await click(box);
  await btn('测试连接');
  await wait(() => body().includes('连接成功'), kind + ' 测试连接', 18000);
  await btn('添加连接');
  await wait(() => !one('#connection-name'), '保存连接');
  if (!one('span', name)) await click(await get('.ops-group-row'));
  await click(await get('span', name), 'dblclick');
  await sleep(700);
}
const tree = '.database-sidebar-tree__row';
const workspace = () => one('.table-workspace');
async function newQuery(node) {
  await click(node, 'contextmenu');
  await btn('新建查询', await get('.database-sidebar-tree__menu'));
  await get('.cm-content');
}
async function editSQL(text) {
  const cm = await get('.cm-content');
  cm.focus();
  const range = document.createRange();
  range.selectNodeContents(cm);
  const selection = getSelection();
  selection.removeAllRanges();
  selection.addRange(range);
  check(document.execCommand('insertText', false, text), '写入 SQL');
  await sleep(165);
}
async function query(text, button = '运行') {
  await editSQL(text);
  await btn(button, workspace());
  await wait(() => one('.table-workspace__notice'), '无执行反馈', 12000);
  await wait(() => !one('.table-workspace__tool', button)?.disabled, '等待完成');
}
async function selectDB(db) {
  const node = await get(tree, new RegExp('▱ ' + db + '$'));
  if (node.ariaExpanded !== 'true') await click(node);
}
const cells = () => all('.table-workspace__cell');
const rows = () => all('.table-workspace__grid-row');
const hasValue = (v) => cells().some((c) => c.value === v);
const tool = (text) => btn(text, workspace());
const expandAsset = (kind) =>
  click(one('.ops-asset-expand', undefined, one('span', 'Test-' + kind).closest('.ops-asset-row')));
async function sqlCase(engine) {
  const [kind, db] = engine;
  const tag = 'qa_' + Date.now().toString(36);
  await connect(engine);
  await wait(() => one('.object-browser__schema')?.innerText.includes('public'), '对象列表未限定 public');
  await expandAsset(kind);
  await selectDB(db);
  await newQuery(await get(tree, /▱ public$/));
  await query('CREATE SCHEMA ' + tag + ';\nSELECT current_schema();');
  check(hasValue('public'), '默认模式');
  await btn('刷新', one('.database-sidebar-tree'));
  await selectDB(db);
  const schema = await get(tree, new RegExp('▱ ' + tag + '$'));
  await click(schema);
  await newQuery(schema);
  await query(`CREATE TABLE work_items (id INTEGER PRIMARY KEY, title VARCHAR(64), score INTEGER);
COMMENT ON COLUMN work_items.title IS '工作名称';
INSERT INTO work_items SELECT i,'Item'||i,i*2 FROM generate_series(1,32) AS i;
ALTER TABLE work_items ADD COLUMN flag VARCHAR(12) DEFAULT 'yes';
UPDATE work_items SET flag='no' WHERE id=1;
CREATE VIEW work_view AS SELECT * FROM work_items WHERE id=1;
SELECT current_schema(),count(*) FROM work_items;`);
  check(hasValue(tag) && hasValue('32') && all('.table-workspace__batch button').length === 7, '多条 SQL');
  await click(all('.table-workspace__batch button')[4]);
  check(/1 行/.test(one('.table-workspace__notice').innerText), 'UPDATE 反馈');
  await click(all('.table-workspace__batch button')[6]);
  check(hasValue(tag), '切换结果');
  await query('SELECT 991;\nSELECT 992;', '运行当前语句');
  check(hasValue('992') && !hasValue('991') && body().includes('当前语句 ·'), '当前语句');
  await query('SELECT 5;\nSELECT * FROM qa_missing;\nDELETE FROM work_items;');
  check(body().includes('1 条未执行') && one('.table-workspace__notice--error'), '失败中断');
  await query('SELECT count(*) FROM work_items;');
  check(hasValue('32'), '失败后继续');
  await query("UPDATE work_items SET flag='no' WHERE id=-1;");
  check(one('.table-workspace__notice').innerText.includes('影响 0 行'), '零行更新反馈');
  if (kind !== 'opengauss') {
    await query("SELECT * FROM work_items WHERE id LIKE '%12%';");
    check(one('.table-workspace__notice--error')?.innerText.includes('QUERY_FAILED'), '操作符错误归类');
  }
  await query("BEGIN; UPDATE work_items SET title='rolled' WHERE id=1; ROLLBACK; SELECT title FROM work_items WHERE id=1;");
  check(hasValue('Item1'), '事务回滚');
  log(kind + ' 多条/当前/错误中断/模式隔离/零行更新/事务回滚通过');
  await editorChecks(kind);
  await tool('查询库');
  const library = await get('.library');
  await btn(/^本页历史/, library);
  await fill('[aria-label="检索查询库"]', '7788');
  await get('.library .preview pre', /7788/);
  await fill('[aria-label="收藏名称"]', 'qa-favorite');
  await btn(/^收藏当前 SQL/, library);
  await get('.library .list strong', 'qa-favorite');
  await btn('删除收藏', library);
  await btn('确认删除', library);
  await get('.library .list p', '暂无匹配的查询');
  await click(await get('.ops-dialog-root [aria-label="关闭"]'));
  await editSQL('SELECT 1;\n'.repeat(450) + 'SELECT * FROM work_items w WHERE w.ti');
  await tool('补全');
  await get('.cm-completionLabel', /title/);
  log(kind + ' 长脚本字段补全通过');
  await click(await get(tree, /◉ 视图/));
  await click(await get(tree, 'work_view'), 'dblclick');
  await tool('运行');
  await wait(() => rows().length === 1 && hasValue('Item1'), '从视图生成查询');
  log(kind + ' 查询历史/收藏/视图读取通过');
  await click(await get(tree, /▦ 表/));
  await click(await get(tree, 'work_items'), 'dblclick');
  await wait(() => rows().length === 32, '数据浏览');
  await transfer(engine, tag, schema);
  await fill('[aria-label="每页显示条数"]', 25);
  await wait(() => rows().length === 25, '每页条数');
  await click(await get('.table-workspace__pagination [title="下一页"]'));
  await wait(() => rows().length === 8, '翻页');
  await click(await get('.table-workspace__pagination [title="上一页"]'));
  await wait(() => rows().length === 25, '上一页');
  await tool('筛选与排序');
  await tool('添加条件');
  await fill('[aria-label="筛选值"]', '12');
  await tool('应用');
  await wait(() => rows().length === 1 && cells()[0].value === '12', '整数主键包含');
  await fill('[aria-label="比较方式"]', 'not_contains');
  await fill('[aria-label="筛选值"]', '2');
  await tool('应用');
  await wait(
    () =>
      rows().length === 20 &&
      rows().every((row) => !one('input.table-workspace__cell', undefined, row).value.includes('2')),
    '整数主键不包含'
  );
  await fill('[aria-label="比较方式"]', 'contains');
  await fill('[aria-label="筛选字段"]', '工作名称');
  await click(await get('[role=option]', /title/));
  await fill('[aria-label="筛选值"]', 'Item2');
  await tool('添加排序');
  await tool('应用');
  await wait(() => rows().length === 11, '说明搜索及筛选');
  log(kind + ' 分页/按字段说明筛选通过');
  await tool('重置');
  await wait(() => rows().length === 25, '重置筛选');
  await fill('[aria-label="每页显示条数"]', 50);
  await wait(() => rows().length === 33, '恢复大页');
  await click(cells()[1], 'dblclick');
  await fill('[aria-label="字段内容"]', '{"k":1}');
  await btn('格式化 JSON', one('.cell-editor'));
  check(one('[aria-label="字段内容"]').value.includes('\n'), '单元格格式化');
  await btn('应用到草稿', one('.cell-editor'));
  await tool('放弃');
  await fill(cells()[1], 'discarded');
  await tool('放弃');
  check(!hasValue('discarded'), '放弃更改');
  await fill(cells()[1], 'edited');
  await tool(/^保存/);
  await tool('刷新');
  await fill('[aria-label="在当前结果中查找"]', 'edited');
  await wait(() => rows().length === 1, '写入和刷新');
  await fill('[aria-label="在当前结果中查找"]', '');
  await tool('表单');
  await tool('下一条');
  await tool('上一条');
  await fill('[aria-label="查找字段"]', 'title');
  check(all('textarea', workspace()).length === 1, '表单筛选');
  await tool('表格');
  await click(one('input[aria-label="选择第 1 行"]'));
  await click(one('input[aria-label="选择第 2 行"]'));
  await tool('改字段');
  await fill('[aria-label="批量更新字段"]', '工作名称');
  await click(await get('[role=option]', /title/));
  await fill('.table-workspace__bulk-panel label input', 'two_updated');
  await btn('应用', one('.table-workspace__bulk-panel'));
  await wait(() => body().includes('已更新 2 条记录'), '批量修改');
  await tool('编辑 SQL');
  await query("SELECT count(*) FROM work_items WHERE title='two_updated';");
  check(hasValue('2'), '表内 SQL 核对');
  log(kind + ' 表格/表单/保存/放弃/批量更新通过');
  await design(kind);
  await objectChecks(kind, tag);
  await expandAsset(kind);
}
async function objectChecks(kind, tag) {
  const parent = await get('.session-tab', new RegExp('Test-' + kind));
  await click(parent);
  const browser = await get('.object-browser');
  await btn('刷新', browser);
  await fill('.object-browser__search input', 'work_it');
  await click(await get('.object-browser__row', /work_items/));
  await get('.object-browser__column-list', /extra_field/);
  await btn('DDL', browser);
  await get('.object-browser__ddl pre', /CREATE TABLE/i);
  await fill('.object-browser__search input', '');
  await btn('新建表', browser);
  await fill('[aria-label="表名"]', 'created_ui');
  await btn('SQL 预览', one('.table-designer'));
  check(one('.table-designer pre').innerText.includes(tag), '建表目标模式');
  await btn('保存', one('.table-designer'));
  await btn('确认执行');
  await get('.table-designer h2', 'created_ui');
  await click(parent);
  await btn('刷新', browser);
  await get('.object-browser__row', /created_ui/);
  log(kind + ' 对象搜索/查看 DDL/可视化建表通过');
}
async function cross(engine) {
  const [kind, db] = engine;
  if (!one('span', 'Test-' + kind)) await connect(engine);
  await expandAsset(kind);
  await selectDB(db);
  const other = 'qadb' + Date.now().toString(36);
  await newQuery(await get(tree, /▱ public$/));
  const table = other + '_same';
  await query(
    'CREATE DATABASE ' +
      other +
      '; CREATE TABLE ' +
      table +
      '(id INTEGER PRIMARY KEY, title VARCHAR(32)); INSERT INTO ' +
      table +
      " VALUES(1,'parent');"
  );
  check(!one('.table-workspace__notice--error'), '建库');
  await btn('刷新', one('.database-sidebar-tree'));
  const node = await get(tree, new RegExp('▱ ' + other + '$'));
  await runFile(node);
  await newQuery(node);
  await query('SELECT current_database(), count(*) FROM synced;');
  check(hasValue('0'), '库节点 SQL 文件建表');
  check(hasValue(other), '跨库查询预期 ' + other + ' 实际 ' + cells()[0]?.value);
  await selectDB(other);
  const schema = await get(tree, /▱ public$/);
  await click(schema);
  await newQuery(schema);
  await query(
    'CREATE TABLE ' +
      table +
      '(id INTEGER PRIMARY KEY, title VARCHAR(32)); INSERT INTO ' +
      table +
      " VALUES(1,'real_other'); SELECT current_database();"
  );
  check(hasValue(other), '跨库模式');
  if (kind !== 'opengauss') {
    await click(await get('.session-tab', new RegExp('Test-' + kind)));
    const browser = await get('.object-browser');
    await btn('刷新', browser);
    await click(await get('.object-browser__row', new RegExp(table)), 'contextmenu');
    await btn('复制表（结构和数据）', await get('.object-browser__context-menu'));
    await btn('复制', await get('.ops-dialog-root'));
    const copied = await get('.object-browser__row', new RegExp(table + '_copy'));
    await click(copied, 'dblclick');
    await wait(() => hasValue('real_other'), '跨库复制数据');
    await click(await get('.session-tab', new RegExp('Test-' + kind)));
    await click(copied, 'contextmenu');
    await btn('删除表', await get('.object-browser__context-menu'));
    await btn('删除表', await get('.ops-dialog-root'));
    await get('.object-browser__status', /已删除表/);
    log(kind + ' 对象菜单跨库复制和删除通过');
  }
  await click(await get(tree, /▦ 表/));
  await click(await get(tree, table), 'dblclick');
  await wait(() => hasValue('real_other'), '跨库表格');
  await fill(cells()[1], 'other_edited');
  await tool(/^保存/);
  await tool('刷新');
  await wait(() => !one('.table-workspace__tool', '刷新').disabled && hasValue('other_edited'), '跨库保存');
  await click(one('input[aria-label="选择第 1 行"]'));
  await tool('删除');
  await btn('删除', await get('.ops-dialog-root'));
  await wait(() => rows().length === 0 && body().includes('已删除 1 条记录'), '跨库删除');
  await newQuery(schema);
  await query('SELECT count(*) FROM ' + table);
  check(hasValue('0'), '复查删除');
  await newQuery(await get(tree, new RegExp('▱ ' + db + '$')));
  await query('SELECT title FROM public.' + table);
  check(hasValue('parent'), '父库同名表必须不受影响');
  log(kind + ' 跨库新建查询/同名表浏览/保存/删除及原库隔离通过');
}
async function runFile(node) {
  await click(node, 'contextmenu');
  await btn('运行 SQL 文件…', one('.database-sidebar-tree__menu'));
  await get('.sql-file-progress h3', '执行完成');
  await btn('关闭', one('.sql-file-progress'));
}
async function transfer(engine, tag, schema) {
  const kind = engine[0];
  const modal = () => one('.transfer');
  const action = (text) => btn(text, modal());
  await runFile(schema);
  await tool('导入');
  await action('选择 CSV 或 JSON 文件');
  await action('下一步');
  await fill('.target-search', '工作名称');
  await fill('[aria-label="映射到 title"]', 'title');
  await click(await get('[role=option]', /title/));
  await action('预览变更');
  await action('确认写入 1 行');
  await action('完成');
  await wait(() => hasValue('imported'), '导入刷新');
  for (const format of ['csv', 'json', 'sql']) {
    await tool('导出');
    await fill('.transfer .settings select', format);
    await action('预览数据');
    await action('保存文件');
    await get('.transfer .done', /已导出 33 行/);
    await action('完成');
  }
  log(kind + ' SQL 文件/CSV 导入/三种格式导出通过');
  await tool('编辑 SQL');
  await query("DELETE FROM work_items WHERE id=32; UPDATE work_items SET title='changed' WHERE id=77;");
  await tool('刷新');
  await wait(() => rows().length === 32 && hasValue('changed'), '准备合并测试数据');
  await tool('导入');
  await action('选择 CSV 或 JSON 文件');
  await action('下一步');
  await fill('.transfer .line select', 'merge');
  await action('预览变更');
  await action('确认写入 2 行');
  await action('完成');
  await wait(() => rows().length === 33 && hasValue('Item32') && hasValue('imported'), '合并导入回读');
  log(kind + ' 本库导出 JSON 按主键新增并更新通过');
  await tool('数据同步');
  const target = await get('.transfer .settings select');
  const session = [...target.options].find((o) => o.text.includes('Test-' + kind));
  await wait(() => !target.matches(':disabled'), '目标加载');
  await fill(target, session.value);
  const selectors = () => all('.transfer .settings select');
  await wait(
    () =>
      selectors()[2] && !target.matches(':disabled') && [...selectors()[2].options].some((o) => o.value === tag),
    '选择目标模式'
  );
  await fill(selectors()[2], tag);
  await wait(
    () => !target.matches(':disabled') && [...selectors()[3].options].some((o) => o.value === 'synced'),
    '目标表'
  );
  await fill(selectors()[3], 'synced');
  await action('下一步');
  await fill('.target-search', '同步名称');
  await fill('[aria-label="映射到 title"]', '工作名称');
  await click(await get('[role=option]', /title/));
  await action('预览变更');
  await action('确认写入 33 行');
  await action('完成');
  await tool('编辑 SQL');
  await query('SELECT count(*) FROM synced;');
  check(hasValue('33'), '核对目标表');
  log(kind + ' 映射/同步/目标表核对通过');
  await tool('刷新');
}
async function design(kind) {
  await click(await get('[title="查看 work_items 表结构"]'));
  await get('.table-designer [aria-label="字段名 4"]');
  const designBtn = (text) => btn(text, one('.table-designer'));
  await fill('[aria-label="查找设计字段"]', '工作名称');
  check(all('.table-designer tbody tr').length === 1, '设计字段过滤');
  await fill('[aria-label="查找设计字段"]', '');
  await designBtn('＋ 添加字段');
  await fill('[aria-label="字段名 5"]', 'extra_field');
  await designBtn('SQL 预览');
  check(/ALTER TABLE/i.test(one('.table-designer pre').innerText), '结构预览');
  await designBtn('保存');
  await btn('确认执行');
  await wait(() => body().includes('已执行 1 条语句'), '设计保存');
  await designBtn('索引');
  const pk = await get('.indexes tbody tr', /主键/);
  check(pk.innerText.includes('约束保护') && !one('button', '删除', pk), '主键保护');
  await designBtn('新建索引');
  await fill('[placeholder="idx_customer_status"]', 'idx_qa_title');
  await fill('[aria-label="索引字段 1"]', 'title');
  await btn('添加索引字段');
  await fill('[aria-label="索引字段 2"]', 'score');
  await click(one('[aria-label="索引字段 2"]').closest('.row').querySelector('input[type=checkbox]'));
  await btn('创建索引');
  const created = await get('.indexes tbody tr', /idx_qa_title/);
  check(/title\s*,\s*score DESC/.test(created.innerText), '复合索引方向 ' + created.innerText);
  await btn('删除', one('.indexes tbody tr', /idx_qa_title/));
  await btn('确认删除');
  await wait(() => body().includes('已删除索引'), '删除索引');
  log(kind + ' 设计表/新增字段/预览/索引管理通过');
}
async function editorChecks(kind) {
  await editSQL('select id,title from work_items where id=1;');
  await tool('格式化 SQL');
  await wait(
    () => all('.cm-content .cm-line').length > 1 && one('.cm-content').innerText.includes('SELECT'),
    '格式化'
  );
  check(one('.cm-lineNumbers') && one('.cm-line span'), '行号和高亮');
  await editSQL('SELECT * FROM work_it');
  await tool('补全');
  await get('.cm-completionLabel', /work_items/);
  await editSQL('SELECT w.ti FROM work_items w;');
  const cm = one('.cm-content');
  function select(line, start, end) {
    const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    let pos = 0,
      node;
    while ((node = walker.nextNode())) {
      const next = pos + node.length;
      if (start >= pos && start <= next) range.setStart(node, start - pos);
      if (end >= pos && end <= next) {
        range.setEnd(node, end - pos);
        break;
      }
      pos = next;
    }
    getSelection().removeAllRanges();
    getSelection().addRange(range);
  }
  select(one('.cm-line', undefined, cm), 11, 11);
  await sleep(150);
  await tool('补全');
  await get('.cm-completionLabel', /title/);
  await editSQL('SELECT 1122;\nSELECT 3344;');
  const line = one('.cm-line', undefined, cm);
  select(line, 0, line.textContent.length);
  await sleep(150);
  await tool('运行');
  await wait(() => hasValue('1122') && one('.table-workspace__notice').innerText.includes('选区'), '运行选区');
  await editSQL('SELECT 5566;\nSELECT 7788;');
  cm.dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, shiftKey: true, bubbles: true, cancelable: true })
  );
  await wait(() => hasValue('7788') && !hasValue('5566') && body().includes('当前语句 ·'), '快捷键执行当前语句');
  log(kind + ' 格式化/行号/高亮/表与列补全/选中执行通过');
}
async function mongoCase() {
  await connect(engines[3]);
  const root = await get('section[aria-label="MongoDB 文档"]');
  const mb = (text) => btn(text, root);
  const col = await get('select[aria-label="数据库"]');
  check(col.value === 'workqa', 'MongoDB 默认库');
  await click(await get('button[title="samples"]'));
  const docs = () => all('article pre', root);
  await wait(() => docs().length === 20, '文档加载');
  await fill('[aria-label="每页条数"]', 10);
  await mb('下一页');
  await wait(() => body().includes('11–20 条'), '下一页');
  await mb('上一页');
  const [filter, sort] = all('.query input', root);
  await fill(filter, '{"n":{"$gte":50}}');
  await fill(sort, '{"n":-1}');
  await mb('查询');
  await wait(() => docs()[0]?.innerText.includes('Row60'), '排序过滤');
  await mb('JSON 树');
  await mb('收起');
  await fill(filter, '{broken}');
  await mb('查询');
  await get('.db-note[role=alert]');
  await mb('重置');
  await wait(() => docs().length === 10, '重置');
  log('MongoDB 分页/排序/筛选/JSON 树/错误恢复通过');
  const id = 'gui' + Date.now();
  const find = async () => {
    await fill(filter, JSON.stringify({ _id: id }));
    await mb('查询');
  };
  await mb('新增文档');
  await editSQL('{oops}');
  await btn('确认新增');
  await get('.db-form [role=alert]');
  const doc = JSON.stringify({
    _id: id,
    label: 'original',
    nested: [{ amount: { $numberLong: '9007199254740993' } }]
  });
  await editSQL(doc);
  await btn('确认新增');
  await wait(() => !one('.db-form'), '新增');
  await find();
  await wait(() => docs().length === 1 && docs()[0].innerText.includes('9007199254740993'), '长整数');
  await mb('新增文档');
  await editSQL(doc);
  await btn('确认新增');
  await get('.db-form [role=alert]');
  await btn('取消', one('.db-form'));
  await mb('编辑');
  await editSQL(doc.replace('original', 'updated'));
  await btn('保存修改');
  await wait(() => !one('.db-form'), '更新');
  await mb('刷新');
  await wait(() => docs()[0]?.innerText.includes('updated'), '刷新验证修改');
  await mb('删除');
  await btn('取消', one('.db-form'));
  await mb('删除');
  await btn('确认删除');
  await wait(() => body().includes('没有符合条件的文档'), '删除验证');
  await mb('重置');
  await fill('[aria-label="搜索集合"]', 'extr');
  check(!one('button[title="samples"]'), '集合过滤');
  await click(await get('button[title="extra"]'));
  await wait(() => docs()[0]?.innerText.includes('other'), '切换集合');
  await fill('[aria-label="搜索集合"]', '');
  await fill(col, 'admin');
  await wait(() => !col.disabled && col.value === 'admin' && !one('button[title="extra"]'), '切换数据库');
  await fill(col, 'workqa');
  await get('button[title="samples"]');
  log('MongoDB 文档增删改/重复主键/长整数/刷新/集合切换通过');
}
const failed = [];
for (const engine of engines) {
  try {
    if (engine[0] === 'mongodb') await mongoCase();
    else {
      await sqlCase(engine);
      await cross(engine);
    }
  } catch (e) {
    log(engine[0] + ' ' + e + ' ' + e.stack);
    failed.push(engine[0]);
  }
}
if (failed.length) throw Error('失败 ' + failed.join(','));
