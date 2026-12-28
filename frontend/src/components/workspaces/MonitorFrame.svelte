<script>
  import { onDestroy } from 'svelte';
  import { activeSessionIdStore } from '../../stores.js';
  import { clock } from '../../lib/instanceMonitor.js';
  import MonitorGlyph from './MonitorGlyph.svelte';
  import './workspace.css';
  import './monitor.css';
  export let sessionId;
  export let active;
  export let label;
  export let status;
  export let tone;
  export let title;
  export let refresh;
  export let updated;
  export let busy;
  export let error;
  export let stats;
  let seconds = 15;
  let timer;
  let visible = !document.hidden;
  $: enabled = active && visible && sessionId === $activeSessionIdStore;
  $: if (enabled) refresh();
  $: {
    clearInterval(timer);
    if (enabled && seconds) timer = setInterval(refresh, seconds*1000);
  }
  onDestroy(() => clearInterval(timer));
</script>

<svelte:document on:visibilitychange={() => visible = !document.hidden}/>
<section class="db-workspace monitor-desk instance-monitor" hidden={!active} aria-label={label} aria-busy={busy}>
  <div class="kf-monitor">
    <div class="kf-tools">
      <span class="kf-state" class:danger={error || tone === 'danger'} class:warn={!error && tone === 'warn'} class:pending={!updated}>
        {error ? updated ? '快照已过期' : '采集失败' : !updated ? '采集中' : status}
      </span>
      <div class="kf-id"><strong class="db-truncate" title={title}>{title}</strong></div>
      <div class="kf-refresh">
        {#if updated}<span class="db-muted">更新于 {clock(updated)}</span>{/if}
        <select aria-label="监控自动刷新" bind:value={seconds}>
          <option value={0}>手动刷新</option>
          {#each [5,15,30,60] as interval}<option value={interval}>每 {interval} 秒</option>{/each}
        </select>
        <button on:click={() => refresh()} disabled={busy}><MonitorGlyph name="sync" size={14}/>{busy ? '采集中…' : '刷新指标'}</button>
      </div>
    </div>
    {#if error}<div class="db-note" role="alert">{error}{updated ? ' · 已保留上次快照' : ''}</div>{/if}
    <slot name="notes" />
    {#if updated}
      <div class="kf-overview">
        <div class="kf-stats kf-surface">
          {#each stats as item}
            <button class="kf-stat" class:alarmed={item.warn} title={item.action} on:click={item.click}>
              <span class="kf-tile"><MonitorGlyph name={item.icon} size={18}/></span>
              <span>{item.label}</span><strong title={item.value}>{item.value}</strong>
              <small>{item.hint}</small>
            </button>
          {/each}
        </div>
        <slot />
      </div>
    {:else if busy}
      <div class="db-empty" role="status">正在读取{label}…</div>
    {/if}
  </div>
</section>

<style>
  .instance-monitor { flex:1; min-width:0; }
  .instance-monitor[hidden] { display:none; }
  .kf-state.pending:not(.danger) { background:var(--bg-hover); color:var(--muted); }
  .kf-id { display:flex; }
  .kf-stat { min-width:0; }
  .kf-stat strong { font-size:clamp(17px, 2.25cqw, 25px); }
  .kf-stat :is(span,small,strong) { min-width:0; max-width:100%; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
  .kf-stat small:last-child { color:var(--muted); }
  @container db (max-width:940px) {
    .kf-stat .kf-tile { display:none; }
    .instance-monitor .kf-stats .kf-stat { grid-template-columns:1fr; }
  }
</style>
