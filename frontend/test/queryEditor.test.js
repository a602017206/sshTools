import test from 'node:test';
import assert from 'node:assert/strict';
import { EditorState } from '@codemirror/state';
import { CompletionContext } from '@codemirror/autocomplete';
import { queryDialect, createQueryCompletions, formatQuery } from '../src/lib/queryEditor.js';

function fixture(databaseType = 'postgresql', tableContext = {}) {
  const requests = [];
  const api = {
    async ListDatabaseObjects(id, db, schema, types) {
      requests.push([id, db, schema, types]);
      return ['apps', 'users', 'Active Users', 'order'];
    },
    async GetTableSchemaInSchema(id, db, schema, table) {
      requests.push([id, db, schema, table]);
      return { columns: [{ name: 'id', type: 'int' }, { name: table === 'apps' ? 'app_state' : 'email', type: 'text' }] };
    }
  };
  const source = createQueryCompletions(api, { sessionId: 's', databaseName: 'db', schemaName: 'public', databaseType, ...tableContext });
  async function complete(text, explicit = false) {
    const pos = text.indexOf('|');
    const state = EditorState.create({ doc: text.replace('|', ''), extensions: [queryDialect(databaseType).extension] });
    const result = await source.complete(new CompletionContext(state, pos, explicit));
    return result?.options || [];
  }
  return { complete, requests, source, api };
}

test('表名按当前库与 Schema 读取，复用请求并支持结构刷新', async () => {
  const { complete, requests, source } = fixture();
  const [items] = await Promise.all([complete('select * from ap|'), complete('select * from public.|')]);
  assert.equal(items.find(item => item.label === 'Active Users').apply, '"Active Users"');
  assert.equal(items.find(item => item.label === 'order').apply, '"order"');
  assert.deepEqual(requests, [['s', 'db', 'public', ['TABLE', 'VIEW']]]);
  source.clear();
  assert.ok((await complete('select * from |')).some(item => item.label === 'apps'));
  assert.equal(requests.length, 2);
});

test('只读取当前语句中的目标别名，正确解析带引号表名、JOIN 与字段前缀', async () => {
  const { complete, requests } = fixture();
  const items = await complete('select * from users a; select a.ap| from "public"."apps" as a join users u on u.id=a.id');
  assert.deepEqual(items.map(item => item.label), ['id','app_state']);
  assert.equal(requests.filter(req => req[3] === 'users').length, 0);
  assert.ok((await complete('select * from apps a where a.|')).some(item => item.label === 'app_state'));
  assert.equal(requests.filter(req => req[3] === 'apps').length, 1);
});

test('DML 和无前缀字段、直接表名与手动补全', async () => {
  const { complete } = fixture('mysql');
  for (const text of ['update apps set app_|', 'insert into apps (ap|)', 'select apps.|', 'select | from apps']) {
    assert.ok((await complete(text, true)).some(item => item.label === 'app_state'), text);
  }
});

test('字符串、注释和其他 Schema 不提供当前表的列，元数据异常允许重试', async () => {
  const { complete, requests, api } = fixture();
  for (const text of ["select 'abc|' from apps", 'select 1 -- apps.|', 'select /* apps.| */ 1']) {
    assert.deepEqual(await complete(text, true), []);
  }
  assert.equal(requests.length, 0);
  assert.deepEqual(await complete('select u.| from other.users u'), []);
  const load = api.GetTableSchemaInSchema;
  api.GetTableSchemaInSchema = () => Promise.reject(new Error('closed'));
  assert.deepEqual(await complete('select users.|'), []);
  api.GetTableSchemaInSchema = load;
  assert.ok((await complete('select users.|')).some(item => item.label === 'email'));
});

test('格式化保留选区边界的空白、字符串、注释和多个语句', async () => {
  const text = await formatQuery("  select a,b from apps where name='a;b'; -- 备注\nselect $$x;y$$;\n", 'postgresql');
  assert.match(text, /^  SELECT\n/);
  assert.match(text, /'a;b'/);
  assert.match(text, /-- 备注\n/);
  assert.ok(text.endsWith('$$x;y$$;\n'));
  assert.equal(await formatQuery('   ', 'sqlite'), '   ');
  await assert.rejects(formatQuery("select 'unclosed", 'postgresql'), /未闭合/);
});

test('已加引号的列名按完整标识符替换，候选匹配输入的引号', async () => {
  const { complete } = fixture();
  for (const sql of ['select a."app_|" from apps a', 'select a."app_state"| from apps a']) {
    const field = (await complete(sql, true)).find(item => item.label === '"app_state"');
    assert.equal(field?.apply, '"app_state"');
  }
});

test('表页在没有 FROM 时使用本表字段，有显式目标时只使用对应表的字段', async () => {
  const { complete, requests, source } = fixture('postgresql', {
    tableName: 'apps', tableColumns: [{ name: 'cached_column', type: 'int' }]
  });
  const fields = await complete('SELECT ca|');
  assert.ok(fields.some(item => item.label === 'cached_column'));
  assert.ok(!requests.some(req => req[3] === 'apps'));
  const other = await complete('SELECT e| FROM users');
  assert.ok(other.some(item => item.label === 'email'));
  assert.ok(!other.some(item => item.label === 'cached_column'));
  assert.ok((await complete('SELECT * FROM us|')).some(item => item.label === 'users'));
  source.clear();
  assert.ok((await complete('SELECT ap|')).some(item => item.label === 'app_state'));
});

test('Oracle 未选 Schema 时不自动全库扫列', async () => {
  const { complete, requests } = fixture('oracle', { schemaName: '', tableName: 'apps' });
  await complete('SELECT apps.|');
  assert.equal(requests.length, 0);
});

test('长脚本首屏之外的当前语句也能解析别名，不从注释中补全', async () => {
  const { complete } = fixture();
  const prefix = 'select 1;\n'.repeat(380);
  const result = await complete(prefix + 'select a.ap| from apps a');
  assert.deepEqual(result.map(item => item.label), ['id', 'app_state']);
  assert.deepEqual(await complete(prefix + 'select 1 -- apps.|', true), []);
});

test('大文档尾部在分段解析后仍可补全，已取消的请求不加载元数据', async () => {
  const { source, complete, requests } = fixture();
  const prefix = 'select 1;\n'.repeat(1800);
  const state = EditorState.create({
    doc: prefix + 'select a.ap from apps a',
    extensions: [queryDialect('postgresql').extension]
  });
  const context = new CompletionContext(state, prefix.length + 11, true);
  Object.defineProperty(context, 'aborted', { value: true });
  assert.equal(await source.complete(context), null);
  assert.equal(requests.length, 0);
  const items = await complete(prefix + 'select a.ap| from apps a');
  assert.deepEqual(items.map(item => item.label), ['id', 'app_state']);
});
