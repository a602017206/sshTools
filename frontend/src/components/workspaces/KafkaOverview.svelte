<script>
  import { number, speed, timeLabel, health, healthLabel, topicRows } from '../../lib/kafkaMonitor.js';
  import MonitorGlyph from './MonitorGlyph.svelte';

  export let snapshot;
  export let onTopic;
  export let onGroup;
  export let history;
  let search = '';
  let attention = false;
  let broker = null;
  let order = 'health';
  let page = 0;
  let chart = 'health';
  let topicPanel;
  let nodes;
  let inspected = null;
  const size = 25;
  $: s = snapshot;
  $: if (broker != null && !s.brokers.some(b => b.id === broker)) broker = null;
  $: rows = topicRows(s.topics, search, attention, broker, order);
  $: pages = Math.max(1, Math.ceil(rows.length / size));
  $: if (page >= pages) page = pages - 1;
  $: maxReplicas = Math.max(1,...s.brokers.map(b => b.replicas));
  $: stats = [
    ['brokers','Broker',s.brokers.length, 'Controller ' + (s.controller < 0 ? '未知' : '#' + s.controller)],
    ['metadata','业务 Topic',s.topics.length, '不含内部主题'],
    ['partitions','分区',s.partitions, '无 Leader ' + number(s.offline)],
    ['sync','副本未同步',s.reduced, '需关注 Topic ' + number(s.affected)],
    ['groups','消费组',s.groupError ? null : s.groups.length, s.groupError ? '查看权限提示' : '查看消费积压']
  ];
  $: unhealthy = s.topics.reduce((n,t) => n + t.partitions.filter(p => health(p) !== 'ok').length,0);
  $: good = s.partitions - unhealthy;
  $: pct = s.partitions ? good * 100 / s.partitions : 0;
  $: chartMax = Math.max(1,...history.map(x => x.value));
  $: viewed = history[inspected] || history.at(-1);
  function filter(id, problems) {
    page = 0;
    search = '';
    broker = id;
    attention = problems;
    topicPanel?.scrollIntoView({block:'nearest'});
  }
  function partitionTitle(t,p) {
    return t.name + ' · 分区 ' + p.id + ' · ' + (p.error || healthLabel[health(p)]) +
      ' · Leader ' + (p.leader >= 0 ? '#' + p.leader : '—') + ' · ISR ' + (p.isr?.length ?? 0) + '/' + (p.replicas?.length ?? 0) +
      ' · 末尾 ' + number(p.end);
  }
</script>

