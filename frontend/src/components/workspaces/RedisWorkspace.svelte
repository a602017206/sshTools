<script>
  import { onMount, tick } from 'svelte';
  import { redisEditorContext } from '../../lib/redisConsole.js';
  import RedisConsole from './RedisConsole.svelte';
  import RedisStream from './RedisStream.svelte';
  import RedisCollection from './RedisCollection.svelte';
  import RedisKeyBrowser from './RedisKeyBrowser.svelte';
  import RedisOverview from './RedisOverview.svelte';
  import CopyValue from '../ui/CopyValue.svelte';
  import { redisDirectory } from '../../lib/redisBrowser.js';
  import DatabaseTypeIcon from '../icons/DatabaseTypeIcon.svelte';
  import ConfirmDialog from '../ui/ConfirmDialog.svelte';
  import RedisKeyEditor from '../RedisKeyEditor.svelte';
  import { nativeDatabaseWorkspace } from '../../lib/nativeDatabaseWorkspace.js';
  import {
    NATIVE_DB_OPERATIONS,
    buildRedisDeleteKeysPayload,
    buildRedisSavePayload,
    canSaveRedisEditor,
    createRedisEditorState,
    formatMutationMessage,
    parseNativeMutationArtifact,
    parseNativeResourceContent,
    parseNativeResourcePage,
    redisDatabaseOptions
  } from '../../lib/nativeDatabaseOperations.js';
  import { copilotStore } from '../../stores/copilot.js';
  import { COPILOT_APPLY_NATIVE, COPILOT_EXECUTE_NATIVE } from '../../lib/copilotApply.js';
  import { applyNativeArtifactToRedis } from '../../lib/nativeCopilotApply.js';

  export let sessionId = null;
  export let dbConfig = null;

  let redisDatabases = [];
  let redisKeys = [];
  let keyBrowser;
  $: topGroups = !selectedResource && activeTab === 'key'
    ? redisDirectory(redisKeys, '', '', true).groups.sort((a,b) => b[1] - a[1]).slice(0,8)
    : [];
  let selectedRedisDb = '';
  let keyPattern = '*';
  let scanCursor = '0';
  let hasMoreKeys = false;
  let loadingRedisKeys = false;
  let scanVersion = 0;
  let detailVersion = 0;
  let scanPattern = '*';
  let loading = false;
  let loadingDetails = false;
  let saving = false;
  let errorMessage = '';
  let actionMessage = '';
  let selectedResource = null;
  let selectedParent = '';
  let details = null;
  let redisEditor = null;
  let redisEditTTL = '';
  let pendingNavigation = null;
  $: original = details ? createRedisEditorState(details.content) : null;
  $: dirty = !!(original && redisEditor && ['string', 'json'].includes(redisEditor.type) &&
    (redisEditor.value !== original.value || redisEditTTL !== initialTTL(original)));

  function initialTTL(editor) {
    return editor.ttlSeconds > 0 || (editor.type === 'string' && editor.ttlSeconds === 0)
      ? String(editor.ttlSeconds) : '';
  }

  function resetEditor() {
    redisEditor = createRedisEditorState(details.content);
    redisEditTTL = initialTTL(redisEditor);
  }

  function navigate(next) {
    if (dirty) pendingNavigation = next;
    else return next();
  }

  function chooseKey(key) {
    if (dirty && key.name === selectedResource) activeTab = 'key';
    else navigate(() => selectResource(key));
  }

  function chooseDatabase(event) {
    const next = event.currentTarget.value;
    event.currentTarget.value = selectedRedisDb;
    navigate(() => changeDatabase(next));
  }

  let showDeleteConfirm = false;
  let showBatchDeleteConfirm = false;
  let activeTab = 'key';
  let overviewMounted = false;
  $: monitoring = activeTab === 'overview';
  $: if (monitoring) overviewMounted = true;

  function browseDatabase(db) {
    if (saving) return;
    if (db === selectedRedisDb) {
      activeTab = 'key';
      return;
    }
    navigate(() => {
      activeTab = 'key';
      if (!redisDatabases.some(item => item.name === db)) redisDatabases = [...redisDatabases, { name:db }];
      return changeDatabase(db);
    });
  }
  let cliCommand = 'PING';
  let cli, cliResults = [], cliHistory = [];
  let selectedKeySet = new Set();
  let showCreateDialog = false;
  let createKeyName = '';
  let createKeyType = 'string';
  let createKeyValue = '';
  let createKeyTTL = '';
  let createStreamField = 'data';

  $: if (dirty) actionMessage = '';
  $: databaseType = dbConfig?.metadata?.db_type || 'redis';
  $: workspace = nativeDatabaseWorkspace(databaseType || 'redis');
  $: redisDbOptions = redisDatabaseOptions(redisDatabases);
  $: selectedCount = selectedKeySet.size;
  $: if (sessionId) {
    copilotStore.setWorkspaceFocus(sessionId, {
      database: selectedRedisDb || '',
      objectKind: selectedResource ? 'key' : (selectedRedisDb ? 'database' : ''),
      objectName: selectedResource || selectedRedisDb || '',
      objectParent: selectedRedisDb || '',
      editorContent: activeTab === 'cli' ? redisEditorContext(cliCommand) : (redisEditor ? JSON.stringify(redisEditor) : ''),
      pattern: keyPattern
    });
  }

  onMount(() => {
    loadResources();
    const handleApplyNative = (event) => {
      if (!event?.detail || event.detail.sessionId !== sessionId) return;
      if (saving) return;
      if (dirty) {
        errorMessage = '当前键有未保存的修改，请先保存或撤销。';
        return;
      }
      const next = applyNativeArtifactToRedis(event.detail.artifact, {
        selectedRedisDb,
        selectedResource,
        activeTab,
        cliCommand,
        keyPattern
      });
      if (next.selectedRedisDb && next.selectedRedisDb !== selectedRedisDb) changeDatabase(next.selectedRedisDb);
      if (next.selectedResource && next.selectedResource !== selectedResource) {
        detailVersion++;
        selectedResource = next.selectedResource;
        selectedParent = selectedRedisDb;
        details = redisEditor = null;
        loadingDetails = false;
      }
      activeTab = next.activeTab || activeTab;
      cliCommand = next.cliCommand ?? cliCommand;
      if (next.keyPattern != null) {
        keyPattern = next.keyPattern;
      }
      actionMessage = next.actionMessage || '';
      errorMessage = next.errorMessage || '';
      if (next.shouldReloadKeys) {
        reloadRedisKeys();
      }
      return next;
    };

    const handleExecuteNative = async (event) => {
      if (!event?.detail || event.detail.sessionId !== sessionId) return;
      const next = handleApplyNative(event);
      if (!next) return;
      const artifact = event.detail.artifact;
      if (!artifact) return;
      if (String(artifact.type || '').toLowerCase() === 'native_mutation') {
        const mutation = parseNativeMutationArtifact(artifact.content);
        await mutateResource(
          mutation.operation,
          mutation.name || selectedResource,
          mutation.payload || '{}',
          mutation.parent || selectedRedisDb
        );
        return;
      }
      if (next?.applyTarget === 'match' || next?.shouldReloadKeys) {
        // MATCH 填入时 handleApplyNative 已触发扫描
        return;
      }
      activeTab = 'cli';
      await tick();
      await cli?.runReadOnly();
    };

    window.addEventListener(COPILOT_APPLY_NATIVE, handleApplyNative);
    window.addEventListener(COPILOT_EXECUTE_NATIVE, handleExecuteNative);
    return () => {
      window.removeEventListener(COPILOT_APPLY_NATIVE, handleApplyNative);
      window.removeEventListener(COPILOT_EXECUTE_NATIVE, handleExecuteNative);
    };
  });

  async function loadResources() {
    if (!window.wailsBindings || !sessionId) return;
    loading = true;
    errorMessage = '';
    try {
      redisDatabases = await window.wailsBindings.ListNativeDatabaseResources(sessionId) || [];
      const configuredDb = selectedRedisDb || String(dbConfig?.metadata?.database ?? '').trim();
      const next = redisDatabases.some(item => item.name === configuredDb) ? configuredDb : (redisDatabases[0]?.name || '0');
      if (next !== selectedRedisDb) await navigate(() => changeDatabase(next));
      else await reloadRedisKeys();
    } catch (error) {
      errorMessage = `加载失败: ${error?.message || error || '未知错误'}`;
    } finally {
      loading = false;
    }
  }

  async function reloadRedisKeys() {
    scanVersion++;
    scanPattern = String(keyPattern || '*').trim() || '*';
    errorMessage = '';
    scanCursor = '0';
    redisKeys = [];
    selectedKeySet = new Set();
    hasMoreKeys = false;
    await loadRedisKeysPage(false);
  }

  async function loadRedisKeysPage(append) {
    if (!selectedRedisDb || !window.wailsBindings) return;
    const request = scanVersion;
    loadingRedisKeys = true;
    try {
      const pattern = scanPattern;
      const cursor = append ? scanCursor : '0';
      let page;
      if (typeof window.wailsBindings.ListNativeDatabaseChildResourcesPage === 'function') {
        page = parseNativeResourcePage(
          await window.wailsBindings.ListNativeDatabaseChildResourcesPage(
            sessionId, selectedRedisDb, pattern, cursor, 200
          )
        );
      } else {
        const items = await window.wailsBindings.ListNativeDatabaseChildResources(sessionId, selectedRedisDb) || [];
        page = { items, nextCursor: '0', hasMore: false };
      }
      if (request !== scanVersion) return;
      const combined = append ? [...redisKeys, ...page.items] : page.items;
      redisKeys = [...new Map(combined.map(item => [item.name, item])).values()];
      scanCursor = page.nextCursor || '0';
      hasMoreKeys = Boolean(page.hasMore);
    } catch (error) {
      if (request !== scanVersion) return;
      errorMessage = `加载键失败: ${error?.message || error || '未知错误'}`;
      if (!append) redisKeys = [];
    } finally {
      if (request === scanVersion) loadingRedisKeys = false;
    }
  }

  async function changeDatabase(db) {
    detailVersion++;
    loadingDetails = false;
    selectedRedisDb = db;
    cliResults = [];
    cliCommand = 'PING';
    selectedResource = null;
    selectedParent = '';
    details = null;
    redisEditor = null;
    actionMessage = '';
    await reloadRedisKeys();
  }

  async function selectResource(resource) {
    selectedParent = selectedRedisDb;
    if (!resource?.name || !window.wailsBindings || !sessionId) return;
    const request = ++detailVersion;
    selectedResource = resource.name;
    activeTab = 'key';
    loadingDetails = true;
    errorMessage = '';
    actionMessage = '';
    try {
      const data = await window.wailsBindings.DescribeNativeDatabaseResource(sessionId, selectedParent, resource.name);
      if (request !== detailVersion) return;
      details = data;
      resetEditor();
    } catch (error) {
      if (request !== detailVersion) return;
      details = null;
      redisEditor = null;
      errorMessage = `加载资源详情失败: ${error?.message || error || '未知错误'}`;
    } finally {
      if (request === detailVersion) loadingDetails = false;
    }
  }

  async function mutateResource(operation, name, payload, parent = selectedRedisDb) {
    if (saving || !window.wailsBindings?.MutateNativeDatabaseResource) return;
    saving = true;
    errorMessage = '';
    actionMessage = '';
    try {
      const result = await window.wailsBindings.MutateNativeDatabaseResource(
        sessionId,
        parent,
        name || '',
        operation,
        payload
      );
      actionMessage = formatMutationMessage(result);
      if (operation !== NATIVE_DB_OPERATIONS.REDIS_SAVE) await reloadRedisKeys();
      if (selectedResource && parent === selectedRedisDb) {
        if ((operation === NATIVE_DB_OPERATIONS.REDIS_DELETE && name === selectedResource) ||
          (operation === NATIVE_DB_OPERATIONS.REDIS_DELETE_KEYS && JSON.parse(payload).keys.includes(selectedResource))) {
          detailVersion++;
          selectedResource = details = redisEditor = null;
          loadingDetails = false;
        } else if (!dirty || (operation === NATIVE_DB_OPERATIONS.REDIS_SAVE && selectedResource === name)) {
          await refreshSelectedResource();
        }
      }
      return true;
    } catch (error) {
      errorMessage = `操作失败: ${error?.message || error || '未知错误'}`;
    } finally {
      saving = false;
    }
  }

  async function refreshSelectedResource() {
    if (!selectedResource) return;
    const request = ++detailVersion;
    try {
      const data = await window.wailsBindings.DescribeNativeDatabaseResource(sessionId, selectedParent, selectedResource);
      if (request !== detailVersion) return;
      details = data;
      resetEditor();
    } catch (error) {
      if (request === detailVersion) errorMessage = `写入成功，刷新详情失败：${error?.message || error}`;
    }
  }

  async function commitItem(change, operation = 'collection_item') {
    if (saving) throw new Error('上一次操作尚未完成');
    const key = selectedResource;
    const version = detailVersion;
    saving = true;
    actionMessage = errorMessage = '';
    try {
      const result = await window.wailsBindings.MutateNativeDatabaseResource(
        sessionId, selectedParent, key, operation, JSON.stringify(change)
      );
      const { removed } = parseNativeResourceContent(result.content);
      if (version !== detailVersion) return true;
      actionMessage = formatMutationMessage(result);
      if (removed) {
        detailVersion++;
        selectedResource = details = redisEditor = null;
        redisKeys = redisKeys.filter(item => item.name !== key);
        selectedKeySet.delete(key);
        selectedKeySet = selectedKeySet;
      } else if (change.action === 'ttl') {
        await refreshSelectedResource();
      }
      return removed;
    } finally {
      saving = false;
    }
  }

  function saveRedisKey() {
    if (!redisEditor || !canSaveRedisEditor(redisEditor)) return;
    mutateResource(
      NATIVE_DB_OPERATIONS.REDIS_SAVE,
      selectedResource,
      buildRedisSavePayload(redisEditor, redisEditTTL),
      selectedParent
    );
  }

  function requestDeleteCurrentResource() {
    showDeleteConfirm = true;
  }

  async function confirmDelete() {
    showDeleteConfirm = false;
    await mutateResource(NATIVE_DB_OPERATIONS.REDIS_DELETE, selectedResource, '{}', selectedParent);
  }

  async function confirmBatchDelete() {
    showBatchDeleteConfirm = false;
    const keys = [...selectedKeySet];
    await mutateResource(
      NATIVE_DB_OPERATIONS.REDIS_DELETE_KEYS,
      '',
      buildRedisDeleteKeysPayload(keys),
      selectedRedisDb
    );
    selectedKeySet = new Set();
  }

  async function createKey() {
    const name = String(createKeyName || '').trim();
    if (!name) {
      errorMessage = '请输入键名';
      return;
    }
    if (createKeyType === 'stream') {
      const ttl = Number(createKeyTTL);
      if (!createStreamField || !Number.isSafeInteger(ttl) || ttl < 0) {
        errorMessage = '请填写首条消息的字段名和有效的过期秒数';
        return;
      }
      showCreateDialog = false;
      const created = await mutateResource('stream', name, JSON.stringify({
        action:'create', id:'*', fields:[{ name:createStreamField, value:createKeyValue }], ttlSeconds:ttl
      }));
      if (created) {
        createKeyName = createKeyValue = createKeyTTL = '';
        createStreamField = 'data';
        navigate(() => selectResource({name}));
      }
      return;
    }
    const state = {
      type: createKeyType,
      value: createKeyValue,
      fields: createKeyType === 'hash' ? [{ field: 'field', value: createKeyValue || '' }] : [],
      items: createKeyType === 'list' ? [createKeyValue || ''] : [],
      members: createKeyType === 'set' ? [createKeyValue || 'item'] : [],
      entries: createKeyType === 'zset' ? [{ member: createKeyValue || 'member', score: 0 }] : []
    };
    showCreateDialog = false;
    const created = await mutateResource(
      NATIVE_DB_OPERATIONS.REDIS_CREATE_KEY,
      name,
      buildRedisSavePayload(state, createKeyTTL),
      selectedRedisDb
    );
    if (!created) return;
    createKeyName = '';
    createKeyValue = '';
    createKeyTTL = '';
  }

