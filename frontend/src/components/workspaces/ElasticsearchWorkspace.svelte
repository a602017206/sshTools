<script>
  import { stringify } from 'lossless-json';
  import Dialog from '../ui/Dialog.svelte';
  import DatabaseTypeIcon from '../icons/DatabaseTypeIcon.svelte';
  import JsonEditor from './JsonEditor.svelte';
  import ResourceBrowser from './ResourceBrowser.svelte';
  import ElasticsearchTemplates from './ElasticsearchTemplates.svelte';
  import { prettyJson } from '../../lib/elasticsearchTemplates.js';
  import ElasticsearchDiscoverTools from './ElasticsearchDiscoverTools.svelte';
  import ElasticsearchCharts from './ElasticsearchCharts.svelte';
  import ElasticsearchAnalyzer from './ElasticsearchAnalyzer.svelte';
  import ElasticsearchMonitor from './ElasticsearchMonitor.svelte';
  import {
    discoverFields, discoverConditions, buildDiscoverRequest, emptyDiscoverView, savedSearchKey, columnText
  } from '../../lib/elasticsearchDiscover.js';
  import './workspace.css';
  import { onMount } from 'svelte';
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
  const tabs = { discover: 'Discover', index: '索引管理', templates: '模板管理', monitor: '集群监控', devtools: 'Dev Tools' };
  let sessionOverview = null;
  let overviewError = '';
  let overviewRevision = 0;
  let view = emptyDiscoverView();
  let chart = {};
  let showDSL = true;
  let lastConditions = '';
  $: fields = discoverFields(indexMetadata?.mapping);
  $: draft = { text: queryText, range, timeField, size: querySize, view };
  $: conditions = discoverConditions(queryText, range, timeField, querySize, view);
  $: outdated = !!result && conditions !== lastConditions;
  $: storageKey = savedSearchKey(dbConfig, selectedResource);

  let devMethod = 'GET';
  let devPath = '/_cluster/health';
  let devBody = '';
  let devResult = '';
  let showCreateIndex = false;
  let newIndexName = '';
  let newIndexBody = '{\n  "settings": { "number_of_shards": 1, "number_of_replicas": 0 }\n}';

  $: databaseType = dbConfig?.metadata?.db_type || 'elasticsearch';
  $: workspace = nativeDatabaseWorkspace(databaseType || 'elasticsearch');
  $: queryHits = result ? parseElasticsearchQueryHits(result) : [];
  $: total = result?.total?.value ?? result?.total;
  $: if (activeTab === 'templates') templatesMounted = true;
  $: clusterOverview = sessionOverview ? parseElasticsearchClusterOverview(sessionOverview.content) : null;
  $: indexMetadata = details ? parseElasticsearchIndexMetadata(details.content) : null;
  $: if (sessionId) {
    copilotStore.setWorkspaceFocus(sessionId, {
      objectKind: selectedResource ? 'index' : '',
      objectName: selectedResource || '',
      objectParent: '',
      editorContent: activeTab === 'devtools' ? editorContext(devMethod, devPath, devBody) : activeTab === 'templates' ? '' : queryText
    });
  }

  onMount(() => {
    loadResources();
    const handleApplyNative = (event) => {
      if (saving || !event?.detail || event.detail.sessionId !== sessionId) return;
      const next = applyNativeArtifactToElasticsearch(event.detail.artifact, {
        selectedResource,
        activeTab,
        queryText,
        esDocumentId,
        esDocumentBody,
        showCreateIndex,
        newIndexName,
        newIndexBody,
        devMethod,
        devPath,
        devBody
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
      devMethod = next.devMethod ?? devMethod;
      devPath = next.devPath ?? devPath;
      devBody = next.devBody ?? devBody;
      actionMessage = next.actionMessage || '';
      errorMessage = next.errorMessage || '';
    };

    const handleExecuteNative = async (event) => {
      if (saving || !event?.detail || event.detail.sessionId !== sessionId) return;
      handleApplyNative(event);
      const artifact = event.detail.artifact;
      if (!artifact) return;
      if (String(artifact.type || '').toLowerCase() === 'native_mutation') {
        const mutation = parseNativeMutationArtifact(artifact.content);
        await mutateResource(mutation.operation, mutation.name || selectedResource, mutation.payload || '{}');
        return;
      }
      if (activeTab === 'devtools') {
        await runDevTools();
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


  function editorContext(method, path, body) {
    try { return buildElasticsearchDevToolsQuery(method, path, body); }
    catch { return JSON.stringify({ method, path, body }); }
  }

  async function refreshOverview() {
    const revision = ++overviewRevision;
    overviewError = '';
    try {
      const next = await window.wailsBindings.DescribeNativeDatabaseSession(sessionId);
      if (revision === overviewRevision) sessionOverview = next;
    } catch (e) {
      if (revision !== overviewRevision) return;
      sessionOverview = null;
      overviewError = '集群概览读取失败 · ' + (e?.message || e);
    }
  }

  async function loadResources(preferred = selectedResource) {
    if (!window.wailsBindings || !sessionId) return;
    loading = true;
    errorMessage = '';
    const api = window.wailsBindings;
    refreshOverview();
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
      if (!devBody && devMethod === 'GET') devPath = name ? '/' + name + '/_search' : '/_cluster/health';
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
    devMethod = entry.method;
    devPath = entry.path;
    devBody = entry.body;
    devResult = errorMessage = actionMessage = '';
    event.currentTarget.value = '';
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

  async function runDevTools() {
    if (saving) return;
    saving = true;
    errorMessage = actionMessage = devResult = '';
    try {
      const request = { method: devMethod, path: devPath, body: devBody };
      const query = buildElasticsearchDevToolsQuery(devMethod, devPath, devBody);
      const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, '', selectedResource || '', query);
      rememberRequest(request);
      actionMessage = response.summary;
      devResult = prettyJson(response.content);
    } catch (e) { errorMessage = '请求失败 · ' + (e?.message || e); }
    finally { saving = false; }
  }

  function formatEditor() {
    errorMessage = '';
    try {
      if (activeTab === 'devtools') devBody = prettyJson(devBody);
      else queryText = prettyJson(queryText);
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
    {#if clusterOverview}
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
  <nav class="db-tabs" aria-label="Elasticsearch 功能">
    {#each Object.entries(tabs) as [id, text]}
      <button class:active={activeTab === id} aria-pressed={activeTab === id} on:click={() => {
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

  {#if activeTab === 'monitor'}
    <ElasticsearchMonitor {sessionId} overview={clusterOverview} {overviewError} {refreshOverview} {resources} disabled={saving || loading}
      onIndex={name => {
        if (saving || loading) return;
        selectResource(name);
        activeTab = 'index';
      }} />
  {:else if activeTab === 'devtools'}
    <main class="db-main">
      <div class="db-stack">
        <div class="db-row">
          {#if history.length}
            <select class="history" aria-label="本次会话历史" on:change={restoreRequest}>
              <option value="">请求历史</option>
              {#each history as item, i}<option value={i}>{i + 1} · {item.method} {item.path}</option>{/each}
            </select>
          {/if}
          <select aria-label="HTTP 方法" bind:value={devMethod}><option>GET</option><option>POST</option><option>PUT</option><option>HEAD</option></select>
          <input class="db-grow" bind:value={devPath} aria-label="请求路径" placeholder="/index/_search" />
          <button class="db-primary" on:click={runDevTools} disabled={saving || !devPath}>{saving ? '执行中…' : '发送请求'}</button>
        </div>
        <div class="db-row">
          {#each ['/_cluster/health','/_cat/indices?format=json','/_index_template', ...(selectedResource ? ['/' + selectedResource + '/_mapping'] : [])] as path}
            <button class="db-link" on:click={() => { devMethod = 'GET'; devPath = path; devBody = ''; }}>{path}</button>
          {/each}
        </div>
        <div class="db-row"><strong>请求体</strong><span class="db-muted">JSON · 可选</span><button class="db-link db-end" disabled={!devBody} on:click={formatEditor}>格式化</button></div>
        <JsonEditor bind:value={devBody} label="请求体" run={runDevTools} />
        <strong>响应</strong>
        {#if devResult}<pre>{devResult}</pre>{:else}<span class="db-muted">在编辑器中按 ⌘ / Ctrl + Enter 发送请求</span>{/if}
      </div>
    </main>
  {:else if activeTab !== 'templates'}
    <div class="db-split">
      <ResourceBrowser items={resources} selected={selectedResource} {loading} label="索引" disabled={saving || loading} onSelect={selectResource}>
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
              <pre>{JSON.stringify(indexMetadata.mapping, null, 2)}</pre>
            {/if}
          </section>
        {:else}
          <div class="db-stack">
            <div class="db-row">
              <strong class="db-grow">{selectedResource}</strong>
              {#if details}<span class="db-muted">{details.summary}</span>{/if}
              <button disabled={saving} on:click={() => openDocument()}>写入文档</button>
            </div>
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
              <JsonEditor bind:value={queryText} label="查询 DSL" height="148px" run={() => runElasticsearchQuery()} />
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
                <div class="results" style:--columns={view.columns.length}>
                  {#if view.columns.length}
                    <div class="columns heading">
                      <span>文档 ID</span>
                      {#each view.columns as name}<span class="db-truncate" title={name}>{name}</span>{/each}
                    </div>
                  {/if}
                  {#each queryHits as hit}
                    <details>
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
                      <pre>{stringify(hit.document, null, 2)}</pre>
                      <div class="db-row">
                        <button class="db-link" disabled={saving} on:click={() => openDocument(hit)}>编辑</button>
                        <button class="db-danger" disabled={saving || !hit.id} on:click={() => {
                          pendingDeleteTarget = { name: selectedResource, id: hit.id };
                          showDeleteConfirm = true;
                        }}>删除</button>
                      </div>
                    </details>
                  {:else}<div class="db-empty">没有命中文档，可查看原始响应或调整查询。</div>{/each}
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
        <JsonEditor label="索引设置" bind:value={newIndexBody} height="280px" />
        <button class="db-primary db-end" disabled={saving || !newIndexName.trim()} on:click={() => saveForm(NATIVE_DB_OPERATIONS.ES_CREATE_INDEX)}>创建索引</button>
      {:else}
        <label>文档 ID<input bind:value={esDocumentId} placeholder="留空自动生成" /></label>
        <JsonEditor label="文档内容" bind:value={esDocumentBody} height="300px" />
        <div class="db-row">
          <button class="db-end" disabled={saving || !esDocumentId.trim()} on:click={() => saveForm(NATIVE_DB_OPERATIONS.ES_UPDATE)}>部分更新</button>
          <button class="db-primary" disabled={saving} on:click={() => saveForm(NATIVE_DB_OPERATIONS.ES_INDEX)}>{esDocumentId.trim() ? '覆盖写入' : '写入文档'}</button>
        </div>
      {/if}
    </div>
  </Dialog>
{/if}

<style>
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
  .results { overflow-x: auto; }
  .results .columns { display: grid; grid-template-columns: 135px repeat(var(--columns), minmax(145px, 1fr)); gap: 12px;
    min-width: calc(155px + var(--columns) * 157px); padding: 9px 10px; font-size: 12px; }
  .columns::-webkit-details-marker { display: none; }
  .columns code::before { content: '▸ '; }
  details[open] .columns code::before { content: '▾ '; }
  .heading { background: var(--bg-tertiary); color: var(--muted); font-weight: 600; }
  summary { overflow-wrap: anywhere; }
  summary code { color: var(--teal); margin-right: 10px; }
</style>
