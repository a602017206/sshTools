import test from 'node:test';
import assert from 'node:assert/strict';
import {
  canTransferTo, transferScope, loadTransferTable, mappingSourceMetadata, loadSourceMetadata, autoMapping, selectColumns, compareRows, selectedChanges
} from '../src/lib/tableTransfer.js';

const fields = [
  { name: 'tenant', is_primary_key: true },
  { name: 'id', is_primary_key: true },
  { name: 'note', nullable: true }
];
const source = { columns: ['id', 'TENANT', 'note'], rows: [
  ['b|c', 'a', ''], ['c', 'a|b', null], ['3', 'a', 'A']
] };
const target = { columns: ['note', 'tenant', 'id'], rows: [
  [null, 'a', 'b|c'], ['A', 'a', '3'], ['仅目标', 'a', '4']
] };
const mapping = autoMapping(source.columns, fields);
const plan = mode => compareRows(source, fields, mapping, target, mode);

test('单向合并按复合主键精确比对，区分空串和 NULL，保留独有行', () => {
  assert.deepEqual(mapping, [1, 0, 2]);
  const delta = plan('merge');
  assert.deepEqual(delta.counts, { insert: 1, update: 1, skip: 1 });
  assert.deepEqual(delta.rows[0].before, ['a', 'b|c', null]);
  assert.deepEqual(delta.rows[0].values, ['a', 'b|c', '']);
  delta.rows[1].selected = false;
  delta.rows[2].selected = true;
  const payload = selectedChanges({ database: 'd', schema: 's', product: 'mysql', table: 't' }, delta);
  assert.deepEqual(payload.keys, ['tenant', 'id']);
  assert.deepEqual(payload.rows.map(r => r.number), [1]);
  delta.rows[0].selected = false;
  assert.throws(() => selectedChanges({}, delta), /选择/);
});

test('仅新增、仅更新和追加有不同写入范围', () => {
  assert.deepEqual(plan('insert').counts, { insert: 1, update: 0, skip: 2 });
  assert.deepEqual(plan('update').counts, { insert: 0, update: 1, skip: 2 });
  assert.deepEqual(compareRows(source, fields, mapping, null, 'append').counts, { insert: 3, update: 0, skip: 0 });
  const noKey = [{ name: 'note', nullable: true }];
  assert.throws(() => compareRows(source, noKey, [2], target, 'merge'), /主键/);
  assert.equal(compareRows(source, noKey, [2], null, 'append').rows.length, 3);
});

test('拒绝缺失主键、空主键和源或目标重复键', () => {
  assert.throws(() => compareRows(source, fields, [1, -1, 2], target, 'merge'), /主键/);
  assert.throws(() => compareRows(source, fields, [1, 1, 2], target, 'merge'), /一次/);
  assert.throws(() => compareRows({ ...source, rows: [[null, 'a', '']] }, fields, mapping, target, 'merge'), /NULL/);
  assert.throws(() => compareRows({ ...source, rows: source.rows.concat(source.rows) }, fields, mapping, target, 'merge'), /主键重复/);
  assert.throws(() => compareRows(source, fields, mapping, { ...target, rows: target.rows.concat(target.rows) }, 'update'), /目标主键重复/);
  assert.throws(() => compareRows(source, fields, mapping, { ...target, columns: [] }, 'update'), /结构已变更/);
});

test('列映射不猜测重名来源，跳过二进制，导出只含所选列', () => {
  assert.deepEqual(autoMapping(['ID', 'id', 'data'], [{ name: 'Id' }, { name: 'data', type: 'BLOB' }]), [-1, -1]);
  assert.deepEqual(selectColumns(source, [2]), { columns: ['note'], rows: [[''], [null], ['A']] });
  assert.throws(() => selectColumns(source, []), /至少/);
  assert.throws(() => selectColumns({ columns: ['id', 'id'], rows: [] }, [0, 1]), /重复/);
});

test('限制可写库、阻止跨 PostgreSQL 目录误写，超限时不静默截断', async () => {
  assert.equal(canTransferTo('doris'), false);
  assert.equal(canTransferTo('starrocks'), false);
  assert.equal(canTransferTo('duckdb'), true);
  assert.equal(canTransferTo('tidb'), true);
  assert.throws(() => transferScope({ metadata: { db_type: 'postgresql', database: 'app' } }, 's', 'other', 'public', 't'), /直接连接/);
  const scope = transferScope({ metadata: { db_type: 'sqlite', database: '/tmp/app.db' } }, 's', 'main', '', 'a"b');
  const api = { ExecuteDatabaseQuery: async (session, sql) => {
    assert.equal(session, 's');
    assert.equal(sql, 'SELECT * FROM "main"."a""b" LIMIT 5001;');
    return JSON.stringify({ columns: ['id'], rows: Array(5001).fill(['1']) });
  } };
  await assert.rejects(loadTransferTable(api, scope), /未截断/);
});

test('导入列按同名字段补充说明，精确名称优先，大小写有歧义时不猜测', () => {
  const fields = [
    { name: 'id', description: '编号' },
    { name: 'STATUS', description: '大写状态' },
    { name: 'status', description: '小写状态' }
  ];
  const metadata = mappingSourceMetadata(['ID', 'status', 'Status', 'other'], fields);
  assert.equal(metadata.ID.description, '编号');
  assert.equal(metadata.status.description, '小写状态');
  assert.equal(metadata.Status, undefined);
  assert.equal(metadata.other, undefined);
});

test('同步从来源表读取说明，无法读取时仅按名称搜索', async () => {
  const scope = { sessionId: 'source', database: 'app', schema: 'public', table: 'users' };
  const api = { GetTableSchemaInSchema: async (...args) => {
    assert.deepEqual(args, ['source', 'app', 'public', 'users']);
    return { columns: [{ name: 'name', description: '原用户名' }] };
  } };
  const metadata = await loadSourceMetadata(api, scope, ['name']);
  assert.equal(metadata.name.description, '原用户名');
  api.GetTableSchemaInSchema = async () => { throw new Error('无元数据权限'); };
  assert.deepEqual(await loadSourceMetadata(api, scope, ['name']), {});
});
