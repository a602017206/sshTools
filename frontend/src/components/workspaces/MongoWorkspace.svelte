<script>
  import { onMount } from 'svelte';
  import { copilotStore } from '../../stores/copilot.js';
  import DatabaseTypeIcon from '../icons/DatabaseTypeIcon.svelte';
  import CopyValue from '../ui/CopyValue.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import ResourceBrowser from './ResourceBrowser.svelte';
  import JsonEditor from './JsonEditor.svelte';
  import JsonTree from './RedisJsonEditor.svelte';
  import './workspace.css';

  export let sessionId;
  export let dbConfig;

  let databases = [];
  let database = dbConfig?.metadata?.database || '';
  let collections = [];
  let selected = '';
  let filter = '{}';
  let sort = '{}';
  let limit = 20;
  let appliedFilter = '{}';
  let appliedSort = '{}';
  let offset = 0;
  let history = [];
  let documents = [];
  let more = false;
  let expanded = -1;
  let busy = false;
  let error = '';
  let notice = '';
  let action = '';
  let draft = '';
  let original = '';
  let editError = '';
  let results;
  const titles = { insert:'新增文档', replace:'编辑文档', delete:'删除文档' };
  $: changed = (filter.trim() || '{}') !== appliedFilter || (sort.trim() || '{}') !== appliedSort;
  $: if (sessionId) copilotStore.setWorkspaceFocus(sessionId, {
    objectKind: selected ? 'collection' : '', objectName: selected, objectParent: database
  });

  onMount(() => { refresh(); });

  function clearPage() {
    documents = [];
    expanded = -1;
    offset = 0;
    history = [];
    more = false;
  }

  async function refresh() {
    if (busy) return;
    busy = true;
    error = notice = '';
    try {
      databases = await window.wailsBindings.ListNativeDatabaseResources(sessionId) || [];
      const preferred = databases.some(item => item.name === database) ? database : databases[0]?.name;
      await loadCollections(preferred || '');
    } catch (e) { error = e.message || String(e); }
    finally { busy = false; }
  }

  async function loadCollections(name) {
    const previous = name === database ? selected : '';
    busy = true;
    error = notice = '';
    database = name;
    collections = [];
    selected = '';
    clearPage();
    try {
      if (!name) return;
      collections = await window.wailsBindings.ListNativeDatabaseChildResources(sessionId, name) || [];
      const keep = collections.some(item => item.name === previous);
      await selectCollection(keep ? previous : collections[0]?.name || '', keep);
    } catch (e) { error = e.message || String(e); }
    finally { busy = false; }
  }

  function selectCollection(name, keep = false) {
    selected = name;
    if (!keep) filter = sort = '{}';
    notice = error = '';
    clearPage();
    if (name) return loadPage();
  }

  async function loadPage(skip = 0, previous = []) {
    busy = true;
    clearPage();
    try {
      if (!skip) {
        appliedFilter = filter.trim() || '{}';
        appliedSort = sort.trim() || '{}';
      }
      const query = JSON.stringify({ filter:appliedFilter, sort:appliedSort, skip, limit });
      const result = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, database, selected, query);
      const page = JSON.parse(result.content);
      documents = page.documents;
      more = page.hasMore;
      history = previous;
      offset = skip;
      if (results) results.scrollTop = 0;
    } catch (e) { error = e.message || String(e); }
    finally { busy = false; }
  }

  function run(skip = 0, previous = []) {
    if (busy || !selected) return;
    error = notice = '';
    return loadPage(skip, previous);
  }

  function openEditor(operation, text = '') {
    original = text;
    draft = text || '{\n  \n}';
    editError = '';
    action = operation;
  }

  async function save() {
    if (!action || busy) return;
    busy = true;
    editError = '';
    try {
      const payload = JSON.stringify({ original, document: action === 'delete' ? '' : draft });
      const result = await window.wailsBindings.MutateNativeDatabaseResource(sessionId, database, selected, action, payload);
      const first = action === 'insert';
      const back = action === 'delete' && documents.length === 1 && !more && history.length;
      notice = result.summary;
      action = error = '';
      await loadPage(first || changed ? 0 : back ? history.at(-1) : offset, first || changed ? [] : back ? history.slice(0,-1) : history);
    } catch (e) { editError = e.message || String(e); }
    finally { busy = false; }
  }
</script>

