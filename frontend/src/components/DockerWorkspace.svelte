<script>
  import { paneSize } from '../stores.js';
  import { resizePane } from '../lib/paneResize.js';
  import StatusFilters from './ui/StatusFilters.svelte';
  import { onMount, tick } from 'svelte';
  import ConfirmDialog from './ui/ConfirmDialog.svelte';
  import DockerContainerDetail from './DockerContainerDetail.svelte';
  import DockerResourceDetail from './DockerResourceDetail.svelte';
  import {
    DOCKER_RESOURCE_TABS,
    filterResourceRows,
    formatDockerSize,
    imageDisplayTags,
    removeResourceConfirmCopy,
    resourceRowKey
  } from '../lib/dockerResources.js';
  import { portalToBody, resolveContextMenuPoint } from '../lib/contextMenu.js';
  import {
    actionSuccessLabel,
    containerActionMenu,
    isStillRunningError,
    removeConfirmCopy
  } from '../lib/dockerContainerActions.js';
  import {
    containerField,
    containerKey,
    inspectContainerWithRefresh,
    dockerTransportLabel,
    filterContainersByQuery,
    formatContainerCreated,
    usedCliFallback,
    containerGroup,
    containerAttention,
    sortContainers,
    clampDockerDetailWidth,
    DEFAULT_DOCKER_DETAIL_WIDTH, MIN_DOCKER_DETAIL_WIDTH, MAX_DOCKER_DETAIL_WIDTH
  } from '../lib/dockerWorkspace.js';

  export let sessionId = '';
  export let active = false;
  export let connection = null;
  /** (connected: boolean, error: string) => void，供 TerminalPanel 同步页签状态 */
  export let onStatus = () => {};
  /** 打开/关闭详情时回调 (containerId, detail|null) */
  export let onSelect = () => {};
  /** 在容器内打开 Exec 终端页签：({ containerId, containerName }) => void */
  export let onExec = (payload) => {};

  let status = 'idle'; // idle | connecting | connected | error
  let errorMessage = '';
  let loading = false;
  let group = '';
  let sort = '';
  let interval = 0;
  let timer;
  let refreshedAt = '';
  let inspector;
  const filters = [
    { id: '', label: '全部' }, { id: 'running', label: '运行中', tone: 'success' },
    { id: 'stopped', label: '已停止' }, { id: 'paused', label: '暂停', tone: 'warn' },
    { id: 'attention', label: '需关注', tone: 'alert' }
  ];
  let containers = [];
  let destroyed = false;

  // 行操作：菜单 / 忙碌 / 删除确认 / 选中容器（Task 7 侧栏使用）
  let menu = null; // { x, y, container }
  let busyId = '';
  let actionNotice = '';
  let noticeTimer = null;
  let removeTarget = null;
  let removeForce = false;
  let showRemoveConfirm = false;
  export let selectedContainerId = '';
  let selectedSummary = null;
  export let selectedDetail = null;
  let detailError = '';

  // 资源 Tab：containers | images | networks | volumes
  let resourceKind = 'containers';
  let resourceRows = [];
  let searchQueries = { containers: '', images: '', networks: '', volumes: '' };
  let resourceToken = 0; // 使过期的列表结果失效
  let inspectToken = 0; // 使过期的 Inspect 结果失效
  let selectedResourceKey = '';
  let selectedResourceRow = null;
  let selectedResourceDetail = null;
  let resourceDetailError = '';
  let resRemoveTarget = null; // { kind, row }
  let resRemoveForce = false;
  let showResRemoveConfirm = false;
  let resBusyKey = '';

  const detailSize = paneSize('dockerDetail', DEFAULT_DOCKER_DETAIL_WIDTH, MIN_DOCKER_DETAIL_WIDTH, MAX_DOCKER_DETAIL_WIDTH);
  $: detailWidth = $detailSize;
  let dockerMainEl = null;
  $: detailResize = {
    value:detailWidth, reverse:true, reset:DEFAULT_DOCKER_DETAIL_WIDTH,
    min:MIN_DOCKER_DETAIL_WIDTH, max:MAX_DOCKER_DETAIL_WIDTH,
    measure:handle => handle.parentElement.getBoundingClientRect().width,
    set:next => detailSize.set(clampDockerDetailWidth(next,dockerMainEl?.clientWidth)),
    onReset:detailSize.set
  };

  $: connected = status === 'connected';
  $: transportLabel = dockerTransportLabel(connection);
  $: searchQuery = searchQueries[resourceKind] ?? '';
  $: searched = filterContainersByQuery(containers, searchQueries.containers);
  $: statuses = filters.map(item => ({ ...item, count: searched.filter(row => containerGroup(row, item.id)).length }));
  $: rows = sortContainers(searched.filter(row => containerGroup(row, group)), sort);
  $: {
    clearInterval(timer);
    if (active && connected && resourceKind === 'containers' && interval) {
      timer = setInterval(() => {
        if (!document.hidden && !busyId && !loading && !menu && !showRemoveConfirm) refreshContainers();
      }, interval * 1000);
    }
  }
  $: visibleResourceRows = filterResourceRows(
    resourceKind,
    resourceRows,
    searchQueries[resourceKind] ?? ''
  );
  $: cliFallback = usedCliFallback(containers);

  function bindings() {
    return window.wailsBindings || {};
  }

  function errText(error) {
    return String(error?.message || error || '未知错误');
  }

  async function connect() {
    const { ConnectDocker } = bindings();
    if (typeof ConnectDocker !== 'function') {
      status = 'error';
      errorMessage = 'Docker 连接功能不可用';
      onStatus(false, errorMessage);
      return;
    }
    status = 'connecting';
    errorMessage = '';
    try {
      await ConnectDocker(sessionId, connection);
      if (destroyed) return;
      status = 'connected';
      onStatus(true, '');
      await tick();
      await refresh();
    } catch (error) {
      if (destroyed) return;
      status = 'error';
      errorMessage = errText(error);
      containers = [];
      onStatus(false, errorMessage);
    }
  }

  const LIST_METHODS = {
    images: 'ListDockerImages',
    networks: 'ListDockerNetworks',
    volumes: 'ListDockerVolumes'
  };
  const INSPECT_METHODS = {
    images: 'InspectDockerImage',
    networks: 'InspectDockerNetwork',
    volumes: 'InspectDockerVolume'
  };
  const REMOVE_METHODS = {
    images: 'RemoveDockerImage',
    networks: 'RemoveDockerNetwork',
    volumes: 'RemoveDockerVolume'
  };

  /** 刷新当前 Tab 的列表。 */
  async function refresh() {
    if (resourceKind === 'containers') return refreshContainers();
    return refreshResources();
  }

  async function refreshResources() {
    const kind = resourceKind;
    const list = bindings()[LIST_METHODS[kind]];
    if (!connected || typeof list !== 'function') return;
    const token = ++resourceToken;
    loading = true;
    try {
      const result = await list(sessionId);
      if (destroyed || token !== resourceToken) return;
      resourceRows = Array.isArray(result) ? result : [];
      errorMessage = '';
    } catch (error) {
      if (destroyed || token !== resourceToken) return;
      errorMessage = errText(error);
    } finally {
      if (token === resourceToken) loading = false;
    }
  }

  function clearResourceSelection() {
    inspectToken += 1; // 丢弃进行中的 Inspect
    selectedResourceKey = '';
    selectedResourceRow = null;
    selectedResourceDetail = null;
    resourceDetailError = '';
  }

  async function switchTab(kind) {
    if (kind === resourceKind) return;
    closeMenu();
    closeDetail();
    clearResourceSelection();
    resourceToken += 1; // 丢弃上一个 Tab 进行中的列表请求
    resourceKind = kind;
    resourceRows = [];
    errorMessage = '';
    actionNotice = '';
    loading = false;
    if (connected) await refresh();
  }

  function resourceId(kind, row) {
    return kind === 'volumes' ? String(row?.Name ?? '') : String(row?.ID ?? '');
  }

  function resourceLabel(kind, row) {
    if (!row) return '';
    if (kind === 'images') {
      const tags = imageDisplayTags(row);
      return tags !== '<none>' ? tags : String(row.ID ?? '').slice(0, 12);
    }
    if (kind === 'networks') return row.Name || String(row.ID ?? '').slice(0, 12);
    return row.Name || '';
  }

  async function openResourceDetail(row) {
    const kind = resourceKind;
    const key = resourceRowKey(kind, row);
    const id = resourceId(kind, row);
    if (!key || !id) return;
    const token = ++inspectToken;
    selectedResourceKey = key;
    selectedResourceRow = row;
    selectedResourceDetail = null;
    resourceDetailError = '';
    const inspect = bindings()[INSPECT_METHODS[kind]];
    if (typeof inspect !== 'function') {
      selectedResourceDetail = row;
      return;
    }
    try {
      const detail = await inspect(sessionId, id);
      if (destroyed || token !== inspectToken || selectedResourceKey !== key) return;
      selectedResourceDetail = detail || row;
    } catch (error) {
      if (destroyed || token !== inspectToken || selectedResourceKey !== key) return;
      // Inspect 失败：退回列表行字段，并提示原因
      selectedResourceDetail = row;
      resourceDetailError = errText(error);
    }
  }

  function closeResourceDetail() {
    clearResourceSelection();
  }

  function askRemoveResource(row) {
    resRemoveTarget = { kind: resourceKind, row };
    resRemoveForce = false;
    showResRemoveConfirm = true;
  }

  function cancelResourceRemove() {
    showResRemoveConfirm = false;
    resRemoveTarget = null;
    resRemoveForce = false;
  }

  async function confirmResourceRemove() {
    const target = resRemoveTarget;
    const force = resRemoveForce;
    showResRemoveConfirm = false;
    resRemoveTarget = null;
    resRemoveForce = false;
    if (!target) return;
    const { kind, row } = target;
    const remove = bindings()[REMOVE_METHODS[kind]];
    const id = resourceId(kind, row);
    if (!id || typeof remove !== 'function') {
      errorMessage = 'Docker 操作功能不可用';
      return;
    }
    const key = resourceRowKey(kind, row);
    resBusyKey = key;
    errorMessage = '';
    try {
      if (kind === 'images') await remove(sessionId, id, force);
      else await remove(sessionId, id);
      if (destroyed) return;
      if (kind === resourceKind) {
        if (selectedResourceKey === key) clearResourceSelection();
        flashNotice(`${resourceLabel(kind, row)} 已删除`);
        await refreshResources();
      }
    } catch (error) {
      if (destroyed) return;
      errorMessage = errText(error);
    } finally {
      resBusyKey = '';
    }
  }

  async function refreshContainers() {
    const { ListDockerContainers } = bindings();
    if (!connected || resourceKind !== 'containers' || typeof ListDockerContainers !== 'function') return;
    const token = ++resourceToken;
    loading = true;
    try {
      // 状态分组使用同一份容器列表，切换无需再请求。
      const list = await ListDockerContainers(sessionId, true);
      if (destroyed || token !== resourceToken) return;
      if (list != null && !Array.isArray(list)) throw new Error('Docker 返回的容器列表格式异常');
      refreshedAt = new Date().toLocaleTimeString('zh-CN', { hour12: false });
      containers = Array.isArray(list) ? list : [];
      errorMessage = '';
      return containers;
    } catch (error) {
      if (destroyed || token !== resourceToken) return;
      errorMessage = errText(error);
    } finally {
      if (token === resourceToken) loading = false;
    }
  }

  function containerLabel(container) {
    return containerField(container, 'Name') || String(containerField(container, 'ID')).slice(0, 12) || '';
  }

  function flashNotice(text) {
    actionNotice = text;
    if (noticeTimer) clearTimeout(noticeTimer);
    noticeTimer = setTimeout(() => {
      actionNotice = '';
    }, 2500);
  }

  function openMenu(event, container) {
    const point = resolveContextMenuPoint(event, { menuWidth: 140, menuHeight: 190 });
    menu = { x: point.x, y: point.y, container };
  }

  function openMenuFromButton(event, container) {
    const rect = event.currentTarget.getBoundingClientRect();
    openMenu(
      {
        clientX: rect.right - 140,
        clientY: rect.bottom + 2,
        preventDefault: () => event.preventDefault(),
        stopPropagation: () => event.stopPropagation()
      },
      container
    );
  }

  function closeMenu() {
    menu = null;
  }

  async function showLogs(container) {
    if (selectedContainerId !== containerKey(container)) openDetail(container);
    await tick();
    inspector?.openLogs();
  }

  async function openDetail(container) {
    const id = containerKey(container);
    if (!id) return;
    const token = ++inspectToken;
    const isCurrent = () => !destroyed && token === inspectToken && selectedContainerId === id;
    selectedContainerId = id;
    selectedSummary = container;
    selectedDetail = null;
    detailError = '';
    onSelect(id, null);
    const { InspectDockerContainer } = bindings();
    if (typeof InspectDockerContainer !== 'function') {
      detailError = '容器详情功能不可用';
      return;
    }
    try {
      const detail = await inspectContainerWithRefresh(
        id, target => InspectDockerContainer(sessionId, target), refreshContainers, isCurrent
      );
      if (!isCurrent()) return;
      if (!detail) {
        closeDetail();
        flashNotice(`容器 ${containerLabel(container)} 已不存在，已刷新列表。`);
        return;
      }
      selectedDetail = detail;
      onSelect(id, selectedDetail);
    } catch (error) {
      if (!isCurrent()) return;
      detailError = errText(error);
    }
  }

  export function closeDetail() {
    inspectToken += 1;
    selectedContainerId = '';
    selectedSummary = null;
    selectedDetail = null;
    detailError = '';
    onSelect('', null);
  }

  async function runAction(actionId, container, extra) {
    const id = containerKey(container);
    const methodName = {
      start: 'StartDockerContainer',
      stop: 'StopDockerContainer',
      restart: 'RestartDockerContainer',
      remove: 'RemoveDockerContainer'
    }[actionId];
    const method = bindings()[methodName];
    if (!id || typeof method !== 'function') {
      errorMessage = 'Docker 操作功能不可用';
      return false;
    }
    busyId = id;
    errorMessage = '';
    try {
      if (actionId === 'remove') await method(sessionId, id, Boolean(extra));
      else await method(sessionId, id);
      if (destroyed) return true;
      if (actionId === 'remove' && selectedContainerId === id) closeDetail();
      flashNotice(`${containerLabel(container)} ${actionSuccessLabel(actionId)}`);
      await refresh();
      return true;
    } catch (error) {
      if (destroyed) return false;
      errorMessage = errText(error);
      if (actionId === 'remove' && !extra && isStillRunningError(error)) {
        // 删除失败且容器仍在运行：二次确认强制删除
        removeTarget = container;
        removeForce = true;
        showRemoveConfirm = true;
      }
      return false;
    } finally {
      busyId = '';
    }
  }

  function handleMenuAction(actionId) {
    const container = menu?.container;
    closeMenu();
    if (!container) return;
    if (actionId === 'detail') {
      openDetail(container);
    } else if (actionId === 'remove') {
      removeTarget = container;
      removeForce = false;
      showRemoveConfirm = true;
    } else if (actionId === 'exec') {
      onExec({ containerId: containerKey(container), containerName: containerLabel(container) });
    } else {
      runAction(actionId, container);
    }
  }

  function cancelRemove() {
    showRemoveConfirm = false;
    removeTarget = null;
    removeForce = false;
  }

  async function confirmRemove() {
    const target = removeTarget;
    const force = removeForce;
    showRemoveConfirm = false;
    removeTarget = null;
    removeForce = false;
    if (target) await runAction('remove', target, force);
  }

  $: resourceTabLabel = DOCKER_RESOURCE_TABS.find((tab) => tab.id === resourceKind)?.label || '';
  $: resRemoveCopy = removeResourceConfirmCopy(
    resRemoveTarget?.kind || 'images',
    resRemoveTarget ? resourceLabel(resRemoveTarget.kind, resRemoveTarget.row) : '',
    resRemoveForce
  );
  $: menuItems = menu ? containerActionMenu(menu.container) : [];
  $: removeCopy = removeConfirmCopy(removeTarget ? containerLabel(removeTarget) : '', removeForce);

  onMount(() => {
    connect();
    return () => {
      destroyed = true;
      clearInterval(timer);
      if (noticeTimer) clearTimeout(noticeTimer);
    };
  });
