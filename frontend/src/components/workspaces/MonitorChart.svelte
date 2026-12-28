<script>
  import { clock, fmt } from '../../lib/instanceMonitor.js';
  export let label;
  export let value;
  export let percent;
  export let rows;
  export let history;
  export let options;
  let chart = '';
  let hover = null;
  $: metric = options.find(o => o[0] === chart);
  $: points = history.filter(p => p[chart] != null);
  $: max = Math.max(.001,...points.map(p => p[chart]));
  $: point = points.includes(hover) ? hover : points.at(-1);
  export function show(key='') {
    chart = key;
    hover = null;
  }
</script>

<section class="kf-surface">
  <div class="kf-heading">
    <div class="db-segments">
      <button class:active={!chart} aria-pressed={!chart} on:click={() => show()}>{label}</button>
      <button class:active={!!chart} aria-pressed={!!chart} on:click={() => show(chart || options[0][0])}>性能趋势</button>
    </div>
    {#if metric}
      <select class="db-end" aria-label="趋势指标" bind:value={chart}>
        {#each options as entry}<option value={entry[0]}>{entry[1]}</option>{/each}
      </select>
    {/if}
  </div>
  {#if !metric}
    <div class="kf-health">
      <div class="kf-donut" class:empty={percent == null} style:--good={(percent ?? 0)+'%'} style:--warn="100%">
        <div><strong>{value}</strong><small>{label}</small></div>
      </div>
      <dl>{#each rows as row}<dt>{row[0]}</dt><dd>{row[1]}</dd>{/each}</dl>
    </div>
  {:else}
    <div class="kf-trend">
      <div class="kf-heading"><b>{fmt(point?.[chart],metric[2],2)}</b><small>{point ? clock(point.time) : '等待采样'}</small></div>
      {#if points.length}
        <div class="kf-ticks">
          {#each history as p}
            <button class:gap={p[chart] == null} aria-label={clock(p.time)+' '+fmt(p[chart],metric[2],2)}
              on:focus={() => hover=p} on:blur={() => hover=null}
              on:mouseenter={() => hover=p} on:mouseleave={() => hover=null}>
              <i style:height={Math.max(2,(p[chart] || 0)*100/max)+'%'}></i>
            </button>
          {/each}
        </div>
        <small>{metric[1]} · 最近 {history.length} 次采样{metric[3] ? ' · '+metric[3] : ''}</small>
      {:else}
        <p class="db-muted">暂无可用样本，请刷新指标或等待下一次采集。</p>
      {/if}
    </div>
  {/if}
</section>

<style>
  .kf-health { gap:6%; }
  .kf-health dl { gap:8px 12px; }
  .kf-health dd { font-size:13px; }
  .kf-health dt:nth-of-type(3)::before { background:var(--kf-blue); }
  .kf-trend small { display:block; }
  .kf-ticks .gap i { background:var(--muted); }
  @container db (max-width:380px) { .kf-health { flex-wrap:wrap; gap:12px; } }
</style>
