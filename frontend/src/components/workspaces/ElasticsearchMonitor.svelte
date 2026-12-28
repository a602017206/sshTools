<script>
  import Dialog from '../ui/Dialog.svelte';
  import MonitorFrame from './MonitorFrame.svelte';
  import MonitorChart from './MonitorChart.svelte';
  import MonitorGlyph from './MonitorGlyph.svelte';
  import { addPoint, clock, esPoint, esStatsPath, fmt, metric, percent, shardRows } from '../../lib/instanceMonitor.js';
  export let sessionId;
  export let active;
  export let overviewError;
  export let refreshOverview;
  export let resources;
  export let disabled;
  export let onIndex;

  let scope = '';
  let state = '';
  let keyword = '';
  let node = '';
  let rows = [];
  let busy = false;
  let shardError = '';
  let statsError = '';
  let updated;
  let shardTime;
  let overview;
  let history = [];
  let page = 0;
  let selected = null;
  let explanation = null;
  let explainError = '';
  let panels, chart, table;
  const pageSize = 50;
  const states = { UNASSIGNED: '未分配', INITIALIZING: '初始化', RELOCATING: '迁移中', STARTED: '已启动' };
  const metrics = { 'heap.percent': 'JVM 堆', cpu: 'CPU', 'ram.percent': '内存' };
  const options = [['searches','查询速率',' 次/s','分片查询'],['writes','写入速率',' 次/s','含副本操作'],['cpu','最高 CPU','%'],['heap','最高 JVM 堆','%']];
  const health = {green:'集群正常',yellow:'副本需关注',red:'主分片异常'};

  $: filtered = shardRows(rows,state,keyword,node);
  $: pages = Math.max(1,Math.ceil(filtered.length/pageSize));
  $: if (page >= pages) page = pages - 1;
  $: visible = filtered.slice(page*pageSize,(page+1)*pageSize);
  $: indices = [...new Set([...resources.map(r=>r.name),...rows.map(r=>r.index),scope].filter(Boolean))].sort();
  $: data = overview || {};
  $: nodes = data.nodes || [];
  $: if (node && !nodes.some(n => n.name === node)) node = '';
  $: point = history.at(-1);
  $: title = [data.clusterName,data.version].filter(Boolean).join(' · ');
  $: healthLabel = health[data.health] || '状态未知';
  $: tone = data.health === 'red' ? 'danger' : data.health === 'green' ? '' : 'warn';
  $: total = [data.activeShards, data.initializingShards, data.unassignedShards].map(metric);
  $: fraction = total.includes(null) ? null : percent(total[0],total[0]+total[1]+total[2]);
  $: stats = [
    {icon:'brokers',label:'集群节点',value:fmt(data.numberOfNodes ?? data.nodeCount),hint:'数据节点 '+fmt(data.numberOfDataNodes),action:'查看节点资源',click:()=>panels.scrollIntoView({block:'nearest'})},
    {icon:'partitions',label:'活跃分片',value:fmt(data.activeShards),hint:'主分片 '+fmt(data.activePrimaryShards),action:'查看分片分布',click:()=>filter('')},
    {icon:'sync',label:'未分配分片',value:fmt(data.unassignedShards),hint:'初始化 '+fmt(data.initializingShards)+' · 迁移 '+fmt(data.relocatingShards),warn:data.unassignedShards>0,action:'筛选未分配分片',click:()=>filter('UNASSIGNED')},
    {icon:'search',label:'查询 /s',value:fmt(point?.searches,'',2),hint:'分片查询速率',action:'查看查询趋势',click:()=>trend('searches')},
    {icon:'chart',label:'写入 /s',value:fmt(point?.writes,'',2),hint:'含副本操作',action:'查看写入趋势',click:()=>trend('writes')}
  ];
  function trend(key) {
    chart.show(key);
    panels.scrollIntoView({block:'nearest'});
  }
  function filter(next, name = '') {
    state = next;
    node = name;
    keyword = '';
    page = 0;
    table.scrollIntoView({block:'nearest'});
  }
  async function readShards() {
    try {
      const result = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, 'shards', scope, '');
      const list = JSON.parse(result.content);
      if (!Array.isArray(list)) throw Error('分片列表格式不正确');
      rows = list.sort((a,b)=>(a.state !== 'UNASSIGNED')-(b.state !== 'UNASSIGNED'));
      shardTime = Date.now();
      shardError = '';
    } catch (e) {
      shardError = '分片读取失败 · ' + (e.message || e);
    }
  }

  async function readStats() {
    try {
      const query = JSON.stringify({method:'GET',path:esStatsPath});
      const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId,'','',query);
      const stats = JSON.parse(response.content).body;
      if (!stats?.nodes || stats._nodes?.failed > 0) throw Error('部分节点未返回查询与写入计数');
      statsError = '';
      return stats;
    } catch (e) {
      statsError = '速率采集受限 · ' + (e.message || e);
      return null;
    }
  }

  async function refresh() {
    if (busy) return;
    busy = true;
    try {
      const [next, stats] = await Promise.all([refreshOverview(), readStats(), readShards()]);
      if (!next) return;
      const sample = esPoint(stats,next,history.at(-1));
      if (sample.identity !== history.at(-1)?.identity) history = [];
      history = addPoint(history,sample);
      overview = next;
      updated = sample.time;
    } finally { busy = false; }
  }
  async function selectScope(value) {
    if (busy) return;
    busy = true;
    scope = value;
    rows = [];
    shardTime = null;
    page = 0;
    try { await readShards(); }
    finally { busy = false; }
  }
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

  function meter(value) {
    const n = Number(value);
    return value != null && value !== '' && Number.isFinite(n) && n >= 0 && n <= 100 ? n : null;
  }
