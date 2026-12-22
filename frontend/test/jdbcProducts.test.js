import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { databaseHasSchemas, initialDatabaseName, isAnalyticalDatabase, jdbcDriverId, jdbcProducts, sqlDialect } from '../src/lib/jdbcProducts.js';
import { categoryForDbType, groupDatabaseTypesByCategory, JDBC_DRIVER_CATEGORIES } from '../src/lib/databaseTypeCatalog.js';
import { databaseTypeLabel, resolveDatabaseTypeIconKind } from '../src/lib/databaseTypeIcon.js';
import { databaseSidebarCategories } from '../src/lib/databaseObjectTree.js';
import { connectionAllowsEmptyPassword, isNativeDatabaseType } from '../src/lib/nativeDatabaseTypes.js';
import { buildQualifiedTableName, buildTableBrowseSQL } from '../src/lib/tableQueryBuilder.js';
import { buildUpdateSQL } from '../src/lib/tableDataMutations.js';
import { displayCell, editRecordCell, formatRecordJSON } from '../src/lib/databaseRecord.js';

test('连接产品都能定位内置 JDBC 驱动、图标和管理分类', async () => {
  const manifest = JSON.parse(await readFile(new URL('../../internal/service/jdbc_builtin_manifest.json', import.meta.url), 'utf8'));
  assert.equal(new Set(jdbcProducts.map(item => item.value)).size, 9);
  assert.equal(groupDatabaseTypesByCategory(jdbcProducts).flatMap(group => group.types).length, jdbcProducts.length);
  for (const item of jdbcProducts) {
    const driver = manifest.drivers.find(d => d.id === jdbcDriverId(item.value));
    assert.ok(driver, item.value);
    assert.equal(isNativeDatabaseType(item.value), false);
    assert.equal(categoryForDbType(item.value), item.category);
    assert.equal(databaseTypeLabel(item.value), item.label);
    assert.equal(resolveDatabaseTypeIconKind(item.value), item.value);
    assert.ok(JDBC_DRIVER_CATEGORIES.some(category => category.id === driver.category));
    if (!item.driver) assert.equal(driver.profiles[0].defaultPort, Number(item.port));
  }
});

test('文件路径不混入 SQL，DuckDB 可使用自定义 Schema', () => {
  for (const databaseType of ['sqlite', 'duckdb']) {
    const databaseName = '/tmp/项目.db';
    assert.equal(initialDatabaseName(databaseType, databaseName), 'main');
    assert.equal(connectionAllowsEmptyPassword(databaseType, 'password'), true);
    assert.equal(buildQualifiedTableName({ databaseType, databaseName, tableName: 't"1' }), '"main"."t""1"');
  }
  assert.equal(databaseHasSchemas('sqlite'), false);
  assert.equal(databaseHasSchemas('duckdb'), true);
  assert.deepEqual(databaseSidebarCategories('duckdb')[0].types, ['TABLE', 'BASE TABLE']);
  assert.equal(buildQualifiedTableName({ databaseType: 'duckdb', schemaName: 'finance', tableName: 'orders' }), '"finance"."orders"');
});

test('兼容类型使用对应库或 Schema，保留空密码的显式选择', () => {
  for (const databaseType of ['mariadb', 'tidb', 'oceanbase', 'doris', 'starrocks', 'clickhouse']) {
    assert.equal(databaseHasSchemas(databaseType), false);
    assert.equal(connectionAllowsEmptyPassword(databaseType, 'password'), false);
    assert.equal(connectionAllowsEmptyPassword(databaseType, 'none'), true);
    assert.equal(buildQualifiedTableName({ databaseType, databaseName: 'shop', tableName: 'items' }), '`shop`.`items`');
    assert.equal(isAnalyticalDatabase(databaseType), ['clickhouse', 'doris', 'starrocks'].includes(databaseType));
  }
  for (const databaseType of ['cockroachdb', 'yugabytedb']) {
    assert.equal(jdbcDriverId(databaseType), 'postgresql');
    assert.equal(buildQualifiedTableName({ databaseType, databaseName: 'shop', tableName: 'items' }), '"public"."items"');
  }
  assert.equal(sqlDialect('MariaDB'), 'mysql');
  assert.equal(jdbcDriverId('MariaDB'), 'mariadb');
  assert.equal(jdbcDriverId('TiDB'), 'mysql');
  assert.equal(initialDatabaseName('clickhouse', ''), 'default');
  assert.equal(initialDatabaseName('cockroachdb', ''), 'defaultdb');
  assert.equal(initialDatabaseName('yugabytedb', ''), 'yugabyte');
});

test('筛选和编辑保留 MySQL 协议的反斜杠及单引号', () => {
  const value = "one\\two's";
  const expected = "'one\\\\two''s'";
  const sql = buildTableBrowseSQL({ databaseType: 'tidb', fromSQL: 't', filters: [{ field: 'name', operation: 'equals', value }] });
  assert.ok(sql.includes(expected));
  const update = buildUpdateSQL({ databaseType: 'mariadb', table: 't', columns: ['id', 'name'], row: ['1', null], primaryKeys: [], changes: { name: value } });
  assert.equal(update, "UPDATE t SET `name` = " + expected + " WHERE `id` <=> '1' AND `name` <=> NULL;");
});

test('草稿区分空字符串和空值，恢复原值时只撤销对应字段', () => {
  const first = editRecordCell({}, 5, 1, '', null);
  const both = editRecordCell(first, 2, 1, null, '');
  assert.equal(displayCell('', both, 5, 1), null);
  assert.equal(displayCell(null, both, 2, 1), '');
  assert.equal(displayCell('未修改', both, 3, 1), '未修改');
  assert.deepEqual(editRecordCell(both, 2, 1, null, null), first);
  assert.deepEqual(editRecordCell(first, 5, 1, '', ''), {});
  assert.deepEqual(editRecordCell({}, 1, 1, 123, '123'), {});
});

test('多行 JSON 保留长整数和小数精度，拒绝无效输入', () => {
  const formatted = formatRecordJSON('{"id":9223372036854775807,"amount":1.100}');
  assert.match(formatted, /\n  "id": 9223372036854775807/);
  assert.match(formatted, /"amount": 1.100/);
  assert.throws(() => formatRecordJSON('{"id":}'));
});
