<script>
  import { stringify } from 'lossless-json';
  import Dialog from '../ui/Dialog.svelte';
  import DatabaseTypeIcon from '../icons/DatabaseTypeIcon.svelte';
  import CopyValue from '../ui/CopyValue.svelte';
  import DocumentFields from './DocumentFields.svelte';
  import JsonEditor from './JsonEditor.svelte';
  import ResourceBrowser from './ResourceBrowser.svelte';
  import ElasticsearchTemplates from './ElasticsearchTemplates.svelte';
  import { prettyJson } from '../../lib/elasticsearchTemplates.js';
  import ElasticsearchDiscoverTools from './ElasticsearchDiscoverTools.svelte';
  import ElasticsearchCharts from './ElasticsearchCharts.svelte';
  import ElasticsearchAnalyzer from './ElasticsearchAnalyzer.svelte';
  import ServiceMetrics from './ServiceMetrics.svelte';
  import ElasticsearchMonitor from './ElasticsearchMonitor.svelte';
  import {
    discoverFields, discoverConditions, buildDiscoverRequest, emptyDiscoverView, savedSearchKey, columnText, searchPage
  } from '../../lib/elasticsearchDiscover.js';
  import './workspace.css';
  import { onMount, onDestroy } from 'svelte';
  import OperationResults from './OperationResults.svelte';
  import ElasticsearchRequestEditor from './ElasticsearchRequestEditor.svelte';
  import {
    scanRequests, currentRequest, prepareRequests, requestText, maxRequests, needsConfirmation
  } from '../../lib/elasticsearchConsole.js';
  import { runSeries, esHint } from '../../lib/operationSeries.js';
  import ConfirmDialog from '../ui/ConfirmDialog.svelte';
  import { nativeDatabaseWorkspace } from '../../lib/nativeDatabaseWorkspace.js';
  import { copilotStore } from '../../stores/copilot.js';
  import {
    NATIVE_DB_OPERATIONS,
    buildElasticsearchDevToolsQuery,
    buildElasticsearchDocumentPayload,
    buildElasticsearchPagedQuery,
    ES_MAX_FROM,
    canPageElasticsearch,
    formatMutationMessage,
    parseElasticsearchClusterOverview,
    parseElasticsearchIndexMetadata,
    parseElasticsearchQueryHits,
    parseNativeMutationArtifact,
    parsePreciseJSON
  } from '../../lib/nativeDatabaseOperations.js';
  import { COPILOT_APPLY_NATIVE, COPILOT_EXECUTE_NATIVE } from '../../lib/copilotApply.js';
  import { applyNativeArtifactToElasticsearch } from '../../lib/nativeCopilotApply.js';

  export let sessionId = null;
  export let dbConfig = null;

  let resources = [];
  let loading = false;
  let loadingDetails = false;
  let saving = false;
  let errorMessage = '';
  let actionMessage = '';
  let selectedResource = null;
  let selectionRevision = 0;
  let details = null;
  let activeTab = 'discover';
  const defaultQuery = JSON.stringify({ query: { match_all: {} } }, null, 2);
  let queryText = defaultQuery;
  let startFrom = 0;
  let history = [];
  let fieldSearch = '';
  let pageSearch = '';
  let expanded = new Set();
  let queryFrom = 0;
  let querySize = 20;
  let result = null;
  let esDocumentId = '';
  let esDocumentBody = '{\n  \n}';
  let showDeleteConfirm = false;
  let pendingDeleteTarget = null;
  let showDocument = false;
  let formError = '';
  let templatesMounted = false;
  let range = '';
  let timeField = '@timestamp';
  let raw = false;
  let lastQuery = '';
  let lastSize = 20;
  let metadataError = '';
  const tabs = { discover: 'Discover', index: '索引管理', templates: '模板管理', monitor: '集群监控', aliases: '索引别名', pools: '线程池', devtools: 'Dev Tools' };
  let monitorMounted = false;
  $: if (activeTab === 'monitor') monitorMounted = true;
  let sessionOverview = null;
  let overviewError = '';
  let overviewRequest;
  let view = emptyDiscoverView();
  let chart = {};
  let showDSL = true;
  let lastConditions = '';
  $: fields = discoverFields(indexMetadata?.mapping);
  $: draft = { text: queryText, range, timeField, size: querySize, view };
  $: conditions = discoverConditions(queryText, range, timeField, querySize, view);
  $: outdated = !!result && conditions !== lastConditions;
  $: storageKey = savedSearchKey(dbConfig, selectedResource);

  let devEditor;
  let devText = '';
  let devRange = {anchor:0,head:0,empty:true};
  let devTouched = false;
  let responses;
  $: blocks = scanRequests(devText);
  $: current = currentRequest(blocks,devRange.head);
  $: selectedCount = devRange.empty ? 0 : blocks.filter(b => b.from < devRange.to && b.to > devRange.from).length;
  let devResults = [];
  let queue = [];
  let queuedWrite = null;
  let stopRequests = false;
  onDestroy(() => stopRequests = true);
  let showCreateIndex = false;
  let newIndexName = '';
  let newIndexBody = '{\n  "settings": { "number_of_shards": 1, "number_of_replicas": 0 }\n}';

  $: databaseType = dbConfig?.metadata?.db_type || 'elasticsearch';
  $: workspace = nativeDatabaseWorkspace(databaseType || 'elasticsearch');
  $: queryHits = result ? parseElasticsearchQueryHits(result) : [];
  $: visibleHits = searchPage(queryHits, pageSearch);
  $: total = result?.total?.value ?? result?.total;
  $: if (activeTab === 'templates') templatesMounted = true;
  $: clusterOverview = sessionOverview ? parseElasticsearchClusterOverview(sessionOverview.content) : null;
  $: indexMetadata = details ? parseElasticsearchIndexMetadata(details.content) : null;
  $: if (sessionId) {
    copilotStore.setWorkspaceFocus(sessionId, {
      objectKind: selectedResource ? 'index' : '',
      objectName: selectedResource || '',
      objectParent: '',
      editorContent: activeTab === 'devtools' ? editorContext(devText,current) : activeTab === 'templates' ? '' : queryText
    });
  }

  onMount(() => {
    loadResources();
    const handleApplyNative = (event) => {
      if (saving || queuedWrite || !event?.detail || event.detail.sessionId !== sessionId) return;
      const next = applyNativeArtifactToElasticsearch(event.detail.artifact, {
        selectedResource,
        activeTab,
        queryText,
        esDocumentId,
        esDocumentBody,
        showCreateIndex,
        newIndexName,
        newIndexBody
      });
      if (next.selectedResource && next.selectedResource !== selectedResource) selectResource(next.selectedResource);
      if (event.detail.artifact?.type === 'native_mutation') {
        showDocument = ['index_document', 'update_document'].includes(parseNativeMutationArtifact(event.detail.artifact.content).operation);
      }
      activeTab = next.activeTab || activeTab;
      if (next.activeTab === 'discover' && event.detail.artifact?.type !== 'native_mutation') {
        view = emptyDiscoverView();
        range = '';
        startFrom = 0;
        showDSL = true;
      }
      queryText = next.queryText ?? queryText;
      esDocumentId = next.esDocumentId ?? esDocumentId;
      esDocumentBody = next.esDocumentBody ?? esDocumentBody;
      showCreateIndex = Boolean(next.showCreateIndex);
      newIndexName = next.newIndexName ?? newIndexName;
      newIndexBody = next.newIndexBody ?? newIndexBody;
      if (next.devMethod && next.devPath) {
        if (/[\r\n]/.test(next.devMethod + next.devPath)) {
          errorMessage = '请求方法和路径必须在同一行';
          return;
        }
        fillRequest({method:next.devMethod,path:next.devPath,body:next.devBody});
      }
      actionMessage = next.actionMessage || '';
      errorMessage = next.errorMessage || '';
      return next;
    };

    const handleExecuteNative = async (event) => {
      if (saving || queuedWrite || !event?.detail || event.detail.sessionId !== sessionId) return;
      const applied = handleApplyNative(event);
      if (!applied || applied.errorMessage) return;
      const artifact = event.detail.artifact;
      if (!artifact) return;
      if (String(artifact.type || '').toLowerCase() === 'native_mutation') {
        const mutation = parseNativeMutationArtifact(artifact.content);
        await mutateResource(mutation.operation, mutation.name || selectedResource, mutation.payload || '{}');
        return;
      }
      if (activeTab === 'devtools') {
        // 助手只执行这一条提案，不能带上编辑器里的其他草稿。
        if (applied.devMethod && applied.devPath) {
          const text = requestText({method:applied.devMethod,path:applied.devPath,body:applied.devBody});
          try { await runDevTools(prepareRequests(text)); }
          catch (e) { errorMessage = e.message; }
        }
      } else {
        await runElasticsearchQuery();
      }
    };

    window.addEventListener(COPILOT_APPLY_NATIVE, handleApplyNative);
    window.addEventListener(COPILOT_EXECUTE_NATIVE, handleExecuteNative);
    return () => {
      window.removeEventListener(COPILOT_APPLY_NATIVE, handleApplyNative);
      window.removeEventListener(COPILOT_EXECUTE_NATIVE, handleExecuteNative);
    };
  });


  function editorContext(text, block) {
    if (!block?.path) return '';
    const { method, path, bodyFrom, to } = block;
    const body = bodyFrom == null ? '' : text.slice(bodyFrom,to).trim();
    try { return buildElasticsearchDevToolsQuery(method, path, body); }
    catch { return JSON.stringify({ method, path, body }); }
  }

  function refreshOverview() {
    if (overviewRequest) return overviewRequest;
    overviewRequest = window.wailsBindings.DescribeNativeDatabaseSession(sessionId).then(next => {
      const data = JSON.parse(next.content);
      if (!data?.health && !Array.isArray(data?.nodes)) throw Error('未返回集群健康状态');
      sessionOverview = next;
      overviewError = '';
      return data;
    }).catch(e => {
      overviewError = '集群概览读取失败 · ' + (e?.message || e);
      return null;
    }).finally(() => { overviewRequest = null; });
    return overviewRequest;
  }

  async function loadResources(preferred = selectedResource) {
    if (!window.wailsBindings || !sessionId) return;
    loading = true;
    errorMessage = '';
    const api = window.wailsBindings;
    if (activeTab !== 'monitor') refreshOverview();
    try {
      resources = await api.ListNativeDatabaseResources(sessionId) || [];
      const next = resources.find(r => r.name === preferred) || resources.find(r => !r.name.startsWith('.')) || resources[0];
      await selectResource(next?.name || '');
    } catch (e) {
      errorMessage = '加载索引失败 · ' + (e?.message || e);
    } finally { loading = false; }
  }

  async function selectResource(name) {
    const revision = ++selectionRevision;
    if (name !== selectedResource) {
      selectedResource = name;
      queryFrom = 0;
      result = null;
      startFrom = 0;
      fieldSearch = '';
      queryText = defaultQuery;
      range = '';
      timeField = '@timestamp';
      raw = false;
      view = emptyDiscoverView();
      showDSL = true;
      esDocumentId = '';
      esDocumentBody = '{}';
      if (!devTouched && !devEditor) {
        devText = name ? 'GET /' + name + '/_search\n' + defaultQuery : 'GET /_cluster/health';
        devRange = {anchor:0,head:0,empty:true};
      }
    }
    details = null;
    metadataError = '';
    loadingDetails = !!name;
    if (!name) return;
    try {
      const next = await window.wailsBindings.DescribeNativeDatabaseResource(sessionId, '', name);
      if (revision === selectionRevision) details = next;
    } catch (e) {
      if (revision === selectionRevision) metadataError = '无法读取索引统计 · ' + (e?.message || e);
    } finally { if (revision === selectionRevision) loadingDetails = false; }
  }

  function rememberRequest(entry) {
    history = [entry, ...history.filter(item => item.method !== entry.method || item.path !== entry.path || item.body !== entry.body)].slice(0, 15);
  }

  function restoreRequest(event) {
    const entry = history[event.currentTarget.value];
    if (!entry) return;
    fillRequest(entry);
    event.currentTarget.value = '';
  }

  function fillRequest(entry) {
    const text = requestText(entry);
    if (devEditor) devEditor.append(text,!devTouched || !devText.trim());
    else {
      devText = devTouched && devText.trim() ? devText + '\n\n' + text : text;
      const from = devText.length - text.length;
      devRange = {anchor:from,head:devText.length,from,to:devText.length,empty:false};
    }
    devTouched = true;
    errorMessage = actionMessage = '';
  }

  function restoreSearch(entry) {
    queryText = entry.text;
    view = entry.view;
    range = entry.range;
    timeField = entry.timeField;
    querySize = entry.size;
    startFrom = 0;
    raw = false;
    showDSL = true;
    result = null;
    errorMessage = actionMessage = '';
  }

  function changeView(next, run) {
    if (saving) return;
    if (next.timeline !== view.timeline || next.terms !== view.terms) showDSL = !(next.timeline || next.terms);
    view = next;
    raw = false;
    if (run) runElasticsearchQuery(0);
  }

  function drillDown(item) {
    if (outdated || saving) return;
    const filters = view.filters.filter(f => !(f.field === item.field && f.op === item.op));
    changeView({ ...view, filters: [...filters, item] }, true);
  }

  async function runElasticsearchQuery(from = startFrom, paging = false) {
    if (!selectedResource || saving) return;
    saving = true;
    errorMessage = actionMessage = '';
    const name = selectedResource;
    try {
      const size = paging ? lastSize : querySize;
      const snapshot = discoverConditions(queryText, range, timeField, querySize, view);
      const request = paging ? { body: buildElasticsearchPagedQuery(lastQuery, from, size), chart }
        : buildDiscoverRequest(queryText, from, size, { range, field: timeField }, view);
      const { body } = request;
      const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, '', name, body);
      rememberRequest({ method: 'POST', path: '/' + name + '/_search', body });
      if (name !== selectedResource) return;
      result = parsePreciseJSON(response.content);
      expanded = new Set();
      pageSearch = '';
      queryFrom = from;
      startFrom = from;
      chart = request.chart;
      if (!paging) lastConditions = snapshot;
      lastQuery = body;
      lastSize = size;
    } catch (e) {
      showDSL = true;
      errorMessage = '查询失败 · ' + (e?.message || e);
      result = null;
    } finally { saving = false; }
  }

  function enqueue() {
    if (saving || queuedWrite) return;
    errorMessage = '';
    try {
      const items = devEditor.requests(devRange.empty);
      if (queue.length + items.length > maxRequests) throw new Error('请求队列最多容纳 ' + maxRequests + ' 条');
      queue = [...queue,...items];
    } catch (e) { errorMessage = e.message; }
  }

  function runEditor(currentOnly = false) {
    if (saving || queuedWrite) return;
    try { runDevTools(devEditor.requests(currentOnly)); }
    catch (e) { errorMessage = e.message; }
  }

  async function runDevTools(items) {
    if (saving || queuedWrite || !items.length) return;
    errorMessage = actionMessage = '';
    if (items.some(needsConfirmation)) queuedWrite = items;
    else await sendRequests(items);
  }

  async function sendRequests(items) {
    queuedWrite = null;
    saving = true;
    stopRequests = false;
    if (responses) responses.scrollTop = 0;
    errorMessage = actionMessage = '';
    const index = selectedResource || '';
    try {
      await runSeries(items, async request => {
        rememberRequest({method:request.method, path:request.path, body:request.body});
        const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, '', index, request.query);
        return prettyJson(response.content);
      }, rows => devResults = rows, () => stopRequests);
    } finally { saving = false; }
  }

  function formatEditor() {
    errorMessage = '';
    try {
      queryText = prettyJson(queryText);
    } catch (e) { errorMessage = e.message; }
  }

  async function mutateResource(operation, name, payload) {
    if (saving || !name) return;
    saving = true;
    errorMessage = actionMessage = formError = '';
    try {
      const response = await window.wailsBindings.MutateNativeDatabaseResource(sessionId, '', name, operation, payload);
      actionMessage = formatMutationMessage(response);
      showDocument = showCreateIndex = false;
      if (operation === 'create_index' || operation === 'delete_index') {
        newIndexName = '';
        await loadResources(operation === 'create_index' ? name : selectedResource);
      } else if (selectedResource === name) {
        await selectResource(name);
        // 写入后清掉可能尚未刷新的旧命中，避免对已删除的文档再次操作。
        result = null;
      }
    } catch (e) {
      const reason = '操作失败 · ' + (e?.message || e);
      if (showDocument || showCreateIndex) formError = reason;
      else errorMessage = reason;
    } finally { saving = false; }
  }

  function confirmDelete() {
    const { name, id } = pendingDeleteTarget;
    showDeleteConfirm = false;
    pendingDeleteTarget = null;
    if (id == null) mutateResource(NATIVE_DB_OPERATIONS.ES_DELETE_INDEX, name, '{}');
    else mutateResource(NATIVE_DB_OPERATIONS.ES_DELETE, name, JSON.stringify({ id }));
  }

  function openDocument(hit) {
    esDocumentId = hit?.id || '';
    esDocumentBody = stringify(hit?.document ?? {}, null, 2);
    formError = '';
    showDocument = true;
  }

  function saveForm(operation) {
    try {
      const content = showDocument ? esDocumentBody : newIndexBody;
      const body = JSON.parse(content);
      if (!body || typeof body !== 'object' || Array.isArray(body)) throw new Error('请填写 JSON 对象');
      if (showDocument) {
        mutateResource(operation, selectedResource, buildElasticsearchDocumentPayload(esDocumentId.trim(), content, operation));
      } else {
        mutateResource(NATIVE_DB_OPERATIONS.ES_CREATE_INDEX, newIndexName.trim(), content);
      }
    } catch (e) { formError = e.message; }
  }