</script>

<MonitorFrame {sessionId} {active} {refresh} {busy} updated={updated || shardTime} error={overviewError} {stats}
  label="ES 集群监控" status={healthLabel} {tone} {title}>
  <svelte:fragment slot="notes">
    {#if data.nodeError}<div class="db-note caution">节点资源读取受限 · {data.nodeError}</div>{/if}
    {#if statsError}<div class="db-note caution">{statsError}</div>{/if}
  </svelte:fragment>
  <div class="kf-charts" bind:this={panels}>
    <section class="kf-surface">
      <div class="kf-heading">
        <h3>节点资源</h3>
        <span class="db-muted db-end">点击节点筛选分片</span>
      </div>
      <div class="node-list">
        <div class="node-row labels"><span>节点 / 可用磁盘</span>{#each Object.values(metrics) as label}<span>{label}</span>{/each}</div>
        {#each nodes as n}
          <button class="node-row" class:picked={node === n.name} aria-pressed={node === n.name}
            title={[n.name,n.ip,'角色 '+n['node.role'],'1 分钟负载 '+(n.load_1m || '—'),'版本 '+n.version].join(' · ')}
            on:click={() => filter('',node === n.name ? '' : n.name)}>
            <span class="db-truncate">
              <strong>{#if n.master==='*'}<span class="crown" title="主节点"><MonitorGlyph name="crown" size={14}/></span>{/if}{n.name}</strong>
              <small>{n.ip || '—'} · {n['disk.avail'] || '—'}</small>
            </span>
            {#each Object.keys(metrics) as key}
              {@const v = meter(n[key])}
              <span class="gauge" class:high={v>=85}>{fmt(v,'%')}<span><i style:width={(v ?? 0)+'%'}></i></span></span>
            {/each}
          </button>
        {:else}<p class="db-empty">未返回节点明细</p>{/each}
      </div>
      {#if nodes.length}
        <details>
          <summary>节点详情 · 角色、负载与版本</summary>
          <div class="kf-scroll"><table class="kf-table">
            <thead><tr><th>节点</th><th>地址</th><th>角色</th><th>可用磁盘</th><th>1 分钟负载</th><th>版本</th></tr></thead>
            <tbody>{#each nodes as n}<tr><td>{n.name}</td><td>{n.ip}</td><td>{n['node.role']}</td><td>{n['disk.avail']}</td><td>{n.load_1m || '—'}</td><td>{n.version}</td></tr>{/each}</tbody>
          </table></div>
        </details>
      {/if}
    </section>
    <MonitorChart bind:this={chart} label="活跃占比" value={fmt(fraction,'%')} percent={fraction}
      rows={[['活跃',fmt(data.activeShards)],['未分配',fmt(data.unassignedShards)],['初始化',fmt(data.initializingShards)]]} {history} {options}/>
  </div>
  <section class="kf-surface kf-topics" bind:this={table}>
    <div class="kf-heading">
      <h3>分片分布 <small>{filtered.length} / {rows.length}</small></h3>
      {#if node}<button class="db-link" on:click={() => node=''}>{node} ×</button>{/if}
      <label class="kf-search db-end"><MonitorGlyph name="search" size={15}/><input type="search" aria-label="搜索分片" placeholder="索引、节点或原因" bind:value={keyword} on:input={() => page=0}/></label>
      <select aria-label="分片索引范围" value={scope} disabled={busy} on:change={e=>selectScope(e.currentTarget.value)}>
        <option value="">所有索引</option>
        {#each indices as index}<option value={index}>{index}</option>{/each}
      </select>
      <select aria-label="分片状态" bind:value={state} on:change={() => page=0}>
        <option value="">所有状态</option><option value="attention">仅看异常</option>
        {#each Object.entries(states) as [key,label]}<option value={key}>{label}</option>{/each}
      </select>
    </div>
    {#if shardError}<div class="db-note" role="alert">{shardError}{shardTime ? ' · 已保留上次分片快照' : ''}</div>{/if}
    <div class="kf-scroll">
      <table class="kf-table">
        <thead><tr><th>索引</th><th>分片</th><th>类型</th><th>状态</th><th>节点</th><th>文档</th><th>大小</th><th>上次未分配原因</th></tr></thead>
        <tbody>
          {#each visible as row}
            <tr>
              <td><button class="db-link" {disabled} on:click={() => onIndex(row.index)}>{row.index}</button></td>
              <td>{row.shard}</td><td>{primary(row) ? '主分片' : '副本'}</td>
              <td><div class="db-row"><span class="kf-state" class:warn={row.state !== 'STARTED'}>{states[row.state] || row.state}</span>
                {#if row.state === 'UNASSIGNED'}
                  <button class="db-link" on:click={() => explain(row)}>分配诊断</button>
                {/if}
              </div></td>
              <td>{row.node || '—'}</td><td>{row.docs ?? '—'}</td><td>{row.store ?? '—'}</td>
              <td>{row['unassigned.reason'] || '—'}</td>
            </tr>
          {:else}<tr><td colspan="8">{busy ? '读取分片中…' : shardError ? '分片不可用' : '没有符合条件的分片'}</td></tr>{/each}
        </tbody>
      </table>
    </div>
    <footer>
      {#if shardTime}分片快照 {clock(shardTime)} · 点击索引名称打开索引管理{/if}
      {#if pages>1}
        <button class="db-end" disabled={!page} on:click={() => page--}>上一页</button>{page+1} / {pages}
        <button disabled={page+1>=pages} on:click={() => page++}>下一页</button>
      {/if}
    </footer>
  </section>
</MonitorFrame>

{#if selected && active}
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
  .decisions { overflow-wrap:anywhere; user-select:text; }
  .node-list { padding:0 10px; max-height:222px; overflow:auto; }
  :global(.monitor-desk) .node-row {
    display:grid; grid-template-columns:minmax(114px,2fr) repeat(3,minmax(50px,1fr)); gap:14px;
    width:100%; padding:9px 8px; text-align:left; align-items:center;
    border:0; border-top:1px solid var(--line); background:transparent;
  }
  :global(.monitor-desk) .node-row.labels { position:sticky; top:0; background:var(--bg-secondary); color:var(--muted); font-size:11px; padding-block:6px; border:0; }
  .node-row small { display:block; text-overflow:ellipsis; overflow:hidden; }
  .crown { display:inline-flex; margin-right:4px; color:var(--ops-warn); }
  .gauge span { display:block; height:6px; border-radius:6px; margin-top:4px; background:var(--kf-track); }
  .gauge i { display:block; background:var(--kf-blue); height:100%; border-radius:inherit; }
  .gauge:nth-child(3) i { background:var(--ops-violet); }
  .gauge:nth-child(4) i { background:var(--kf-ok); }
  .node-row .gauge.high i { background:var(--ops-warn); }
  .kf-heading select { max-width:170px; }
  .kf-surface details { margin:0 12px; color:var(--muted); border:0; }
  .kf-table .db-row { flex-wrap:nowrap; }
</style>