<section class="db-workspace" aria-label="MongoDB 文档">
  <header class="db-top">
    <div class="db-identity db-grow">
      <DatabaseTypeIcon databaseType="mongodb" size={22} />
      <strong class="db-truncate">{dbConfig?.name || 'MongoDB'}</strong>
      <span class="db-muted db-compact-hide">MongoDB</span>
    </div>
    <select aria-label="数据库" disabled={busy || !databases.length} value={database} on:change={e => loadCollections(e.currentTarget.value)}>
      {#each databases as item}<option value={item.name}>{item.name}</option>{/each}
    </select>
    <button disabled={busy} on:click={refresh}>刷新</button>
  </header>
  <div class="db-split">
    <ResourceBrowser layoutKey="mongoCollections" label="集合" items={collections} {selected} loading={busy}
      disabled={busy} onSelect={selectCollection} />
    <main class="db-main">
      {#if error}<div role="alert" class="db-note">{error}</div>{/if}
      {#if notice}<div role="status" class="db-note">{notice}</div>{/if}
      {#if selected}
        <div class="query">
          <div class="db-row">
            <strong>{database}.{selected}</strong>
            <button class="db-end" disabled={busy} on:click={() => openEditor('insert')}>新增文档</button>
          </div>
          <div class="db-row">
            <label class="db-grow">筛选
              <input class="db-grow" placeholder={'{"active":true}'} bind:value={filter} disabled={busy}
                on:keydown={event => { if (event.key === 'Enter') run(); }} />
            </label>
            <label class="db-grow">排序
              <input class="db-grow" placeholder={'{"_id":-1}'} bind:value={sort} disabled={busy}
                on:keydown={event => { if (event.key === 'Enter') run(); }} />
            </label>
            <button class="db-primary" disabled={busy} on:click={() => run()}>查询</button>
            <button disabled={busy} on:click={() => { filter = sort = '{}'; run(); }}>重置</button>
          </div>
          <span class="db-muted">支持扩展 JSON，筛选示例 <code>{'{"age":{"$gte":18}}'}</code>，排序用 1 升序、-1 降序。</span>
        </div>
        <div class="documents" bind:this={results}>
          {#each documents as text, i}
            <article>
              <div class="db-row">
                <span class="db-muted">#{offset+i+1}</span>
                <button class="db-link" aria-expanded={expanded === i} on:click={() => expanded = expanded === i ? -1 : i}>
                  {expanded === i ? '收起' : 'JSON 树'}
                </button>
                <div class="db-end"><CopyValue text={text} /></div>
                <button disabled={busy} on:click={() => openEditor('replace', text)}>编辑</button>
                <button disabled={busy} class="db-danger" on:click={() => openEditor('delete', text)}>删除</button>
              </div>
              {#if expanded === i}
                <JsonTree value={text} readOnly />
              {:else}
                <pre>{text}</pre>
              {/if}
            </article>
          {:else}
            {#if !error}<div class="db-empty">{busy ? '正在读取文档…' : '没有符合条件的文档'}</div>{/if}
          {/each}
        </div>
        <footer class="db-row">
          <span class="db-muted">{documents.length ? (offset+1) + '–' + (offset+documents.length) + ' 条' : '0 条'}</span>
          <select class="db-end" aria-label="每页条数" bind:value={limit} disabled={busy} on:change={() => run()}>
            {#each [10,20,50,100] as size}<option value={size}>每页 {size} 条</option>{/each}
          </select>
          <button disabled={busy || !history.length || changed} on:click={() => run(history.at(-1), history.slice(0,-1))}>上一页</button>
          <button disabled={busy || !more || changed} on:click={() => run(offset+documents.length, [...history,offset])}>下一页</button>
        </footer>
      {:else if !error}
        <div class="db-empty">{busy ? '正在加载…' : database ? '当前数据库暂无集合' : '没有可访问的数据库'}</div>
      {/if}
    </main>
  </div>
</section>

<Dialog isOpen={!!action} title={titles[action]} size="lg" onClose={() => { if (!busy) action = ''; }}>
  <div class="db-form">
    <strong>{database}.{selected}</strong>
    {#if action === 'delete'}
      <p>确定删除以下文档？此操作无法撤销。</p>
      <pre>{original}</pre>
    {:else}
      <span class="db-muted">{action === 'insert' ? '省略 _id 时由 MongoDB 自动生成。' : '将替换整条文档，请保留原始 _id。'}</span>
      <JsonEditor label="MongoDB 文档内容" layoutKey="mongoDocument" height="320px" bind:value={draft} />
    {/if}
    {#if editError}<div class="db-note" role="alert">{editError}</div>{/if}
    <div class="db-row">
      <button class="db-end" disabled={busy} on:click={() => action = ''}>取消</button>
      <button class:db-danger={action === 'delete'} class:db-primary={action !== 'delete'} disabled={busy}
        on:click={save}>{action === 'delete' ? '确认删除' : action === 'insert' ? '确认新增' : '保存修改'}</button>
    </div>
  </div>
</Dialog>

<style>
  .db-main { display: flex; flex-direction: column; }
  .query { display: grid; gap: 9px; padding: 14px 16px; border-bottom: 1px solid var(--line); }
  .query input { font-family: var(--mono); }
  .documents { flex: 1; min-height: 150px; overflow: auto; }
  article { padding: 10px 16px 14px; border-bottom: 1px solid var(--line); }
  pre { max-height: 220px; overflow: auto; padding: 12px; background: var(--bg-tertiary); border-radius: 6px; margin-top: 6px; white-space: pre-wrap; overflow-wrap: anywhere; }
  footer { border-top: 1px solid var(--line); padding: 10px 16px; }
  strong { overflow-wrap: anywhere; }
  @container db (max-width: 660px) {
    .query, article, footer { padding: 10px; }
    .query label { flex-basis: 100%; }
    .documents { flex: none; overflow: visible; }
  }
</style>