</script>

<section class="db-workspace" aria-label={workspace.title}>
  <header class="db-top native-database-panel__context">
    <div class="db-identity">
      <DatabaseTypeIcon {databaseType} size={21} />
      <strong class="db-truncate">{dbConfig?.name || workspace.title}</strong>
    </div>
    {#if clusterOverview && !overviewError && activeTab !== 'monitor'}
      <div class="db-row db-muted db-compact-hide">
        <span class={'health ' + clusterOverview.health}>{clusterOverview.health}</span>
        <span>{clusterOverview.clusterName}</span>
        <span>{clusterOverview.version}</span>
        <span>{clusterOverview.nodeCount} 节点</span>
        <span>{clusterOverview.unassignedShards} 未分配分片</span>
      </div>
    {/if}
    <button class="db-end" disabled={saving || loading} on:click={() => loadResources()}>刷新索引列表</button>
  </header>
  <nav class="db-tabs" aria-label={workspace.title + '功能'}>
    {#each Object.entries(tabs) as [id, text]}
      <button class:active={activeTab === id} aria-pressed={activeTab === id} on:click={() => {
        if (id === 'devtools' && !devTouched && !devText) devText = 'GET /_cluster/health';
        activeTab = id;
        errorMessage = actionMessage = '';
      }}>{text}</button>
    {/each}
  </nav>
  {#if errorMessage}<div class="db-note" role="alert">{errorMessage}</div>{/if}
  {#if actionMessage}<div class="db-note" role="status">{actionMessage}</div>{/if}

  {#if templatesMounted}
    <div class="templates" hidden={activeTab !== 'templates'}>
      <ElasticsearchTemplates {sessionId} connection={dbConfig?.name || workspace.title} />
    </div>
  {/if}

  {#if monitorMounted}
    <ElasticsearchMonitor {sessionId} active={activeTab === 'monitor'} {overviewError} {refreshOverview} {resources} disabled={saving || loading}
      onIndex={name => {
        if (saving || loading) return;
        selectResource(name);
        activeTab = 'index';
      }} />
  {/if}

  {#if activeTab === 'aliases' || activeTab === 'pools'}
    {#key activeTab}
      <ServiceMetrics {sessionId} kind={activeTab} onSelect={name => {
        if (saving || loading) return;
        selectResource(name);
        activeTab = 'index';
      }}/>
    {/key}
  {:else if activeTab === 'monitor'}
    <!-- 监控面板独立挂载，切换时保留采样和筛选条件。 -->
  {:else if activeTab === 'devtools'}
    <main class="console">
      <div class="db-row commands">
        <button class="db-primary" disabled={saving || !devText.trim()} title="Ctrl / ⌘ + Enter" on:click={() => runEditor()}>
          {devRange.empty ? '运行全部' : '运行选区'}
        </button>
        <button disabled={saving} title="Ctrl / ⌘ + Shift + Enter" on:click={() => runEditor(true)}>运行当前请求</button>
        <button disabled={!devText.trim()} title="Ctrl / ⌘ + Shift + F" on:click={() => devEditor.format()}>格式化</button>
        <button on:click={() => devEditor.complete()}>补全</button>
        <button title="选中多条或将光标所在请求加入队列" on:click={enqueue} disabled={saving || queue.length >= maxRequests}>加入队列</button>
        {#if history.length}
          <select class="history" aria-label="本次会话历史" disabled={saving} on:change={restoreRequest}>
            <option value="" disabled selected>请求历史</option>
            {#each history as item, i}<option value={i}>{i + 1} · {item.method} {item.path}</option>{/each}
          </select>
        {/if}
        {#if saving && devResults.length > 1}
          <button class="db-danger db-end" disabled={stopRequests} on:click={() => stopRequests = true}>停止后续请求</button>
        {:else if devResults.length}
          <button class="db-link db-end" disabled={saving} on:click={() => devResults = []}>清空结果</button>
        {/if}
      </div>
      <div class="panes">
        <section class="draft" aria-label="请求">
          <div class="db-row caption">
            <b>请求 · {blocks.length}</b>
            <span class="db-muted db-truncate">{devRange.empty
              ? current ? '第 ' + current.line + ' 行 · ' + current.method + ' ' + current.path : '光标未落在请求内'
              : '选区涉及 ' + selectedCount + ' 条请求'}</span>
          </div>
          <ElasticsearchRequestEditor bind:this={devEditor} bind:value={devText} bind:range={devRange}
            {sessionId} {resources} {fields} {selectedResource} run={runEditor}
            report={message => { errorMessage = message; actionMessage = ''; devTouched = true; }} />
          <div class="hint db-muted">
            {current?.path ? esHint(current.method,current.path) : '方法和路径写在一行，下一行可接 JSON 请求体'}
          </div>
          {#if queue.length}
            <div class="queue">
              <div class="db-row">
                <b>请求队列 · {queue.length}</b>
                <button class="db-end" disabled={saving} on:click={() => queue = []}>清空队列</button>
                <button class="db-primary" disabled={saving} on:click={() => runDevTools(queue)}>按顺序执行</button>
              </div>
              {#each queue as request,i}
                <div class="db-row">
                  <code class="db-grow db-truncate" title={request.title}>{i + 1} · {request.title}</code>
                  <button disabled={saving} on:click={() => fillRequest(request)}>填入</button>
                  <button disabled={saving} on:click={() => queue = queue.filter((_,j) => j !== i)}>移除</button>
                </div>
              {/each}
            </div>
          {/if}
        </section>
        <section class="responses" aria-label="执行结果" bind:this={responses}>
          {#if devResults.length}
            <OperationResults rows={devResults} restore={fillRequest} busy={saving} />
          {:else}
            <div class="examples">
              <b>执行结果</b>
              <p class="db-muted">运行后，每条请求的响应和耗时会单独显示。</p>
              <b>常用请求</b>
              {#each ['/_cluster/health','/_cat/indices?format=json','/_index_template', ...(selectedResource ? ['/' + selectedResource + '/_mapping','/' + selectedResource + '/_stats'] : [])] as path}
                <button class="db-link" title="填入编辑器" on:click={() => fillRequest({method:'GET',path})}>
                  <code>GET</code><span class="db-truncate">{path}</span>
                </button>
              {/each}
            </div>
          {/if}
        </section>
      </div>
      <div class="db-row shortcuts db-muted">
        <span>⌘ / Ctrl + Enter 运行选区或全部</span>
        <span>加 Shift 运行当前请求</span>
        <span>Tab 接受补全</span>
      </div>
    </main>
  {:else if activeTab !== 'templates'}
    <div class="db-split">
      <ResourceBrowser layoutKey="esIndices" items={resources} selected={selectedResource} {loading} label="索引" disabled={saving || loading} onSelect={selectResource}>
        <button class="db-link" disabled={saving} on:click={() => { formError = ''; showCreateIndex = true; }}>新建索引</button>
      </ResourceBrowser>
      <main class="db-main">
        {#if !selectedResource}
          <div class="db-empty">{loading ? '正在加载索引…' : '没有可用索引，可新建索引或打开模板管理。'}</div>
        {:else if activeTab === 'index'}
          <section class="db-stack native-database-panel__inspector">
            <div class="db-row">
              <strong class="db-grow">{selectedResource}</strong>
              {#key selectedResource}
                <ElasticsearchAnalyzer {sessionId} index={selectedResource} {fields} />
              {/key}
              <button disabled={saving} on:click={() => mutateResource(NATIVE_DB_OPERATIONS.ES_REFRESH_INDEX, selectedResource, '{}')}>刷新索引</button>
              <button class="db-danger" disabled={saving} on:click={() => { pendingDeleteTarget = { name: selectedResource }; showDeleteConfirm = true; }}>删除索引</button>
            </div>
            {#if loadingDetails}<span class="db-muted">正在加载统计…</span>
            {:else if metadataError}<div class="db-note" role="alert">{metadataError}</div>
            {:else if indexMetadata}
              <div class="db-row db-muted">
                <span class={'health ' + indexMetadata.health}>{indexMetadata.health}</span>
                <span>{indexMetadata.status}</span><span>{indexMetadata.docsCount} 文档</span>
                <span>{indexMetadata.storeSize}</span>
                <span>主分片 {indexMetadata.primaries}</span><span>副本 {indexMetadata.replicas}</span>
              </div>
              {#if indexMetadata.mapping?.mappings?.properties}
                <div class="db-row">
                  <strong>字段</strong>
                  <input class="db-end" type="search" aria-label="搜索字段" placeholder="按字段名搜索" bind:value={fieldSearch} />
                </div>
                <div class="fields">
                  <table class="db-table">
                    <thead><tr><th>字段名</th><th>类型</th><th>子字段</th></tr></thead>
                    <tbody>
                      {#each Object.entries(indexMetadata.mapping.mappings.properties).filter(([field]) => field.toLowerCase().includes(fieldSearch.toLowerCase())) as [field, def]}
                        <tr><td><code>{field}</code></td><td>{def.type || 'object'}</td><td>{Object.keys(def.fields || def.properties || {}).join(', ') || '—'}</td></tr>
                      {:else}<tr><td colspan="3">没有匹配的字段</td></tr>{/each}
                    </tbody>
                  </table>
                </div>
              {/if}
              <strong>字段映射 · Mapping</strong>
              <pre>{stringify(indexMetadata.mapping, null, 2)}</pre>
            {/if}
          </section>
        {:else}
          <div class="db-stack">
            <div class="db-row">
              <strong class="db-grow">{selectedResource}</strong>
              {#if details?.summary}<span class="db-muted">{details.summary}</span>{/if}
              <button disabled={saving} on:click={() => openDocument()}>写入文档</button>
            </div>
            <form class="db-row quick-search" on:submit|preventDefault={() => {
              if (!saving && !loading) {
                if (queryText === defaultQuery) showDSL = false;
                raw = false;
                runElasticsearchQuery(0);
              }
            }}>
              <select aria-label="索引搜索方式" value={view.byId ? 'id' : 'text'} disabled={saving} on:change={e => { view.byId = e.currentTarget.value === 'id'; startFrom = 0; }}>
                <option value="text">全文检索</option>
                <option value="id">文档 ID</option>
              </select>
              <input type="search" class="db-grow" aria-label="索引搜索内容" value={view.search || ''} disabled={saving}
                placeholder={view.byId ? '输入完整文档 ID' : '搜索当前索引，与下方筛选和 DSL 一起生效'}
                on:input={e => { view.search = e.currentTarget.value; startFrom = 0; }} />
              <button type="submit" class="db-primary" disabled={saving || loading}>搜索索引</button>
            </form>
            {#if metadataError}<div class="db-note caution">字段选项暂不可用 · {metadataError}</div>{/if}
            {#key selectedResource}
              <ElasticsearchDiscoverTools {fields} {draft} {storageKey} disabled={saving || loading}
                onChange={changeView} onRestore={restoreSearch} />
            {/key}
            <div class="db-row">
              <button class="db-link" aria-expanded={showDSL} on:click={() => showDSL = !showDSL}>{showDSL ? '▾' : '▸'} 查询 DSL</button>
              {#if showDSL}<button class="db-link" on:click={formatEditor}>格式化</button>{/if}
              <div class="db-end"></div>
              {#if range}<input class="time-field" aria-label="时间字段" bind:value={timeField} />{/if}
              <select aria-label="时间范围" bind:value={range}>
                <option value="">全部时间</option><option value="15m">最近 15 分钟</option>
                <option value="1h">最近 1 小时</option><option value="24h">最近 24 小时</option><option value="7d">最近 7 天</option>
              </select>
              <label>起始<input class="page-start" type="number" min="0" max={ES_MAX_FROM} bind:value={startFrom} /></label>
              <select aria-label="每页条数" bind:value={querySize}>
                {#each [10,20,50,100] as size}<option value={size}>{size} 条 / 页</option>{/each}
              </select>
              <button class="db-primary" disabled={saving} on:click={() => runElasticsearchQuery()}>{saving ? '执行中…' : '执行查询'}</button>
            </div>
            <div hidden={!showDSL}>
              <JsonEditor layoutKey="esDSL" bind:value={queryText} label="查询 DSL" height="148px" run={() => runElasticsearchQuery()} />
            </div>
            {#if result}
              {#if outdated}<div class="db-note">条件已修改，当前仍显示上次结果。请重新执行查询。</div>{/if}
              {#if result.raw?.timed_out || result.raw?._shards?.failed}
                <div class="db-note caution">查询超时或部分分片失败，结果可能不完整。请查看原始响应。</div>
              {/if}
              {#if !raw && (chart.trend || chart.top)}
                {#key result}
                  <ElasticsearchCharts {chart} aggregations={result.raw?.aggregations} disabled={saving || outdated} onFilter={drillDown} />
                {/key}
              {/if}
              <div class="db-row">
                <strong>{total ?? queryHits.length}{result.total?.relation === 'gte' ? '+' : ''} 条命中</strong>
                {#if result.raw?.took != null}<code>{result.raw.took} ms</code>{/if}
                <button class="db-link" on:click={() => raw = !raw}>{raw ? '文档列表' : '原始响应'}</button>
                <button class="db-end" on:click={() => runElasticsearchQuery(Math.max(0, queryFrom - lastSize), true)} disabled={!queryFrom || saving || outdated}>上一页</button>
                <span class="db-muted">{queryFrom + (queryHits.length ? 1 : 0)}–{queryFrom + queryHits.length}</span>
                <button on:click={() => runElasticsearchQuery(queryFrom + lastSize, true)} disabled={saving || outdated || !canPageElasticsearch(result, queryFrom, lastSize)}>下一页</button>
              </div>
              {#if queryFrom >= ES_MAX_FROM}<span class="db-muted">已到分页上限，请缩小查询范围。</span>{/if}
              {#if raw}
                <details><summary>实际查询请求 · POST /{selectedResource}/_search</summary><pre>{lastQuery}</pre></details>
                <pre>{stringify(result.raw ?? result, null, 2)}</pre>
              {:else}
                <div class="db-row page-tools">
                  <input class="db-grow" type="search" placeholder="在本页查找 ID、字段或内容" aria-label="搜索本页文档" bind:value={pageSearch} />
                  <span class="db-muted">本页 {visibleHits.length} / {queryHits.length}</span>
                  <CopyValue label="复制可见结果 · JSONL" disabled={!visibleHits.length} text={() => visibleHits.map(hit => stringify(hit.raw)).join('\n')} />
                </div>
                <div class="results" style:--columns={view.columns.length}>
                  {#if view.columns.length}
                    <div class="columns heading">
                      <span>文档 ID</span>
                      {#each view.columns as name}<span class="db-truncate" title={name}>{name}</span>{/each}
                    </div>
                  {/if}
                  {#each visibleHits as hit (hit)}
                    <details on:toggle={event => {
                      if (event.currentTarget.open) expanded.add(hit);
                      else expanded.delete(hit);
                      expanded = expanded;
                    }}>
                      <summary class:columns={view.columns.length}>
                        <code class="db-truncate" title={hit.id}>{hit.id}</code>
                        {#if view.columns.length}
                          {#each view.columns as name}
                            {@const cell = columnText(hit.document, name)}
                            <span class="db-truncate" title={cell}>{cell}</span>
                          {/each}
                        {:else}
                          <span class="db-muted">{stringify(hit.document).slice(0, 150)}</span>
                        {/if}
                      </summary>
                      {#if expanded.has(hit)}
                        <DocumentFields {hit} {fields} disabled={saving || outdated}
                          onFilter={item => changeView({ ...view, filters: [...view.filters, item] }, true)} />
                      {/if}
                      <div class="db-row">
                        <button class="db-link" disabled={saving} on:click={() => openDocument(hit)}>编辑</button>
                        <button class="db-danger" disabled={saving || !hit.id} on:click={() => {
                          pendingDeleteTarget = { name: selectedResource, id: hit.id };
                          showDeleteConfirm = true;
                        }}>删除</button>
                      </div>
                    </details>
                  {:else}<div class="db-empty">{pageSearch ? '本页没有匹配的文档，请调整搜索词。' : '没有命中文档，可查看原始响应或调整查询。'}</div>{/each}
                </div>
              {/if}
            {:else}
              <span class="db-muted">按 ⌘ / Ctrl + Enter 执行查询。翻页由工具栏控制。</span>
            {/if}
          </div>
        {/if}
      </main>
    </div>
  {/if}
</section>

{#if showDeleteConfirm}
  <ConfirmDialog isOpen title="确认删除"
    message={'确定删除索引 ' + pendingDeleteTarget.name + (pendingDeleteTarget.id != null ? ' 中的文档 ' + pendingDeleteTarget.id : ' 和其中所有文档') + '？操作无法撤销。'}
    confirmText="删除" type="danger" onConfirm={confirmDelete} onCancel={() => showDeleteConfirm = false} />
{/if}

{#if showCreateIndex || showDocument}
  <Dialog isOpen size="lg" title={showCreateIndex ? '新建索引' : '文档编辑 · ' + selectedResource}
    onClose={() => { if (!saving) showDocument = showCreateIndex = false; }}>
    <div class="db-form">
      {#if formError}<div class="db-note" role="alert">{formError}</div>{/if}
      {#if showCreateIndex}
        <label>索引名<input bind:value={newIndexName} /></label>
        <JsonEditor layoutKey="esIndexSettings" label="索引设置" bind:value={newIndexBody} height="280px" />
        <button class="db-primary db-end" disabled={saving || !newIndexName.trim()} on:click={() => saveForm(NATIVE_DB_OPERATIONS.ES_CREATE_INDEX)}>创建索引</button>
      {:else}
        <label>文档 ID<input bind:value={esDocumentId} placeholder="留空自动生成" /></label>
        <JsonEditor layoutKey="esDocument" label="文档内容" bind:value={esDocumentBody} height="300px" />
        <div class="db-row">
          <button class="db-end" disabled={saving || !esDocumentId.trim()} on:click={() => saveForm(NATIVE_DB_OPERATIONS.ES_UPDATE)}>部分更新</button>
          <button class="db-primary" disabled={saving} on:click={() => saveForm(NATIVE_DB_OPERATIONS.ES_INDEX)}>{esDocumentId.trim() ? '覆盖写入' : '写入文档'}</button>
        </div>
      {/if}
    </div>
  </Dialog>
{/if}

{#if queuedWrite}
  <ConfirmDialog isOpen title="确认发送请求" type="warning"
    message={`将按顺序执行 ${queuedWrite.length} 条请求，其中以下请求可能修改集群数据。单条失败后仍会继续。`}
    confirmText="确认发送" onConfirm={() => sendRequests(queuedWrite)} onCancel={() => queuedWrite = null}>
    <pre class="writes">{queuedWrite.filter(needsConfirmation).map(r=>r.title).join('\n')}</pre>
  </ConfirmDialog>
{/if}

<style>
  .console,.draft { display:flex; flex-direction:column; min-height:0; min-width:0; }
  .console { flex:1; overflow:auto; }
  .commands,.shortcuts { padding:10px 14px; flex:none; }
  .commands,.caption { border-bottom:1px solid var(--line); }
  .panes { flex:1; display:grid; grid-template-columns:minmax(0,1.05fr) minmax(0,1fr); grid-template-rows:minmax(0,1fr); min-height:300px; }
  .draft { border-right:1px solid var(--line); overflow:auto; }
  .caption { padding:9px 14px; flex-wrap:nowrap; background:var(--bg-tertiary); font-size:12px; }
  .caption b { flex:none; }
  .hint,.shortcuts,.queue { border-top:1px solid var(--line); }
  .hint,.shortcuts { padding:7px 14px; }
  .shortcuts { column-gap:20px; }
  .responses { min-width:0; overflow:auto; padding:10px 14px; }
  .examples { display:grid; grid-template-columns:minmax(0,1fr); gap:4px; }
  .examples p { margin:3px 0 20px; }
  .examples button { display:flex; align-items:center; gap:12px; font-family:var(--mono); }
  .examples code { font-weight:700; color:var(--ops-blue); }
  .examples span { color:var(--ink); font:12px var(--mono); }
  .queue { max-height:38%; overflow:auto; padding:8px 12px; flex:none; }
  .queue .db-row { flex-wrap:nowrap; padding:3px 0; }
  .writes { white-space:pre-wrap; overflow-wrap:anywhere; max-height:200px; overflow:auto; font-size:12px; }
  @container db (max-width: 820px) {
    .panes { grid-template-columns:minmax(0,1fr); grid-template-rows:minmax(270px,1fr) auto; min-height:auto; flex:none; }
    .draft { height:clamp(300px,45vh,540px); border:0; border-bottom:1px solid var(--line); }
    .commands { padding:8px 10px; }
    .responses { overflow:visible; padding:10px; }
  }
  .templates { display: flex; flex: 1; min-height: 0; flex-direction: column; }
  .health { font: 12px var(--mono); }
  .health::before { content: ''; display: inline-block; border-radius: 50%; width: 7px; height: 7px; background: currentColor; margin-right: 6px; }
  .green { color: var(--ops-success); }
  .yellow { color: var(--ops-warn); }
  .red { color: var(--ops-alert); }
  .time-field { width: 125px; }
  .history { width: 112px; }
  .page-start { width: 68px; }
  .fields { max-height: 280px; overflow: auto; }
  .fields th { position: sticky; top: 0; }
  .quick-search { padding:8px; background:var(--bg-tertiary); border-radius:6px; }
  .page-tools { background:var(--bg-tertiary); padding:8px; border-radius:6px; }
  .results { overflow-x: auto; }
  .results details[open] { border-left:2px solid var(--accent-primary); padding-left:8px; }
  .results details[open] > summary { background:var(--accent-subtle); }
  .results .columns { display: grid; grid-template-columns: 135px repeat(var(--columns), minmax(145px, 1fr)); gap: 12px;
    min-width: calc(155px + var(--columns) * 157px); padding: 9px 10px; font-size: 12px; }
  .columns::-webkit-details-marker { display: none; }
  .columns code::before { content: '▸ '; }
  details[open] .columns code::before { content: '▾ '; }
  .heading { background: var(--bg-tertiary); color: var(--muted); font-weight: 600; }
  summary { overflow-wrap: anywhere; }
  summary code { color: var(--teal); margin-right: 10px; }
</style>
