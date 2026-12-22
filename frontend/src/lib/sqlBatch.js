import { sqlDialect } from './jdbcProducts.js';
import { formatConnectionError } from './formatConnectionError.js';

export function editorSql(text, start, end) {
  return start < end ? text.slice(start, end) : text;
}

function quotedEnd(text, start, close, escapes) {
  for (let i = start + 1; i < text.length; i++) {
    if (escapes && text[i] === '\\') i++;
    else if (text[i] === close) {
      if (text[i + 1] !== close) return i + 1;
      i++;
    }
  }
  throw new Error('SQL 引号未闭合');
}

function commentEnd(text, start, nested) {
  let depth = 1;
  for (let i = start + 2; i < text.length; i++) {
    if (nested && text.startsWith('/*', i)) {
      depth++;
      i++;
    } else if (text.startsWith('*/', i)) {
      if (--depth === 0) return i + 2;
      i++;
    }
  }
  throw new Error('SQL 块注释未闭合');
}

// 保留原文范围及首尾代码位置，避免把语句间的注释和空行当作执行目标。
function* statementRanges(text, databaseType) {
  const dialect = sqlDialect(databaseType);
  const mysql = dialect === 'mysql';
  const pg = ['postgresql', 'postgres', 'kingbase', 'opengauss', 'duckdb'].includes(dialect);
  const bracket = ['sqlserver', 'mssql', 'sqlite'].includes(dialect);
  const nested = pg || ['sqlserver', 'mssql'].includes(dialect);
  let start = 0;
  let codeStart = null, codeEnd = 0;

  for (let i = 0; i < text.length;) {
    const ch = text[i];
    if (ch === ';') {
      if (codeStart !== null) yield { start, end: i, codeStart, codeEnd };
      start = ++i;
      codeStart = null;
      continue;
    }
    if (/\s/.test(ch)) {
      i++;
      continue;
    }
    if ((ch === '#' && mysql) || (text.startsWith('--', i) && (!mysql || /\s/.test(text[i + 2] ?? ' ')))) {
      while (i < text.length && !/[\r\n]/.test(text[i])) i++;
      continue;
    }
    if (text.startsWith('/*', i)) {
      const end = commentEnd(text, i, nested);
      if (mysql && text.startsWith('/*!', i)) {
        codeStart ??= i;
        codeEnd = end;
      }
      i = end;
      continue;
    }
    if (codeStart === null && mysql && /^delimiter\b/i.test(text.slice(i, i + 10))) {
      throw new Error('查询编辑器不支持 DELIMITER 指令');
    }
    codeStart ??= i;
    if (dialect === 'oracle' && (ch === 'q' || ch === 'Q') && text[i + 1] === "'" && text[i + 2]) {
      const open = text[i + 2];
      const close = { '[': ']', '{': '}', '(': ')', '<': '>' }[open] ?? open;
      const end = text.indexOf(close + "'", i + 3);
      if (end < 0) throw new Error('SQL 替代引号未闭合');
      i = end + 2;
    } else if (ch === "'" || ch === '"' || ch === '`' || (ch === '[' && bracket)) {
      const escapeString = pg && ch === "'" && /[Ee]/.test(text[i - 1] || '') && !/[\w$]/.test(text[i - 2] || '');
      i = quotedEnd(text, i, ch === '[' ? ']' : ch, escapeString || ((mysql || dialect === 'clickhouse') && ch !== '`'));
    } else if (ch === '$' && pg && !/[\w$]/.test(text[i - 1] || '')) {
      const tag = text.slice(i).match(/^\$(?:[\p{L}_][\p{L}\d_]*)?\$/u)?.[0];
      if (tag) {
        const end = text.indexOf(tag, i + tag.length);
        if (end < 0) throw new Error('SQL 美元引号未闭合');
        i = end + tag.length;
      } else i++;
    } else i++;
    codeEnd = i;
  }
  if (codeStart !== null) yield { start, end: text.length, codeStart, codeEnd };
}

// 批量执行前检查整个选区，光标执行只扫描到目标语句。
export function splitEditorSql(text, databaseType = '') {
  return Array.from(statementRanges(text, databaseType), ({ start, end }) => text.slice(start, end).trim());
}

export function currentEditorSql(text, cursor, databaseType = '') {
  if (!Number.isInteger(cursor) || cursor < 0 || cursor > text.length) return '';
  for (const { start, end, codeStart, codeEnd } of statementRanges(text, databaseType)) {
    if (cursor < start) return '';
    // 紧贴分号的下一条语句优先，否则行尾光标仍算在分号所属的语句内。
    const onDelimiter = cursor === end && text[end] === ';';
    const afterDelimiter = cursor === end + 1 && (cursor === text.length || /\s/.test(text[cursor]));
    if (onDelimiter || afterDelimiter) return text.slice(start, end).trim();
    if (cursor > end) continue;
    if (cursor < codeStart && !/^[ \t]*$/.test(text.slice(cursor, codeStart))) return '';
    if (cursor > codeEnd && !/^[ \t]*$/.test(text.slice(codeEnd, cursor))) return '';
    return text.slice(start, end).trim();
  }
  return '';
}

export async function* runSqlBatch(statements, execute) {
  for (const sql of statements) {
    const started = performance.now();
    try {
      const result = await execute(sql);
      yield { sql, result, elapsed: Math.round(performance.now() - started) };
    } catch (error) {
      yield { sql, error: formatConnectionError(error, '未知错误'), elapsed: Math.round(performance.now() - started) };
      return;
    }
  }
}