</script>

<section class="native-database-panel" aria-label={workspace.title}>
  <header class="native-database-panel__header native-database-panel__context">
    <div class="redis-identity">
      <DatabaseTypeIcon {databaseType} size={21} />
      <strong>{dbConfig?.name || workspace.title}</strong>
      <span>{workspace.title}</span>
    </div>
    {#if !monitoring}
    <div class="native-database-panel__header-actions">
      <button class="native-database-panel__refresh" type="button" disabled={saving} on:click={() => { showCreateDialog = true; }}>新建键</button>
      <button class="native-database-panel__refresh" type="button" on:click={loadResources} disabled={loading || saving}>
        {loading ? '加载中…' : '刷新'}
      </button>
    </div>
    {/if}
  </header>

  {#if !monitoring}
  <div class="native-database-panel__toolbar native-database-panel__toolbar--top">
    <label>
      <span>逻辑库</span>
      <select class="native-database-panel__db-select" aria-label="逻辑库" value={selectedRedisDb} disabled={saving} on:change={chooseDatabase}>
        {#each redisDbOptions as option}
          <option value={option.value}>{option.label}</option>
        {/each}
      </select>
    </label>
    <label class="native-database-panel__grow">
      <span>MATCH</span>
      <input
        bind:value={keyPattern}
        placeholder="user:*"
        autocomplete="off"
        autocapitalize="off"
        autocorrect="off"
        spellcheck="false"
        on:keydown={(e) => e.key === 'Enter' && reloadRedisKeys()}
      />
    </label>
    <button type="button" on:click={reloadRedisKeys} disabled={loadingRedisKeys}>扫描</button>
    {#if selectedCount}
      <button type="button" disabled={saving} class="danger" on:click={() => { showBatchDeleteConfirm = true; }}>删除选中 ({selectedCount})</button>
    {/if}
  </div>

  {/if}
  <div class="native-database-panel__tabs">
    <button type="button" disabled={saving} class:active={activeTab === 'key'} on:click={() => activeTab = 'key'}>键详情</button>
    <button type="button" disabled={saving} aria-pressed={monitoring} class:active={monitoring} on:click={() => activeTab = 'overview'}>实例概览</button>
    <button type="button" disabled={saving} class:active={activeTab === 'cli'} on:click={() => activeTab = 'cli'}>CLI</button>
  </div>

  {#if overviewMounted}
    <RedisOverview {sessionId} active={monitoring} database={selectedRedisDb} product={workspace.title} onBrowse={browseDatabase}/>
  {/if}
  {#if !monitoring && errorMessage}
    <div class="native-database-panel__state native-database-panel__error" role="alert">{errorMessage}</div>
  {:else if !monitoring && actionMessage}
    <div class="native-database-panel__state native-database-panel__success" role="status">{actionMessage}</div>
  {/if}
  <div class="native-database-panel__body" hidden={monitoring}>
    <aside class="native-database-panel__list">
      {#key selectedRedisDb}
        <RedisKeyBrowser bind:this={keyBrowser} keys={redisKeys} selected={selectedResource}
          bind:checked={selectedKeySet} loading={loadingRedisKeys} {saving} hasMore={hasMoreKeys}
          loadMore={() => loadRedisKeysPage(true)} onSelect={chooseKey} />
      {/key}
    </aside>

    <main class="native-database-panel__content native-database-panel__inspector">
      {#if activeTab === 'cli'}
        {#key selectedRedisDb}
          <RedisConsole bind:this={cli} bind:value={cliCommand} bind:results={cliResults} bind:history={cliHistory}
            bind:saving {sessionId} database={selectedRedisDb} keys={redisKeys}
            onStart={() => { actionMessage = errorMessage = ''; }} />
        {/key}
      {:else if loadingDetails}
        <div class="native-database-panel__state">正在读取键…</div>
      {:else if details && redisEditor}
        <div class="native-database-panel__details">
          <div class="key-bar">
            <strong>{details.name || selectedResource}</strong>
            {#if dirty}
              <span class="draft">未保存</span>
              <button class="undo" disabled={saving} on:click={resetEditor}>撤销修改</button>
            {/if}
            <CopyValue label="复制键名" text={selectedResource} />
            {#if ['string','json'].includes(redisEditor.type)}<CopyValue label={redisEditor.truncated ? '复制预览' : '复制值'} text={redisEditor.value} />{/if}
          </div>
          <span class="summary">{details.summary || redisEditor.type}</span>
          {#if redisEditor.type === 'stream'}
            {#key details}
              <RedisStream {sessionId} database={selectedParent} keyName={selectedResource}
                {saving} commit={change => commitItem(change, 'stream')} onDeleteKey={requestDeleteCurrentResource}
                onBrowse={() => actionMessage = ''} />
            {/key}
          {:else if ['hash','list','set','zset'].includes(redisEditor.type)}
            {#key details}
              <RedisCollection {sessionId} database={selectedParent} keyName={selectedResource}
                kind={redisEditor.type} ttlSeconds={redisEditor.ttlSeconds} {saving}
                commit={commitItem} onDeleteKey={requestDeleteCurrentResource} />
            {/key}
          {:else}
            <RedisKeyEditor
              bind:state={redisEditor}
              bind:ttlInput={redisEditTTL}
              {saving}
              saveDisabled={!canSaveRedisEditor(redisEditor)}
              onSave={saveRedisKey}
              onDelete={requestDeleteCurrentResource}
            />
          {/if}
        </div>
      {:else}
        <div class="start">
          <strong>DB {selectedRedisDb} · {scanPattern}</strong>
          <p>选择键查看值和过期时间。MATCH 按游标分批扫描，列表搜索只过滤已加载的键。</p>
          {#if topGroups.length}
            <strong>已加载键中数量最多的前缀</strong>
            {#each topGroups as [path, count]}
              <button class="prefix" title={path} on:click={() => keyBrowser?.revealPrefix(path)}>
                <code>{path}</code>
                <span><i style:width={100 * count / topGroups[0][1] + '%'}></i></span>
                <b>{count} ›</b>
              </button>
            {/each}
          {/if}
          <div class="native-database-panel__editor-actions">
            <button on:click={() => activeTab = 'overview'}>查看内存与命中率</button>
            <button on:click={() => activeTab = 'cli'}>打开命令行</button>
          </div>
        </div>
      {/if}
    </main>
  </div>
</section>

{#if showCreateDialog}
  <div class="native-database-panel__modal" role="dialog">
    <div class="native-database-panel__modal-card">
      <h4>新建键</h4>
      <label><span>键名</span><input bind:value={createKeyName} /></label>
      <label>
        <span>类型</span>
        <select bind:value={createKeyType}>
          <option value="string">string</option>
          <option value="hash">hash</option>
          <option value="list">list</option>
          <option value="set">set</option>
          <option value="zset">zset</option>
          <option value="stream">stream</option>
        </select>
      </label>
      {#if createKeyType === 'stream'}
        <label><span>首条消息字段名</span><input bind:value={createStreamField} /></label>
      {/if}
      <label><span>{createKeyType === 'stream' ? '首条消息字段值' : '初始值'}</span><input bind:value={createKeyValue} /></label>
      <label><span>TTL 秒（可选）</span><input bind:value={createKeyTTL} /></label>
      <div class="native-database-panel__editor-actions">
        <button type="button" on:click={() => { showCreateDialog = false; }}>取消</button>
        <button type="button" on:click={createKey} disabled={saving}>创建</button>
      </div>
    </div>
  </div>
{/if}

{#if pendingNavigation}
  <ConfirmDialog isOpen title="放弃未保存的修改？" message={`切换后将丢失对「${selectedResource}」的修改。`}
    type="warning" confirmText="放弃修改" cancelText="继续编辑"
    onConfirm={() => { const next = pendingNavigation; pendingNavigation = null; next(); }}
    onCancel={() => { pendingNavigation = null; activeTab = 'key'; }} />
{/if}

<ConfirmDialog
  isOpen={showDeleteConfirm}
  title="确认删除"
  message={`确定删除键 ${selectedResource} 吗？`}
  confirmText="删除"
  type="danger"
  onConfirm={confirmDelete}
  onCancel={() => { showDeleteConfirm = false; }}
/>

<ConfirmDialog
  isOpen={showBatchDeleteConfirm}
  title="批量删除"
  message={`确定删除选中的 ${selectedCount} 个键吗？`}
  confirmText="删除"
  type="danger"
  onConfirm={confirmBatchDelete}
  onCancel={() => { showBatchDeleteConfirm = false; }}
/>

<style>
  .native-database-panel { height: 100%; display: flex; flex-direction: column; overflow: hidden; background: var(--bg-tertiary); color: var(--text-primary); }
  .native-database-panel__header { display: flex; align-items: center; justify-content: space-between; gap: 16px; min-height: 54px; padding: 9px 16px; background: var(--bg-secondary); border-bottom: 1px solid var(--border-primary); }
  .native-database-panel__header-actions { display: flex; gap: 8px; }
  .redis-identity { display: flex; align-items: center; gap: 9px; min-width: 0; }
  .redis-identity strong { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-size: 14px; }
  .redis-identity span { font-size: 12px; white-space: nowrap; color: var(--text-secondary); }
  .native-database-panel__header-actions { flex: none; }
  p { margin: 0; color: var(--text-secondary); font-size: 12px; }

  .native-database-panel__refresh, .native-database-panel__toolbar button, .native-database-panel__editor-actions button {
    min-height: 32px; padding: 0 12px; border: 1px solid var(--border-primary); border-radius: 5px; background: var(--bg-secondary); cursor: pointer;
  }
  .danger { color: var(--ops-alert); border-color: #fecaca; }
  .native-database-panel__toolbar--top { display: flex; gap: 10px; align-items: end; padding: 10px 16px; background: var(--bg-secondary); border-bottom: 1px solid var(--border-primary); }
  .native-database-panel__toolbar label { display: grid; gap: 4px; font-size: 11px; color: var(--text-secondary); }
  .native-database-panel__grow { flex: 1; min-width: 90px; }
  .native-database-panel__toolbar--top { flex-wrap: wrap; }
  .native-database-panel__db-select { min-width: 95px; }
  .native-database-panel__inspector { font-size: 13px; }
  .native-database-panel__toolbar select, .native-database-panel__toolbar input, .native-database-panel__modal input, .native-database-panel__modal select {
    min-height: 34px; border: 1px solid var(--border-primary); border-radius: 4px; padding: 0 10px; background: var(--bg-secondary);
  }
  .native-database-panel__tabs { display: flex; gap: 4px; padding: 8px 16px 0; background: var(--bg-secondary); }
  .native-database-panel__tabs button { border: 0; background: transparent; padding: 8px 12px; cursor: pointer; color: var(--text-secondary); }
  .native-database-panel__tabs button.active { color: var(--accent-hover); border-bottom: 2px solid var(--accent-hover); }
  .native-database-panel__body[hidden] { display:none; }
  .native-database-panel__body { min-height: 0; flex: 1; display: grid; grid-template-columns: minmax(140px, 28%) minmax(0, 1fr); overflow: hidden; }
  .native-database-panel__list, .native-database-panel__content { overflow: auto; padding: 12px 16px; background: var(--bg-secondary); min-width: 0; }
  .native-database-panel__list { border-right: 1px solid var(--border-primary); }
  .native-database-panel__state { padding: 8px 16px; max-height:80px; overflow:auto; overflow-wrap:anywhere; border-left: 3px solid var(--border-primary); color: var(--text-secondary); font-size: 13px; }
  .native-database-panel__error { border-color: var(--ops-alert); color: var(--ops-alert); }
  .native-database-panel__success { background:var(--accent-subtle); border-color: #059669; color: var(--accent-hover); }
  .native-database-panel__details { display: grid; grid-template-columns:minmax(0,1fr); gap: 10px; }
  .native-database-panel__editor-actions { display: flex; gap: 8px; flex-wrap: wrap; }
  .native-database-panel__modal { position: fixed; inset: 0; background: rgba(0,0,0,.35); display: grid; place-items: center; z-index: 80; }
  .native-database-panel__modal-card { width: min(420px, 92vw); background: var(--bg-secondary); border-radius: 10px; padding: 16px; display: grid; gap: 10px; }
  .native-database-panel__modal-card label { display: grid; gap: 4px; font-size: 12px; }
  .native-database-panel { container: redis / inline-size; }
  .native-database-panel__body { grid-template-columns: clamp(250px, 30%, 410px) minmax(0,1fr); border-top:1px solid var(--border-primary); }
  .native-database-panel__list { display:flex; flex-direction:column; overflow:hidden; padding:0; background:var(--bg-tertiary); min-height:0; }
  .summary { color:var(--text-secondary); font-size:12px; }
  .draft, .undo { font-size:12px; color:var(--ops-warn); }
  .undo { background:transparent; border:0; cursor:pointer; color:var(--accent-hover); }
  .key-bar { display:flex; align-items:center; gap:6px; flex-wrap:wrap; }
  .key-bar strong { flex:1 1 130px; overflow-wrap:anywhere; user-select:text; font-family:ui-monospace,Menlo,monospace; }
  .prefix { display:grid; grid-template-columns: minmax(0,1fr) 40% auto; align-items:center; text-align:left; gap:12px; font-size:12px; color:var(--accent-hover); cursor:pointer; }
  .prefix code { white-space:nowrap; text-overflow:ellipsis; overflow:hidden; }
  .prefix span { background:var(--bg-tertiary); }
  .prefix i { display:block; height:6px; border-radius:2px; background:var(--ops-signal); }
  .prefix:hover { text-decoration:underline; }
  .start { margin:3% auto; max-width:480px; display:grid; gap:12px; overflow-wrap:anywhere; }
  .native-database-panel__toolbar--top > button:not(.danger) { background:var(--accent-hover); color:var(--bg-input); }
  @container redis (max-width:560px) {
    .native-database-panel__body { grid-template-columns:1fr; grid-template-rows: minmax(220px,42%) minmax(220px,1fr); overflow:auto; }
    .native-database-panel__list { border-bottom:1px solid var(--border-primary); }
  }
</style>