</script>

<svelte:window
  on:click={closeMenu}
  on:keydown={(event) => {
    if (event.key === 'Escape') closeMenu();
  }}
/>

<div class="docker-workspace">
  <div class="docker-toolbar">
    <div class="docker-title">
      <span class="docker-name">{connection?.name || 'Docker'}</span>
      <span class="docker-badge">{transportLabel}</span>
      {#if cliFallback}
        <span class="docker-hint">CLI 回退</span>
      {/if}
    </div>
    <div class="docker-actions">
      {#if resourceKind === 'containers'}
        <select aria-label="容器列表自动刷新" bind:value={interval}>
          <option value={0}>手动刷新</option>
          {#each [5, 15, 30, 60] as seconds}<option value={seconds}>每 {seconds} 秒</option>{/each}
        </select>
      {/if}
      <input
        type="search"
        class="docker-search"
        placeholder={resourceKind === 'containers'
          ? '搜索容器…'
          : resourceKind === 'images'
            ? '搜索镜像…'
            : resourceKind === 'networks'
              ? '搜索网络…'
              : '搜索卷…'}
        value={searchQuery}
        disabled={!connected}
        on:input={(event) => {
          searchQueries = { ...searchQueries, [resourceKind]: event.currentTarget.value };
        }}
      />
      <button
        type="button"
        class="docker-btn"
        disabled={status === 'connecting' || loading}
        on:click={() => (connected ? refresh() : connect())}
      >
        {connected ? (loading ? '刷新中…' : '刷新') : '重新连接'}
      </button>
    </div>
  </div>

  <div class="docker-resource-tabs" role="tablist" aria-label="Docker 资源">
    {#each DOCKER_RESOURCE_TABS as tab (tab.id)}
      <button
        type="button"
        role="tab"
        class="docker-resource-tab"
        class:is-active={resourceKind === tab.id}
        aria-selected={resourceKind === tab.id}
        on:click={() => switchTab(tab.id)}
      >{tab.label}</button>
    {/each}
  </div>

  {#if connected && resourceKind === 'containers'}
    <div class="container-tools">
      <StatusFilters label="容器状态" items={statuses} bind:value={group} />
      <span class="refresh-time">{refreshedAt ? '更新于 ' + refreshedAt : ''}</span>
      <select aria-label="容器排序" bind:value={sort}>
        <option value="">默认顺序</option><option value="name">名称升序</option>
        <option value="newest">最新创建</option><option value="image">按镜像</option>
      </select>
    </div>
  {/if}
  <div class="docker-main" bind:this={dockerMainEl}>
  <div class="docker-body">
    {#if status === 'connecting' || status === 'idle'}
      <div class="docker-empty" role="status">
        <p class="kicker">容器</p>
        <h2>正在连接 Docker…</h2>
      </div>
    {:else if status === 'error'}
      <div class="docker-empty" role="alert">
        <p class="kicker">容器</p>
        <h2>未连接到 Docker</h2>
        <p class="detail">{errorMessage}</p>
      </div>
    {:else if resourceKind !== 'containers'}
      {#if errorMessage}<div class="docker-banner docker-error">{errorMessage}</div>{/if}
      {#if actionNotice}<div class="docker-banner docker-notice" role="status">{actionNotice}</div>{/if}
      {#if resourceRows.length === 0}
        <div class="docker-empty" role="status">
          <p class="kicker">{resourceTabLabel}</p>
          <h2>{loading ? '加载中…' : `没有${resourceTabLabel}`}</h2>
          {#if !loading}<p class="detail">该 Docker 引擎上还没有{resourceTabLabel}。</p>{/if}
        </div>
      {:else if visibleResourceRows.length === 0 && searchQuery.trim()}
        <div class="docker-empty" role="status">
          <p class="kicker">{resourceTabLabel}</p>
          <h2>没有匹配的{resourceTabLabel}</h2>
          <p class="detail">试试其他关键词。</p>
        </div>
      {:else}
        <div class="docker-table-wrap">
          <table class="docker-table">
            <thead>
              <tr>
                {#if resourceKind === 'images'}
                  <th>标签</th><th>ID</th><th>大小</th><th>创建时间</th>
                {:else if resourceKind === 'networks'}
                  <th>名称</th><th>ID</th><th>驱动</th><th>范围</th>
                {:else}
                  <th>名称</th><th>驱动</th><th>挂载点</th><th>创建时间</th>
                {/if}
                <th class="docker-col-actions">操作</th>
              </tr>
            </thead>
            <tbody>
              {#each visibleResourceRows as row (resourceRowKey(resourceKind, row))}
                <tr
                  class:docker-row--selected={selectedResourceKey !== '' && selectedResourceKey === resourceRowKey(resourceKind, row)}
                  class:docker-row--busy={resBusyKey !== '' && resBusyKey === resourceRowKey(resourceKind, row)}
                  on:click={() => openResourceDetail(row)}
                >
                  {#if resourceKind === 'images'}
                    <td class="docker-cell-name" title={imageDisplayTags(row)}>{imageDisplayTags(row)}</td>
                    <td class="docker-mono">{String(row.ID ?? '').replace(/^sha256:/, '').slice(0, 12) || '-'}</td>
                    <td>{formatDockerSize(row.Size)}</td>
                    <td>{formatContainerCreated(row.Created)}</td>
                  {:else if resourceKind === 'networks'}
                    <td class="docker-cell-name">{row.Name || '-'}</td>
                    <td class="docker-mono">{String(row.ID ?? '').slice(0, 12) || '-'}</td>
                    <td>{row.Driver || '-'}</td>
                    <td>{row.Scope || '-'}</td>
                  {:else}
                    <td class="docker-cell-name">{row.Name || '-'}</td>
                    <td>{row.Driver || '-'}</td>
                    <td class="docker-mono" title={row.Mountpoint || ''}>{row.Mountpoint || '-'}</td>
                    <td>{formatContainerCreated(row.Created)}</td>
                  {/if}
                  <td class="docker-col-actions">
                    <button
                      type="button"
                      class="docker-res-delete"
                      title="删除"
                      aria-label="删除"
                      disabled={resBusyKey !== '' && resBusyKey === resourceRowKey(resourceKind, row)}
                      on:click|stopPropagation={() => askRemoveResource(row)}
                    >删除</button>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    {:else if rows.length === 0}
      {#if actionNotice}<div class="docker-banner docker-notice" role="status">{actionNotice}</div>{/if}
      <div class="docker-empty" role="status">
        <p class="kicker">容器</p>
        <h2>{loading ? '正在读取容器…' : containers.length ? '没有符合条件的容器' : '没有容器'}</h2>
        {#if !loading && (group || searchQueries.containers)}
          <button class="docker-btn" on:click={() => { group = ''; searchQueries.containers = ''; }}>清除筛选</button>
        {/if}
        {#if errorMessage}<p class="detail docker-error">{errorMessage}</p>{/if}
      </div>
    {:else}
      {#if errorMessage}<div class="docker-banner docker-error">{errorMessage}</div>{/if}
      {#if actionNotice}<div class="docker-banner docker-notice" role="status">{actionNotice}</div>{/if}
      <div class="docker-table-wrap">
        <table class="docker-table">
          <thead>
            <tr>
              <th>名称</th>
              <th>镜像</th>
              <th>状态</th>
              <th>端口</th>
              <th>ID</th>
              <th>创建时间</th>
              <th class="docker-col-actions">操作</th>
            </tr>
          </thead>
          <tbody>
            {#each rows as container (containerKey(container))}
              <tr
                class:docker-row--selected={selectedContainerId !== '' && selectedContainerId === containerKey(container)}
                class:docker-row--busy={busyId !== '' && busyId === containerKey(container)}
                on:click={() => openDetail(container)}
                on:contextmenu={(event) => openMenu(event, container)}
              >
                <td class="docker-cell-name">
                  <span class="ops-status-dot docker-dot" class:docker-dot--up={containerGroup(container,'running')}
                    class:paused={containerGroup(container,'paused')} class:problem={containerAttention(container)}></span>
                  {containerField(container, 'Name') || '-'}
                </td>
                <td>{containerField(container, 'Image') || '-'}</td>
                <td class:attention={containerAttention(container)} title={containerField(container, 'Status')}>{containerField(container, 'Status') || '-'}</td>
                <td class="docker-mono">{containerField(container, 'Ports') || '-'}</td>
                <td class="docker-mono">{String(containerField(container, 'ID')).slice(0, 12) || '-'}</td>
                <td>{formatContainerCreated(containerField(container, 'Created'))}</td>
                <td class="docker-col-actions quick">
                  <button class="logs-link" on:click|stopPropagation={() => showLogs(container)}>日志</button>
                  <button
                    type="button"
                    class="docker-more"
                    title="容器操作"
                    aria-label="容器操作"
                    aria-haspopup="menu"
                    disabled={busyId !== '' && busyId === containerKey(container)}
                    on:click|stopPropagation={(event) => openMenuFromButton(event, container)}
                  >⋯</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
  {#if connected && resourceKind !== 'containers' && selectedResourceKey}
    <div
      class="docker-detail-shell"
      style={`width: ${detailWidth}px;`}
    >
      <div
        class="docker-detail-resizer ops-split-handle ops-split-handle-col"
        role="separator" tabindex="0" aria-orientation="vertical" aria-label="调整详情栏宽度"
        aria-valuenow={detailWidth} aria-valuemin={MIN_DOCKER_DETAIL_WIDTH} aria-valuemax={MAX_DOCKER_DETAIL_WIDTH}
        title="拖动调整详情栏宽度，双击还原" use:resizePane={detailResize}
      ></div>
      {#key selectedResourceKey}
        <DockerResourceDetail
          kind={resourceKind}
          title={resourceLabel(resourceKind, selectedResourceRow)}
          detail={selectedResourceDetail}
          detailError={resourceDetailError}
          onClose={closeResourceDetail}
        />
      {/key}
    </div>
  {:else if connected && resourceKind === 'containers' && selectedContainerId}
    <!-- key：切换容器时销毁旧侧栏（onDestroy 内 StopLogs），再挂载新的 -->
    <div
      class="docker-detail-shell"
      style={`width: ${detailWidth}px;`}
    >
      <div
        class="docker-detail-resizer ops-split-handle ops-split-handle-col"
        role="separator" tabindex="0" aria-orientation="vertical" aria-label="调整详情栏宽度"
        aria-valuenow={detailWidth} aria-valuemin={MIN_DOCKER_DETAIL_WIDTH} aria-valuemax={MAX_DOCKER_DETAIL_WIDTH}
        title="拖动调整详情栏宽度，双击还原" use:resizePane={detailResize}
      ></div>
      {#key selectedContainerId}
        <DockerContainerDetail
          bind:this={inspector}
          {sessionId}
          containerId={selectedContainerId}
          containerName={containerField(selectedSummary, 'Name')}
          onRetry={() => openDetail(selectedSummary)}
          detail={selectedDetail}
          {detailError}
          onClose={closeDetail}
          onExec={() => onExec({
            containerId: selectedContainerId,
            containerName: containerField(selectedDetail, 'Name') || String(selectedContainerId).slice(0, 12)
          })}
        />
      {/key}
    </div>
  {/if}
  </div>
</div>

{#if menu}
  <div
    class="docker-menu ops-flyout fixed z-[80] rounded-xl text-xs py-1"
    style={`left: ${menu.x}px; top: ${menu.y}px; width: 140px;`}
    use:portalToBody
    on:mousedown|stopPropagation
  >
    {#each menuItems as item (item.id)}
      <button
        type="button"
        class="docker-menu-item"
        class:is-danger={item.danger}
        disabled={item.disabled}
        on:click|stopPropagation={() => handleMenuAction(item.id)}
      >{item.label}</button>
    {/each}
  </div>
{/if}

<ConfirmDialog
  bind:isOpen={showRemoveConfirm}
  title={removeCopy.title}
  message={removeCopy.message}
  type="danger"
  confirmText={removeCopy.confirmText}
  cancelText="取消"
  onConfirm={confirmRemove}
  onCancel={cancelRemove}
>
  <label class="docker-force">
    <input type="checkbox" bind:checked={removeForce} />
    强制删除（容器运行中也会被终止）
  </label>
</ConfirmDialog>

<ConfirmDialog
  bind:isOpen={showResRemoveConfirm}
  title={resRemoveCopy.title}
  message={resRemoveCopy.message}
  type="danger"
  confirmText={resRemoveCopy.confirmLabel}
  cancelText={resRemoveCopy.cancelLabel}
  onConfirm={confirmResourceRemove}
  onCancel={cancelResourceRemove}
>
  {#if resRemoveTarget?.kind === 'images'}
    <label class="docker-force">
      <input type="checkbox" bind:checked={resRemoveForce} />
      强制删除（镜像被引用时也尝试删除）
    </label>
  {/if}
</ConfirmDialog>

<style>
  .docker-workspace {
    height: 100%;
    display: flex;
    flex-direction: column;
    min-height: 0;
    color: var(--text-primary);
  }

  .docker-toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--glass-border);
  }

  .docker-title {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }

  .docker-name {
    font-size: 14px;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .docker-badge {
    flex-shrink: 0;
    padding: 1px 8px;
    border-radius: 999px;
    border: 1px solid var(--glass-border);
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.06em;
    color: var(--ops-signal);
    font-family: var(--terminal-font-family);
  }

  .docker-hint {
    font-size: 10px;
    color: var(--text-secondary);
  }

  .docker-actions {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-shrink: 0;
  }

  .docker-toolbar, .docker-actions { flex-wrap:wrap; }
  .docker-actions { max-width:100%; gap:8px; }
  .docker-workspace { background:var(--bg-secondary); overflow:hidden; container: engine / inline-size; }
  .container-tools { display:flex; align-items:center; flex-wrap:wrap; gap:8px; padding:8px 14px; background:var(--bg-tertiary); border-bottom:1px solid var(--border-primary); }
  .docker-workspace select { color:var(--text-primary); font-size:12px; background:var(--bg-input); padding:5px 6px; border-radius:5px; border:1px solid var(--border-primary); }
  .refresh-time { margin-left:auto; font-size:11px; font-variant-numeric:tabular-nums; color:var(--text-secondary); }
  .docker-table .attention { color:var(--ops-alert); }
  .docker-table .quick { position:sticky; right:0; background:var(--bg-secondary); border-left:1px solid var(--border-primary); }
  .logs-link { font-size:12px; color:var(--accent-hover); cursor:pointer; margin-right:5px; }
  .logs-link:hover { text-decoration:underline; }
  @container engine (max-width:630px) {
    .docker-main .docker-detail-shell { width:100% !important; max-width:100%; }
    .docker-main:has(.docker-detail-shell) .docker-body { display:none; }
    .docker-detail-resizer { display:none; }
    .docker-actions .docker-search { width:120px; flex:1; }
  }

  .docker-search {
    appearance: none;
    width: 180px;
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--glass-border);
    border-radius: 10px;
    background: var(--glass-bg);
    color: var(--text-primary);
    font: inherit;
    font-size: 12px;
  }

  .docker-search::placeholder {
    color: var(--text-secondary);
  }

  .docker-search:disabled {
    cursor: not-allowed;
    opacity: 0.5;
  }

  .docker-search:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 2px;
  }

  .docker-btn {
    appearance: none;
    cursor: pointer;
    font: inherit;
    font-size: 12px;
    font-weight: 600;
    min-height: 30px;
    padding: 0 14px;
    border-radius: 10px;
    border: 1px solid var(--glass-border);
    background: var(--glass-bg);
    color: var(--text-primary);
    box-shadow: var(--shadow-glass);
    transition: border-color var(--trans-fast), color var(--trans-fast);
  }

  .docker-btn:hover:not(:disabled) {
    border-color: var(--ops-signal);
    color: var(--ops-signal);
  }

  .docker-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .docker-btn:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 2px;
  }

  .docker-resource-tabs {
    display: flex;
    gap: 4px;
    padding: 6px 14px 0;
    border-bottom: 1px solid var(--glass-border);
  }

  .docker-resource-tab {
    appearance: none;
    cursor: pointer;
    font: inherit;
    font-size: 12px;
    font-weight: 600;
    padding: 6px 14px;
    border: 0;
    border-bottom: 2px solid transparent;
    background: transparent;
    color: var(--text-secondary);
  }

  .docker-resource-tab:hover {
    color: var(--text-primary);
  }

  .docker-resource-tab.is-active {
    color: var(--ops-signal);
    border-bottom-color: var(--ops-signal);
  }

  .docker-resource-tab:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }

  .docker-res-delete {
    appearance: none;
    cursor: pointer;
    font: inherit;
    font-size: 11px;
    padding: 2px 8px;
    border-radius: 8px;
    border: 1px solid transparent;
    background: transparent;
    color: var(--ops-alert);
  }

  .docker-res-delete:hover:not(:disabled) {
    border-color: var(--glass-border);
    background: var(--glass-bg);
  }

  .docker-res-delete:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }

  .docker-main {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: row;
  }

  .docker-detail-shell {
    flex-shrink: 0;
    max-width: max(320px, 55%);
    display: flex;
    flex-direction: row;
    min-width: 0;
    min-height: 0;
    border-left: 1px solid var(--glass-border);
    background: var(--glass-bg-strong);
  }

  .docker-body {
    flex: 1;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .docker-empty {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 32px;
    text-align: center;
  }

  .kicker {
    margin: 0;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--ops-signal);
    font-family: var(--terminal-font-family);
  }

  h2 {
    margin: 0;
    font-size: 20px;
    letter-spacing: -0.03em;
  }

  .detail {
    margin: 0;
    max-width: 480px;
    font-size: 13px;
    color: var(--text-secondary);
    word-break: break-word;
  }

  .docker-error {
    color: var(--ops-danger, #ef4444);
  }

  .docker-banner {
    padding: 6px 14px;
    font-size: 12px;
    border-bottom: 1px solid var(--glass-border);
  }

  .docker-table-wrap {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }

  .docker-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12px;
  }

  .docker-table th {
    position: sticky;
    top: 0;
    z-index: 1;
    text-align: left;
    padding: 8px 14px;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.04em;
    color: var(--text-secondary);
    background: var(--glass-bg-strong);
    border-bottom: 1px solid var(--glass-border);
  }

  .docker-table td {
    padding: 7px 14px;
    border-bottom: 1px solid var(--glass-border);
    max-width: 280px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .docker-table tbody tr:hover {
    background: var(--glass-bg);
  }

  .docker-cell-name {
    font-weight: 600;
  }

  .docker-dot {
    display: inline-block;
    margin-right: 8px;
    background: var(--text-secondary);
    opacity: 0.5;
  }

  .docker-dot--up {
    background: var(--ops-success);
    opacity: 1;
  }

  .docker-dot.paused { background:var(--ops-warn); opacity:1; }
  .docker-dot.problem { background:var(--ops-alert); opacity:1; }
  .docker-table th.docker-col-actions { right:0; z-index:2; background:var(--bg-secondary); }
  .docker-mono {
    font-family: var(--terminal-font-family);
  }

  .docker-table tbody tr {
    cursor: pointer;
  }

  .docker-row--selected {
    background: color-mix(in srgb, var(--ops-signal) 12%, transparent);
  }

  .docker-row--busy {
    opacity: 0.55;
    pointer-events: none;
  }

  .docker-notice {
    color: var(--ops-signal);
  }

  .docker-col-actions {
    width: 56px;
    text-align: center !important;
  }

  .docker-more {
    appearance: none;
    cursor: pointer;
    font: inherit;
    font-size: 16px;
    line-height: 1;
    width: 28px;
    height: 24px;
    border-radius: 8px;
    border: 1px solid transparent;
    background: transparent;
    color: var(--text-secondary);
  }

  .docker-more:hover:not(:disabled) {
    border-color: var(--glass-border);
    color: var(--text-primary);
    background: var(--glass-bg);
  }

  .docker-more:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 1px;
  }

  .docker-menu {
    pointer-events: auto;
    color: var(--text-primary);
  }

  .docker-menu-item {
    display: block;
    width: 100%;
    min-height: 30px;
    text-align: left;
    padding: 5px 12px;
    color: var(--text-primary);
    background: transparent;
    border: 0;
    cursor: pointer;
  }

  .docker-menu-item:hover:not(:disabled) {
    background: color-mix(in srgb, var(--ops-signal) 16%, transparent);
  }

  .docker-menu-item:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }

  .docker-menu-item.is-danger {
    color: var(--ops-alert);
  }

  .docker-force {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 12px;
    color: var(--text-secondary);
    cursor: pointer;
  }
</style>
