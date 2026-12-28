<script>
  import { onDestroy } from 'svelte';
  import { number, lagTotals, visibleLag, timeLabel } from '../../lib/kafkaMonitor.js';
  import ResourceBrowser from './ResourceBrowser.svelte';
  import CopyValue from '../ui/CopyValue.svelte';
  export let snapshot;
  export let sessionId;
  export let onTopic;
  export let polling;
  let selected = '';
  let info = null;
  let error = '';
  let running = false;
  let search = '';
  let filter = 'all';
  let page = 0;
  let revision = 0;
  let updated = 0;
  const size = 50;
  $: items = snapshot.groups.map(g => ({name:g.name, hint:(g.state || '状态未知')+' · Broker #'+g.coordinator}));
  $: if (!items.some(g => g.name === selected)) select(items[0]?.name || '');
  $: if (selected && polling && snapshot.sampledAt) load(selected);
  $: rows = visibleLag(info?.rows || [],search,filter);
  $: totals = lagTotals(info?.rows || []);
  $: pages = Math.max(1,Math.ceil(rows.length/size));
  $: if (page >= pages) page = pages-1;

  function select(name) {
    if (selected === name) return;
    revision++;
    running = false;
    info = null;
    error = search = '';
    filter = 'all';
    page = 0;
    selected = name;
  }
  function canLocate(cluster, row) {
    if (!row.commit || row.error) return false;
    const partition = cluster.byName.get(row.topic)?.partitions.find(p => p.id === row.partition);
    return partition?.leader >= 0 && !partition.error;
  }

  async function load(name) {
    if (running) return;
    running = true;
    const current = ++revision;
    try {
      const result = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId,'kafka-group',name,'lag');
      if (current !== revision) return;
      const data = JSON.parse(result.content);
      if (data.name !== name || !Array.isArray(data.rows)) throw Error('消费组数据不完整');
      info = data;
      updated = Date.now();
      error = '';
    } catch (e) {
      if (current === revision) error = e.message || String(e);
    } finally {
      if (current === revision) running = false;
    }
  }
  onDestroy(() => revision++);
</script>

<section class="kf-groups db-split kf-surface" aria-label="Kafka 消费组">
  <ResourceBrowser layoutKey="kafkaGroups" {items} {selected} label="消费组" onSelect={select}/>
  <div class="db-main db-stack">
    {#if !selected}
      <p class="db-empty">{snapshot.groupError ? '无法列出消费组，请检查消费组的访问权限。' : '没有可见的消费组。消费者提交位点后，可在这里检查积压。'}</p>
    {:else}
      <div class="kf-heading">
        <h3 class="db-truncate" title={selected}>{selected}</h3>
        {#if info}<span class="kf-state" class:warn={info.state!=='Stable'}>{info.state || '未知'}</span>{/if}
        <span class="db-end db-muted">{running ? '读取中…' : info ? timeLabel(updated) : ''}</span>
        <button disabled={running} on:click={() => load(selected)}>刷新位点</button>
      </div>
      {#if error}<div role="alert" class="db-note">{error}{info ? ' · 保留上次数据' : ''}</div>{/if}
      {#if info}
        <div class="kf-summary">
          <div>已知积压 Lag<strong class:kf-problem={totals.total > 0n}>{number(totals.total)}</strong></div>
          <div>成员<strong>{info.members}</strong></div>
          <div>协调节点<strong>#{info.coordinator}</strong></div>
          <div>分配策略<strong>{info.protocol || '—'}</strong></div>
        </div>
        {#if !info.members && totals.total > 0n}<div class="db-note caution">存在积压，当前没有在线消费成员。</div>{/if}
        {#if totals.unknown}<p class="db-muted">{totals.unknown} 个分区未提交或无法读取位点，未计入已知积压。</p>{/if}
        <div class="kf-heading">
          <strong>分区明细 · {rows.length}</strong>
          <input type="search" class="db-grow" placeholder="搜索 Topic、分区、客户端或地址" aria-label="搜索消费分区" bind:value={search} on:input={() => page=0}/>
          <select bind:value={filter} on:change={() => page=0} aria-label="积压筛选">
            <option value="all">全部分区</option><option value="lag">仅看积压</option><option value="issue">未提交或异常</option>
          </select>
          <CopyValue disabled={!rows.length} label="复制明细" text={() => JSON.stringify(rows,null,2)}/>
        </div>
        <div class="kf-scroll">
          <table class="kf-table">
            <thead><tr><th>Topic / 分区</th><th>已提交</th><th>末尾位点</th><th>Lag ↓</th><th>消费者</th><th>操作</th></tr></thead>
            <tbody>{#each rows.slice(page*size,(page+1)*size) as r}
              <tr>
                <td><strong>{r.topic}</strong> · P{r.partition}
                  {#if r.error}<small class="kf-problem">{r.error}</small>{/if}</td>
                <td>{r.commit ? number(r.commit) : r.error ? '—' : '未提交'}</td>
                <td>{number(r.end)}</td>
                <td class:kf-problem={r.lag && r.lag !== '0'}>{number(r.lag)}</td>
                <td>{r.client || '—'}{#if r.host}<small>{r.host}</small>{/if}</td>
                <td><button class="db-link" disabled={!canLocate(snapshot, r)}
                  title="定位至已提交位点，不提交新位点" on:click={() => onTopic(r.topic, r.partition, r.commit)}>定位消息</button></td>
              </tr>
            {:else}<tr><td colspan="6">没有匹配的分区位点</td></tr>{/each}</tbody>
          </table>
        </div>
        {#if pages>1}
          <div class="db-row"><button class="db-end" disabled={!page} on:click={() => page--}>上一页</button>{page+1} / {pages}
          <button disabled={page+1===pages} on:click={() => page++}>下一页</button></div>
        {/if}
        <p class="db-muted">Lag 按末尾位点与已提交位点的差值计算。定位消息仅填入读取条件，不改变消费进度。</p>
      {/if}
    {/if}
  </div>
</section>
