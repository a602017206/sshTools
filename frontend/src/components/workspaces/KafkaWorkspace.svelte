<script>
  import { onMount } from 'svelte';
  import { nativeDatabaseWorkspace } from '../../lib/nativeDatabaseWorkspace.js';
  import { nativeCopilotObjectKind } from '../../lib/copilotContext.js';
  import { copilotStore } from '../../stores/copilot.js';
  import RedisJsonEditor from './RedisJsonEditor.svelte';
  import { nextKafkaOffset, createLocalQueue, messagePayload, messageQuery, messageRoutes, messageKind, filterMessages, formatMessage } from '../../lib/messageDebug.js';
  import StatusFilters from '../ui/StatusFilters.svelte';
  import CopyValue from '../ui/CopyValue.svelte';
  import ConfirmDialog from '../ui/ConfirmDialog.svelte';
  import DatabaseTypeIcon from '../icons/DatabaseTypeIcon.svelte';
  import ServiceMetrics from './ServiceMetrics.svelte';
  import ResourceBrowser from './ResourceBrowser.svelte';
  import JsonEditor from './JsonEditor.svelte';
  import KafkaMonitor from './KafkaMonitor.svelte';
  import MonitorGlyph from './MonitorGlyph.svelte';
  import { number, health, healthLabel, timeLabel } from '../../lib/kafkaMonitor.js';
  import './workspace.css';
  import './monitor.css';
  import './kafka.css';

  export let sessionId = null;
  export let dbConfig = null;

  const localQueue = createLocalQueue();
  let resources = [];
  let selected = '';
  let manualQueue = '';
  let metadata = {};
  let summary = '';
  let loading = false;
  let busy = false;
  let loadError = '';
  let error = '';
  let notice = '';
  let revision = 0;
  let local = true;
  const kafka = dbConfig?.metadata?.db_type?.toLowerCase() === 'kafka';
  const kafkaTabs = [['cluster','集群监控'],['groups','消费组'],['metadata','Topic 详情'],['consume','消费消息'],['send','发送消息']];
  let tab = kafka ? 'cluster' : 'consume';
  let monitor;
  let snapshot;
  let topicFilter = '';
  let monitorBusy = false;
  $: monitoring = kafka && (tab === 'cluster' || tab === 'groups');
  let routeIndex = 0;
  let start = 'latest';
  let offset = '0';
  let limit = 10;
  let records = [];
  let search = '';
  let count = 0;
  let key = '';
  let tag = '';
  let headers = '';
  let value = '';
  let format = '文本';
  let pending = null;
  let kind = '';
  let reuse = null;
  let batches = [];
  let batchIndex = 0;
  let treeRow = null;
  $: nextOffset = nextKafkaOffset(records);

  function showBatch(index) {
    batchIndex = index;
    records = batches[index];
    if (!local && !rabbit && records[0]?.offset) {
      start = 'offset';
      offset = records[0].offset;
    }
    treeRow = null;
    rawRows = new Set();
    notice = '已恢复本次会话读取的批次，未再次消费消息';
    error = '';
  }

  function nextBatch() {
    if (!nextOffset || busy) return;
    start = 'offset';
    offset = nextOffset;
    prepare('consume');
  }

  function inspectPartition(index) {
    local = false;
    routeIndex = index;
    resetResult();
    openTab('consume');
  }

  let rawRows = new Set();
  function toggleFormat(row) {
    if (rawRows.has(row)) rawRows.delete(row);
    else rawRows.add(row);
    rawRows = rawRows;
  }
  $: bytes = new TextEncoder().encode(value).length;
  $: categories = [
    { id: '', label: '全部', count: records.length },
    { id: 'json', label: 'JSON', count: records.filter(r => r.kind === 'json').length, tone: 'signal' },
    { id: 'text', label: '文本', count: records.filter(r => r.kind === 'text').length },
    { id: 'preview', label: '二进制 / 截断', count: records.filter(r => r.kind === 'preview').length, tone: 'warn' }
  ];

  $: databaseType = (dbConfig?.metadata?.db_type || 'kafka').toLowerCase();
  $: workspace = nativeDatabaseWorkspace(databaseType);
  $: rabbit = databaseType === 'rabbitmq';
  $: rocket = databaseType === 'rocketmq';
  $: routes = messageRoutes(databaseType, metadata);
  $: route = routes[routeIndex]?.route || {};
  $: partitionInfo = kafka && metadata.partitions?.[routeIndex];
  $: target = JSON.stringify([selected, route]);
  $: count = localQueue.count(target);
  $: canOperate = local || (selected && (rabbit || routes.length > 0));
  $: matches = filterMessages(records, search, kind);
  $: if (sessionId) {
    copilotStore.setWorkspaceFocus(sessionId, {
      objectKind: selected ? nativeCopilotObjectKind(databaseType) : '', objectName: selected, objectParent: ''
    });
  }

  onMount(() => { if (!kafka) loadResources(); });

  function receiveSnapshot(next) {
    if (busy || pending || loading) return;
    snapshot = next;
    resources = next.topics.map(t => ({
      name:t.name, hint:t.partitions.length+' 个分区 · '+(t.attention ? '需关注' : '副本 × '+t.factor)
    }));
    const topic = next.byName.get(selected) || next.topics[0];
    if (!topic) {
      if (selected) resetResult();
      selected = '';
      metadata = {};
      local = true;
      summary = loadError = '';
      return;
    }
    const index = topic.partitions.findIndex(p => p.id === route.partition);
    if (topic.name !== selected || topic.uid !== metadata.uid || index < 0) {
      resetResult();
      local = true;
      routeIndex = 0;
    } else routeIndex = index;
    applyTopic(topic);
  }

  function applyTopic(topic) {
    selected = topic.name;
    metadata = topic;
    summary = topic.partitions.length+' 个分区';
    loadError = topic.error || '';
  }

  function goToTopic(name, partition, at) {
    if (busy || pending) return;
    const topic = snapshot?.byName.get(name);
    if (!topic) return;
    const index = topic.partitions.findIndex(p => p.id === partition);
    const jump = partition !== undefined;
    if (jump && index < 0) return;
    if (selected !== name || jump) {
      resetResult();
      local = !jump;
      routeIndex = Math.max(0,index);
    }
    applyTopic(topic);
    topicFilter = '';
    openTab(jump ? 'consume' : 'metadata');
    if (at != null) { start = 'offset'; offset = at; }
  }

  function kafkaTab(next) {
    if (busy || loading || (monitorBusy && !snapshot)) return;
    openTab(next);
    if (!snapshot && next !== 'cluster' && next !== 'groups' && !resources.length) loadResources();
  }
  async function refreshTopic() {
    if (!snapshot) return loadResources();
    loadError = await monitor.refresh() || metadata.error || '';
  }

  function useManualQueue() {
    if (busy || !manualQueue.trim()) return;
    selected = manualQueue;
    local = true;
    metadata = {};
    summary = '手动指定队列';
    resetResult();
  }

  function resetResult() {
    treeRow = null;
    batches = [];
    batchIndex = 0;
    start = 'latest';
    offset = '0';
    records = [];
    rawRows = new Set();
    reuse = null;
    error = notice = search = kind = '';
    pending = null;
  }

  // 只在连接存活期间保留草稿。真实发送与模拟使用不同的槽位，切换时不复制内容。
  const drafts = new Map();
  let draftSlot = '';
  $: restoreDraft(JSON.stringify([target, local]));

  function restoreDraft(slot) {
    if (slot === draftSlot) return;
    if (draftSlot && (key || tag || value || headers)) {
      drafts.set(draftSlot, { key, tag, value, headers, format });
    } else {
      drafts.delete(draftSlot);
    }
    draftSlot = slot;
    const draft = drafts.get(slot);
    key = draft?.key ?? '';
    tag = draft?.tag ?? '';
    value = draft?.value ?? '';
    headers = draft?.headers ?? '';
    format = draft?.format ?? '文本';
  }

  function switchMode(next) {
    if (busy || next === local) return;
    local = next;
    resetResult();
  }

  async function loadResources() {
    if (busy) return;
    loading = true;
    loadError = '';
    try {
      resources = await window.wailsBindings.ListNativeDatabaseResources(sessionId) || [];
      const name = resources.find(item => item.name === selected)?.name || resources[0]?.name || '';
      await selectResource(name);
    } catch (e) {
      loadError = '读取列表失败 · ' + (e?.message || e);
    } finally {
      loading = false;
    }
  }

  async function selectResource(name) {
    if (busy) return;
    if (kafka && snapshot?.byName.has(name)) {
      const current = tab;
      goToTopic(name);
      openTab(current);
      return;
    }
    const request = ++revision;
    if (name !== selected) {
      selected = name;
      local = true;
      routeIndex = 0;
      metadata = {};
    }
    loadError = summary = '';
    resetResult();
    if (!name) return;
    loading = true;
    try {
      const details = await window.wailsBindings.DescribeNativeDatabaseResource(sessionId, '', name);
      if (request !== revision) return;
      const updated = JSON.parse(details.content);
      const index = messageRoutes(databaseType, updated).findIndex(item =>
        JSON.stringify(item.route) === JSON.stringify(route));
      if (index < 0 && !rabbit) local = true;
      routeIndex = Math.max(0, index);
      metadata = updated;
      summary = details.summary;
      if (metadata.error) loadError = metadata.error;
    } catch (e) {
      if (request === revision) {
        loadError = '读取详情失败 · ' + (e?.message || e);
        if (!rabbit) local = true;
        metadata = {};
      }
    } finally {
      if (request === revision) loading = false;
    }
  }

  function prepare(action) {
    if (busy || loading || !canOperate) return;
    error = notice = '';
    try {
      const payload = action === 'send'
        ? messagePayload(databaseType, route, { key, tag, headers, value, format })
        : messageQuery(databaseType, route, start, offset, limit);
      const request = { action, payload, name: selected, target, local };
      if (!local && (action === 'send' || rabbit)) pending = request;
      else execute(request);
    } catch (e) { error = e.message; }
  }

  async function execute(request) {
    pending = null;
    if (busy || !request || request.target !== target || request.local !== local) return;
    const { action, payload, name } = request;
    busy = true;
    try {
      if (action === 'send') {
        if (local) {
          localQueue.send(target, databaseType, payload);
          notice = '模拟消息已入队，可在「消费消息」中读取';
        } else {
          const result = await window.wailsBindings.MutateNativeDatabaseResource(sessionId, 'messages', name, 'send_message', JSON.stringify(payload));
          notice = result.summary;
        }
      } else {
        let received;
        if (local) received = action === 'peek' ? localQueue.peek(target, payload.limit) : localQueue.consume(target, payload.limit);
        else {
          const result = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, 'messages', name, JSON.stringify(payload));
          received = JSON.parse(result.content).messages || [];
        }
        if (!received.length && records.length) {
          notice = '本次没有新消息，仍显示上一批结果';
          return;
        }
        records = received.map(row => ({ ...row, kind: messageKind(row) }));
        treeRow = null;
        rawRows = new Set();
        search = kind = '';
        if (records.length) {
          // 保留当前批，旧批最多九个，限制长期占用的消息体空间。
          const retained = [records];
          let remaining = 4 * 1024 * 1024;
          for (const batch of batches.slice(batchIndex,batchIndex + 9)) {
            remaining -= batch.reduce((sum,row) => sum + (row.value?.length || 0) * 2,0);
            if (remaining < 0) break;
            retained.push(batch);
          }
          batches = retained;
          batchIndex = 0;
        }
        if (action === 'peek') notice = '预览 ' + records.length + ' 条，模拟队列未改变';
        else if (records.length) notice = '已读取 ' + records.length + ' 条' + (rabbit && !local ? '，已请求重新入队' : '');
        else notice = '本次没有读到消息';
      }
      count = localQueue.count(target);
    } catch (e) {
      error = (action === 'send' ? '发送未确认，请核对后再试' : '读取失败') + ' · ' + (e?.message || e);
    } finally {
      busy = false;
    }
  }

  function openTab(next) {
    tab = next;
    error = notice = '';
  }

  function useBody(row, confirmed = false) {
    if (!row || row.binary || row.truncated || busy) return;
    if (!confirmed && (value || key || tag || headers)) {
      reuse = row;
      return;
    }
    reuse = null;
    key = tag = headers = '';
    value = row.value;
    format = row.kind === 'json' ? 'JSON' : '文本';
    openTab('send');
    notice = '已填入原始消息体，未发送。请核对目标和消息头。';
  }

  function formatBody() {
    try { value = formatMessage(value); error = ''; }
    catch { error = '消息体不是有效的 JSON，请检查语法。'; }
  }

  function example() {
    value = JSON.stringify({ event: 'order.created', orderId: 'A-1024', amount: 128 }, null, 2);
    format = 'JSON';
  }
