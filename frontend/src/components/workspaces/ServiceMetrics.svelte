<script>
  // 由所在工作区按需挂载。切换产品视图时重新建立快照，绝不触发取样、发送或索引变更。
  import { onMount, onDestroy } from 'svelte';
  import { activeSessionIdStore } from '../../stores.js';
  import CopyValue from '../ui/CopyValue.svelte';
  import { metricViews, metricRows } from '../../lib/serviceMetrics.js';
  export let kind;
  export let sessionId;
  export let onSelect = null;
  const view = metricViews[kind];
  const pageSize = 40;
  let rows = [];
  let sort = view.sort;
  let descending = kind !== 'aliases';
  let query = '';
  let attentionOnly = false;
  let error = '';
  let updated = '';
  let page = 0;
  let busy = false;
  let interval = 0;
  let timer;
  let visibleWindow = !document.hidden;
  // 非活动连接暂停轮询，慢请求未完成时跳过本轮。
  $: {
    clearInterval(timer);
    if (interval && visibleWindow && $activeSessionIdStore === sessionId) {
      timer = setInterval(load, interval * 1000);
    }
  }
  onDestroy(() => clearInterval(timer));
  $: visible = metricRows(view, rows, query, attentionOnly, sort, descending);
  $: pages = Math.max(1, Math.ceil(visible.length / pageSize));
  $: if (page >= pages) page = pages - 1;
  $: current = visible.slice(page * pageSize, (page + 1) * pageSize);

  async function load() {
    if (busy) return;
    busy = true;
    error = '';
    const api = window.wailsBindings;
    try {
      const response = view.path
        ? await api.ExecuteNativeDatabaseQuery(sessionId, '', '', JSON.stringify({method:'GET', path:view.path}))
        : await api.DescribeNativeDatabaseSession(sessionId);
      const data = JSON.parse(response.content);
      const values = view.path ? data.body : data;
      if (!Array.isArray(values) || values.some(row => !row || typeof row !== 'object')) throw new Error('未返回完整指标列表，请检查权限或响应大小。');
      rows = values;
      updated = new Date().toLocaleTimeString();
    } catch (e) { error = e.message || String(e); }
    finally { busy = false; }
  }
  function order(key) {
    descending = key !== sort || !descending;
    sort = key;
    page = 0;
  }
  onMount(() => { load(); });
</script>

<svelte:document on:visibilitychange={() => visibleWindow = !document.hidden}/>

<section class="db-main db-stack" aria-label={view.title}>
  <div class="db-row">
    <strong>{view.title}</strong>
    <input aria-label={'搜索' + view.title} type="search" placeholder="搜索名称、节点或状态" bind:value={query} on:input={() => page = 0}/>
    <label><input type="checkbox" bind:checked={attentionOnly} on:change={() => page = 0}/> {view.filter}</label>
    <span class="db-muted db-end">{visible.length} / {rows.length} 项 {updated ? ' · ' + updated : ''}</span>
    <select aria-label="指标自动刷新" bind:value={interval}>
      <option value={0}>手动刷新</option>
      {#each [5, 15, 30, 60] as seconds}<option value={seconds}>每 {seconds} 秒</option>{/each}
    </select>
    <button disabled={busy} on:click={load}>{busy ? '读取中…' : '刷新指标'}</button>
    <CopyValue label="复制当前页 JSON" disabled={!current.length} text={() => JSON.stringify(current, null, 2)}/>
  </div>
  {#if error}<div class="db-note" role="alert">{error}{updated ? ' · 保留上次快照' : ''}</div>{/if}
  {#if kind === 'queues'}<p class="db-muted">显示当前虚拟主机的真实管理指标，不消费消息。待投递为排队条数，待确认为已交付但尚未确认的条数。</p>{/if}
  <div class="scroll">
    <table class="db-table">
      <thead><tr>{#each Object.entries(view.columns) as [key,label]}
        <th aria-sort={sort !== key ? 'none' : descending ? 'descending' : 'ascending'}>
          <button on:click={() => order(key)}>{label}{sort === key ? descending ? ' ↓' : ' ↑' : ''}</button>
        </th>
      {/each}</tr></thead>
      <tbody>{#each current as row}
        <tr class:attention={view.attention(row)}>
          {#each Object.keys(view.columns) as key}
            <td>{#if onSelect && view.target === key && row[key]}
              <button class="db-link" on:click={() => onSelect(row[key])}>{row[key]}</button>
            {:else}{row[key] ?? '—'}{/if}</td>
          {/each}
        </tr>
      {/each}</tbody>
    </table>
    {#if !busy && !error && !visible.length}<p class="db-muted">暂无符合条件的记录</p>{/if}
  </div>
  {#if pages > 1}
    <div class="db-row">
      <button disabled={page === 0} on:click={() => page--}>上一页</button>
      <span>{page + 1} / {pages}</span>
      <button disabled={page >= pages - 1} on:click={() => page++}>下一页</button>
    </div>
  {/if}
</section>

<style>
  .scroll { overflow:auto; min-height:90px; max-height:58vh; }
  .scroll th { position:sticky; top:0; padding:5px; z-index:1; }
  .scroll table th button { border:0; background:transparent; padding:4px; }
  .scroll table td { min-width:70px; max-width:280px; }
  .scroll table td button { white-space:normal; text-align:left; overflow-wrap:anywhere; }
  .attention { background:var(--accent-subtle); }
  .scroll tr:hover { background:var(--bg-hover); }
  label { display:flex; align-items:center; gap:5px; }
</style>
