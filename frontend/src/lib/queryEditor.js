import { MSSQL, MySQL, PLSQL, PostgreSQL, SQLite, StandardSQL } from '@codemirror/lang-sql';
import { ensureSyntaxTree, syntaxTree } from '@codemirror/language';
import { databaseSidebarCategories } from './databaseObjectTree.js';
import { sqlDialect } from './jdbcProducts.js';
import { splitEditorSql } from './sqlBatch.js';
import { quoteIdentifier } from './tableDataMutations.js';

function languageFor(type) {
  const dialect = sqlDialect(type);
  if (['postgres', 'kingbase', 'opengauss'].includes(dialect)) return 'postgresql';
  if (['sqlserver', 'mssql'].includes(dialect)) return 'transactsql';
  if (['oracle', 'dm'].includes(dialect)) return 'plsql';
  return dialect;
}

export function queryDialect(type) {
  switch (languageFor(type)) {
    case 'postgresql': case 'duckdb': return PostgreSQL;
    case 'mysql': case 'clickhouse': return MySQL;
    case 'sqlite': return SQLite;
    case 'transactsql': return MSSQL;
    case 'plsql': return PLSQL;
    default: return StandardSQL;
  }
}

export async function formatQuery(text, type) {
  if (!text.trim()) return text;
  const before = splitEditorSql(text, type);
  const { format, supportedDialects } = await import('sql-formatter');
  const dialect = languageFor(type);
  const output = format(text.trim(), {
    language: supportedDialects.includes(dialect) ? dialect : 'sql',
    keywordCase: 'upper', tabWidth: 2, linesBetweenQueries: 1
  });
  if (splitEditorSql(output, type).length !== before.length) throw new Error('格式化会改变语句数量，已保留原文');
  return text.match(/^\s*/)[0] + output + text.match(/\s*$/)[0];
}

