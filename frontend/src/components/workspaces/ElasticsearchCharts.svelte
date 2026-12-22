<script>
  import { bucketEnd } from '../../lib/elasticsearchDiscover.js';
  export let chart;
  export let aggregations;
  export let disabled;
  export let onFilter;

  $: trend = aggregations?.[chart.trend?.key];
  $: top = aggregations?.[chart.top?.key];
  $: periods = (trend?.buckets || []).map((b, i, list) => ({
    ...b, end: list[i + 1]?.key ?? bucketEnd(b.key, trend.interval)
  }));
  $: terms = top?.buckets || [];
  $: peak = Math.max(1, ...periods.map(b => Number(b.doc_count)));
  $: maxCount = Math.max(1, ...terms.map(b => Number(b.doc_count)));
  let hover = null;
  function datetime(key) {
    return new Date(key).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false });
  }
  function addTerm(bucket) {
    const { field, type } = chart.top;
    const value = type === 'boolean' ? String(Boolean(Number(bucket.key))) : String(bucket.key);
    onFilter({ field, type, op: 'eq', value });
  }
</script>

<div class="plots" class:paired={chart.trend && chart.top}>
  {#if chart.trend}
    <section>
      <div class="caption"><strong class="db-truncate" title={chart.trend.field}>时间分布 · {chart.trend.field}</strong>
        <span class="db-muted">{hover ? datetime(hover.key) + ' · ' + hover.doc_count + ' 条' : trend?.interval ? '间隔 ' + trend.interval : ''}</span>
      </div>
      {#if periods.length}
        <div class="plot">
          <div class="scale"><span>{peak}</span><span>0</span></div>
          <div class="bars">
            {#each periods as bucket}
              <button class="bar" title={datetime(bucket.key) + ' · ' + bucket.doc_count + ' 条'}
                aria-label={'筛选时间段 ' + datetime(bucket.key) + '，' + bucket.doc_count + ' 条'}
                disabled={disabled || !bucket.end || bucket.doc_count === 0}
                on:mouseenter={() => hover = bucket} on:mouseleave={() => hover = null}
                on:focus={() => hover = bucket} on:blur={() => hover = null}
                on:click={() => onFilter({ field: chart.trend.field, op: 'period', value: bucket.key, end: bucket.end })}>
                <span style:height={100 * Number(bucket.doc_count) / peak + '%'}></span>
              </button>
            {/each}
          </div>
        </div>
        <div class="axis db-muted"><span>{datetime(periods[0].key)}</span>
          {#if periods.length > 1}<span>{datetime(periods.at(-1).key)}</span>{/if}
        </div>
      {:else}<div class="empty db-muted">没有时间数据</div>{/if}
    </section>
  {/if}
  {#if chart.top}
    <section>
      <div class="caption"><strong class="db-truncate" title={chart.top.field}>高频值 · {chart.top.field}</strong>
        <span class="db-muted">{top?.doc_count_error_upper_bound ? '近似计数' : '文档数'}</span>
      </div>
      {#each terms as bucket}
        <button class="term" title={'筛选 ' + (bucket.key_as_string ?? bucket.key)}
          disabled={disabled || bucket.key === ''} on:click={() => addTerm(bucket)}>
          <span class="db-truncate">{bucket.key === '' ? '（空值）' : (bucket.key_as_string ?? bucket.key)}</span>
          <span class="track"><span style:width={100 * Number(bucket.doc_count) / maxCount + '%'}></span></span>
          <span>{bucket.doc_count}</span>
        </button>
      {:else}<div class="empty db-muted">没有聚合值</div>{/each}
    </section>
  {/if}
</div>

<style>
  .plots { display: grid; border-block: 1px solid var(--line); gap: 24px; padding: 12px 0; font-variant-numeric: tabular-nums; }
  .paired { grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr); }
  section { min-width: 0; }
  .caption, .axis { display: flex; align-items: baseline; justify-content: space-between; gap: 6px; white-space: nowrap; }
  .caption { margin-bottom: 8px; }
  .caption strong { font-weight: 600; }
  .caption .db-muted, .axis, .scale { font-size: 11px; color: var(--muted); }
  .plot { display: flex; height: 94px; gap: 8px; }
  .bars { flex: 1; display: flex; gap: 2px; align-items: end; border-bottom: 1px solid var(--line);
    background: repeating-linear-gradient(180deg, var(--line) 0 1px, transparent 1px 33.33%); }
  .scale { display: flex; flex-direction: column; justify-content: space-between; text-align: right; }
  .axis { padding: 4px 0 0 24px; }
  .plots button.bar, .plots button.term { display: flex; min-height: 0; background: transparent; border: 0; border-radius: 2px; padding: 0; align-items: end; }
  .plots button.bar { flex: 1; height: 100%; justify-content: center; }
  .bar span { width: 100%; max-width: 60px; border-radius: 2px 2px 0 0; background: var(--teal); opacity: .85; }
  .plots button.bar:hover { background: var(--accent-subtle); }
  .plots button.term { display: grid; height: 23px; width: 100%; align-items: center; grid-template-columns: 33% minmax(0, 1fr) max-content; gap: 10px; text-align: left; }
  .plots button.term:hover { color: var(--teal); }
  .track { background: var(--bg-tertiary); height: 7px; border-radius: 2px; }
  .track span { height: 100%; display: block; background: var(--ops-blue); border-radius: 2px; }
  .empty { text-align: center; padding-block: 36px; }
  @container db (max-width: 890px) { .paired { grid-template-columns: minmax(0, 1fr); gap: 14px; } }
</style>
