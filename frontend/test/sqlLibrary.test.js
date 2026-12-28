import assert from 'node:assert/strict';
import test from 'node:test';
import { sqlTemplates, libraryKey, readLibrary, saveQuery, updateQuery, removeQuery } from '../src/lib/sqlLibrary.js';
import { jdbcDriverId, usesEditorQuerySession, initialSchemaName } from '../src/lib/jdbcProducts.js';

test('兼容数据库模板、驱动、查询会话与模式关联', () => {
  for (const type of ['timescaledb','greenplum']) {
    assert.equal(jdbcDriverId(type), 'postgresql');
    assert.equal(initialSchemaName(type), 'public');
    assert.ok(usesEditorQuerySession(type, 'postgres', 'public'));
    assert.ok(sqlTemplates(type)[0].sql.includes(type === 'greenplum' ? 'gp_segment_configuration' : 'hypertables'));
  }
  assert.equal(jdbcDriverId('percona'), 'mysql');
  assert.ok(usesEditorQuerySession('percona', 'demo', ''));
  assert.ok(sqlTemplates('percona', '`shop`.`order`').some(row => row.sql === 'SHOW INDEX FROM `shop`.`order`;'));
  assert.equal(sqlTemplates('sqlite').some(row => row.sql.includes('PROCESSLIST')), false);
});

test('更新收藏只替换所选 SQL，旧版本、空白和超限内容不能覆盖其他窗口的新值', () => {
  let data = '[]';
  const storage = { getItem: () => data, setItem: (_, value) => { data = value; } };
  const [old] = saveQuery('db', '统计', 'SELECT 1', storage);
  const [other] = saveQuery('db', '其他', 'SELECT 2', storage);
  assert.throws(() => updateQuery('db', old, ' ', storage));
  assert.throws(() => updateQuery('db', old, 'x'.repeat(100001), storage));
  const current = updateQuery('db', old, 'SELECT 3', storage);
  assert.deepEqual(current, [other, {title:'统计', sql:'SELECT 3'}]);
  assert.throws(() => updateQuery('db', old, 'SELECT 4', storage), /已被修改/);
  assert.deepEqual(readLibrary('db', storage), current);
});

test('查询收藏按连接、库和模式隔离，拒绝覆盖、损坏与超限内容', () => {
  const data = new Map();
  const storage = { getItem: key => data.get(key), setItem: (key, value) => data.set(key, value) };
  const key = libraryKey('a', 'mysql', 'db', '');
  const [item] = saveQuery(key, '检查', 'SELECT 1;', storage);
  assert.deepEqual(readLibrary(key, storage), [item]);
  assert.deepEqual(readLibrary(libraryKey('a', 'mysql', 'other', ''), storage), []);
  assert.notEqual(key, libraryKey('b', 'mysql', 'db', ''));
  assert.notEqual(key, libraryKey('a', 'mysql', 'db', 'public'));
  assert.throws(() => saveQuery(key, '检查', 'SELECT 2', storage));
  assert.throws(() => saveQuery(key, 'a', 'x'.repeat(100001), storage));
  assert.deepEqual(removeQuery(key, item, storage), []);
  data.set(key, '{}');
  assert.throws(() => saveQuery(key, 'a', 'SELECT 1', storage));
  assert.equal(data.get(key), '{}');
});
