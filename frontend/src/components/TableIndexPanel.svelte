<script>
  import { onMount } from 'svelte';
  import Dialog from './ui/Dialog.svelte';
  import { indexListSQL, indexStatement, parseIndexes } from '../lib/tableIndexes.js';
  import { transferScope } from '../lib/tableTransfer.js';

  export let scope;
  export let dbConfig;
  export let sessionId;
  export let columns;
  export let onChanged;
  let indexes = [];
  let busy = false;
  let error = '';
  let message = '';
  let draft = null;
  let dropping = false;
  let dialogError = '';
  $: query = indexListSQL(scope);
  $: duplicate = draft && !dropping && indexes.some(index => index.name.toLowerCase() === draft.name.trim().toLowerCase());
  $: sql = draft ? indexStatement(scope, { ...draft, name: dropping ? draft.name : draft.name.trim() }, dropping) : '';

  async function load() {
    if (!query) return;
    busy = true;
    error = '';
    try {
      transferScope(dbConfig, sessionId, scope.databaseName, scope.schemaName, scope.tableName);
      const result = JSON.parse(await window.wailsBindings.ExecuteDatabaseQuery(sessionId, query));
      indexes = parseIndexes(result.rows);
    } catch (cause) {
      indexes = [];
      error = cause?.message || String(cause);
    } finally { busy = false; }
  }
  onMount(() => { load(); });

  function start(index) {
    dropping = !!index;
    draft = index || { name: '', unique: false, columns: [{ name: columns[0], desc: false }] };
    dialogError = '';
    message = '';
  }
  function move(i, offset) {
    const items = [...draft.columns];
    items.splice(i + offset, 0, ...items.splice(i, 1));
    draft.columns = items;
  }
  async function apply() {
    if (busy || !sql || duplicate) return;
    busy = true;
    try {
      await window.wailsBindings.ExecuteDatabaseQuery(sessionId, sql);
      message = (dropping ? '已删除索引 ' : '已创建索引 ') + draft.name;
      draft = null;
      onChanged();
      await load();
    } catch (cause) {
      dialogError = cause?.message || String(cause);
    } finally { busy = false; }
  }
</script>

<section class="indexes">
  {#if !query}
    <p>当前连接暂不支持图形化索引管理。</p>
  {:else}
    <div class="tools">
      <strong>索引 · {indexes.length}</strong>
      <button type="button" on:click={load} disabled={busy}>刷新索引</button>
      <button type="button" class="primary" on:click={() => start(null)} disabled={busy || !columns.length || !!error}>新建索引</button>
    </div>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if message}<p role="status">{message}</p>{/if}
    <div class="scroll">
      <table><thead><tr><th>索引名</th><th>类型</th><th>索引字段 · 从左到右</th><th>方法</th><th>操作</th></tr></thead>
        <tbody>{#each indexes as index}
          <tr><td><strong>{index.name}</strong></td><td>{index.primary ? '主键' : index.unique ? '唯一' : '普通'}</td>
            <td><code>{index.columns.join(' , ')}</code></td><td>{index.method}</td>
            <td>{#if index.locked}约束保护{:else}<button class="danger" type="button" disabled={busy} on:click={() => start(index)}>删除</button>{/if}</td></tr>
        {:else}<tr><td colspan="5">{busy ? '正在加载…' : '未列出独立索引'}</td></tr>{/each}</tbody>
      </table>
    </div>
    <p>主键和约束由表结构管理。部分数据库不会单独列出隐式索引。</p>
  {/if}
</section>

{#if draft}
  <Dialog isOpen={true} title={dropping ? '确认删除索引' : '新建索引'} size="lg" onClose={() => { if (!busy) draft = null; }}>
    <div class="editor">
      {#if dropping}
        <p>将从 {scope.tableName} 删除 {draft.name}。{draft.unique ? '删除后将不再通过此索引约束唯一性。' : '查询性能可能变化。'}</p>
      {:else}
        <div class="row"><label>索引名 <input type="text" bind:value={draft.name} placeholder="idx_customer_status" disabled={busy} /></label>
          <label><input type="checkbox" bind:checked={draft.unique} disabled={busy} /> 唯一索引</label></div>
        {#each draft.columns as col, i}
          <div class="row">
            <span>{i + 1}</span>
            <select aria-label={'索引字段 ' + (i + 1)} bind:value={col.name} disabled={busy}>
              {#each columns as name}<option value={name}>{name}</option>{/each}
            </select>
            {#if scope.databaseType !== 'duckdb'}<label><input type="checkbox" bind:checked={col.desc} disabled={busy} /> 降序</label>{/if}
            <button type="button" disabled={!i || busy} on:click={() => move(i, -1)}>上移</button>
            <button type="button" disabled={i === draft.columns.length - 1 || busy} on:click={() => move(i, 1)}>下移</button>
            <button type="button" disabled={busy || draft.columns.length === 1} on:click={() => draft.columns = draft.columns.filter((_, j) => j !== i)}>移除</button>
          </div>
        {/each}
        <button type="button" disabled={busy || draft.columns.length >= columns.length} on:click={() => draft.columns = [...draft.columns, { name: columns.find(name => !draft.columns.some(c => c.name === name)), desc: false }]}>添加索引字段</button>
      {/if}
      <pre>{sql || '填写索引名并选择不重复的字段以预览 SQL'}</pre>
      {#if duplicate || dialogError}<p class="error" role="alert">{duplicate ? '此表已有同名索引' : dialogError}</p>{/if}
      <div class="tools"><button type="button" on:click={() => draft = null} disabled={busy}>取消</button>
        <button type="button" class:danger={dropping} class:primary={!dropping} disabled={!sql || busy || duplicate} on:click={apply}>{busy ? '执行中…' : dropping ? '确认删除' : '创建索引'}</button></div>
    </div>
  </Dialog>
{/if}

<style>
  .indexes, .editor { font-size: 12px; color: var(--text-primary); }
  .tools, .row, label { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .tools { justify-content: flex-end; margin-bottom: 12px; }
  .tools strong { margin-right: auto; }
  .row { margin-bottom: 12px; }
  .row select { min-width: 100px; flex: 1; }
  .scroll { overflow: auto; border: 1px solid var(--border-primary); border-radius: 5px; }
  table { width: 100%; border-collapse: collapse; text-align: left; }
  th, td { padding: 10px; white-space: nowrap; border-bottom: 1px solid var(--border-primary); }
  th, pre { background: var(--bg-secondary); }
  button, input[type=text], select { background: var(--bg-primary); border: 1px solid var(--border-primary); color: inherit; font: inherit; padding: 6px 10px; border-radius: 5px; }
  button { cursor: pointer; }
  button:disabled { opacity: .48; cursor: default; }
  .primary { background: var(--accent-hover); color: var(--bg-primary); }
  button:hover:not(:disabled) { border-color: var(--accent-hover); }
  pre { padding: 12px; margin: 14px 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  p { margin: 12px 0; color: var(--text-secondary); }
  .error, .danger { color: #cf5143; }
</style>
