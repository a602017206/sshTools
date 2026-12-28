<script>
  import { onDestroy, onMount } from 'svelte';
  import {
    GetJDBCAgentLogTail,
    GetJDBCAgentStatus,
    GetJDBCRuntimeStatus,
    ImportJDBCDriverPackage,
    ImportJDBCRuntimeArchive,
    InstallJDBCDriver,
    InstallJDBCManagedRuntime,
    ListJDBCDrivers,
    RemoveJDBCDriver,
    RestartJDBCAgent,
    SelectJDBCDriverPackage,
    SelectJDBCJavaExecutable,
    SelectJDBCRuntimeArchive,
    SetJDBCRuntimeMode,
    ValidateJDBCDriver
  } from '../../wailsjs/go/main/App.js';
  import { jdbcProfileActionState } from '../lib/jdbcDriverProfileState.js';
  import { jdbcDriverRemovalConfirmation } from '../lib/jdbcDriverRemovalState.js';
  import { filterDrivers, visibleDriver } from '../lib/jdbcDriverCatalog.js';
  import CopyValue from './ui/CopyValue.svelte';
  import { JDBC_DRIVER_CATEGORIES, categoryLabel } from '../lib/databaseTypeCatalog.js';
  import ConfirmDialog from './ui/ConfirmDialog.svelte';

  // 原生驱动只参与设置页展示和筛选，不写入 JDBC 清单。
  const mongo = { id: 'native-mongodb', name: 'MongoDB', category: 'document_cache_search', installed: true, builtin: true };
  const categories = [...JDBC_DRIVER_CATEGORIES, { id: mongo.category, label: '文档数据库' }];
  const driverStatus = driver => driver.builtin ? '已内置' : driver.installed ? '已安装' : '未安装';
  let drivers = [];
  let runtimeStatus = null;
  let agentStatus = null;
  let selectedDriverId = '';
  let selectedProfileId = '';
  let search = '';
  let filter = 'all';
  let categoryFilter = 'all';
  let isBusy = false;
  let activeTaskMessage = '';
  let errorMessage = '';
  let errorCode = '';
  let errorProfile = null;
  let rawError = '';
  let showRawError = false;
  let resourcePath = '';
  let statusTimer = null;
  let statusPollError = '';
  const statusPollInterval = 2000;
  let showAgentLog = false;
  let agentLog = null;
  let agentLogBusy = false;
  let agentLogError = '';
  let agentLogCopyStatus = '';
  let pendingRemoval = null;

  $: filteredDrivers = filterDrivers(drivers, search, filter, categoryFilter);

  $: categoryCounts = categories.reduce((acc, category) => {
    if (category.id === 'all') {
      acc[category.id] = drivers.length;
      return acc;
    }
    acc[category.id] = drivers.filter(
      (driver) => String(driver.category || 'relational').toLowerCase() === category.id
    ).length;
    return acc;
  }, {});

  $: selectedDriver = visibleDriver(filteredDrivers, selectedDriverId);

  $: profiles = selectedDriver?.profiles || [];
  $: selectedProfile =
    profiles.find((profile) => selectedDriverId === selectedDriver?.id && profile.id === selectedProfileId) ||
    profiles.find((profile) => profile.version === selectedDriver?.recommendedVersion) ||
    profiles[0] ||
    null;
  $: selectedProfileActions = jdbcProfileActionState({
    profileInstalled: selectedProfile?.installed
  });

  $: agentStatusLabel = activeTaskMessage ? activeTaskMessage : agentStateLabel(agentStatus?.state);

  onMount(() => {
    loadData();
    statusTimer = setInterval(pollJDBCStatus, statusPollInterval);
  });

  onDestroy(() => {
    if (statusTimer) clearInterval(statusTimer);
  });

  async function pollJDBCStatus() {
    if (typeof document !== 'undefined' && document.hidden) return;
    try {
      const [runtime, agent] = await Promise.all([GetJDBCRuntimeStatus(), GetJDBCAgentStatus()]);
      runtimeStatus = runtime;
      agentStatus = agent;
      statusPollError = '';
    } catch (error) {
      statusPollError = error?.message || String(error);
    }
  }

  async function loadData() {
    await runTask('正在刷新驱动状态', async () => {
      const [driverList, runtime, agent] = await Promise.all([
        ListJDBCDrivers(),
        GetJDBCRuntimeStatus(),
        GetJDBCAgentStatus()
      ]);
      drivers = [...(driverList || []), mongo];
      runtimeStatus = runtime;
      agentStatus = agent;
      if (!selectedDriverId && drivers.length > 0) {
        selectedDriverId = drivers[0].id;
      }
    });
  }

  function clearFilters() {
    search = '';
    filter = 'all';
    categoryFilter = 'all';
  }

  function selectDriver(driver) {
    selectedDriverId = driver.id;
    selectedProfileId = '';
    errorMessage = '';
  }

  async function runTask(message, task) {
    const taskProfile = selectedProfile;
    isBusy = true;
    activeTaskMessage = message;
    errorMessage = '';
    errorCode = '';
    rawError = '';
    showRawError = false;
    resourcePath = '';
    try {
      await task();
    } catch (error) {
      rawError = error?.message || String(error);
      errorProfile = taskProfile;
      errorCode = parseJDBCErrorCode(rawError);
      errorMessage = jdbcErrorLabel(errorCode);
    } finally {
      isBusy = false;
      activeTaskMessage = '';
    }
  }

  async function installSelected() {
    if (!selectedDriver || !selectedProfile) return;
    await runTask('正在安装推荐驱动', async () => {
      await InstallJDBCDriver(selectedDriver.id, selectedProfile.version);
      await loadData();
    });
  }

  async function importOfflinePackage() {
    const path = await SelectJDBCDriverPackage();
    if (!path) return;
    await runTask('正在导入离线驱动包', async () => {
      await ImportJDBCDriverPackage(path);
      await loadData();
    });
  }

  async function validateSelected() {
    if (!selectedDriver || !selectedProfile) return;
    await runTask('正在校验驱动文件', async () => {
      await ValidateJDBCDriver(selectedDriver.id, selectedProfile.version);
      activeTaskMessage = '校验完成';
    });
  }

  function removeSelected() {
    if (!selectedDriver || !selectedProfile) return;
    pendingRemoval = {
      driver: selectedDriver,
      profile: selectedProfile,
      confirmation: jdbcDriverRemovalConfirmation(selectedDriver, selectedProfile)
    };
  }

  function cancelRemoveSelected() {
    pendingRemoval = null;
  }

  async function confirmRemoveSelected() {
    const removal = pendingRemoval;
    pendingRemoval = null;
    if (!removal) return;
    await runTask('正在卸载驱动', async () => {
      await RemoveJDBCDriver(removal.driver.id, removal.profile.version);
      await loadData();
    });
  }

  async function restartAgent() {
    await runTask('正在重启 agent', async () => {
      try {
        await RestartJDBCAgent();
      } finally {
        agentStatus = await GetJDBCAgentStatus();
      }
    });
  }

  function parseJDBCErrorCode(message) {
    const knownCodes = [
      'RUNTIME_MISSING',
      'DRIVER_MISSING',
      'DRIVER_INVALID',
      'DRIVER_IN_USE',
      'AGENT_UNAVAILABLE',
      'DB_CONNECT_FAILED'
    ];
    const upper = String(message || '').toUpperCase();
    const exact = knownCodes.find((code) => upper.includes(code));
    if (exact) return exact;
    if (upper.includes('JAVA') || upper.includes('运行时') || upper.includes('JRE')) return 'RUNTIME_MISSING';
    return 'DB_CONNECT_FAILED';
  }

  function jdbcErrorLabel(code) {
    switch (code) {
      case 'RUNTIME_MISSING':
        return '未找到可用 Java 运行时';
      case 'DRIVER_MISSING':
        return '所需 JDBC 驱动尚未安装';
      case 'DRIVER_INVALID':
        return 'JDBC 驱动文件校验失败';
      case 'DRIVER_IN_USE':
        return '该 JDBC 驱动正在被已保存连接或活动会话使用';
      case 'AGENT_UNAVAILABLE':
        return 'JDBC agent 当前不可用';
      default:
        return '数据库连接失败';
    }
  }

  async function useManagedRuntime() {
    await runTask('正在安装托管 JRE', async () => {
      applyActivationResult(await InstallJDBCManagedRuntime());
    });
  }

  async function importRuntimeArchive() {
    const archivePath = await SelectJDBCRuntimeArchive();
    if (!archivePath) return;
    await runTask('正在导入 Java 运行时', async () => {
      applyActivationResult(await ImportJDBCRuntimeArchive(archivePath));
    });
  }

  async function chooseJavaRuntime() {
    const javaPath = await SelectJDBCJavaExecutable();
    if (!javaPath) return;
    await runTask('正在更新 Java 运行时', async () => {
      applyActivationResult(await SetJDBCRuntimeMode('system', javaPath));
    });
  }

  function applyActivationResult(result) {
    if (!result) return;
    runtimeStatus = result.runtime || runtimeStatus;
    agentStatus = result.agent || agentStatus;
  }

  async function openAgentLog() {
    showAgentLog = true;
    await refreshAgentLog();
  }

  function closeAgentLog() {
    showAgentLog = false;
    agentLogError = '';
    agentLogCopyStatus = '';
  }

  async function refreshAgentLog() {
    agentLogBusy = true;
    agentLogError = '';
    agentLogCopyStatus = '';
    try {
      agentLog = await GetJDBCAgentLogTail(65536);
    } catch (error) {
      agentLogError = error?.message || String(error);
    } finally {
      agentLogBusy = false;
    }
  }

  async function copyAgentLog() {
    if (!agentLog?.content) return;
    try {
      await navigator.clipboard.writeText(agentLog.content);
      agentLogCopyStatus = '已复制';
    } catch (error) {
      agentLogCopyStatus = '';
      agentLogError = `复制日志失败：${error?.message || String(error)}`;
    }
  }

  function formatLogSize(size) {
    if (!size) return '0 B';
    if (size < 1024) return `${size} B`;
    if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KiB`;
    return `${(size / (1024 * 1024)).toFixed(1)} MiB`;
  }

  function showResource(path) {
    resourcePath = path;
  }

  function runtimeLabel(kind) {
    switch (kind) {
      case 'managed':
        return '托管 JRE';
      case 'system':
        return '系统 Java';
      case 'missing':
        return '未配置';
      default:
        return '未知';
    }
  }

  function agentStateLabel(state) {
    switch (state) {
      case 'starting':
        return '启动中';
      case 'running':
        return '运行中';
      case 'failed':
        return '启动失败';
      case 'stopped':
        return '已停止';
      default:
        return '未知';
    }
  }
</script>

<div class="jdbc-manager">
  <header class="jdbc-manager__status">
    <div class="runtime-row">
      <div class="status-item">
        <strong>Java 环境</strong>
        <span>{runtimeLabel(runtimeStatus?.kind)}</span>
      </div>
      <div class="jdbc-manager__status-actions">
        <button type="button" class="jdbc-manager__button" disabled={isBusy} on:click={useManagedRuntime}>托管 JRE</button>
        <button type="button" class="jdbc-manager__button" disabled={isBusy} on:click={importRuntimeArchive}>导入 JRE</button>
        <button type="button" class="jdbc-manager__button" disabled={isBusy} on:click={chooseJavaRuntime}>系统 Java</button>
      </div>
    </div>
    <div class="runtime-row">
      <div class="status-item">
        <strong>JDBC Agent</strong>
        <span class="agent-state" class:running={agentStatus?.state === 'running' && !statusPollError}
          class:failed={agentStatus?.state === 'failed' || !!statusPollError}>
          {statusPollError ? '状态刷新失败' : agentStatusLabel}
        </span>
      </div>
      <div class="jdbc-manager__status-actions">
        <button type="button" class="jdbc-manager__button" on:click={openAgentLog}>查看日志</button>
        <button type="button" class="jdbc-manager__button" disabled={isBusy} on:click={loadData}>刷新</button>
        <button type="button" class="jdbc-manager__button" disabled={isBusy} on:click={restartAgent}>重启 Agent</button>
      </div>
    </div>
    <div class="runtime-path">
      <code>{runtimeStatus?.javaPath || '未找到可用 Java 运行时'}</code>
      {#if runtimeStatus?.javaPath}<CopyValue text={runtimeStatus.javaPath} label="复制路径" />{/if}
    </div>
    {#if agentStatus?.lastError}
      <div class="agent-error" role="alert">{agentStatus.lastError}</div>
    {/if}
  </header>

  {#if errorMessage}
    <div class="jdbc-manager__error" role="alert">
      <strong>{errorMessage}</strong>
      <div class="jdbc-manager__error-actions">
        {#if errorCode === 'RUNTIME_MISSING'}
          <button type="button" disabled={isBusy} on:click={useManagedRuntime}>安装 JRE</button>
          <button type="button" disabled={isBusy} on:click={importRuntimeArchive}>导入 JRE</button>
          <button type="button" disabled={isBusy} on:click={chooseJavaRuntime}>选择系统 Java</button>
        {:else if errorCode === 'DRIVER_MISSING' && selectedProfile && selectedProfile === errorProfile}
          <button type="button" disabled={isBusy} on:click={installSelected}>安装推荐驱动</button>
          <button type="button" disabled={isBusy} on:click={importOfflinePackage}>导入离线包</button>
        {:else if errorCode === 'DRIVER_INVALID' && selectedProfile && selectedProfile === errorProfile}
          <button type="button" disabled={isBusy} on:click={installSelected}>重新安装</button>
          <button type="button" on:click={() => showResource(selectedProfile?.installPath || '~/.sshtools/drivers')}>查看文件</button>
          <button type="button" disabled={isBusy} on:click={removeSelected}>删除</button>
        {:else if errorCode === 'DRIVER_IN_USE'}
          <button type="button" on:click={() => (showRawError = !showRawError)}>查看引用详情</button>
        {:else if errorCode === 'AGENT_UNAVAILABLE'}
          <button type="button" disabled={isBusy} on:click={restartAgent}>重启 agent</button>
          <button type="button" on:click={openAgentLog}>查看日志</button>
        {:else}
          <button type="button" on:click={() => (showRawError = !showRawError)}>查看原始错误</button>
        {/if}
      </div>
      {#if resourcePath}
        <code class="jdbc-manager__error-detail">{resourcePath}</code>
      {/if}
      {#if showRawError}
        <pre class="jdbc-manager__error-detail">{rawError}</pre>
      {/if}
    </div>
  {/if}

  <div class="jdbc-manager__body">
    <aside class="jdbc-manager__list" aria-label="驱动目录">
      <div class="jdbc-manager__filters">
        <select aria-label="驱动分类" bind:value={categoryFilter}>
          {#each categories as category}
            <option value={category.id}>{category.label}（{categoryCounts[category.id] || 0}）</option>
          {/each}
        </select>
        <input type="search" bind:value={search} aria-label="搜索驱动" placeholder="搜索驱动、兼容产品或版本" />
        <div class="jdbc-manager__segments">
          {#each [['all', '全部'], ['installed', '已安装'], ['missing', '未安装']] as [id, label]}
            <button type="button" aria-pressed={filter === id} on:click={() => filter = id}>{label}</button>
          {/each}
        </div>
        {#if selectedDriver}
          <select class="compact-driver" aria-label="选择驱动" value={selectedDriver.id}
            on:change={event => selectDriver(filteredDrivers.find(d => d.id === event.currentTarget.value))}>
            {#each filteredDrivers as driver}
              <option value={driver.id}>{driver.name} · {driverStatus(driver)}</option>
            {/each}
          </select>
        {/if}
      </div>
      <div class="jdbc-manager__driver-list">
        {#each filteredDrivers as driver (driver.id)}
          <button type="button" class="jdbc-manager__driver" aria-pressed={driver.id === selectedDriver?.id}
            on:click={() => selectDriver(driver)}>
            <span>
              <strong>{driver.name}</strong>
              <small>{driver.builtin ? '文档数据库 · 原生连接' : categoryLabel(driver.category || 'relational') + ' · ' + (driver.recommendedVersion || '未指定')}</small>
            </span>
            <em class:installed={driver.installed}>{driverStatus(driver)}</em>
          </button>
        {/each}
      </div>
    </aside>

    {#key selectedDriver?.id}
      <section class="jdbc-manager__detail">
        {#if selectedDriver}
          <div class="jdbc-manager__detail-head">
            <div>
              <h3>{selectedDriver.name}</h3>
              {#if selectedDriver.builtin}
                <p>已内置 MongoDB 原生驱动，无需安装 JRE 或 JAR 文件。</p>
              {:else}
                <p>{categoryLabel(selectedDriver.category || 'relational')} · 推荐版本 {selectedDriver.recommendedVersion || '未指定'}</p>
              {/if}
            </div>
            <div class="jdbc-manager__detail-actions">
              {#if selectedProfile && selectedProfileActions.canValidate}
                <button type="button" class="jdbc-manager__button" disabled={isBusy} on:click={validateSelected}>校验</button>
                <button type="button" class="jdbc-manager__button" disabled={isBusy} on:click={installSelected}>重新安装</button>
                <button type="button" class="jdbc-manager__button jdbc-manager__button--danger" disabled={isBusy} on:click={removeSelected}>卸载</button>
              {:else if selectedProfile}
                <button type="button" class="jdbc-manager__button jdbc-manager__button--primary" disabled={isBusy} on:click={installSelected}>安装</button>
                <button type="button" class="jdbc-manager__button" disabled={isBusy} on:click={importOfflinePackage}>导入离线包</button>
              {/if}
            </div>
          </div>

          {#if selectedDriver.builtin}
            <div class="jdbc-manager__section">
              <dl class="driver-fields">
                <div><dt>连接方式</dt><dd>添加连接 → 数据库 → MongoDB</dd></div>
                <div><dt>认证方式</dt><dd>无认证或用户名和密码</dd></div>
                <div><dt>默认端口</dt><dd><code>27017</code></dd><dt>认证库</dt><dd><code>admin</code></dd></div>
              </dl>
            </div>
            <div class="jdbc-manager__section">
              <h4>文档操作</h4>
              <p>连接后可切换数据库、搜索集合，使用扩展 JSON 筛选和排序，查看、新增、编辑或删除单条文档。</p>
            </div>
          {:else if selectedProfile}
            <div class="jdbc-manager__profile-row">
              <h4>驱动版本</h4>
              {#each profiles as profile}
                <button type="button" class="jdbc-manager__profile" aria-pressed={profile.id === selectedProfile.id}
                  on:click={() => { selectedDriverId = selectedDriver.id; selectedProfileId = profile.id; }}>
                  {profile.version}
                  <small>{profile.installed ? '已安装' : '未安装'}</small>
                </button>
              {/each}
            </div>
            <dl class="driver-fields">
              {#each [['驱动类', selectedProfile.driverClass], ['连接模板', selectedProfile.urlTemplate]] as [label, value]}
                <div>
                  <dt>{label}</dt>
                  <dd><code>{value || '—'}</code>{#if value}<CopyValue text={value} />{/if}</dd>
                </div>
              {/each}
              <div>
                <dt>默认端口</dt><dd><code>{selectedProfile.defaultPort || '—'}</code></dd>
                <dt>JRE 要求</dt><dd><code>{selectedProfile.jre || '—'}</code></dd>
              </div>
            </dl>
            <div class="jdbc-manager__section">
              <h4>JAR 文件</h4>
              {#each selectedProfile.jars || [] as jar}
                <div class="jdbc-manager__jar">
                  <strong>{jar.name}</strong>
                  <div class="checksum">
                    <span>SHA-256</span>
                    <code>{jar.sha256 || '未提供校验值'}</code>
                    {#if jar.sha256}<CopyValue text={jar.sha256} />{/if}
                  </div>
                </div>
              {:else}
                <p>暂无文件</p>
              {/each}
            </div>
            <div class="jdbc-manager__section">
              <h4>高级配置</h4>
              {#if selectedProfile.properties?.length}
                {#each selectedProfile.properties as prop}
                  <div class="jdbc-manager__prop">
                    <span>{prop.name}</span>
                    <small>{prop.required ? '必填' : '可选'} · 默认 {prop.defaultValue || '无'}</small>
                  </div>
                {/each}
              {:else}
                <p>当前版本没有额外属性。</p>
              {/if}
            </div>
          {:else}
            <p>暂无可用版本</p>
          {/if}
        {:else}
          <div class="jdbc-manager__empty">
            {#if drivers.length}
              没有符合条件的驱动
              <button type="button" class="jdbc-manager__button" on:click={clearFilters}>清空筛选</button>
            {:else}
              {isBusy ? '正在加载驱动…' : '没有可显示的 JDBC 驱动。'}
            {/if}
          </div>
        {/if}
      </section>
    {/key}
  </div>

  {#if showAgentLog}
    <div class="jdbc-manager__log-dialog" role="dialog" aria-modal="true" aria-labelledby="jdbc-agent-log-title">
      <div class="jdbc-manager__log-panel">
        <header class="jdbc-manager__log-header">
          <div>
            <h3 id="jdbc-agent-log-title">JDBC Agent 日志</h3>
            <p>
              {formatLogSize(agentLog?.size || 0)}
              {#if agentLog?.truncated} · 仅显示最近 64 KiB{/if}
            </p>
          </div>
          <div class="jdbc-manager__log-actions">
            <button type="button" disabled={agentLogBusy} on:click={refreshAgentLog}>刷新</button>
            <button type="button" disabled={!agentLog?.content || agentLogBusy} on:click={copyAgentLog}>复制</button>
            <button type="button" on:click={closeAgentLog}>关闭</button>
          </div>
        </header>
        {#if agentLogError}
          <div class="jdbc-manager__log-error" role="alert">{agentLogError}</div>
        {:else if agentLogBusy}
          <div class="jdbc-manager__log-empty">正在读取日志...</div>
        {:else if agentLog?.content}
          <pre class="jdbc-manager__log-content">{agentLog.content}</pre>
        {:else}
          <div class="jdbc-manager__log-empty">暂无 JDBC Agent 日志。</div>
        {/if}
        {#if agentLogCopyStatus}
          <div class="jdbc-manager__log-copy-status">{agentLogCopyStatus}</div>
        {/if}
      </div>
    </div>
  {/if}
</div>

<ConfirmDialog
  isOpen={Boolean(pendingRemoval)}
  title={pendingRemoval?.confirmation?.title || ''}
  message={pendingRemoval?.confirmation?.message || ''}
  confirmText={pendingRemoval?.confirmation?.confirmText || '卸载'}
  cancelText="取消"
  type="danger"
  onConfirm={confirmRemoveSelected}
  onCancel={cancelRemoveSelected}
/>

<style>
  .jdbc-manager {
    container: manager / inline-size;
    height: 100%;
    min-height: 0;
    display: flex;
    flex-direction: column;
    color: var(--text-primary);
    font-size: 13px;
    line-height: 1.5;
    --line: var(--border-primary);
    --muted: var(--text-secondary);
    --selection: color-mix(in srgb, var(--accent-primary) 9%, var(--bg-secondary));
  }
  .jdbc-manager code {
    font: 12px/1.65 var(--terminal-font-family);
    color: var(--text-primary);
    overflow-wrap: anywhere;
    user-select: text;
  }
  .jdbc-manager__status {
    display: grid;
    flex: none;
    grid-template-columns: repeat(2, minmax(0,1fr));
    gap: 10px 20px;
    background: var(--bg-tertiary);
    padding: 16px 22px 12px;
    border-bottom: 1px solid var(--line);
  }
  .runtime-row, .status-item, .runtime-path, .jdbc-manager__status-actions, .jdbc-manager__detail-actions {
    display: flex;
    align-items: center;
    gap: 7px;
    flex-wrap: wrap;
  }
  .runtime-row { justify-content: space-between; }
  .runtime-row + .runtime-row { border-left: 1px solid var(--line); padding-left: 20px; }
  .status-item { gap: 10px; }
  .status-item span { color: var(--muted); font-size: 12px; }
  .agent-state { display: flex; align-items: center; gap: 6px; }
  .agent-state::before { content: ''; width: 7px; height: 7px; background: currentColor; border-radius: 50%; }
  .agent-state.running, .installed { color: var(--ops-success); }
  .agent-state.failed, .agent-error { color: var(--ops-alert); }
  .runtime-path, .agent-error { grid-column: 1 / -1; overflow-wrap: anywhere; }
  .runtime-path { flex-wrap: nowrap; }
  .runtime-path code { color: var(--muted); }
  .jdbc-manager__status-actions { gap: 6px; }
  .jdbc-manager__button {
    min-height: 31px;
    padding: 0 11px;
    border: 1px solid var(--line);
    border-radius: 6px;
    background: var(--bg-secondary);
    color: var(--text-primary);
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
  }
  .jdbc-manager__button:hover:enabled { border-color: var(--accent-primary); }
  .jdbc-manager__button:disabled { cursor: not-allowed; opacity: .55; }
  .jdbc-manager__button--primary { background: var(--accent-primary); color: white; }
  .jdbc-manager__button--danger { color: var(--ops-alert); }
  .jdbc-manager__button--danger:hover:enabled { border-color: currentColor; }
  .jdbc-manager__error {
    margin: 8px 16px;
    flex: none;
    overflow-wrap: anywhere;
    border: 1px solid rgba(220, 38, 38, 0.35);
    border-radius: 8px;
    background: rgba(220, 38, 38, 0.08);
    color: #dc2626;
    padding: 10px 12px;
    font-size: 12px;
  }

  .jdbc-manager__error strong {
    display: block;
  }

  .jdbc-manager__error-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 7px;
    margin-top: 8px;
  }

  .jdbc-manager__error-actions button {
    min-height: 28px;
    border: 1px solid rgba(220, 38, 38, 0.35);
    border-radius: 6px;
    background: var(--bg-secondary);
    color: #dc2626;
    padding: 0 9px;
    font-size: 11px;
    font-weight: 700;
  }

  .jdbc-manager__error-actions button:disabled {
    opacity: 0.55;
  }

  .jdbc-manager__error-detail {
    display: block;
    max-height: 96px;
    overflow: auto;
    margin: 8px 0 0;
    border: 1px solid rgba(220, 38, 38, 0.2);
    border-radius: 6px;
    background: var(--bg-input);
    padding: 8px;
    color: var(--text-primary);
    font-family: Menlo, Monaco, 'Courier New', monospace;
    font-size: 11px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .jdbc-manager__body {
    flex: 1;
    display: grid;
    grid-template-columns: clamp(256px, 30%, 312px) minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
    min-height: 340px;
  }
  .jdbc-manager__list { display: flex; flex-direction: column; border-right: 1px solid var(--line); }
  .jdbc-manager__filters { padding: 16px; display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; border-bottom: 1px solid var(--line); }
  .jdbc-manager__filters select, .jdbc-manager__filters input {
    width: 100%;
    min-width: 0;
    height: 34px;
    padding: 0 10px;
    border: 1px solid var(--line);
    border-radius: 6px;
    background: var(--bg-input);
    color: var(--text-primary);
    font-size: 13px;
  }
  .jdbc-manager__filters input::placeholder { color: var(--text-tertiary); }
  .compact-driver { display: none; }
  .jdbc-manager__segments {
    display: grid;
    grid-template-columns: repeat(3,1fr);
    padding: 3px;
    background: var(--bg-primary);
    border-radius: 7px;
    color: var(--muted);
  }
  .jdbc-manager__segments button { font-size: 12px; border-radius: 5px; padding: 5px 2px; }
  .jdbc-manager__segments button[aria-pressed=true] {
    background: var(--bg-elevated);
    color: var(--accent-hover);
    font-weight: 700;
    box-shadow: 0 1px 3px var(--line);
  }
  .jdbc-manager__driver-list, .jdbc-manager__detail { overflow: auto; overscroll-behavior: contain; }
  .jdbc-manager__driver-list { padding: 8px; }
  .jdbc-manager__driver {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    width: 100%;
    text-align: left;
    padding: 10px 12px;
    border-radius: 6px;
    overflow-wrap: anywhere;
  }
  .jdbc-manager__driver:hover { background: var(--bg-hover); }
  .jdbc-manager__driver[aria-pressed=true] {
    background: var(--selection);
    box-shadow: inset 3px 0 var(--accent-primary);
  }
  .jdbc-manager__driver strong { font-size: 14px; }
  .jdbc-manager__driver[aria-pressed=true] strong { color: var(--accent-hover); }
  .jdbc-manager__driver small { display: block; font-size: 11px; color: var(--muted); margin-top: 2px; }
  .jdbc-manager__driver em { font-size: 11px; font-style: normal; white-space: nowrap; }
  .jdbc-manager__driver em:not(.installed) { color: var(--text-tertiary); }
  .jdbc-manager__detail { padding: 22px 26px; overflow-wrap: anywhere; container: detail / inline-size; }
  .jdbc-manager__detail-head, .jdbc-manager__profile-row, .jdbc-manager__prop {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
    justify-content: space-between;
  }
  .jdbc-manager__detail h3 { font-size: 21px; font-weight: 700; line-height: 1.3; }
  .jdbc-manager__detail p, .jdbc-manager__prop small { color: var(--muted); font-size: 12px; margin-top: 5px; }
  .jdbc-manager__detail h4 { font-size: 13px; font-weight: 650; }
  .jdbc-manager__profile-row { justify-content: flex-start; padding: 20px 0; }
  .jdbc-manager__profile-row h4 { margin-right: 5px; }
  .jdbc-manager__profile { padding: 7px 12px; border: 1px solid var(--line); border-radius: 6px; font-weight: 600; }
  .jdbc-manager__profile small { font-size: 11px; margin-left: 6px; font-weight: 400; }
  .jdbc-manager__profile[aria-pressed=true] { background: var(--selection); border-color: var(--accent-primary); color: var(--accent-hover); }
  .driver-fields { border: 1px solid var(--line); border-radius: 8px; overflow: hidden; }
  .driver-fields > div { display: grid; grid-template-columns: 96px minmax(0, 1fr); }
  .driver-fields > div:last-child { grid-template-columns: repeat(2, 96px minmax(0,1fr)); }
  .driver-fields > div + div { border-top: 1px solid var(--line); }
  .driver-fields dt, .driver-fields dd, .checksum { display: flex; align-items: center; gap: 10px; }
  .driver-fields dt, .driver-fields dd { padding: 10px 14px; }
  .driver-fields dt { background: var(--bg-tertiary); font-size: 12px; color: var(--muted); }
  .driver-fields dd { justify-content: space-between; }
  .jdbc-manager__section { margin-top: 20px; }
  .jdbc-manager__section + .jdbc-manager__section { border-top: 1px solid var(--line); padding-top: 16px; }
  .jdbc-manager__jar { padding: 10px 0 0; }
  .jdbc-manager__jar strong { font: 13px/1.6 var(--terminal-font-family); }
  .checksum { font-size: 11px; color: var(--muted); margin-top: 4px; }
  .checksum span { white-space: nowrap; }
  .checksum code { color: var(--muted); font-size: 11px; }
  .jdbc-manager__prop { margin-top: 8px; }
  .jdbc-manager__empty { display: grid; justify-items: center; gap: 12px; padding-top: 54px; color: var(--muted); }

  .jdbc-manager__log-dialog {
    position: fixed;
    inset: 0;
    z-index: 90;
    display: flex;
    align-items: center;
    justify-content: center;
    background: rgba(0, 0, 0, 0.48);
    padding: 24px;
  }

  .jdbc-manager__log-panel {
    min-height: 0;
    overflow: auto;
    width: min(860px, 100%);
    max-height: min(680px, calc(100vh - 48px));
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border-primary);
    border-radius: 8px;
    background: var(--bg-elevated);
    box-shadow: 0 18px 48px rgba(0, 0, 0, 0.28);
    padding: 16px;
  }

  .jdbc-manager__log-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
    border-bottom: 1px solid var(--border-primary);
    padding-bottom: 12px;
  }

  .jdbc-manager__log-header h3,
  .jdbc-manager__log-header p {
    margin: 0;
  }

  .jdbc-manager__log-header p {
    color: var(--text-tertiary);
    font-size: 11px;
    margin-top: 3px;
  }

  .jdbc-manager__log-actions {
    display: flex;
    gap: 8px;
  }

  .jdbc-manager__log-actions button {
    min-height: 30px;
    border: 1px solid var(--border-primary);
    border-radius: 6px;
    background: var(--bg-tertiary);
    color: var(--text-primary);
    padding: 0 10px;
    font-size: 12px;
  }

  .jdbc-manager__log-actions button:disabled {
    opacity: 0.5;
  }

  .jdbc-manager__log-content {
    flex: 1;
    min-height: 0;
    overflow: auto;
    margin: 12px 0 0;
    border: 1px solid var(--border-primary);
    border-radius: 6px;
    background: var(--bg-input);
    color: var(--text-primary);
    padding: 12px;
    font-family: Menlo, Monaco, 'Courier New', monospace;
    font-size: 11px;
    line-height: 1.5;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .jdbc-manager__log-empty,
  .jdbc-manager__log-error {
    margin-top: 12px;
    border: 1px solid var(--border-primary);
    border-radius: 6px;
    padding: 20px;
    color: var(--text-tertiary);
    text-align: center;
    font-size: 12px;
  }

  .jdbc-manager__log-error {
    border-color: rgba(220, 38, 38, 0.35);
    color: #dc2626;
  }

  .jdbc-manager__log-copy-status {
    color: var(--accent-primary);
    font-size: 11px;
    margin-top: 8px;
    text-align: right;
  }

  .jdbc-manager__log-header { flex-wrap: wrap; }
  @container manager (max-width: 950px) {
    .jdbc-manager__status { grid-template-columns: minmax(0,1fr); padding: 12px 16px; gap: 8px; }
    .runtime-row + .runtime-row { padding-left: 0; border: 0; grid-row: 3; }
    .jdbc-manager__detail { padding: 18px; }
  }
  @container manager (max-width: 660px) {
    .jdbc-manager__body { display: block; flex: none; min-height: 0; }
    .jdbc-manager__list { border-right: 0; }
    .jdbc-manager__filters { grid-template-columns: repeat(2,minmax(0,1fr)); padding: 12px; }
    .jdbc-manager__driver-list { display: none; }
    .compact-driver { display: block; }
    .jdbc-manager__detail { overflow: visible; padding: 16px 12px; }
    .jdbc-manager__status { padding: 12px; }
  }
  @container manager (max-width: 450px) {
    .jdbc-manager__filters { grid-template-columns: minmax(0,1fr); gap: 7px; }
    .jdbc-manager__log-dialog { padding: 10px; }
    .jdbc-manager__log-panel { padding: 10px; }
    .jdbc-manager__button { padding-inline: 9px; }
    .runtime-path { flex-wrap: wrap; }
    .runtime-row + .runtime-row { border-top: 1px solid var(--line); padding-top: 10px; }
  }
  @container detail (max-width: 485px) {
    .driver-fields > div { grid-template-columns: 76px minmax(0, 1fr); }
    .driver-fields > div:last-child { grid-template-columns: repeat(2,76px minmax(0,1fr)); }
    .driver-fields dt, .driver-fields dd { padding: 8px 10px; }
    .jdbc-manager__profile-row { padding: 14px 0; }
  }
  @container detail (max-width: 380px) {
    .driver-fields > div, .driver-fields > div:last-child { grid-template-columns: minmax(0,1fr); }
    .driver-fields dt, .driver-fields dd { padding: 7px 10px; }
    .checksum { flex-wrap: wrap; gap: 4px; }
    .checksum code { flex-basis: 100%; }
  }
</style>
