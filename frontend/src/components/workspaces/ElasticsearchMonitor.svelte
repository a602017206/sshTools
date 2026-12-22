<script>
  import { onMount } from 'svelte';
  import Dialog from '../ui/Dialog.svelte';
  export let sessionId;
  export let overview;
  export let overviewError;
  export let refreshOverview;
  export let resources;
  export let disabled;
  export let onIndex;

  let scope = '';
  let state = '';
  let keyword = '';
  let rows = [];
  let busy = false;
  let error = '';
  let timestamp = '';
  let page = 0;
  let selected = null;
  let explanation = null;
  let explainError = '';
  const pageSize = 50;
  const states = { UNASSIGNED: '未分配', INITIALIZING: '初始化', RELOCATING: '迁移中', STARTED: '已启动' };
  const metrics = { 'heap.percent': 'JVM 堆', cpu: 'CPU', 'ram.percent': '内存' };
  $: filtered = rows.filter(row => (!state || row.state === state) &&
    (!keyword.trim() || [row.index, row.node, row['unassigned.reason']].some(v => v?.toLowerCase().includes(keyword.trim().toLowerCase()))));
  $: visible = filtered.slice(page * pageSize, (page + 1) * pageSize);

  onMount(() => { refresh(); });

  function primary(row) {
    return row.prirep === 'primary' || row.prirep === 'p';
  }

  async function explain(row) {
    selected = row;
    explanation = null;
    explainError = '';
    const target = { shard: Number(row.shard), primary: primary(row) };
    try {
      const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, 'allocation', row.index, JSON.stringify(target));
      if (selected === row) explanation = JSON.parse(response.content);
    } catch (e) {
      if (selected === row) explainError = '分配诊断失败 · ' + (e.message || e);
    }
  }

  async function refresh(shardsOnly = false) {
    if (busy) return;
    busy = true;
    error = timestamp = '';
    rows = [];
    page = 0;
    const snapshot = shardsOnly ? null : refreshOverview();
    try {
      const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, 'shards', scope, '');
      const data = JSON.parse(response.content);
      if (!Array.isArray(data)) throw new Error('分片列表格式不正确');
      rows = data.sort((a, b) => (a.state !== 'UNASSIGNED') - (b.state !== 'UNASSIGNED'));
      timestamp = new Date().toLocaleTimeString('zh-CN', { hour12: false });
    } catch (e) { error = '分片读取失败 · ' + (e.message || e); }
    finally { await snapshot; busy = false; }
  }

  function meter(value) {
    const n = Number(value);
    return value != null && value !== '' && Number.isFinite(n) && n >= 0 && n <= 100 ? n : null;
  }
</script>

