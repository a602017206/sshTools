import test from 'node:test';
import assert from 'node:assert/strict';
import { hydrateFields, validateDesign, guardedMySQLFields, primaryConstraintSQL, columnComments } from '../src/lib/tableDesign.js';
import { buildAlterTableStatements } from '../src/lib/tableAlterSQL.js';
import { buildCreateTableSQL } from '../src/lib/tableDefinitionSQL.js';
import { indexListSQL, parseIndexes, indexStatement } from '../src/lib/tableIndexes.js';

const schema = [
  { name: 'id', is_primary_key: true, type: 'BIGINT', column_size: 20 },
  { name: 'total', type: 'DECIMAL', column_size: 12, decimal_digits: 2, nullable: true },
  { name: 'note', type: 'VARCHAR', column_size: 30, default_value: "O'Neil", has_default: true }
];
const mysql = { databaseType: 'mysql', databaseName: "o'neil", tableName: 'orders' };
const local = { databaseType: 'sqlite', databaseName: 'main', schemaName: '', tableName: 'orders' };

test('字段草稿保留精度与转义，阻止空字段误删、碰撞、不合法精度及主键误删', () => {
  const originals = hydrateFields(schema, 'mysql');
  assert.equal(originals[1].length, '12,2');
  assert.equal(originals[2].defaultValue, "'O''Neil'");
  const check = patch => validateDesign('orders', [originals[0], { ...originals[1], ...patch }, originals[2]], originals, 'mysql');
  assert.equal(check({}), '');
  assert.match(check({ name: '' }), /未命名/);
  assert.match(check({ name: 'ID' }), /重复/);
  assert.match(check({ length: '5,6' }), /小数/);
  assert.match(check({ defaultValue: '0; SELECT 1' }), /单个/);
  assert.match(validateDesign('t', originals.slice(1), originals, 'mysql'), /主键/);
});

test('MySQL 自增只允许无默认值的整数首主键', () => {
  const fields = hydrateFields(schema, 'mysql').map(field => ({ ...field, _originalName: '' }));
  fields[0].autoIncrement = true;
  assert.equal(validateDesign('orders', fields, [], 'mysql'), '');
  assert.match(buildCreateTableSQL({ ...mysql, fields }), /NOT NULL AUTO_INCREMENT/);
  fields[0].defaultValue = '123';
  assert.match(validateDesign('orders', fields, [], 'mysql'), /自增/);
});

test('MySQL 特殊列改名不会通过重建列丢失自增等属性', () => {
  const originalFields = guardedMySQLFields(hydrateFields(schema, 'mysql'), 'CREATE TABLE orders (\n  `id` bigint unsigned NOT NULL AUTO_INCREMENT,\n  `total` decimal(12,2)\n)');
  assert.deepEqual(originalFields.map(f => f.guarded), [true, false, true]);
  const fields = originalFields.map((field, i) => i ? field : { ...field, name: 'order_id' });
  const statements = buildAlterTableStatements({ ...mysql, originalFields, fields });
  assert.equal(statements.length, 1);
  assert.match(statements[0], /RENAME COLUMN `id` TO `order_id`/);
});

test('PG 按真实约束名变更主键，缺少名称时禁止替换', () => {
  const scope = { databaseType: 'postgresql', schemaName: "my'app", tableName: 'orders' };
  const originalFields = hydrateFields(schema, 'postgresql');
  const fields = originalFields.map((field, i) => ({ ...field, primary: i === 2 }));
  assert.match(primaryConstraintSQL(scope), /"my''app"."orders"/);
  assert.match(validateDesign('orders', fields, originalFields, 'postgresql'), /约束名/);
  originalFields[0].constraintName = 'custom"key';
  assert.equal(validateDesign('orders', fields, originalFields, 'postgresql'), '');
  assert.match(buildAlterTableStatements({ ...scope, originalFields, fields }).join(' '), /DROP CONSTRAINT "custom""key"/);
  assert.match(columnComments(scope, [{ name: 'name', comment: "O'Neil" }])[0], /'O''Neil'/);
});

test('本地文件库表设计支持创建、增加、重命名及删除，不将文件路径写入 SQL', () => {
  for (const databaseType of ['sqlite', 'duckdb']) {
    const scope = { ...local, databaseType, databaseName: '/tmp/test', schemaName: 'main' };
    const originalFields = hydrateFields(schema, databaseType);
    assert.match(buildCreateTableSQL({ ...scope, fields: originalFields }), /^CREATE TABLE "main"."orders"/);
    const fields = [originalFields[0], { ...originalFields[1], name: 'amount' }, { ...originalFields[2], name: 'extra', _originalName: '' }];
    const sql = buildAlterTableStatements({ ...scope, originalFields, fields }).join(' ');
    assert.match(sql, /RENAME COLUMN "total" TO "amount"/);
    assert.match(sql, /DROP COLUMN "note"/);
    assert.match(sql, /ADD COLUMN "extra"/);
    assert.doesNotMatch(sql, /tmp/);
  }
});

test('复合索引按字段顺序合并，主键与约束不允许删除', () => {
  const rows = [['ix', '1', '0', 'BTREE', 'total', 'D', '0'], ['ix', '1', '0', 'BTREE', 'id', 'A', '0'],
    ['pk', 't', 'true', 'BTREE', 'id', 'A', '0'], ['unique_name', true, false, 'BTREE', 'title', 'A', 1]];
  const [pk, index, unique] = parseIndexes(rows);
  assert.equal(indexStatement(local, pk, true), '');
  assert.equal(indexStatement(local, unique, true), '');
  assert.deepEqual(index.columns, ['total DESC', 'id']);
  assert.equal(index.unique, true);
  assert.equal(indexStatement(local, index, true), 'DROP INDEX "main"."ix";');
});

test('索引按方言限定表、库和标识符，拒绝重复字段及分析库写入', () => {
  const draft = { name: 'a"b', unique: true, columns: [{ name: 'id' }, { name: 'a"b', desc: true }] };
  assert.equal(indexStatement(local, draft), 'CREATE UNIQUE INDEX "main"."a""b" ON "orders" ("id", "a""b" DESC);');
  assert.equal(indexStatement(local, { ...draft, columns: [draft.columns[0], draft.columns[0]] }), '');
  assert.match(indexListSQL(mysql), /TABLE_SCHEMA = 'o''neil'/);
  assert.equal(indexStatement(mysql, { name: 'a`b' }, true), "DROP INDEX `a``b` ON `o'neil`.`orders`;");
  assert.equal(indexStatement({ ...mysql, databaseType: 'starrocks' }, draft), '');
  assert.doesNotMatch(indexStatement({ ...local, databaseType: 'duckdb' }, draft), /DESC/);
});

test('openGauss 分解复合索引不依赖 LATERAL，读取列方向并保留约束保护', () => {
  const scope = { databaseType: 'opengauss', schemaName: "a'b", tableName: 'orders' };
  const sql = indexListSQL(scope);
  assert.doesNotMatch(sql, /LATERAL/i);
  assert.match(sql, /current_setting\('max_index_keys'\)/);
  assert.match(sql, /k\.pos <= x\.indnatts/);
  assert.match(sql, /indoption\[k\.pos - 1\]/);
  assert.match(sql, /n.nspname='a''b'/);
  assert.match(sql, /c\.oid IS NOT NULL/);
  assert.match(indexListSQL({ ...scope, databaseType: 'kingbase' }), /LATERAL/);
});
