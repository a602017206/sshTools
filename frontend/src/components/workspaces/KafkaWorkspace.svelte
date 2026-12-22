<script>
  import { onMount } from 'svelte';
  import { nativeDatabaseWorkspace } from '../../lib/nativeDatabaseWorkspace.js';
  import { nativeCopilotObjectKind } from '../../lib/copilotContext.js';
  import { copilotStore } from '../../stores/copilot.js';
  import { createLocalQueue, messagePayload, messageQuery, messageRoutes } from '../../lib/messageDebug.js';
  import ConfirmDialog from '../ui/ConfirmDialog.svelte';
  import DatabaseTypeIcon from '../icons/DatabaseTypeIcon.svelte';
  import ResourceBrowser from './ResourceBrowser.svelte';
  import JsonEditor from './JsonEditor.svelte';
  import './workspace.css';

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
  let tab = 'consume';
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

  $: databaseType = (dbConfig?.metadata?.db_type || 'kafka').toLowerCase();
  $: workspace = nativeDatabaseWorkspace(databaseType);
  $: rabbit = databaseType === 'rabbitmq';
  $: rocket = databaseType === 'rocketmq';
  $: routes = messageRoutes(databaseType, metadata);
  $: route = routes[routeIndex]?.route || {};
  $: target = JSON.stringify([selected, route]);
  $: count = localQueue.count(target);
  $: canOperate = local || (selected && (rabbit || routes.length > 0));
  $: matches = records.filter(item => [item.key, item.id, item.value, item.tag, item.offset].some(v => v?.toLowerCase().includes(search.toLowerCase())));
  $: if (sessionId) {
    copilotStore.setWorkspaceFocus(sessionId, {
      objectKind: selected ? nativeCopilotObjectKind(databaseType) : '', objectName: selected, objectParent: ''
    });
  }

  onMount(() => { loadResources(); });

  function useManualQueue() {
    if (busy || !manualQueue.trim()) return;
    switchMode(true);
    selected = manualQueue;
    metadata = {};
    summary = '手动指定队列';
    resetResult();
  }

  function resetResult() {
    records = [];
    error = notice = search = '';
    pending = null;
  }

  function switchMode(next) {
    if (next === local || busy) return;
    local = next;
    resetResult();
    key = tag = value = headers = '';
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
    const request = ++revision;
    if (name !== selected) {
      key = tag = value = headers = '';
      switchMode(true);
    }
    selected = name;
    routeIndex = 0;
    loadError = summary = '';
    metadata = {};
    resetResult();
    if (!name) return;
    loading = true;
    try {
      const details = await window.wailsBindings.DescribeNativeDatabaseResource(sessionId, '', name);
      if (request !== revision) return;
      metadata = JSON.parse(details.content);
      summary = details.summary;
      if (metadata.error) loadError = metadata.error;
    } catch (e) {
      if (request === revision) loadError = '读取详情失败 · ' + (e?.message || e);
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
        records = [];
        search = '';
        if (local) records = localQueue.consume(target, payload.limit);
        else {
          const result = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, 'messages', name, JSON.stringify(payload));
          records = JSON.parse(result.content).messages;
        }
        notice = records.length ? '已读取 ' + records.length + ' 条' + (rabbit && !local ? '，已请求重新入队' : '') : '本次没有读到消息';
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

  function example() {
    value = JSON.stringify({ event: 'order.created', orderId: 'A-1024', amount: 128 }, null, 2);
    format = 'JSON';
  }
</script>

<section class="db-workspace" aria-label={workspace.title}>
  <header class="db-top native-database-panel__context">
    <div class="db-identity db-grow">
      <DatabaseTypeIcon {databaseType} size={21} />
      <strong class="db-truncate" title={dbConfig?.name}>{dbConfig?.name || workspace.title}</strong>
      <span class="db-muted db-compact-hide">{workspace.title}</span>
    </div>
    <div class="db-segments" aria-label="消息调试模式">
      <button class:active={local} aria-pressed={local} disabled={busy} on:click={() => switchMode(true)}>本地模拟</button>
      <button class:active={!local} aria-pressed={!local} disabled={busy || !selected || loading} on:click={() => switchMode(false)}>真实集群</button>
    </div>
    <button disabled={loading || busy} on:click={loadResources}>{loading ? '加载中…' : '刷新'}</button>
  </header>
  {#if loadError}<div role="alert" class="db-note">{loadError}</div>{/if}
  <div class="db-split">
    <ResourceBrowser items={resources} {selected} {loading} label={workspace.resourceLabel} disabled={busy || loading} onSelect={selectResource} />
    <main class="db-main">
      {#if rabbit && !resources.length && !loading}
        <div class="db-row route">
          <input class="db-grow" placeholder="Management API 不可用时，可手动输入队列名" aria-label="手动队列名" bind:value={manualQueue} />
          <button disabled={busy || !manualQueue.trim()} on:click={useManualQueue}>选择队列</button>
        </div>
      {/if}
      <div class="db-row route">
        <strong class="db-truncate db-grow" title={selected}>{selected || '本地调试队列'}</strong>
        {#if !rabbit && routes.length}
          <select aria-label={rocket ? 'Broker / 队列' : '分区'} bind:value={routeIndex} disabled={busy} on:change={resetResult}>
            {#each routes as item, i}<option value={i}>{item.label}</option>{/each}
          </select>
        {/if}
        {#if local}<span class="db-muted">待消费 {count} 条</span>{:else}<span class="live">真实集群</span>{/if}
      </div>
      <nav class="db-tabs" aria-label="消息操作">
        <button class:active={tab === 'consume'} on:click={() => openTab('consume')}>消费消息</button>
        <button class:active={tab === 'send'} on:click={() => openTab('send')}>发送消息</button>
        <button class:active={tab === 'metadata'} on:click={() => openTab('metadata')}>{rabbit ? '队列详情' : 'Topic 详情'}</button>
      </nav>
      {#if error}<div class="db-note" role="alert">{error}</div>{/if}
      {#if notice}<div class="db-note" role="status">{notice}</div>{/if}
      <div class="db-stack">
        {#if tab === 'metadata'}
          <section class="native-database-panel__inspector db-stack">
            <strong>{summary || '暂无资源信息'}</strong>
            {#if metadata.partitions}
              <table class="db-table">
                <thead><tr><th>分区</th><th>Leader</th><th>副本</th><th>ISR</th></tr></thead>
                <tbody>{#each metadata.partitions as p}<tr><td>{p.id}</td><td>{p.leader}</td><td>{p.replicas?.join(', ')}</td><td>{p.isr?.join(', ')}</td></tr>{/each}</tbody>
              </table>
            {:else if metadata.queues}
              <table class="db-table">
                <thead><tr><th>Broker</th><th>队列 ID</th></tr></thead>
                <tbody>{#each metadata.queues as q}<tr><td>{q.brokerName}</td><td>{q.queueId}</td></tr>{/each}</tbody>
              </table>
            {:else if selected}<pre>{JSON.stringify(metadata, null, 2)}</pre>{/if}
          </section>
        {:else if tab === 'send'}
          <div class="db-row">
            <label class="db-grow">{rabbit ? 'Message ID' : 'Key'}<input class="db-grow" bind:value={key} placeholder="可选" /></label>
            {#if rocket}<label>Tag<input bind:value={tag} placeholder="可选" /></label>{/if}
            <select aria-label="消息格式" bind:value={format}><option>文本</option><option>JSON</option></select>
          </div>
          <div class="db-row">
            <strong>消息体</strong>
            <span class="db-muted">最多 256 KiB</span>
            <button class="db-link db-end" disabled={!!value} on:click={example}>填入示例</button>
          </div>
          {#if format === 'JSON'}
            <JsonEditor bind:value label="消息体" height="220px" />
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
            <span class="db-muted db-grow">{local ? '只进入当前会话的模拟队列，关闭连接后清空。' : '消息将写入所选目标，可能触发下游处理。'}</span>
            <button class="db-primary" on:click={() => prepare('send')} disabled={busy || loading || !canOperate || !value}>{busy ? '处理中…' : local ? '模拟发送' : '发送到集群'}</button>
          </div>
        {:else}
          <div class="db-row">
            {#if !local && !rabbit}
              <label>起点
                <select bind:value={start}><option value="latest">最近消息</option><option value="earliest">最早保留</option><option value="offset">指定位点</option></select>
              </label>
              {#if start === 'offset'}<input class="offset" aria-label="Offset" inputmode="numeric" bind:value={offset} />{/if}
            {/if}
            <label>条数<input class="limit" type="number" min="1" max="50" bind:value={limit} /></label>
            <button class="db-primary" on:click={() => prepare('consume')} disabled={busy || loading || !canOperate}>{busy ? '处理中…' : local ? '模拟消费' : rabbit ? '取样并放回' : '拉取消息'}</button>
            {#if records.length}<input class="db-end" aria-label="过滤消息" placeholder="过滤本批消息" type="search" bind:value={search} />{/if}
          </div>
          <span class="db-muted">
            {local ? '按发送顺序取出本地消息，不访问集群消息。' : rabbit ? '取样后重新入队，可能改变消息顺序或触发重投。' : rocket ? '使用独立调试组，不提交业务组位点。' : '直接读取指定分区，不加入消费组或提交位点。'}
          </span>
          {#if matches.length}
            <div class="records">
              <div class="record db-muted"><span>时间</span><span>{rabbit ? '消息 ID' : 'Offset'}</span><span>消息体</span></div>
              {#each matches as row}
                <details>
                  <summary class="record">
                    <span>{row.time ? new Date(row.time).toLocaleTimeString('zh-CN', {hour12:false}) : '—'}</span>
                    <code class="db-truncate">{row.offset ?? row.id ?? '—'}</code>
                    <code class="db-truncate">{row.value}</code>
                  </summary>
                  <div class="db-row db-muted">
                    <span>{row.bytes} B</span>
                    {#if row.key}<span>Key · {row.key}</span>{/if}
                    {#if row.tag}<span>Tag · {row.tag}</span>{/if}
                    {#if row.id}<span>ID · {row.id}</span>{/if}
                    {#if row.redelivered}<span>重新投递</span>{/if}
                    {#if row.binary}<span>Base64</span>{/if}
                    {#if row.truncated}<span>内容已截断</span>{/if}
                  </div>
                  {#if row.headers && Object.keys(row.headers).length}<pre>Headers · {JSON.stringify(row.headers, null, 2)}</pre>{/if}
                  <pre>{row.value}</pre>
                </details>
              {/each}
            </div>
          {:else if !busy}
            <div class="db-empty">
              {#if search}没有匹配消息
              {:else if local && !count}
                <p>模拟队列为空</p>
                <button class="db-link" on:click={() => openTab('send')}>发送第一条消息 →</button>
              {:else}{local ? '点击「模拟消费」取出待消费消息' : '选择读取条件后拉取消息'}{/if}
            </div>
          {/if}
        {/if}
      </div>
    </main>
  </div>
</section>

{#if pending}
  <ConfirmDialog isOpen title={pending.action === 'send' ? '确认真实发送' : '确认取样并放回'}
    message={(dbConfig?.name || workspace.title) + ' · ' + pending.name + ' · ' + (routes[routeIndex]?.label || '') +
      (pending.action === 'send' ? '。将向真实集群投递一条消息，可能触发下游处理。' : '。取样后会重新入队，可能改变顺序或触发重投，请确认队列的重投策略。')}
    confirmText={pending.action === 'send' ? '确认发送' : '确认取样'} type="warning"
    onConfirm={() => execute(pending)} onCancel={() => pending = null} />
{/if}

<style>
  .route { padding: 14px 18px 6px; }
  .live { font-weight: 600; color: var(--ops-warn); }
  .limit { width: 72px; }
  .offset { width: 145px; }
  .record { display: grid; grid-template-columns: 74px minmax(62px, 18%) minmax(0, 1fr); gap: 10px; align-items: center; padding: 9px 8px; font-variant-numeric: tabular-nums; }
  .records > .record { background: var(--bg-tertiary); }
  .records .db-row { padding: 6px; overflow-wrap: anywhere; }
  .record::-webkit-details-marker { display: none; }
  .native-database-panel__inspector { padding: 0; }
</style>
