import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

test('表数据页面包含数据工作区的核心区域', async () => {
  const source = await readFile(new URL('../src/components/DatabaseTablePanel.svelte', import.meta.url), 'utf8');

  assert.match(source, /class="table-workspace"/);
  assert.match(source, /table-workspace__mode--active/);
  assert.match(source, /table-workspace__toolbar/);
  assert.match(source, /table-workspace__row-number/);
  assert.match(source, /table-workspace__details/);
  assert.match(source, /table-workspace__status/);
  assert.match(source, /table-workspace__query-builder/);
  assert.match(source, /table-workspace__filter-rule/);
  assert.match(source, /table-workspace__sort-rule/);
  assert.match(source, /buildTableBrowseSQL/);
  assert.match(source, /GetTableSchemaInSchema/);
  assert.match(source, /table-workspace__column-metadata/);
  assert.match(source, /formatColumnType/);
  assert.match(source, /formatColumnLength/);
  assert.match(source, /formatColumnDescription/);
  assert.match(source, /table-workspace__context/);
  assert.match(source, /table-workspace__query-strip/);
  assert.match(source, /table-workspace__column-accent/);
  assert.match(source, /table-workspace__inspector/);
  assert.match(source, /新建查询/);
  assert.match(source, /database:new-query/);
  assert.doesNotMatch(source, /title="设计表"/);
  assert.doesNotMatch(source, /title="新建表"/);
  assert.doesNotMatch(source, /\.table-workspace__tool:disabled \{ opacity: \.5; cursor: wait; \}/);
  assert.match(source, /column\.is_primary_key \|\| column\.primary_key \|\| column\.isPrimaryKey/);
  assert.doesNotMatch(source, /disabled=!hasEdits \|\| !hasPrimaryKey \|\| isMutating/);
  assert.doesNotMatch(source, /disabled=!hasPrimaryKey \|\| isMutating/);
  assert.match(source, /ConfirmDialog/);
  assert.match(source, /删除结果：未匹配到记录/);
  assert.doesNotMatch(source, /confirm\(message\)/);
});

test('表页与独立查询共用选区执行、当前语句按钮和编辑器快捷键', async () => {
  const source = await readFile(new URL('../src/components/DatabaseTablePanel.svelte', import.meta.url), 'utf8');
  const editor = await readFile(new URL('../src/components/QuerySqlEditor.svelte', import.meta.url), 'utf8');
  assert.ok(source.includes("import('./QuerySqlEditor.svelte')"));
  assert.ok(!source.includes('<textarea bind:value={query}'));
  assert.ok(!source.includes('if (tableName) return executeQuery()'));
  assert.ok(source.includes('sqlEditor.executionScope()'));
  assert.match(source, /on:click=\{runCurrentStatement\}[^>]*>运行当前语句/);
  assert.match(source, /runCurrent=\{runCurrentStatement\}/);
  assert.match(editor, /event.key === 'Enter'.*event.shiftKey \? runCurrent : run/);
  assert.match(editor, /cursor: head/);
});

test('批量更新的字段选择使用当前表的列名和字段说明搜索', async () => {
  const source = await readFile(new URL('../src/components/DatabaseTablePanel.svelte', import.meta.url), 'utf8');
  const dialog = source.split('{#if bulkUpdateOpen}')[1].split('</form>')[0];
  assert.match(dialog, /<TableFieldSelect\s[^>]*value=\{bulkUpdateColumn\}/);
  assert.match(dialog, /columns=\{availableColumns\}/);
  assert.match(dialog, /metadata=\{columnMetadata\}/);
  assert.doesNotMatch(dialog, /<select\b/);
});