</script>

<section class="db-workspace" class:kafka-desk={kafka} class:monitor-desk={kafka} aria-label={workspace.title}>
  <header class="db-top native-database-panel__context">
    <div class="db-identity db-grow">
      <DatabaseTypeIcon {databaseType} size={21} />
      <strong class="db-truncate" title={dbConfig?.name}>{dbConfig?.name || workspace.title}</strong>
      <span class="db-muted db-compact-hide">{kafka ? 'Kafka' : workspace.title}</span>
    </div>
    {#if kafka}
      <nav class="kf-nav" aria-label="Kafka 工作区">
        {#each kafkaTabs as entry}
          <button disabled={busy || loading || (monitorBusy && !snapshot)} class:current={tab===entry[0]} aria-pressed={tab===entry[0]} on:click={() => kafkaTab(entry[0])}>
            <MonitorGlyph name={entry[0]}/>{entry[1]}
          </button>
        {/each}
      </nav>
    {:else if tab === 'queues' && rabbit}
      <span class="live">管理接口 · 只读</span>
    {:else}
    <div class="db-segments" aria-label="消息调试模式">
      <button class:active={local} aria-pressed={local} disabled={busy} on:click={() => switchMode(true)}>本地模拟</button>
      <button class:active={!local} aria-pressed={!local} disabled={busy || !selected || loading} on:click={() => switchMode(false)}>真实集群</button>
    </div>
    {/if}
    {#if !kafka}<button disabled={loading || busy} on:click={loadResources} title="刷新资源列表">{loading ? '加载中…' : '刷新'}</button>{/if}
  </header>
  {#if kafka}
    <KafkaMonitor bind:this={monitor} bind:busy={monitorBusy} {sessionId} page={tab} onTopic={goToTopic} onGroup={() => openTab('groups')} onSnapshot={receiveSnapshot}/>
  {/if}
  {#if !monitoring}
  {#if loadError}<div role="alert" class="db-note">{loadError}</div>{/if}
  <div class="db-split">
    <ResourceBrowser layoutKey={rabbit ? 'rabbitQueues' : rocket ? 'rocketQueues' : 'kafkaTopics'}
      items={resources} {selected} {loading} label={workspace.resourceLabel} disabled={busy || loading} onSelect={selectResource}>
      {#if kafka}<button class="db-link" aria-label="刷新资源列表" title="刷新资源列表" disabled={busy || loading || monitorBusy} on:click={refreshTopic}><MonitorGlyph name="sync" size={14}/></button>{/if}
    </ResourceBrowser>
    <main class="db-main">
      {#if tab !== 'queues'}
      {#if rabbit && !resources.length && !loading}
        <div class="db-row route">
          <input class="db-grow" placeholder="Management API 不可用时，可手动输入队列名" aria-label="手动队列名" bind:value={manualQueue} />
          <button disabled={busy || !manualQueue.trim()} on:click={useManualQueue}>选择队列</button>
        </div>
      {/if}
      <div class="db-row route">
        <strong class="db-truncate db-grow" title={selected}>{selected || '本地调试队列'}</strong>
        {#if !rabbit && routes.length && (!kafka || tab !== 'metadata')}
          <select aria-label={rocket ? 'Broker / 队列' : '分区'} bind:value={routeIndex} disabled={busy} on:change={resetResult}>
            {#each routes as item, i}<option value={i}>{item.label}</option>{/each}
          </select>
        {/if}
        {#if kafka && tab === 'metadata'}
          <span class="db-muted">{metadata.partitions?.length ?? 0} 个分区</span>
        {:else}
          {#if kafka}
            <div class="db-segments" aria-label="消息调试模式">
              <button class:active={local} aria-pressed={local} disabled={busy} on:click={() => switchMode(true)}>本地模拟</button>
              <button class:active={!local} aria-pressed={!local} disabled={busy || !selected || loading} on:click={() => switchMode(false)}>真实集群</button>
            </div>
          {/if}
          {#if local}<span class="db-muted">待消费 {count} 条</span>{:else if !kafka}<span class="live">真实集群</span>{/if}
        {/if}
      </div>
      {/if}
      {#if !kafka}
      <nav class="db-tabs" aria-label="消息操作">
        {#if rabbit}<button disabled={busy} class:active={tab === 'queues'} on:click={() => openTab('queues')}>队列监控</button>{/if}
        <button class:active={tab === 'consume'} on:click={() => openTab('consume')}>消费消息</button>
        <button class:active={tab === 'send'} on:click={() => openTab('send')}>发送消息</button>
        <button class:active={tab === 'metadata'} on:click={() => openTab('metadata')}>{rabbit ? '队列详情' : 'Topic 详情'}</button>
      </nav>
      {/if}
      {#if error}<div class="db-note" role="alert">{error}</div>{/if}
      {#if notice}<div class="db-note" role="status">{notice}</div>{/if}
      <div class="db-stack" class:kf-work={kafka} class:kf-editor={kafka && tab === 'send'}>
        {#if tab === 'queues' && rabbit}
          <ServiceMetrics kind="queues" {sessionId} onSelect={name => {
            if (busy || loading) return;
            selectResource(name);
            openTab('metadata');
          }}/>
        {:else if tab === 'metadata'}
          <section class="native-database-panel__inspector db-stack" class:kf-detail={kafka}>
            <div class="db-row">
              <strong class="db-grow">{summary || '暂无资源信息'}</strong>
              {#if kafka}<select aria-label="分区状态" bind:value={topicFilter}><option value="">全部分区</option><option value="attention">仅看异常</option></select>{/if}
              {#if selected}<CopyValue label={rabbit ? '复制队列名' : '复制 Topic'} text={selected} />{/if}
            </div>
            {#if kafka && metadata.partitions}
              <div class="kf-scroll kf-surface">
                <table class="kf-table">
                  <thead><tr><th>分区</th><th>Leader</th><th>副本</th><th>ISR</th><th>同步状态</th><th>最早位点</th><th>末尾位点</th><th></th></tr></thead>
                  <tbody>{#each metadata.partitions as p,i}
                    {#if !topicFilter || health(p)!=='ok'}
                      <tr>
                        <td>P{p.id}</td><td>{p.leader >= 0 ? '#'+p.leader : '—'}</td>
                        <td>{p.replicas?.join(', ') || '—'}</td><td>{p.isr?.join(', ') || '—'}</td>
                        <td class:kf-problem={health(p)!=='ok'} title={p.error || ''}>{healthLabel[health(p)]}</td>
                        <td>{number(p.start)}</td><td>{number(p.end)}</td>
                        <td><button class="db-link" disabled={busy || p.leader < 0 || !!p.error} on:click={() => snapshot ? goToTopic(selected,p.id) : inspectPartition(i)}>查看分区</button></td>
                      </tr>
                    {/if}
                  {/each}</tbody>
                </table>
                {#if !metadata.partitions.length || (topicFilter && metadata.partitions.every(p => health(p)==='ok'))}
                  <p class="db-empty">没有匹配的分区</p>
                {/if}
                <footer>末尾位点是下一条记录的位置。查看分区后可手动拉取，不会提交业务位点。</footer>
              </div>
            {:else if metadata.queues}
              <table class="db-table">
                <thead><tr><th>Broker</th><th>队列 ID</th></tr></thead>
                <tbody>{#each metadata.queues as q}<tr><td>{q.brokerName}</td><td>{q.queueId}</td></tr>{/each}</tbody>
              </table>
            {:else if rabbit && metadata.vhost != null}
              <div class="db-row">
                <strong>虚拟主机 {metadata.vhost}</strong>
                <span>待投递 {metadata.ready ?? '—'}</span>
                <span>待确认 {metadata.unacked ?? '—'}</span>
                <span>{metadata.queueType || ''} {metadata.state || ''}</span>
                {#if metadata.node}<span>节点 {metadata.node}</span>{/if}
                <span>{metadata.durable ? '持久化' : '非持久化'}</span>
                <span>{metadata.autoDelete ? '自动删除' : '保留队列'}</span>
              </div>
              {#if metadata.messages > 0 && metadata.consumers === 0}
                <div class="db-note caution">队列有 {metadata.messages} 条消息，当前没有消费者。</div>
              {/if}
              <details><summary>原始信息</summary><pre>{JSON.stringify(metadata, null, 2)}</pre></details>
            {:else if selected}<pre>{JSON.stringify(metadata, null, 2)}</pre>{/if}
          </section>
        {:else if tab === 'send'}
          {#if kafka}
            <div class="kf-heading"><h3>{local ? '编写模拟消息' : '向集群写入消息'}</h3>
              <span class="kf-state" class:warn={!local}>{local ? '仅本地' : '真实发送'}</span>
            </div>
          {/if}
          <div class="db-row">
            <label class="db-grow">{rabbit ? 'Message ID' : 'Key'}<input class="db-grow" bind:value={key} placeholder="可选" /></label>
            {#if rocket}<label>Tag<input bind:value={tag} placeholder="可选" /></label>{/if}
            <select aria-label="消息格式" bind:value={format}><option>文本</option><option>JSON</option></select>
          </div>
          <div class="db-row">
            <strong>消息体</strong>
            <span class="db-muted" class:oversize={bytes > 262144}>{bytes.toLocaleString()} / 262,144 字节</span>
            {#if format === 'JSON'}<button disabled={!value} on:click={formatBody}>格式化 JSON</button>{/if}
            <button class="db-link db-end" disabled={!!value} on:click={example}>填入示例</button>
          </div>
          {#if format === 'JSON'}
            <JsonEditor layoutKey={rabbit ? 'rabbitBody' : rocket ? 'rocketBody' : 'kafkaBody'} bind:value label="消息体" height="220px" />
          {:else}
            <textarea rows="9" aria-label="消息体" bind:value spellcheck="false" placeholder="输入要发送的消息…"></textarea>
          {/if}
          {#if !rocket}
            <details>
              <summary>Headers · 可选</summary>
              <textarea rows="3" aria-label="Headers" bind:value={headers} placeholder={'{"source":"sshTools"}'}></textarea>
            </details>
          {/if}
          <div class="db-row">
            <span class="db-muted db-grow">{local ? '模拟草稿单独保留，关闭连接后清空。' : '消息将写入所选目标，可能触发下游处理。'}</span>
            <button class="db-primary" on:click={() => prepare('send')} disabled={busy || loading || !canOperate || !value || bytes > 262144}>{busy ? '处理中…' : local ? '模拟发送' : '发送到集群'}</button>
          </div>
        {:else}
          {#if partitionInfo && !local}
            <div class="kf-read-info">
              <span class="kf-state" class:warn={health(partitionInfo) !== 'ok'}>{healthLabel[health(partitionInfo)]}</span>
              <span>Leader <strong>{partitionInfo.leader >= 0 ? '#' + partitionInfo.leader : '—'}</strong></span>
              <span>ISR <strong>{partitionInfo.isr?.length ?? '—'} / {partitionInfo.replicas?.length ?? '—'}</strong></span>
              <span>最早位点 <strong>{number(partitionInfo.start)}</strong></span>
              <span>末尾位点 <strong>{number(partitionInfo.end)}</strong></span>
              {#if snapshot}<small class="db-end">快照 {timeLabel(snapshot.sampledAt)}</small>{/if}
            </div>
          {/if}
          <div class="db-row">
            {#if !local && !rabbit}
              <label>起点
                <select bind:value={start}><option value="latest">最近消息</option><option value="earliest">最早保留</option><option value="offset">指定位点</option></select>
              </label>
              {#if start === 'offset'}<input class="offset" aria-label="Offset" inputmode="numeric" bind:value={offset} />{/if}
            {/if}
            <label>条数<input class="limit" type="number" min="1" max="50" bind:value={limit} /></label>
            <button class="db-primary" on:click={() => prepare('consume')} disabled={busy || loading || !canOperate}>{busy ? '处理中…' : local ? '模拟消费' : rabbit ? '取样并放回' : '拉取消息'}</button>
            {#if local}
              <button disabled={busy || loading || !count} on:click={() => prepare('peek')}>预览队首</button>
            {/if}
          </div>
          <span class="db-muted">
            {local ? '按发送顺序取出本地消息，不访问集群消息。' : rabbit ? '取样后重新入队，可能改变消息顺序或触发重投。' : rocket ? '使用独立调试组，不提交业务组位点。' : '直接读取指定分区，不加入消费组或提交位点。'}
          </span>
          {#if records.length}
            <div class="db-row batch-navigation">
              <strong>{local ? '模拟记录' : rabbit ? '取样记录' : '分区 ' + route.partition}</strong>
              {#if !rabbit}<code>{records[0].offset} – {records.at(-1).offset}</code>{/if}
              <span class="db-muted">会话批次 {batches.length - batchIndex} / {batches.length}</span>
              <button class="db-end" disabled={busy || batchIndex + 1 >= batches.length} on:click={() => showBatch(batchIndex + 1)}>上一批</button>
              {#if batchIndex > 0}
                <button disabled={busy} on:click={() => showBatch(batchIndex - 1)}>下一批</button>
              {:else if !local && !rabbit && !rocket}
                <button disabled={busy || !nextOffset} on:click={nextBatch} title={'从 Offset ' + nextOffset + ' 读取'}>拉取下一批</button>
              {/if}
            </div>
            <div class="db-row batch">
              <StatusFilters label="消息类型" items={categories} bind:value={kind} />
              <input class="db-grow" aria-label="过滤消息" placeholder="搜索正文、Headers、Key 或位点" type="search" bind:value={search} />
              <span class="db-muted">匹配 {matches.length} 条</span>
              <CopyValue label="复制可见记录" text={() => matches.map(row => JSON.stringify(row)).join('\n')} disabled={!matches.length} />
            </div>
          {/if}
          {#if matches.length}
            <div class="records">
              <div class="record db-muted"><span>时间</span><span>{rabbit ? '消息 ID' : 'Offset'}</span>{#if kafka}<span class="kf-key-col">Key</span>{/if}<span>类型</span><span>消息体</span></div>
              {#each matches as row (row)}
                <details>
                  <summary class="record">
                    <span>{row.time ? new Date(row.time).toLocaleTimeString('zh-CN', {hour12:false}) : '—'}</span>
                    <code class="db-truncate" title={row.offset ?? row.id ?? ''}>{row.offset ?? row.id ?? '—'}</code>
                    {#if kafka}<code class="db-truncate kf-key-col" title={row.key || ''}>{row.key || '—'}</code>{/if}
                    <small class:signal={row.kind === 'json'}>{row.truncated ? '已截断' : row.binary ? 'Base64' : row.kind === 'json' ? 'JSON' : '文本'}</small>
                    <code class="db-truncate">{row.value}</code>
                  </summary>
                  <div class="db-row db-muted">
                    {#if row.time}<span>{new Date(row.time).toLocaleString('zh-CN',{hour12:false})}</span>{/if}
                    <span>{row.bytes} B</span>
                    {#if row.key}<span>Key · {row.key}</span>{/if}
                    {#if row.tag}<span>Tag · {row.tag}</span>{/if}
                    {#if row.id}<span>ID · {row.id}</span>{/if}
                    {#if row.redelivered}<span>重新投递</span>{/if}
                    {#if row.binary}<span>Base64</span>{/if}
                    {#if row.truncated}<span>内容已截断</span>{/if}
                  </div>
                  {#if row.headers && Object.keys(row.headers).length}<pre>Headers · {JSON.stringify(row.headers, null, 2)}</pre>{/if}
                  <div class="db-row record-actions">
                    {#if row.kind === 'json'}
                      <button on:click={() => treeRow = treeRow === row ? null : row}>{treeRow === row ? '返回文本' : 'JSON 树'}</button>
                      {#if treeRow !== row}<button on:click={() => toggleFormat(row)}>{rawRows.has(row) ? '格式化 JSON' : '显示原文'}</button>{/if}
                    {/if}
                    <CopyValue label={row.truncated ? '复制预览' : row.binary ? '复制 Base64' : '复制原文'} text={row.value} />
                    <button disabled={busy || row.binary || row.truncated || !row.value} on:click={() => useBody(row)}>填入发送草稿</button>
                  </div>
                  {#if treeRow === row}
                    <RedisJsonEditor readOnly value={row.value} />
                  {:else}
                    <pre>{!rawRows.has(row) && row.kind === 'json' ? formatMessage(row.value) : row.value}</pre>
                  {/if}
                </details>
              {/each}
            </div>
          {:else if !busy}
            <div class="db-empty">
              {#if kafka}<MonitorGlyph name="consume" size={30}/>{/if}
              {#if search || kind}没有匹配消息
              {:else if local && !count}
                <p>模拟队列为空</p>
                <p>先发送一条模拟消息，再预览队首或消费。切换到真实集群后可读取实际消息。</p>
                <button class="db-link" on:click={() => openTab('send')}>发送第一条消息 →</button>
              {:else}{local ? '点击「模拟消费」取出待消费消息' : '选择读取条件后拉取消息'}{/if}
            </div>
          {/if}
        {/if}
      </div>
    </main>
  </div>
  {/if}
</section>

{#if reuse}
  <ConfirmDialog isOpen title="替换发送草稿" message="当前草稿将被替换，仅保留选中的消息体，清空原有消息标识和消息头。"
    confirmText="替换草稿" type="warning" onConfirm={() => useBody(reuse, true)} onCancel={() => reuse = null} />
{/if}

{#if pending}
  <ConfirmDialog isOpen title={pending.action === 'send' ? '确认真实发送' : '确认取样并放回'}
    message={(dbConfig?.name || workspace.title) + ' · ' + pending.name + ' · ' + (routes[routeIndex]?.label || '') +
      (pending.action === 'send' ? '。将向真实集群投递一条消息，可能触发下游处理。' : '。取样后会重新入队，可能改变顺序或触发重投，请确认队列的重投策略。')}
    confirmText={pending.action === 'send' ? '确认发送' : '确认取样'} type="warning"
    onConfirm={() => execute(pending)} onCancel={() => pending = null} />
{/if}

<style>
  .batch { padding:9px; background:var(--bg-tertiary); border-radius:6px; }
  .records { overflow:auto; }
  .records details, .record { min-width:345px; }
  .records details[open] { border-left:2px solid var(--accent-primary); padding-left:8px; }
  .records details[open] summary { background:var(--accent-subtle); }
  .records .record-actions { justify-content:flex-end; }
  .signal { color:var(--accent-hover); }
  .oversize { color:var(--ops-alert); }
  .route { padding: 14px 18px 6px; }
  .live { font-weight: 600; color: var(--ops-warn); }
  .limit { width: 72px; }
  .offset { width: 145px; }
  .record { display: grid; grid-template-columns: 74px minmax(62px, 18%) 52px minmax(0, 1fr); gap: 10px; align-items: center; padding: 9px 8px; font-variant-numeric: tabular-nums; }
  .records > .record { background: var(--bg-tertiary); }
  .records .db-row { padding: 6px; overflow-wrap: anywhere; }
  .record::-webkit-details-marker { display: none; }
  .native-database-panel__inspector { padding: 0; }
</style>
