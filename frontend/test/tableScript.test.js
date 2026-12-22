import test from 'node:test';
import assert from 'node:assert/strict';
import { createInsertScript, preferredScriptDialect, previewInsert } from '../src/lib/tableScript.js';

const target = { dialect: 'sqlite', namespace: 'main', table: '订"单' };
const data = { columns: ['id', 'name', 'n"ote'], rows: [['9876543210987654321', "O'Neil", null], ['2', '中文', '']] };

test('脚本预览与首条 SQL 一致，保留列序、长整数、空字符串和 NULL', () => {
  const sql = createInsertScript(data, [2, 0], target);
  assert.equal(sql, `INSERT INTO "main"."订""单" ("id", "n""ote") VALUES ('9876543210987654321', NULL);
INSERT INTO "main"."订""单" ("id", "n""ote") VALUES ('2', '');
`);
  assert.equal(previewInsert(data, [2, 0], target).sql, sql.split('\n')[0] + '\n');
  assert.match(createInsertScript(data, [1], target), /O''Neil/);
});

test('脚本按输出方言引用库名表名，目标名中的点作为名称的一部分', () => {
  const mysql = { dialect: preferredScriptDialect('mariadb'), namespace: 'a`b', table: 't.x' };
  assert.match(createInsertScript(data, [1], mysql), /^INSERT INTO `a``b`\.`t\.x`/);
  assert.equal(preferredScriptDialect('yugabytedb'), 'postgresql');
  assert.equal(preferredScriptDialect('duckdb'), 'duckdb');
});

test('拒绝空目标、控制字符、空数据、重复列名和超出字节限制的脚本', () => {
  assert.match(previewInsert(data, [1], { ...target, table: '' }).error, /表名/);
  assert.match(previewInsert(data, [1], { ...target, table: 'a\nb' }).error, /控制字符/);
  assert.match(previewInsert({ ...data, rows: [] }, [0], target).error, /没有/);
  assert.throws(() => createInsertScript(data, [0, 0], target), /重复/);
  assert.throws(() => createInsertScript({ columns: ['a'], rows: [['a\0b']] }, [0], target), /NUL/);
  assert.throws(() => createInsertScript({ columns: ['a'], rows: Array(3000).fill(['中'.repeat(1000)]) }, [0], target), /8 MiB/);
});
