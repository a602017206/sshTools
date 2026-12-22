import assert from 'node:assert/strict';
import test from 'node:test';
import { sqlExecutionMessage } from '../src/lib/sqlExecution.js';

test('写入显示驱动返回的影响行数，保留零值', () => {
  assert.equal(sqlExecutionMessage("-- 修复\n/* 表 */ update apps set state = '1'", { columns: null, affected: 3 }), 'UPDATE 执行成功 · 影响 3 行');
  for (const verb of ['INSERT', 'DELETE', 'UPDATE', 'MERGE']) {
    assert.equal(sqlExecutionMessage(verb, { columns: [], rows: [], affected: 0 }), verb + ' 执行成功 · 影响 0 行');
  }
});

test('结构变更和未知计数不虚构影响行数', () => {
  for (const verb of ['CREATE', 'ALTER', 'DROP', 'TRUNCATE']) {
    assert.equal(sqlExecutionMessage(verb + ' TABLE t', { affected: 0 }), verb + ' 执行成功');
  }
  for (const affected of [-1, null, undefined]) {
    assert.equal(sqlExecutionMessage('UPDATE t SET a=1', { affected }), 'UPDATE 执行成功');
  }
});

test('返回列优先于语句类型，包括空查询和 RETURNING', () => {
  assert.equal(sqlExecutionMessage('select id from t', { columns: ['id'], rows: [], affected: 0 }), 'SELECT 执行成功 · 返回 0 行');
  assert.equal(sqlExecutionMessage('DELETE FROM t RETURNING id', { columns: ['id'], rows: [[1]], affected: 0 }), 'DELETE 执行成功 · 返回 1 行');
});
