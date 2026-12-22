import test from 'node:test';
import assert from 'node:assert/strict';
import { editorSql, splitEditorSql, currentEditorSql, runSqlBatch } from '../src/lib/sqlBatch.js';

test('选区精确到字符，空白选区不执行全文，无选区取全文', () => {
  const text = "SELECT '汉字';  SELECT 2; DELETE FROM t";
  const start = text.indexOf('SELECT 2');
  assert.equal(editorSql(text, start, start + 8), 'SELECT 2');
  assert.equal(editorSql(text, start, start), text);
  assert.deepEqual(splitEditorSql(editorSql(text, start - 2, start)), []);
});

test('只按引号和注释外的分号拆分，保留注释，忽略占位空语句', () => {
  const a = "SELECT 'it''s;ok', \"a;b\" /* ; */ FROM t";
  const b = '-- ;\nUPDATE t SET x=2';
  assert.deepEqual(splitEditorSql(';; '+a+'; '+b+'; ; -- 结束;'), [a, b]);
  assert.deepEqual(splitEditorSql('/* abc */ ; -- 文本;\n;'), []);
  assert.deepEqual(splitEditorSql('SELECT 1; SELECT 2'), ['SELECT 1', 'SELECT 2']);
});

test('PostgreSQL 美元引号、转义字符串和嵌套注释中的分号属于语句', () => {
  const parts = ["DO $body$ BEGIN RAISE NOTICE 'a;b'; END; $body$", "SELECT $$a;b$$, E'it\\'s;ok'", 'SELECT /* /* */ ; */ 3'];
  assert.deepEqual(splitEditorSql(parts.join(';'), 'postgresql'), parts);
});

test('MySQL 和 SQL Server 引用标识符以及行注释', () => {
  const mysql = "SELECT `a;b`, 'a\\';b' # ;\nFROM t";
  assert.deepEqual(splitEditorSql(mysql + '; SELECT 2;', 'mariadb'), [mysql, 'SELECT 2']);
  assert.deepEqual(splitEditorSql('SELECT [a;]]b];SELECT 1', 'sqlserver'), ['SELECT [a;]]b]', 'SELECT 1']);
});

test('存在未闭合片段时，在执行前报错', () => {
  for (const bad of ["'a;", '"x;', '/* ;', '$x$a;']) {
    assert.throws(() => splitEditorSql('UPDATE t SET x=1; SELECT ' + bad, 'postgresql'), /未闭合/);
  }
});

test('按顺序等待，失败保留结果并停止，未执行语句不发送', async () => {
  const calls = [], results = [];
  let busy = false;
  for await (const entry of runSqlBatch(['a','b','c','d'], async sql => {
    assert.equal(busy, false);
    busy = true;
    calls.push(sql);
    await Promise.resolve();
    busy = false;
    if (sql === 'c') throw new Error('坏语句');
    return sql === 'a' ? { affected: 2 } : { columns: ['id'], rows: [[1]] };
  })) results.push(entry);
  assert.deepEqual(calls, ['a','b','c']);
  assert.equal(results[0].result.affected, 2);
  assert.deepEqual(results[1].result.rows, [[1]]);
  assert.match(results[2].error, /坏语句/);
  assert.ok(results.every(entry => entry.elapsed >= 0));
});

test('Oracle 替代引号和 MySQL 自定义分隔指令', () => {
  const oracle = "SELECT q'[it's;fine]' FROM dual";
  assert.deepEqual(splitEditorSql(oracle + ';SELECT 1 FROM dual', 'oracle'), [oracle, 'SELECT 1 FROM dual']);
  assert.throws(() => splitEditorSql('SELECT 1; DELIMITER //', 'mysql'), /DELIMITER/);
});

test('停止读取结果时不会提交后续语句', async () => {
  const calls = [];
  for await (const entry of runSqlBatch(['a', 'b'], async sql => calls.push(sql))) {
    assert.equal(entry.sql, 'a');
    break;
  }
  assert.deepEqual(calls, ['a']);
});

test('光标只取所在的语句，支持首尾、缩进、分号和无分隔空格的相邻语句', () => {
  const text = 'SELECT 1;\n  SELECT 2;SELECT 3;\n  SELECT 4  ';
  for (const [cursor, sql] of [
    [0, 'SELECT 1'], [8, 'SELECT 1'], [9, 'SELECT 1'],
    [10, 'SELECT 2'], [16, 'SELECT 2'], [text.indexOf('SELECT 3'), 'SELECT 3'],
    [text.length, 'SELECT 4']
  ]) assert.equal(currentEditorSql(text, cursor), sql);
  assert.equal(currentEditorSql('SELECT 1;', 9), 'SELECT 1');
});

test('独立注释、空行和空语句不误执行相邻写入', () => {
  const text = 'DELETE FROM a;\n\n-- 下一条;\n/* ; */\n ;\nUPDATE b SET c=1\n\n';
  for (const cursor of [15, text.indexOf('下'), text.indexOf('*'), text.indexOf(' ;\n'), text.length]) {
    assert.equal(currentEditorSql(text, cursor), '');
  }
  assert.equal(currentEditorSql('', 0), '');
  assert.equal(currentEditorSql('-- ;', 2), '');
});

test('光标定位沿用方言分隔规则，保留前导注释和多行语句，忽略后续未写完的草稿', () => {
  const target = "/* 提示; */\nSELECT $$中文;🙂$$,\n  'x;y'";
  const text = "DELETE FROM a;\n" + target + ";\nSELECT '";
  for (const cursor of [text.indexOf('🙂'), text.indexOf('x;y') + 1]) {
    assert.equal(currentEditorSql(text, cursor, 'postgresql'), target);
  }
  assert.throws(() => currentEditorSql(text, text.length, 'postgresql'), /未闭合/);
  assert.equal(currentEditorSql('SELECT `a;b`; DROP TABLE a', 9, 'mysql'), 'SELECT `a;b`');
});