<div class="kf-overview">
  <div class="kf-stats kf-surface">
    {#each stats as item, i}
      <button class="kf-stat" class:alarmed={i === 3 && s.affected || i === 2 && s.offline}
        on:click={() => i === 4 ? onGroup() : i === 0 ? nodes.scrollIntoView({block:'nearest'}) : filter(null,i === 3)}
        title={i === 0 ? '查看 Broker 分布' : i === 4 ? '查看消费组' : i === 3 ? '仅看异常 Topic' : '查看全部 Topic'}>
        <span class="kf-tile"><MonitorGlyph name={item[0]} size={18}/></span>
        <span>{item[1]}</span><strong>{number(item[2])}</strong>
        <small>{item[3]}{#if i === 4}<MonitorGlyph name="arrow" size={12}/>{/if}</small>
      </button>
    {/each}
  </div>

  <div class="kf-charts">
    <section class="kf-surface kf-nodes" bind:this={nodes}>
      <div class="kf-heading">
        <h3>Broker 分布</h3>
        <div class="kf-key db-end"><i></i>Leader<i></i>副本</div>
      </div>
      <div class="kf-node-list">
        {#each s.brokers as b (b.id)}
          <button class="kf-node" class:picked={broker === b.id} aria-pressed={broker === b.id}
            title={b.address + ' · 已同步副本 ' + b.synced + '/' + b.replicas + ' · 筛选该节点承载的 Topic'}
            on:click={() => filter(broker === b.id ? null : b.id,false)}>
            <strong>#{b.id}{#if s.controller === b.id}<span title="Controller"><MonitorGlyph name="crown" size={14}/></span>{/if}</strong>
            <span class="db-truncate">{b.address}{#if b.rack}<small> · {b.rack}</small>{/if}</span>
            <span class="kf-bars">
              <span><i style:width={100*b.leaders/maxReplicas+'%'}></i></span><b>{number(b.leaders)}</b>
              <span><i style:width={100*b.replicas/maxReplicas+'%'}></i></span><b>{number(b.replicas)}</b>
            </span>
          </button>
        {:else}<p class="db-empty">未返回 Broker 信息</p>{/each}
      </div>
    </section>
    <section class="kf-surface">
      <div class="kf-heading">
        <div class="db-segments">
          <button class:active={chart==='health'} on:click={() => chart='health'}>分区健康</button>
          <button class:active={chart==='trend'} on:click={() => chart='trend'}>写入趋势</button>
        </div>
        {#if chart === 'health'}
          <button class="db-link db-end" title="查看位点增长趋势" on:click={() => chart='trend'}><MonitorGlyph name="chart" size={14}/>{speed(s.rate)} /s</button>
        {/if}
      </div>
      {#if chart === 'health'}
        <div class="kf-health">
          <div class="kf-donut" class:empty={!s.partitions} style:--good={pct+'%'} style:--warn={s.partitions ? (100 - s.offline * 100/s.partitions)+'%' : '0%'}>
            <div><strong>{s.partitions ? (pct === 100 ? 100 : Math.floor(pct*10)/10)+'%' : '—'}</strong><small>同步正常</small></div>
          </div>
          <dl>
            <dt>同步正常</dt><dd>{number(good)}</dd>
            <dt>需关注</dt><dd>{number(unhealthy - s.offline)}</dd>
            <dt>无 Leader</dt><dd>{number(s.offline)}</dd>
          </dl>
        </div>
      {:else}
        <div class="kf-trend">
          <div class="kf-heading"><b>{speed(viewed?.value)} Offset/s</b><small>{viewed ? timeLabel(viewed.time) : '等待采样'}</small></div>
          {#if history.length}
            <div class="kf-ticks">
              {#each history as point,i}
                <button aria-label={timeLabel(point.time)+' '+speed(point.value)+' Offset/s'}
                  on:focus={() => inspected=i} on:blur={() => inspected=null}
                  on:mouseenter={() => inspected=i} on:mouseleave={() => inspected=null}>
                  <i style:height={Math.max(2,point.value*100/chartMax)+'%'}></i>
                </button>
              {/each}
            </div>
            <small>末尾位点增速 · 最近 {history.length} 次采样，非精确消息数</small>
          {:else}
            <p class="db-muted">需要两次可比较的位点采样。点击「刷新指标」或启用自动刷新。</p>
          {/if}
        </div>
      {/if}
    </section>
  </div>

  <section class="kf-surface kf-topics" bind:this={topicPanel}>
    <div class="kf-heading">
      <h3>Topic 分布 <small>{rows.length} / {s.topics.length}</small></h3>
      {#if broker != null}<button class="db-link" on:click={() => broker=null}>Broker #{broker} ×</button>{/if}
      <label class="kf-search db-end"><MonitorGlyph name="search" size={15}/><input type="search" bind:value={search} on:input={() => page=0} placeholder="搜索 Topic" aria-label="监控搜索 Topic"/></label>
      <select aria-label="Topic 排序" bind:value={order} on:change={() => page=0}>
        <option value="health">异常优先</option><option value="rate">增速优先</option><option value="partitions">分区数优先</option><option value="name">按名称</option>
      </select>
      <button class="kf-filter" class:picked={attention} aria-pressed={attention} on:click={() => {attention=!attention;page=0;}}>仅看异常</button>
    </div>
    <div class="kf-scroll">
      <table class="kf-table">
        <thead><tr><th>Topic</th><th>分区分布</th><th>副本因子</th><th>ISR / 副本</th><th>末尾位点合计</th><th title="每秒末尾位点增量">增速 /s</th><th></th></tr></thead>
        <tbody>{#each rows.slice(page*size,(page+1)*size) as t (t.name)}
          <tr>
            <td>
              <button class="db-link kf-topic-name" title={t.name} on:click={() => onTopic(t.name)}><MonitorGlyph name="topic" size={14}/><span class="db-truncate">{t.name}</span></button>
              {#if t.attention}<small class="kf-problem">{t.error || (t.offline ? t.offline+' 个无 Leader' : t.reduced ? t.reduced+' 个未同步' : '状态未知')}</small>{/if}
            </td>
            <td><div class="kf-stripe">
              <b>{t.partitions.length}</b>
              {#each t.partitions.slice(0,24) as p}
                <button class={'kf-cell '+health(p)} aria-label={partitionTitle(t,p)} title={partitionTitle(t,p)}
                  disabled={health(p)==='offline' || !!p.error} on:click={() => onTopic(t.name,p.id)}></button>
              {/each}
              {#if t.partitions.length>24}<button class="db-link" on:click={() => onTopic(t.name)}>+{t.partitions.length-24}</button>{/if}
            </div></td>
            <td>{t.factor}</td><td class:kf-problem={t.inSync!==t.copies}>{t.inSync} / {t.copies}</td>
            <td>{number(t.end)}</td><td>{speed(t.rate)}</td>
            <td><button class="db-link" on:click={() => onTopic(t.name)}>详情<MonitorGlyph name="arrow" size={13}/></button></td>
          </tr>
        {/each}</tbody>
      </table>
    </div>
    {#if !rows.length}<div class="db-empty">{s.topics.length ? '没有符合筛选条件的 Topic' : '暂无可见的业务 Topic，请检查集群和访问权限。'}</div>{/if}
    <footer>
      <span>点击分区色块查看消息 · 仅统计可见业务 Topic</span>
      {#if pages>1}
        <button class="db-end" disabled={!page} on:click={() => page--}>上一页</button>{page+1} / {pages}
        <button disabled={page+1===pages} on:click={() => page++}>下一页</button>
      {/if}
    </footer>
  </section>
</div>