function unquote(name) {
  if (!/^["`\[]/.test(name)) return name;
  const close = name[0] === '[' ? ']' : name[0];
  return name.slice(1, -1).replaceAll(close + close, close);
}

// 只看光标所在语句的直接子节点，避免把字面量、注释或其他语句中的 FROM 当作表引用。
function tableReferences(state, pos, tree) {
  const statement = tree.topNode.childBefore(pos);
  if (statement?.name !== 'Statement' || (statement.to <= pos && statement.lastChild?.name === ';')) return [];
  const tokens = [];
  for (let node = statement.firstChild; node; node = node.nextSibling) {
    if (!node.name.endsWith('Comment')) tokens.push({ kind: node.name, text: state.sliceDoc(node.from, node.to) });
  }
  const refs = [];
  let inFrom = false;
  for (let i = 0; i < tokens.length; i++) {
    const word = tokens[i].text.toLowerCase();
    if (word === 'from') inFrom = true;
    if (['where', 'on', 'group', 'order', 'having', 'limit'].includes(word)) inFrom = false;
    if (!['from', 'join', 'update', 'into'].includes(word) && !(inFrom && word === ',')) continue;
    const target = tokens[i + 1];
    if (!target || !/Identifier$|^Keyword$/.test(target.kind)) continue;
    const parts = target.text.split(/\s*\.\s*/).map(unquote);
    const next = tokens[i + 2]?.text.toLowerCase() === 'as' ? i + 3 : i + 2;
    const alias = ['Identifier', 'QuotedIdentifier'].includes(tokens[next]?.kind) ? unquote(tokens[next].text) : '';
    refs.push({ name: parts.at(-1), schema: parts.at(-2), alias });
  }
  return refs;
}

export function createQueryCompletions(api, {
  sessionId, databaseType, databaseName, schemaName, tableName = '', tableColumns = []
}) {
  const cache = new Map();
  const scope = [sessionId, databaseName, schemaName];
  const types = databaseSidebarCategories(databaseType).flatMap(item => item.types || []).filter(type => !type.startsWith('SYSTEM'));
  const dialect = queryDialect(databaseType);
  const keywords = new Set(dialect.spec.keywords?.split(' '));
  const same = (a, b) => !!a && a.toLowerCase() === b?.toLowerCase();
  const skipColumnLookup = ['oracle', 'dm'].includes(databaseType) && !schemaName?.trim();
  const local = name => same(name, schemaName) || (!schemaName && same(name, databaseName));

  function cached(key, load) {
    const old = cache.get(key);
    if (old && old.expires > Date.now()) return old.promise;
    const promise = Promise.resolve().then(load).catch(() => {
      if (cache.get(key)?.promise === promise) cache.delete(key);
      return [];
    });
    cache.set(key, { promise, expires: Date.now() + 60000 });
    return promise;
  }

  if (tableName && tableColumns.length) cached(tableName, () => tableColumns);

  function option(label, type, detail, quoted) {
    let apply = label;
    if (quoted) {
      const close = quoted === '[' ? ']' : quoted;
      apply = quoted + label.replaceAll(close, close + close) + close;
    } else if (!/^[A-Za-z_][\w$]*$/.test(label) || keywords.has(label.toLowerCase())
      || (dialect === PostgreSQL && label !== label.toLowerCase())) {
      apply = dialect === MSSQL ? '[' + label.replaceAll(']', ']]') + ']' : quoteIdentifier(label, databaseType);
    }
    return { label: quoted ? apply : label, apply, type, detail, boost: type === 'property' ? 12 : 6 };
  }

  async function complete(context) {
    const { state, pos, explicit } = context;
    // 首屏外的别名可能依赖光标之后的 FROM。分段推进同一棵树，给按键与取消事件留出时间。
    const upto = Math.min(state.doc.length, pos + 4096);
    let tree;
    for (let attempt = 0; attempt < 12; attempt++) {
      if (attempt) await new Promise(resolve => setTimeout(resolve, 0));
      if (context.aborted) return null;
      tree = ensureSyntaxTree(state, upto, 8);
      if (tree) break;
    }
    tree ??= syntaxTree(state);
    if (tree.length < pos) return null;
    const node = tree.resolveInner(pos, -1);
    if (['String', 'LineComment', 'BlockComment', 'Bytes'].includes(node.name)) return null;
    const quoted = node.name === 'QuotedIdentifier' ? state.sliceDoc(node.from, node.from + 1) : '';
    const from = quoted ? node.from : context.matchBefore(/[\p{L}\p{N}_$]+$/u)?.from ?? pos;
    const prefix = state.sliceDoc(Math.max(0, from - 256), from);
    const qualifier = unquote(prefix.match(/([\w$\p{L}]+|"[^"]+"|`[^`]+`|\[[^\]]+\])\s*\.\s*$/u)?.[1] || '');
    const tablePosition = local(qualifier) || /\b(from|join|update|into|table)\s+$/i.test(prefix);
    if (!explicit && from === pos && !qualifier && !tablePosition) return null;

    const tableNames = () => cached(null, async () => (await api.ListDatabaseObjects(...scope, types)) || []);
    const options = [];
    if (!tablePosition) {
      let refs = tableReferences(state, pos, tree);
      if (qualifier) {
        const ref = refs.find(ref => same(ref.alias, qualifier) || same(ref.name, qualifier));
        refs = [ref || { name: qualifier }];
      } else if (!refs.length && tableName) {
        refs = [{ name: tableName }];
      }
      const seen = new Set();
      for (const ref of refs) {
        if (ref.schema && !local(ref.schema)) continue;
        const names = ref.name === tableName ? [tableName] : await tableNames();
        if (context.aborted) return null;
        const table = names.find(name => name === ref.name) || names.find(name => same(name, ref.name));
        if (!table || seen.has(table)) continue;
        seen.add(table);
        // Oracle 和达梦缺少 Schema 时，取列元数据可能扫描全库。
        const columns = await cached(table, async () => {
          if (skipColumnLookup) return [];
          return (await api.GetTableSchemaInSchema(...scope, table))?.columns || [];
        });
        if (context.aborted) return null;
        for (const col of columns) options.push(option(col.name, 'property', [table, col.type].filter(Boolean).join(' · '), quoted));
      }
    }
    if (tablePosition || (!qualifier && !options.length)) {
      const names = await tableNames();
      if (context.aborted) return null;
      for (const name of names) options.push(option(name, 'type', '表 / 视图', quoted));
    }
    if (!options.length) return null;
    const closing = quoted === '[' ? ']' : quoted;
    const to = quoted && state.sliceDoc(pos, pos + 1) === closing ? pos + 1 : pos;
    return { from, to, options, validFor: /^[\p{L}\p{N}_$]*$/u };
  }

  return { complete, clear: () => cache.clear() };
}
