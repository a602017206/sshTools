<script>
  import { onDestroy } from 'svelte';
  import { activeSessionIdStore } from '../../stores.js';
  import { clusterSnapshot, timeLabel } from '../../lib/kafkaMonitor.js';
  import KafkaOverview from './KafkaOverview.svelte';
  import KafkaGroups from './KafkaGroups.svelte';
  import MonitorGlyph from './MonitorGlyph.svelte';
  import CopyValue from '../ui/CopyValue.svelte';

  export let sessionId;
  export let page;
  export let onSnapshot;
  export let onTopic;
  export let onGroup;

  let snapshot = null;
  let history = [];
  export let busy = false;
  let error = '';
  let seconds = 15;
  let visible = !document.hidden;
  let timer;
  let disposed = false;
  $: active = page === 'cluster' || page === 'groups';
  $: polling = active && visible && $activeSessionIdStore === sessionId;
  $: if (polling) refresh();
  $: {
    clearInterval(timer);
    if (polling && seconds) timer = setInterval(refresh, seconds * 1000);
  }
  onDestroy(() => { disposed = true; clearInterval(timer); });

  export async function refresh() {
    if (busy || disposed) return;
    busy = true;
    try {
      const result = await window.wailsBindings.DescribeNativeDatabaseSession(sessionId);
      if (disposed) return;
      const next = clusterSnapshot(JSON.parse(result.content), snapshot);
      history = next.rate == null ? [] : [...history.slice(-39), { time: next.sampledAt, value: next.rate }];
      snapshot = next;
      error = '';
      onSnapshot(next);
    } catch (e) {
      error = e.message || String(e);
      return error;
    } finally { busy = false; }
  }
</script>

<svelte:document on:visibilitychange={() => visible = !document.hidden}/>
<section class="kf-monitor" hidden={!active} aria-label="Kafka 监控" aria-busy={busy}>
  <div class="kf-tools">
    {#if snapshot}
      <span class="kf-state" class:danger={error || snapshot.offline} class:warn={!error && !snapshot.offline && (snapshot.affected || !snapshot.brokers.length)}>
        {error ? '快照已过期' : snapshot.offline ? '有离线分区' : snapshot.affected ? '分区需关注' : !snapshot.brokers.length ? '无可见节点' : !snapshot.partitions ? '暂无业务分区' : '分区正常'}
      </span>
      {#if snapshot.cluster}
        <div class="kf-id"><span>集群 ID</span> <code class="db-truncate" title={snapshot.cluster}>{snapshot.cluster}</code><CopyValue label="复制" text={snapshot.cluster}/></div>
      {/if}
    {/if}
    <div class="kf-refresh">
      {#if snapshot}<span class="db-muted">更新于 {timeLabel(snapshot.sampledAt)}</span>{/if}
      <select aria-label="集群自动刷新" bind:value={seconds}>
        <option value={0}>手动刷新</option>
        {#each [5,15,30,60] as interval}<option value={interval}>每 {interval} 秒</option>{/each}
      </select>
      <button disabled={busy} on:click={refresh}><MonitorGlyph name="sync" size={14}/>{busy ? '采集中…' : '刷新指标'}</button>
    </div>
  </div>
  {#if error}<div class="db-note" role="alert">集群采集失败 · {error}{snapshot ? ' · 已保留上次快照' : ''}</div>{/if}
  {#if snapshot}
    {#if snapshot.groupError}<div class="db-note caution">消费组信息不完整 · {snapshot.groupError}</div>{/if}
    {#if snapshot.offsetError}<div class="db-note caution">位点采集受限 · {snapshot.offsetError}</div>{/if}
    <div hidden={page !== 'cluster'}>
      <KafkaOverview {snapshot} {history} {onTopic} {onGroup}/>
    </div>
    {#if page === 'groups'}
      <KafkaGroups {sessionId} {snapshot} {onTopic} polling={polling && !busy}/>
    {/if}
  {:else if busy}
    <div class="db-empty" role="status">正在读取 Broker、分区和消费组…</div>
  {:else if error}
    <div class="db-empty">请检查连接和集群访问权限。仍可切换到 Topic 详情或消息操作。</div>
  {/if}
</section>
