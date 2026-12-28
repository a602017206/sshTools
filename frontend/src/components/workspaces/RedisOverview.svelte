<script>
  import MonitorFrame from './MonitorFrame.svelte';
  import MonitorChart from './MonitorChart.svelte';
  import { addPoint, bytes, fmt, metric, percent, redisSnapshot } from '../../lib/instanceMonitor.js';
  export let sessionId;
  export let active;
  export let database;
  export let onBrowse;
  export let product;
  let snap;
  let error = '';
  let busy = false;
  let history = [];
  let chart, panels, table;
  let search = '';
  let sort = 'keys';
  let expiry = false;
  let page = 0;
  const size = 25;
  const options = [['ops','操作速率',' ops/s'],['memoryMB','内存使用',' MiB'],['hitPercent','累计命中率','%'],['input','网络入站',' KiB/s'],['output','网络出站',' KiB/s']];

  async function refresh() {
    if (busy) return;
    busy = true;
    try {
      const response = await window.wailsBindings.DescribeNativeDatabaseSession(sessionId);
      const next = redisSnapshot(JSON.parse(response.content));
      const same = next.info.run_id === snap?.info.run_id;
      const {time,ops,memoryMB,hitPercent,input,output} = next;
      history = addPoint(same ? history : [], {time,ops,memoryMB,hitPercent,input,output});
      snap = next;
      error = '';
    } catch (e) { error = '实例采集失败 · ' + (e?.message || e); }
    finally { busy = false; }
  }
  function trend(key) {
    chart.show(key);
    panels.scrollIntoView({block:'nearest'});
  }
  $: info = snap?.info || {};
  $: cluster = snap?.cluster || {};
  $: role = info.role === 'master' ? '主节点' : ['slave','replica'].includes(info.role) ? '副本节点' : info.role || '';
  $: clustered = info.cluster_enabled === '1';
  $: title = [product, info.redis_version, clustered ? '集群模式' : '', role, '运行 '+fmt(info.uptime_in_days,' 天')].filter(Boolean).join(' · ');
  $: danger = info.master_link_status === 'down' || cluster.cluster_state === 'fail';
  $: attention = snap?.warnings.length || snap?.partial;
  $: stats = !snap ? [] : [
    { icon:'memory',label:'使用内存',value:bytes(info.used_memory),hint:'峰值 '+bytes(info.used_memory_peak),warn:snap.memory >= 85,action:'查看内存趋势',click:()=>trend('memoryMB') },
    { icon:'pulse',label:'每秒操作',value:fmt(snap.ops),hint:'累计 '+fmt(info.total_commands_processed),action:'查看操作速率',click:()=>trend('ops') },
    { icon:'groups',label:'客户端',value:fmt(info.connected_clients),hint:'阻塞 '+fmt(info.blocked_clients),warn:metric(info.blocked_clients)>0,action:'查看网络趋势',click:()=>trend('input') },
    { icon:'target',label:'累计命中率',value:snap.hitRate,hint:'未命中 '+fmt(snap.misses),action:'查看命中分布',click:()=>trend('') },
    { icon:'keys',label:'键总数',value:fmt(snap.keys),hint:snap.databases.length+' 个非空库',action:'查看逻辑库分布',click:()=>table.scrollIntoView({block:'nearest'}) }
  ];
  $: rows = (snap?.databases || []).filter(row => (!expiry || row.expires > 0) &&
    ('db'+row.id).includes(search.replace(/\s/g,'').toLowerCase())).sort((a,b) =>
      (sort === 'id' ? 0 : b[sort]-a[sort]) || Number(a.id)-Number(b.id));
  $: pages = Math.max(1,Math.ceil(rows.length/size));
  $: if (page >= pages) page = pages - 1;
  $: peak = (snap?.databases || []).reduce((n,d)=>Math.max(n,d.keys),1);
  $: limit = metric(info.maxmemory);
  $: meters = [
    ['内存使用',bytes(info.used_memory),limit === 0 ? '未设上限' : bytes(limit),snap?.memory],
    ['客户端',fmt(info.connected_clients),fmt(info.maxclients),percent(info.connected_clients,info.maxclients)]
  ];
</script>