<main class="db-main monitor">
  <div class="db-stack">
    <div class="db-row">
      <strong>集群快照</strong>
      <span class="db-muted">{overview?.clusterName || ''}</span>
      <button class="db-end" disabled={busy} on:click={() => refresh()}>{busy ? '读取中…' : '刷新快照'}</button>
    </div>
    {#if overviewError}<div class="db-note" role="alert">{overviewError}</div>{/if}
    {#if overview}
      <div class="stats">
        <div><span>节点</span><strong>{overview.nodeCount}</strong><small>{overview.dataNodeCount} 数据节点</small></div>
        <div><span>活跃分片</span><strong>{overview.activeShards}</strong></div>
        <div><span>未分配分片</span><strong class:warning={overview.unassignedShards}>{overview.unassignedShards}</strong></div>
      </div>
      <div class="db-row"><strong>节点资源</strong><span class="db-muted">星号标记当前主节点</span></div>
      <div class="scroll">
        <table class="db-table">
          <thead><tr>
            <th>节点 / 地址</th><th>角色</th>
            {#each Object.values(metrics) as label}<th>{label}</th>{/each}
            <th>可用磁盘</th><th>1 分钟负载</th><th>版本</th>
          </tr></thead>
          <tbody>
            {#each overview.nodes as node}
              <tr>
                <td>{node.name}{node.master === '*' ? ' *' : ''}<small>{node.ip}</small></td>
                <td><code>{node['node.role'] || '—'}</code></td>
                {#each Object.keys(metrics) as key}
                  {@const n = meter(node[key])}
                  <td>{#if n != null}
                    <div class="meter"><span class:warning={n >= 85} style:width={n + '%'}></span></div>{n}%
                  {:else}—{/if}</td>
                {/each}
                <td>{node['disk.avail'] || '—'}</td><td>{node.load_1m || '—'}</td><td>{node.version || '—'}</td>
              </tr>
            {:else}<tr><td colspan="8">没有节点明细</td></tr>{/each}
          </tbody>
        </table>
      </div>
    {/if}
    <div class="db-row">
      <strong>分片分布</strong>
      <span class="db-muted">{filtered.length} 条 {timestamp ? '· ' + timestamp : ''}</span>
      <select class="db-end" aria-label="分片索引范围" value={scope} disabled={busy}
        on:change={e => { scope = e.currentTarget.value; refresh(true); }}>
        <option value="">所有索引</option>
        {#each resources as index}<option value={index.name}>{index.name}</option>{/each}
      </select>
      <select aria-label="分片状态" bind:value={state} on:change={() => page = 0}>
        <option value="">所有状态</option>
        {#each Object.entries(states) as [key, label]}<option value={key}>{label}</option>{/each}
      </select>
      <input type="search" aria-label="搜索分片" placeholder="索引、节点或原因" bind:value={keyword} on:input={() => page = 0} />
    </div>
    {#if error}
      <div class="db-note" role="alert">{error}</div>
    {:else}
      <div class="scroll">
        <table class="db-table">
          <thead><tr><th>索引</th><th>分片</th><th>类型</th><th>状态</th><th>节点</th><th>文档</th><th>大小</th><th>上次未分配原因</th></tr></thead>
          <tbody>
            {#each visible as row}
              <tr>
                <td><button class="db-link" {disabled} on:click={() => onIndex(row.index)}>{row.index}</button></td>
                <td>{row.shard}</td><td>{primary(row) ? '主分片' : '副本'}</td>
                <td class:warning={row.state !== 'STARTED'}>
                  {states[row.state] || row.state}
                  {#if row.state === 'UNASSIGNED'}
                    <button class="db-link" on:click={() => explain(row)}>分配诊断</button>
                  {/if}
                </td>
                <td>{row.node || '—'}</td><td>{row.docs ?? '—'}</td><td>{row.store ?? '—'}</td>
                <td>{row['unassigned.reason'] || '—'}</td>
              </tr>
            {:else}<tr><td colspan="8">{busy ? '读取分片中…' : '没有符合条件的分片'}</td></tr>{/each}
          </tbody>
        </table>
      </div>
      {#if filtered.length > pageSize}
        <div class="db-row">
          <button class="db-end" disabled={page === 0} on:click={() => page--}>上一页</button>
          <span>{page + 1} / {Math.ceil(filtered.length / pageSize)}</span>
          <button disabled={(page + 1) * pageSize >= filtered.length} on:click={() => page++}>下一页</button>
        </div>
      {/if}
    {/if}
  </div>
</main>

{#if selected}
  <Dialog isOpen size="lg" title="分配诊断" onClose={() => selected = null}>
    <div class="db-form decisions">
      <strong>{selected.index} · 分片 {selected.shard} · {primary(selected) ? '主分片' : '副本'}</strong>
      {#if explainError}
        <div class="db-note" role="alert">{explainError}</div>
      {:else if explanation}
        <div class="db-row">
          <span>当前状态 <code>{explanation.current_state}</code></span>
          {#if explanation.can_allocate}<span>允许分配 <code>{explanation.can_allocate}</code></span>{/if}
        </div>
        <p>{explanation.allocate_explanation || explanation.move_explanation || '请查看原始响应。'}</p>
        {#each explanation.node_allocation_decisions || [] as node}
          <section>
            <strong>{node.node_name || node.node_id} · {node.node_decision}</strong>
            {#each node.deciders || [] as decision}
              <p><code>{decision.decider} · {decision.decision}</code> {decision.explanation}</p>
            {/each}
          </section>
        {/each}
        <details><summary>原始响应</summary><pre>{JSON.stringify(explanation, null, 2)}</pre></details>
      {:else}
        <span class="db-muted">正在读取分配决策…</span>
      {/if}
    </div>
  </Dialog>
{/if}

<style>
  .decisions { overflow-wrap: anywhere; user-select: text; }
  .decisions section { padding-top: 12px; border-top: 1px solid var(--line); }
  .decisions code { color: var(--teal); }
  .monitor { font-variant-numeric: tabular-nums; }
  .stats { display: grid; grid-template-columns: repeat(3, 1fr); background: var(--bg-tertiary); border-radius: 6px; }
  .stats > div { padding: 12px 18px; border-right: 1px solid var(--line); }
  .stats > div:last-child { border-right: none; }
  .stats span, small { display: block; color: var(--muted); font-size: 12px; }
  .stats strong { font-size: 24px; font-weight: 550; margin-right: 10px; }
  .stats small { display: inline; }
  .scroll { overflow: auto; max-height: 390px; }
  .scroll th { position: sticky; top: 0; z-index: 1; background: var(--bg-tertiary); }
  .scroll :is(th,td) { white-space: nowrap; }
  .scroll tbody tr:hover { background: var(--bg-hover); }
  .meter { width: 48px; display: inline-block; vertical-align: middle; margin-right: 7px; background: var(--bg-tertiary); }
  .meter span { display: block; height: 6px; color: var(--teal); background: currentColor; }
  .monitor .warning { color: var(--ops-warn); }
  .monitor select { max-width: min(100%, 190px); }
  @container db (max-width: 660px) { .stats > div { padding: 10px; } .stats small { display: block; } }
</style>