<MonitorFrame {active} {sessionId} {refresh} {busy} {error} {stats} {title} updated={snap?.time} label="Redis 实例监控"
  tone={danger ? 'danger' : attention ? 'warn' : ''} status={attention ? '实例需关注' : '实例在线'}>
  <svelte:fragment slot="notes">
    {#if snap?.warnings.length}<div class="db-note caution">{snap.warnings.join(' · ')}</div>{/if}
    {#if snap?.partial}<div class="db-note caution">集群信息不完整 · {snap.partial}</div>{/if}
  </svelte:fragment>
  {#if snap}
    <div class="kf-charts" bind:this={panels}>
      <section class="kf-surface">
        <div class="kf-heading"><h3>资源用量</h3><span class="db-muted db-end">{info.maxmemory_policy || ''}</span></div>
        <div class="meters">
          {#each meters as item}
            <div>
              <div class="db-row"><span>{item[0]}</span><strong class="db-end">{item[1]}</strong><span class="db-muted">/ {item[2]}</span></div>
              {#if item[3]!=null}<div class="track"><i class:high={item[3]>=85} style:width={item[3]+'%'}></i></div>{/if}
            </div>
          {/each}
          <div class="network"><button class="db-link" on:click={() => trend('input')}>↓ 入站 {fmt(snap.input,' KiB/s')}</button>
            <button class="db-link" on:click={() => trend('output')}>↑ 出站 {fmt(snap.output,' KiB/s')}</button></div>
        </div>
      </section>
      <MonitorChart bind:this={chart} label="命中分布" value={snap.hitRate} percent={snap.hitPercent}
        rows={[['命中',fmt(snap.hits)],['未命中',fmt(snap.misses)],['累计淘汰',fmt(info.evicted_keys)]]} {history} {options}/>
    </div>

    {#if clustered}
      <section class="kf-surface kf-topics">
        <div class="kf-heading"><h3>集群节点</h3>
          <span class="db-muted">可见 {fmt(cluster.cluster_known_nodes)} · 正常槽位 {fmt(cluster.cluster_slots_ok)} / 16,384 · 失败 {fmt(cluster.cluster_slots_fail)}</span>
          <strong class="db-end">{cluster.cluster_state || '状态未知'}</strong>
        </div>
        <div class="kf-scroll"><table class="kf-table">
          <thead><tr><th>节点地址</th><th>角色</th><th>状态</th><th>槽位 / 上游节点 ID</th></tr></thead>
          <tbody>{#each snap.nodes as n}
            <tr><td title={n.id}>{n.addr}{n.self ? ' · 当前' : ''}</td><td>{n.primary ? '主节点' : '副本'}</td>
              <td class:kf-problem={n.problem}>{n.problem ? '需关注' : '已连接'}</td><td>{n.primary ? n.slots || '—' : n.parent}</td></tr>
          {:else}<tr><td colspan="4">未返回节点明细</td></tr>{/each}</tbody>
        </table></div>
        <footer>内存、命中率和逻辑库等实例指标只统计当前连接节点。</footer>
      </section>
    {/if}
    <section class="kf-surface kf-topics" bind:this={table}>
      <div class="kf-heading">
        <h3>逻辑库分布 <small>{rows.length} / {snap.databases.length}</small></h3>
        <input class="db-end" type="search" placeholder="搜索 DB 编号" aria-label="搜索逻辑库" bind:value={search} on:input={() => page=0}/>
        <select aria-label="逻辑库排序" bind:value={sort} on:change={() => page=0}>
          <option value="keys">键数量优先</option><option value="expires">过期键优先</option><option value="id">按库编号</option>
        </select>
        <button class:picked={expiry} aria-pressed={expiry} on:click={() => {expiry=!expiry;page=0;}}>已设过期</button>
      </div>
      <div class="kf-scroll"><table class="kf-table">
        <thead><tr><th>逻辑库</th><th>键数量</th><th>键占比</th><th>设置过期</th><th>平均 TTL</th><th></th></tr></thead>
        <tbody>{#each rows.slice(page*size,(page+1)*size) as row}
          <tr class:current={row.id === database}>
            <td><button class="db-link" on:click={() => onBrowse(row.id)}>DB {row.id} {row.id===database ? '· 当前' : ''}</button></td>
            <td><div class="scale"><div class="track"><i style:width={row.keys*100/peak+'%'}></i></div>{fmt(row.keys)}</div></td>
            <td>{fmt(percent(row.keys,snap.keys),'%')}</td><td>{fmt(row.expires)}</td><td>{row.ttl > 0 ? fmt(row.ttl/1000,' 秒',2) : '—'}</td>
            <td><button class="db-link" on:click={() => onBrowse(row.id)}>浏览键 →</button></td>
          </tr>
        {:else}<tr><td colspan="6">{snap.databases.length ? '没有符合筛选条件的逻辑库' : '未返回非空逻辑库'}</td></tr>{/each}</tbody>
      </table></div>
      <footer>只展示 INFO 返回的逻辑库 · 点击库名浏览键
        {#if pages>1}<button class="db-end" disabled={!page} on:click={() => page--}>上一页</button>{page+1} / {pages}
        <button disabled={page+1===pages} on:click={() => page++}>下一页</button>{/if}
      </footer>
    </section>
    <section class="kf-surface kf-topics">
      <div class="kf-heading"><h3>复制与持久化</h3><span class="db-end db-muted">累计过期 {fmt(info.expired_keys)} · 内存碎片率 {fmt(info.mem_fragmentation_ratio,'',2)}</span></div>
      <div class="kf-scroll"><table class="kf-table">
        <thead><tr><th>角色</th><th>副本数</th><th>上游连接</th><th>上次 RDB 保存</th><th>AOF 写入</th></tr></thead>
        <tbody><tr><td>{role || '—'}</td><td>{fmt(info.connected_slaves)}</td>
          <td>{info.master_host ? info.master_host+':'+info.master_port+' · '+info.master_link_status : '—'}</td>
          <td>{info.rdb_last_bgsave_status || '—'}</td>
          <td>{info.aof_enabled==='0' ? '未开启' : info.aof_last_write_status || '—'}</td></tr></tbody>
      </table></div>
      {#each snap.replicas as r}<footer>{r.ip}:{r.port} · {r.state} · 复制延迟 {fmt(r.lag,' 秒')} · Offset {r.offset || '—'}</footer>{/each}
    </section>
  {/if}
</MonitorFrame>

<style>
  .meters { display:grid; gap:13px; padding:2px 17px 11px; }
  .meters .db-row, .kf-heading span { font-size:12px; }
  .track { background:var(--kf-track); border-radius:5px; height:7px; margin-top:5px; overflow:hidden; }
  .track i { display:block; height:100%; border-radius:inherit; background:var(--kf-blue); }
  .meters > div:nth-child(2) i { background:var(--ops-violet); }
  .meters .track i.high { background:var(--ops-warn); }
  .network { display:flex; flex-wrap:wrap; gap:5px; justify-content:space-between; }
  .network button.db-link { padding:0; }
  .scale { display:flex; align-items:center; gap:9px; }
  .scale .track { margin:0; width:clamp(50px,12cqw,185px); }
  .current { background:var(--accent-subtle); }
  .kf-heading input { width:150px; }
</style>
