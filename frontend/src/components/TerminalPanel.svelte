<script>
  import { initialSchemaName } from '../lib/jdbcProducts.js';
  import { assetsStore, connectionsStore, activeSessionIdStore } from '../stores.js';
  import Terminal from './Terminal.svelte';
  import SshStart from './SshStart.svelte';
  import OperationsCommands from './OperationsCommands.svelte';
  import { resizePane } from '../lib/paneResize.js';
  import { paneSize } from '../stores.js';
  import SelectedDatabaseObjects from './SelectedDatabaseObjects.svelte';
  import DatabaseTablePanel from './DatabaseTablePanel.svelte';
  import TableStructurePanel from './TableStructurePanel.svelte';
  import NativeDatabasePanel from './NativeDatabasePanel.svelte';
  import DockerWorkspace from './DockerWorkspace.svelte';
  import TunnelWorkspace from './TunnelWorkspace.svelte';
  import ConfirmDialog from './ui/ConfirmDialog.svelte';
  import BatchExecuteDialog from './BatchExecuteDialog.svelte';
  import {
    buildBatchPayload,
    decorateSessionTabs,
    listBatchTargets,
    sessionAccentColor,
    sessionTabSubtitle,
    sessionTabTitle,
    viewportIsConsole as isConsoleSession
  } from '../lib/sessionTabs.js';
  import { jumpPath, reconnectDelays } from '../lib/sshRoute.js';
  import InputDialog from './ui/InputDialog.svelte';
  import { onMount, onDestroy, tick } from 'svelte';
  import { EventsOn } from '../../wailsjs/runtime/runtime.js';
  import { isNativeDatabaseType } from '../lib/nativeDatabaseTypes.js';
  import { databaseSessionTabLabel } from '../lib/nativeDatabaseWorkspace.js';
  import {
    listDatabaseSessionsToClose,
    resolveDatabaseCloseBinding,
    resolveDatabaseSessionId
  } from '../lib/databaseSessionClose.js';
  import { resolveMode, sessionMatchesMode } from '../lib/workspaceTabs.js';
  import { buildDockerExecTabSession, newDockerExecSessionId } from '../lib/dockerExecSession.js';
  import { copilotStore } from '../stores/copilot.js';
  import {
    batchCloseConfirmCopy,
    batchCloseNeedsConfirm,
    sessionIdsToClose,
    sessionTabCloseMenuFlags,
    dockerExecCloseFlags,
  } from '../lib/sessionTabClose.js';
  import { portalToBody, resolveContextMenuPoint } from '../lib/contextMenu.js';
  import { applyCharsetToSessionId, applyCharsetToSessionMap, normalizeTerminalCharset } from '../lib/terminalCharset.js';

  export let activeMode = 'ssh';
  export let onCreateTunnel;
  export let onEditTunnel;

  import { createSSHInputQueue } from '../lib/sshInputQueue.js';

  const enqueueSSH = createSSHInputQueue();
  function sendOrdered(sessionId, send, data) {
    const epoch = $connectionsStore.get(sessionId)?.inputEpoch;
    return enqueueSSH(sessionId, () => {
      const session = $connectionsStore.get(sessionId);
      if (!session || session.disconnected || session.inputEpoch !== epoch) throw new Error('SSH 会话已断开');
      return send(sessionId, data);
    });
  }

  let terminalRefs = {};
  let sessionsList = [];
  let visibleSessions = [];
  let sessionUnsubscribers = new Map();
  let sessionCloseUnsubscribers = new Map();
  const dockerExecPending = new Map();
  const dockerExecFlushScheduled = new Set();
  const dockerExecClosedEarly = new Set();
  let osc7PendingBuffers = new Map();
  let handleDatabaseTableSelectEvent = null;
  let handleDatabaseTableStructureEvent = null;
  let handleDatabaseNewQueryEvent = null;
  let handleAppearanceUpdatedEvent = null;
  let databaseQuerySequence = 0;
  let databaseDesignerSequence = 0;
  const terminalOutputDecoder = new TextDecoder();
  let commandSuggestEnabled = true;
  let hideOpsCommands = false;
  let commandTarget;
  let splitIds = [];
  let vertical = false;
  let viewportWidth = 0;
  let viewportHeight = 0;
  const splitRatio = paneSize('sshSplit', 50, 20, 80);
  $: splitResize = {
    axis: vertical ? 'y' : 'x', value: $splitRatio, min: 20, max: 80, step: 2, reset: 50,
    pixelsPerUnit: (vertical ? viewportHeight : viewportWidth) / 100,
    set: value => splitRatio.set(Math.round(value))
  };
  let commandSuggestLimit = 8;
  let commandSuggestTabAccept = false;

  // Close confirmation dialog state
  let showCloseConfirm = false;
  let batchOpen = false;

  async function executeBatch({ command, sessionIds, appendEnter }) {
    const payload = buildBatchPayload(command, appendEnter);
    if (!payload) return { sent: 0, failed: sessionIds.length };
    const { SendSSHData } = window.wailsBindings || {};
    if (typeof SendSSHData !== 'function') return { sent: 0, failed: sessionIds.length };
    let sent = 0;
    let failed = 0;
    for (const sessionId of sessionIds) {
      try {
        await sendOrdered(sessionId, SendSSHData, payload);
        sent += 1;
      } catch (error) {
        console.warn('Batch send failed:', sessionId, error);
        failed += 1;
      }
    }
    return { sent, failed };
  }
  let pendingCloseIds = [];
  let showTabContextMenu = false;
  let tabContextSessionId = '';
  let tabContextPosition = { x: 0, y: 0 };
  let showAuthInput = false;
  let authInputTitle = '';
  let authInputMessage = '';
  let authInputPlaceholder = '';
  let authInputDefault = '';
  let authInputType = 'text';
  let authInputAllowEmpty = false;
  let authInputTrim = true;
  let resolveAuthInput = null;
  let showSavePasswordConfirm = false;
  let resolveSavePasswordConfirm = null;

  $: mode = resolveMode(activeMode);
  $: sessionsList = $connectionsStore ? Array.from($connectionsStore.values()) : [];
  $: visibleSessions = sessionsList.filter((session) => sessionMatchesMode(session, mode));
  $: tabOrdinalMap = decorateSessionTabs(visibleSessions);
  function tabSizeKey(session) {
    // docker-exec 按容器分组，避免与父 Docker 连接页签混算序号
    if (session?.type === 'docker-exec') return `docker-exec:${session.containerId || session.sessionId}`;
    return session?.connection?.id || session?.sessionId;
  }
  $: tabSizeMap = visibleSessions.reduce((map, session) => {
    const key = tabSizeKey(session);
    map.set(key, (map.get(key) || 0) + 1);
    return map;
  }, new Map());
  $: batchTargets = listBatchTargets(visibleSessions);
  $: activeVisibleSession = visibleSessions.find((session) => session.sessionId === $activeSessionIdStore) || null;
  $: sshActive = mode === 'ssh' && activeVisibleSession;
  $: peerSessions = visibleSessions.filter(s => s.connected && s.sessionId !== $activeSessionIdStore);
  // 成对记录窗口位置。切换焦点不互换窗口，关闭任一会话后解除对照。
  $: if (splitIds.some(id => !$connectionsStore.has(id))) splitIds = [];
  $: comparing = !!sshActive && splitIds.includes($activeSessionIdStore);
  $: if (commandTarget && (hideOpsCommands || mode !== 'ssh' || commandTarget.id !== activeVisibleSession?.sessionId)) commandTarget = null;

  function splitWith(id) {
    splitIds = id ? [$activeSessionIdStore, id] : [];
    terminalRefs[$activeSessionIdStore]?.focus();
  }

  function closeCommands() {
    commandTarget = null;
    if (mode === 'ssh') terminalRefs[$activeSessionIdStore]?.focus();
  }

  function fillCommand(command) {
    const id = commandTarget?.id;
    if (!id || id !== $activeSessionIdStore || mode !== 'ssh' || !$connectionsStore.get(id)?.connected) return false;
    if (!terminalRefs[id]?.insertCommand(command)) return false;
    closeCommands();
    return true;
  }

  $: showTunnelList = mode === 'tunnel' && !visibleSessions.length;
  $: viewportIsConsole = !showTunnelList && isConsoleSession(activeVisibleSession);
  $: visibleSessionIds = visibleSessions.map((session) => session.sessionId);
  $: tabCloseMenuFlags = sessionTabCloseMenuFlags(visibleSessionIds, tabContextSessionId);
  $: closeConfirmCopy = batchCloseConfirmCopy(pendingCloseIds, visibleSessions);
  $: {
    const activeId = $activeSessionIdStore;
    const activeSession = activeId
      ? sessionsList.find((session) => session.sessionId === activeId)
      : null;
    if (visibleSessions.length === 0) {
      // 当前模式无会话时不强制改写 activeId，避免影响另一模式的会话保活
    } else if (!activeSession || !sessionMatchesMode(activeSession, mode)) {
      const preferred =
        visibleSessions.find((session) => session.connected) ||
        visibleSessions[visibleSessions.length - 1];
      if (preferred?.sessionId && preferred.sessionId !== activeId) {
        activeSessionIdStore.set(preferred.sessionId);
      }
    }
  }
  export function insertCopilotText(sessionId, text) {
    if (!sessionId || text == null) return;
    handleTerminalData(sessionId, String(text));
  }

  function rememberTerminalOutput(sessionId, octets) {
    if (!sessionId || !octets?.length) return;
    copilotStore.appendTerminalOutput(sessionId, terminalOutputDecoder.decode(octets));
  }

  function buildDbListSession(asset, sessionId) {
    const isNativeDatabase = isNativeDatabaseType(asset?.metadata?.db_type);
    return {
      sessionId,
      connection: asset,
      connected: true,
      createdAt: Date.now(),
      lastActivity: Date.now(),
      type: 'database',
      panelType: isNativeDatabase ? 'native-database' : 'database-list',
      dbSessionId: sessionId,
      tabName: databaseSessionTabLabel(asset)
    };
  }

  function buildDbTablePanelId(dbSessionId, databaseName, schemaName, tableName) {
    const dbPart = databaseName || '__default__';
    const schemaPart = schemaName || '__default__';
    return `dbtable_${dbSessionId}_${dbPart}_${schemaPart}_${tableName}`;
  }

  function updateAssetDbStateBySession(sessionId, connected) {
    if (!sessionId) return;
    assetsStore.update(items => items.map(item => {
      if (item.dbSessionId === sessionId) {
        return {
          ...item,
          dbConnected: connected,
          dbSessionId: connected ? sessionId : null
        };
      }
      return item;
    }));
  }

  export function openDatabaseSession({ asset, sessionId }) {
    if (!asset || !sessionId) return;

    const existing = $connectionsStore.get(sessionId);
    if (existing) {
      activeSessionIdStore.set(sessionId);
      return;
    }

    const newSession = buildDbListSession(asset, sessionId);
    connectionsStore.update(conns => {
      conns.set(sessionId, newSession);
      return conns;
    });
    activeSessionIdStore.set(sessionId);
  }

  /** 打开隧道管理标签页；关闭标签页不会停止隧道。 */
  export function openTunnelSession({ asset, sessionId }) {
    if (!asset || !sessionId) return;
    if ($connectionsStore.has(sessionId)) {
      activeSessionIdStore.set(sessionId);
      return;
    }
    connectionsStore.update(conns => {
      conns.set(sessionId, {
        sessionId,
        connection: asset,
        connected: false,
        createdAt: Date.now(),
        lastActivity: Date.now(),
        type: 'tunnel',
        panelType: 'tunnel-workspace'
      });
      return conns;
    });
    activeSessionIdStore.set(sessionId);
  }

  /** 打开 Docker 会话：只建标签，ConnectDocker 由 DockerWorkspace 挂载后发起，不走 ConnectSSH */
  export function openDockerSession({ asset, sessionId }) {
    if (!asset || !sessionId) return;

    if ($connectionsStore.has(sessionId)) {
      activeSessionIdStore.set(sessionId);
      return;
    }

    connectionsStore.update(conns => {
      conns.set(sessionId, {
        sessionId,
        connection: asset,
        connected: false,
        createdAt: Date.now(),
        lastActivity: Date.now(),
        type: 'docker',
        panelType: 'docker-workspace'
      });
      return conns;
    });
    activeSessionIdStore.set(sessionId);
  }

  let dockerExecError = '';
  let dockerExecErrorTimer = null;
  let dockerExecStarting = false;

  function showDockerExecError(message) {
    dockerExecError = message;
    if (dockerExecErrorTimer) clearTimeout(dockerExecErrorTimer);
    dockerExecErrorTimer = setTimeout(() => { dockerExecError = ''; }, 6000);
  }

  /** 在容器内打开 Exec 终端页签；失败只提示，不建页签。 */
  async function openDockerExecSession(parentDockerSessionId, { containerId, containerName } = {}) {
    if (!parentDockerSessionId || !containerId || dockerExecStarting) return;
    const { StartDockerExec } = window.wailsBindings || {};
    if (typeof StartDockerExec !== 'function') {
      showDockerExecError('Docker Exec 功能不可用');
      return;
    }
    dockerExecStarting = true;
    dockerExecError = '';
    // 首包与结束事件可能早于 StartDockerExec 返回，必须先按自生成 ID 订阅再启动
    const execSessionId = newDockerExecSessionId();
    subscribeToDockerExecOutput(execSessionId);
    try {
      await StartDockerExec(parentDockerSessionId, containerId, execSessionId, 80, 24);
      const parent = $connectionsStore.get(parentDockerSessionId);
      const session = buildDockerExecTabSession({
        execSessionId,
        parentDockerSessionId,
        containerId,
        containerName,
        connection: parent?.connection
      });
      session.createdAt = Date.now();
      session.lastActivity = Date.now();
      if (dockerExecClosedEarly.delete(execSessionId)) {
        session.connected = false;
      }
      connectionsStore.update(conns => {
        conns.set(execSessionId, session);
        return conns;
      });
      activeSessionIdStore.set(execSessionId);
      await tick();
      scheduleDockerExecFlush(execSessionId);
      setTimeout(() => {
        const terminal = terminalRefs[execSessionId];
        if (!terminal) return;
        terminal.focus();
        const size = terminal.getSize?.();
        const { ResizeDockerExec } = window.wailsBindings || {};
        if (size && typeof ResizeDockerExec === 'function') {
          ResizeDockerExec(execSessionId, size.cols, size.rows).catch(console.error);
        }
      }, 50);
    } catch (error) {
      console.error('Failed to start docker exec:', error);
      unsubscribeDockerExec(execSessionId);
      showDockerExecError(`打开容器终端失败：${error?.message || error}`);
    } finally {
      dockerExecStarting = false;
    }
  }

  function handleWorkspaceStatus(sessionId, connected) {
    if ($connectionsStore.get(sessionId)?.connected === connected) return;
    connectionsStore.update(conns => {
      const session = conns.get(sessionId);
      if (session) {
        session.connected = connected;
        conns.set(sessionId, session);
      }
      return conns;
    });
  }

  /** 断开数据库连接：先关闭右侧全部相关标签，再关闭后端会话 */
  export async function closeDatabaseSessionsForAsset(asset) {
    if (!asset) return;

    const sessionId = resolveDatabaseSessionId(asset);
    if (!sessionId) return;

    const sessions = Array.from($connectionsStore.values());
    const toClose = listDatabaseSessionsToClose(sessions, asset);

    for (const id of toClose) {
      await removeSession(id, { closeBackend: true });
    }

    // 无右侧父面板时仍需关闭后端连接并清理资产状态
    if (!$connectionsStore.has(sessionId)) {
      const stillLinked = ($assetsStore || []).some(
        (item) => item.id === asset.id && item.dbConnected && item.dbSessionId === sessionId
      );
      if (stillLinked) {
        const close = resolveDatabaseCloseBinding(asset, window.wailsBindings || {});
        if (typeof close === 'function') {
          try {
            await close(sessionId);
          } catch (error) {
            console.error('Failed to close database backend session:', error);
          }
        }
        updateAssetDbStateBySession(sessionId, false);
      }
    }
  }

  function openDatabaseTablePanel({ sessionId, databaseName, schemaName = '', tableName }) {
    if (!sessionId || !tableName) return;

    const parentSession = $connectionsStore.get(sessionId);
    if (!parentSession) return;

    const panelId = buildDbTablePanelId(sessionId, databaseName, schemaName, tableName);
    const existing = $connectionsStore.get(panelId);
    if (existing) {
      activeSessionIdStore.set(panelId);
      return;
    }

    const dbLabel = databaseName ? `${databaseName}.` : '';
    const tableSession = {
      sessionId: panelId,
      connection: parentSession.connection,
      connected: true,
      createdAt: Date.now(),
      lastActivity: Date.now(),
      type: 'database',
      panelType: 'database-table',
      dbSessionId: sessionId,
      databaseName,
      schemaName,
      tableName,
      tabName: `${dbLabel}${tableName}`
    };

    connectionsStore.update(conns => {
      conns.set(panelId, tableSession);
      return conns;
    });
    activeSessionIdStore.set(panelId);
  }

  function openDatabaseQueryPanel({ sessionId, databaseName = '', schemaName = '', initialQuery = '' }) {
    if (!sessionId) return;
    const parentSession = $connectionsStore.get(sessionId);
    if (!parentSession) return;

    const type = parentSession.connection?.metadata?.db_type;
    if (databaseName && !schemaName && ['timescaledb', 'greenplum'].includes(type)) {
      schemaName = initialSchemaName(type);
    }
    const panelId = `dbquery_${sessionId}_${Date.now()}_${++databaseQuerySequence}`;
    const querySession = {
      sessionId: panelId,
      connection: parentSession.connection,
      connected: true,
      createdAt: Date.now(),
      lastActivity: Date.now(),
      type: 'database',
      panelType: 'database-query',
      dbSessionId: sessionId,
      databaseName,
      schemaName,
      initialQuery,
      tabName: `查询 ${databaseQuerySequence}`
    };

    connectionsStore.update(conns => {
      conns.set(panelId, querySession);
      return conns;
    });
    activeSessionIdStore.set(panelId);
  }

  function openDatabaseTableDesignerPanel({ sessionId, databaseName = '', schemaName = '', tableName = 'new_table', mode = 'design' }) {
    if (!sessionId) return;

    const parentSession = $connectionsStore.get(sessionId);
    if (!parentSession) return;

    const dbPart = databaseName || '__default__';
    const schemaPart = schemaName || '__default__';
    if (mode === 'design') {
      const opened = [...$connectionsStore.values()].find(tab =>
        tab.panelType === 'database-table-designer' && tab.designerMode === 'design' &&
        tab.dbSessionId === sessionId && tab.databaseName === databaseName &&
        tab.schemaName === schemaName && tab.tableName === tableName);
      if (opened) {
        activeSessionIdStore.set(opened.sessionId);
        return;
      }
    }
    const panelId = mode === 'create'
      ? `dbdesigner_${sessionId}_${Date.now()}_${++databaseDesignerSequence}`
      : `dbdesigner_${sessionId}_${dbPart}_${schemaPart}_${tableName}`;
    const existing = $connectionsStore.get(panelId);
    if (existing) {
      activeSessionIdStore.set(panelId);
      return;
    }

    const dbLabel = databaseName ? `${databaseName}.` : '';
    const designerSession = {
      sessionId: panelId,
      connection: parentSession.connection,
      connected: true,
      createdAt: Date.now(),
      lastActivity: Date.now(),
      type: 'database',
      panelType: 'database-table-designer',
      dbSessionId: sessionId,
      databaseName,
      schemaName,
      tableName,
      designerMode: mode,
      tabName: mode === 'create' ? '新建表' : `设计 · ${dbLabel}${tableName}`
    };

    connectionsStore.update(conns => {
      conns.set(panelId, designerSession);
      return conns;
    });
    activeSessionIdStore.set(panelId);
  }

  function onTableCreated(id, tableName) {
    connectionsStore.update(conns => {
      const tab = conns.get(id);
      if (tab?.designerMode === 'create') {
        const displayName = [tab.databaseName, tab.schemaName, tableName].filter(Boolean).join('.');
        conns.set(id, { ...tab, designerMode: 'design', tableName, tabName: '设计 · ' + displayName });
      }
      return conns;
    });
  }

  // 当会话列表更新时，更新全局 terminalRefs
  $: if (window.terminalRefs !== undefined) {
    window.terminalRefs = terminalRefs;
  }
  
  // 导出 handleConnect 供 App.svelte 调用
  export async function handleConnect(asset, retryId = '') {

    // 检查 Wails 绑定是否可用
    if (!window.wailsBindings) {
      console.error('Wails bindings not loaded');
      alert('Wails 绑定未加载，请使用 wails dev 运行');
      return;
    }

    const { ConnectSSH, GetPassword, HasPassword, SavePassword, SetSessionCharset, BindSessionConnection } = window.wailsBindings;

    if (typeof ConnectSSH !== 'function') {
      console.error('ConnectSSH not available');
      alert('SSH 连接功能不可用');
      return;
    }

    const jumpId = asset.metadata?.jump_connection_id;
    const auto = asset.metadata?.auto_reconnect === 'true';
    const secrets = {};
    let route;
    try { route = jumpPath($assetsStore, jumpId, asset.id); }
    catch (error) { alert(error.message); return; }
    for (const jump of route) {
      const key = jump.auth_type === 'key';
      if (key || !(await HasPassword?.(jump.id))) {
        secrets[jump.id] = await requestInput({
          title: '跳板机 · ' + jump.name,
          message: key ? '请输入跳板机密钥口令，未加密可留空' : '请输入跳板机密码',
          placeholder: key ? '跳板机 Passphrase' : '跳板机密码',
          inputType: 'password', allowEmpty: key, trimValue: false
        });
        if (secrets[jump.id] === null) return;
      }
    }
    // 获取认证信息
    let authValue = '';
    let passphrase = '';

    if (asset.auth_type === 'key') {
      // 密钥认证：提示输入 passphrase（如果密钥已加密）
      passphrase = await requestInput({
        title: `连接到 ${asset.name}`,
        message: '如果 SSH 密钥已加密，请输入 Passphrase（否则留空）：',
        placeholder: 'Passphrase（可留空）',
        inputType: 'password',
        allowEmpty: true,
        trimValue: false
      });
      if (passphrase === null) {
        return;
      }
      authValue = asset.key_path || '';
    } else {
      // 密码认证：尝试获取保存的密码
      try {
        const hasSaved = typeof HasPassword === 'function' && await HasPassword(asset.id);
        if (hasSaved) {
          authValue = await GetPassword(asset.id);
          console.log('Using saved password');
        } else {
          // 没有保存的密码，提示用户输入
          authValue = await requestInput({
            title: `连接到 ${asset.name}`,
            message: '请输入密码：',
            placeholder: '密码',
            inputType: 'password',
            allowEmpty: false,
            trimValue: false
          });
          if (authValue === null) {
            return;
          }
          // 询问是否保存密码
          if (authValue && await requestConfirm('保存密码', '是否保存密码以便下次自动连接？', 'warning') && typeof SavePassword === 'function') {
            try {
              await SavePassword(asset.id, authValue);
              console.log('Password saved successfully');
            } catch (error) {
              console.error('Failed to save password:', error);
            }
          }
        }
      } catch (error) {
        console.error('Failed to get saved password:', error);
        authValue = await requestInput({
          title: `连接到 ${asset.name}`,
          message: '请输入密码：',
          placeholder: '密码',
          inputType: 'password',
          allowEmpty: false,
          trimValue: false
        });
        if (authValue === null) {
          return;
        }
      }
    }

    // 如果没有认证信息，取消连接
    if (!authValue) {
      console.log('Connection cancelled - no auth value provided');
      return;
    }

    // 生成唯一的 session ID
    const sessionId = `session_${Date.now()}_${Math.random().toString(36).substr(2, 9)}`;

    console.log('Connecting to server:', asset.host, asset.port, asset.username, 'auth_type:', asset.auth_type);

    // 创建会话元数据
    const newSession = {
      sessionId,
      connection: asset,
      connected: false,
      createdAt: Date.now(),
      lastActivity: Date.now()
    };

      // 添加到连接存储
     connectionsStore.update(conns => {
       conns.set(sessionId, newSession);
       return conns;
     });

    // 设置为活动会话
    activeSessionIdStore.set(sessionId);

    // 获取终端尺寸 - 多次等待确保组件渲染完成
    await tick();
    await new Promise(resolve => setTimeout(resolve, 50));
    let size = terminalRefs[sessionId]?.getSize();
    if (!size) {
      size = { cols: 80, rows: 24 };
      console.warn('Terminal not ready, using default size:', size);
    }

    // 订阅输出事件（必须在 ConnectSSH 之前）
    console.log('Subscribing to events for session:', sessionId);
    subscribeToOutput(sessionId);
    await new Promise(resolve => setTimeout(resolve, 100));

    // 再次验证终端可用
    if (!terminalRefs[sessionId]) {
      console.error('Terminal component not ready after delay');
      return;
    }

    // 显示连接消息
    const terminal = terminalRefs[sessionId];
    if (!terminal) {
      console.error('Failed to get terminal reference for session:', sessionId);
      return;
    }

    console.log('Terminal ready, attempting to connect...');
    const authType = asset.auth_type === 'key' ? 'SSH key' : 'password';
    terminal.writeln(`正在连接 ${asset.username}@${asset.host}:${asset.port} (${authType})...`);
    terminal.writeln('');

    try {
      if (typeof SetSessionCharset === 'function') {
        SetSessionCharset(sessionId, normalizeTerminalCharset(asset.metadata?.encoding || asset.encoding));
      }
      if (typeof BindSessionConnection === 'function' && asset.id) {
        await BindSessionConnection(sessionId, asset.id);
      }
      // 调用 Wails ConnectSSH API
      const args = [
        sessionId,
        asset.host,
        asset.port,
        asset.username,
        asset.auth_type || 'password',
        authValue,
        passphrase,
        size.cols,
        size.rows
      ];
      if (jumpId || auto) {
        await window.wailsBindings.ConnectSSHRoute(...args, jumpId || '', secrets, auto);
      } else {
        await ConnectSSH(...args);
      }

      if (!$connectionsStore.has(sessionId)) {
        await window.wailsBindings.CloseSSH(sessionId);
        return;
      }
      if (newSession.disconnected) return;
      // 连接成功，更新会话状态
      newSession.connected = true;
      connectionsStore.update(conns => {
        conns.set(sessionId, newSession);
        return conns;
      });

      if (retryId) await closeSession(retryId);
      // 连接成功后聚焦终端
      setTimeout(() => {
        // 连接回调可能晚于用户在另一分窗中切换焦点。
        if ($activeSessionIdStore === sessionId && !commandTarget && mode === 'ssh') terminal.focus();
      }, 100);
    } catch (error) {
      console.error('Failed to connect:', error);

      // 显示错误消息
      if (terminal) {
        terminal.writeln(`\r\n连接失败: ${error.message || error}`);
      }

      if (retryId && $connectionsStore.has(retryId)) {
        await closeSession(sessionId);
        handleTabChange(retryId);
        terminalRefs[retryId]?.writeln('重连失败，仍可重新连接。' + (error.message || error));
      } else {
        markSSHDisconnected(sessionId);
        await window.wailsBindings.CloseSSH(sessionId);
      }
    }
  }

  function requestInput({ title, message, placeholder, defaultValue, inputType, allowEmpty, trimValue }) {
    return new Promise(resolve => {
      authInputTitle = title || '';
      authInputMessage = message || '';
      authInputPlaceholder = placeholder || '';
      authInputDefault = defaultValue || '';
      authInputType = inputType || 'text';
      authInputAllowEmpty = Boolean(allowEmpty);
      authInputTrim = trimValue !== false;
      resolveAuthInput = resolve;
      showAuthInput = true;
    });
  }

  function handleAuthInputConfirm(value) {
    showAuthInput = false;
    if (resolveAuthInput) {
      resolveAuthInput(value);
      resolveAuthInput = null;
    }
  }

  function handleAuthInputCancel() {
    showAuthInput = false;
    if (resolveAuthInput) {
      resolveAuthInput(null);
      resolveAuthInput = null;
    }
  }

  function requestConfirm(title, message, type = 'default') {
    return new Promise(resolve => {
      confirmTitle = title;
      confirmMessage = message;
      confirmType = type;
      resolveSavePasswordConfirm = resolve;
      showSavePasswordConfirm = true;
    });
  }

  let confirmTitle = '';
  let confirmMessage = '';
  let confirmType = 'default';

  function handleSavePasswordConfirm() {
    showSavePasswordConfirm = false;
    if (resolveSavePasswordConfirm) {
      resolveSavePasswordConfirm(true);
      resolveSavePasswordConfirm = null;
    }
  }

  function handleSavePasswordCancel() {
    showSavePasswordConfirm = false;
    if (resolveSavePasswordConfirm) {
      resolveSavePasswordConfirm(false);
      resolveSavePasswordConfirm = null;
    }
  }
  
  async function closeSession(sessionId) {
    await removeSession(sessionId, { closeBackend: true });
  }

  async function removeSession(sessionId, { closeBackend = true } = {}) {
    const session = $connectionsStore.get(sessionId);
    if (!session) return;
    const isDatabaseListPanel = session?.type === 'database' && session?.panelType === 'database-list';
    const isNativeDatabasePanel = session?.type === 'database' && session?.panelType === 'native-database';
    const isDatabaseTablePanel = session?.type === 'database' && session?.panelType === 'database-table';
    const isDatabaseQueryPanel = session?.type === 'database' && session?.panelType === 'database-query';
    const isDatabaseDesignerPanel = session?.type === 'database' && session?.panelType === 'database-table-designer';

    forgetRetry(sessionId);
    // 取消订阅
    const unsubscribe = sessionUnsubscribers.get(sessionId);
    if (unsubscribe) {
      unsubscribe();
      sessionUnsubscribers.delete(sessionId);
    }
    const closeUnsubscribe = sessionCloseUnsubscribers.get(sessionId);
    if (closeUnsubscribe) {
      closeUnsubscribe();
      sessionCloseUnsubscribers.delete(sessionId);
    }

    // 释放终端引用
    delete terminalRefs[sessionId];
    dockerExecPending.delete(sessionId);
    dockerExecClosedEarly.delete(sessionId);
    const execFlags = dockerExecCloseFlags(session);

    if (closeBackend && (isDatabaseListPanel || isNativeDatabasePanel)) {
      const { CloseDatabase, CloseNativeDatabase } = window.wailsBindings || {};
      const close = isNativeDatabasePanel ? CloseNativeDatabase : CloseDatabase;
      if (typeof close === 'function') {
        try {
          await close(sessionId);
        } catch (error) {
          console.error('Failed to close database session:', error);
        }
      }
      updateAssetDbStateBySession(sessionId, false);
    } else if (closeBackend && execFlags.isDockerExec) {
      const closeExec = (window.wailsBindings || {})[execFlags.closeBinding];
      if (typeof closeExec === 'function') {
        try {
          await closeExec(sessionId);
        } catch (error) {
          console.error('Failed to close docker exec session:', error);
        }
      }
    } else if (session?.type === 'tunnel') {
      // 隧道标签页只是管理入口：关闭标签页不停止隧道，也不关闭后台 SSH 连接
    } else if (closeBackend && session?.type === 'docker') {
      const { CloseDocker } = window.wailsBindings || {};
      if (typeof CloseDocker === 'function') {
        try {
          await CloseDocker(sessionId);
        } catch (error) {
          console.error('Failed to close docker session:', error);
        }
      }
    } else if (closeBackend && !execFlags.isDockerExec && session?.type !== 'docker' && !isDatabaseTablePanel && !isDatabaseQueryPanel && !isDatabaseDesignerPanel) {
      const { CloseSSH } = window.wailsBindings || {};
      if (typeof CloseSSH === 'function') {
        try {
          await CloseSSH(sessionId);
        } catch (error) {
          console.error('Failed to close session:', error);
        }
      }
    }

    connectionsStore.update(conns => {
      conns.delete(sessionId);

      if (isDatabaseListPanel || isNativeDatabasePanel) {
        const relatedPanels = Array.from(conns.entries())
          .filter(([_, value]) => value?.type === 'database' && value?.dbSessionId === sessionId)
          .map(([key]) => key);
        relatedPanels.forEach(key => {
          copilotStore.clearSession(key);
          conns.delete(key);
        });
      }

      return conns;
    });

    copilotStore.clearSession(sessionId);

    // 切换到另一个会话
    const remainingSessions = Array.from($connectionsStore.keys());
    if ($activeSessionIdStore === sessionId) {
      if (remainingSessions.length > 0) {
        activeSessionIdStore.set(remainingSessions[0]);
      } else {
        activeSessionIdStore.set(null);
      }
    }
  }

  const retries = new Map();
  function forgetRetry(id) {
    clearTimeout(retries.get(id)?.timer);
    retries.delete(id);
  }

  function stopRetry(id) {
    forgetRetry(id);
    markSSHDisconnected(id);
    window.wailsBindings.CloseSSH(id).catch(console.error);
  }

  function scheduleRetry(id, attempt = 0) {
    const session = $connectionsStore.get(id);
    if (!session) return;
    forgetRetry(id);
    const seconds = reconnectDelays[attempt];
    if (!seconds) {
      terminalRefs[id]?.writeln('[自动重连次数已用完，可手动重新连接]');
      stopRetry(id);
      return;
    }
    const state = {};
    retries.set(id, state);
    const update = text => connectionsStore.update(items => {
      const current = items.get(id);
      if (current) current.retryStatus = text;
      return items;
    });
    update(seconds + ' 秒后重连 · ' + (attempt + 1) + '/' + reconnectDelays.length);
    state.timer = setTimeout(async () => {
      if (retries.get(id) !== state) return;
      update('重连中…');
      try {
        const api = window.wailsBindings;
        const size = terminalRefs[id]?.getSize();
        await api.BindSessionConnection(id, session.connection.id);
        if (retries.get(id) !== state) return;
        await api.SetSessionCharset(id, normalizeTerminalCharset(session.connection.metadata?.encoding));
        if (retries.get(id) !== state) return;
        await api.RetrySSH(id, size?.cols || 80, size?.rows || 24);
        if (retries.get(id) !== state) return;
        forgetRetry(id);
        connectionsStore.update(items => {
          const current = items.get(id);
          if (current) Object.assign(current, { connected: true, disconnected: false, retryStatus: '' });
          return items;
        });
        terminalRefs[id]?.writeln('[已自动重连 · 新 Shell，未重发命令]');
        if ($activeSessionIdStore === id && mode === 'ssh') terminalRefs[id]?.focus();
      } catch (error) {
        if (retries.get(id) !== state) return;
        const message = String(error?.message || error);
        terminalRefs[id]?.writeln('[重连失败] ' + message);
        if (/自动重连已停止|主机指纹|unable to authenticate/.test(message)) stopRetry(id);
        else scheduleRetry(id, attempt + 1);
      }
    }, seconds * 1000);
  }

  function markSSHDisconnected(sessionId, keepEvents = false) {
    const session = $connectionsStore.get(sessionId);
    if (!session) return;
    session.disconnected = true;
    session.connected = false;
    session.inputEpoch = (session.inputEpoch || 0) + 1;
    session.retryStatus = '';
    connectionsStore.update(conns => conns.set(sessionId, session));
    if (splitIds.includes(sessionId)) splitWith('');
    if (keepEvents) return;
    sessionUnsubscribers.get(sessionId)?.();
    sessionUnsubscribers.delete(sessionId);
    sessionCloseUnsubscribers.get(sessionId)?.();
    sessionCloseUnsubscribers.delete(sessionId);
  }

  async function handleBackendSessionClosed(sessionId) {
    const session = $connectionsStore.get(sessionId);
    if (!session) return;

    session.connected = false;
    connectionsStore.update(conns => {
      conns.set(sessionId, session);
      return conns;
    });

    await removeSession(sessionId, { closeBackend: false });
  }
  
  export function handleTabChange(sessionId) {
    showTabContextMenu = false;
    if (!$connectionsStore.has(sessionId)) return;
    activeSessionIdStore.set(sessionId);

    // 聚焦终端
    setTimeout(() => {
      const terminal = terminalRefs[sessionId];
      if (terminal && $activeSessionIdStore === sessionId && !commandTarget) {
        terminal.focus();
        
        // 同步终端尺寸与后端
        const size = terminal.getSize();
        const { ResizeSSH, ResizeDockerExec } = window.wailsBindings || {};
        const resize = $connectionsStore.get(sessionId)?.type === 'docker-exec' ? ResizeDockerExec : ResizeSSH;
        if (typeof resize === 'function') {
          resize(sessionId, size.cols, size.rows).catch(console.error);
        }
      }
    }, 50);
  }
  
  function handleTabClose(sessionId, event) {
    event.stopPropagation();
    showTabContextMenu = false;
    requestCloseSessions([sessionId]);
  }

  function openTabContextMenu(session, event) {
    event.preventDefault();
    event.stopPropagation();
    tabContextSessionId = session.sessionId;
    tabContextPosition = resolveContextMenuPoint(event, { menuWidth: 176, menuHeight: 168 });
    showTabContextMenu = true;
  }

  function closeTabContextMenu() {
    showTabContextMenu = false;
  }

  function requestTabCloseAction(action) {
    const toClose = sessionIdsToClose(visibleSessionIds, tabContextSessionId, action);
    showTabContextMenu = false;
    requestCloseSessions(toClose);
  }

  function requestCloseSessions(sessionIds) {
    const toClose = (sessionIds || []).filter(Boolean);
    if (toClose.length === 0) return;

    if (batchCloseNeedsConfirm(visibleSessions, toClose)) {
      pendingCloseIds = toClose;
      showCloseConfirm = true;
      return;
    }

    closeSessionBatch(toClose);
  }

  async function closeSessionBatch(sessionIds) {
    for (const sessionId of sessionIds || []) {
      if ($connectionsStore.has(sessionId)) {
        await closeSession(sessionId);
      }
    }
  }

  function handleConfirmClose() {
    const ids = pendingCloseIds;
    pendingCloseIds = [];
    showCloseConfirm = false;
    closeSessionBatch(ids);
  }

  function handleCancelClose() {
    pendingCloseIds = [];
    showCloseConfirm = false;
  }
  
  function handleTabRename(sessionId, newName) {
    const session = $connectionsStore.get(sessionId);
    if (!session) return;

    session.tabName = newName.trim();
    connectionsStore.update(conns => {
      conns.set(sessionId, session);
      return conns;
    });
  }
  
  // 标签页双击编辑
  let editingTabId = null;
  let editingTabName = '';
  
  function startEditTab(sessionId) {
    const session = $connectionsStore.get(sessionId);
    if (session) {
      editingTabId = sessionId;
      editingTabName = session.tabName || session.connection.name;
    }
  }
  
  function finishEditTab() {
    if (editingTabId && editingTabName.trim()) {
      handleTabRename(editingTabId, editingTabName.trim());
    }
    editingTabId = null;
    editingTabName = '';
  }
  
  function cancelEditTab() {
    editingTabId = null;
    editingTabName = '';
  }
  
  function handleKeyDown(event) {
    if (event.key === 'Enter') {
      finishEditTab();
    } else if (event.key === 'Escape') {
      cancelEditTab();
    }
  }

  async function handleNewLocalTerminal() {
    if (!window.wailsBindings) {
      console.error('Wails bindings not loaded');
      alert('Wails 绑定未加载，请使用 wails dev 运行');
      return;
    }

    // Open local terminal directly (PowerShell on Windows, default shell on Unix)
    await openLocalTerminal('');
  }

  async function openLocalTerminal(shellType) {
    const { ConnectLocalShell } = window.wailsBindings;

    // Generate unique session ID
    const sessionId = `local_${Date.now()}_${Math.random().toString(36).substr(2, 9)}`;

    const localNumber = 1 + Math.max(0, ...sessionsList.filter(s => s.type === 'local').map(s => s.localNumber || 1));
    const newSession = {
      sessionId,
      connection: {
        name: 'Local Shell',
        host: 'localhost',
        port: 0,
        username: ''
      },
      connected: false,
      createdAt: Date.now(),
      lastActivity: Date.now(),
      tabName: '本地 ' + localNumber,
      localNumber,
      type: 'local'
    };

    connectionsStore.update(conns => {
      conns.set(sessionId, newSession);
      return conns;
    });

    // Set as active session
    activeSessionIdStore.set(sessionId);

    // Get terminal size
    await tick();
    await new Promise(resolve => setTimeout(resolve, 50));
    let size = terminalRefs[sessionId]?.getSize();
    if (!size) {
      size = { cols: 80, rows: 24 };
      console.warn('Terminal not ready, using default size:', size);
    }

    // Subscribe to local output events
    console.log('Subscribing to local events for session:', sessionId);
    subscribeToLocalOutput(sessionId);
    await new Promise(resolve => setTimeout(resolve, 100));

    // Verify terminal is ready
    if (!terminalRefs[sessionId]) {
      console.error('Terminal component not ready after delay');
      return;
    }

    // Display connection message
    const terminal = terminalRefs[sessionId];
    if (!terminal) {
      console.error('Failed to get terminal reference for session:', sessionId);
      return;
    }

    console.log('Terminal ready, starting local shell...');
    terminal.writeln(`正在启动本地终端${shellType ? ` (${shellType})` : ''}...`);
    terminal.writeln('');

    try {
      // Call Wails ConnectLocalShell API
      await ConnectLocalShell(sessionId, shellType, size.cols, size.rows);

      // Connection successful, update session state
      newSession.connected = true;
      connectionsStore.update(conns => {
        conns.set(sessionId, newSession);
        return conns;
      });

      // Focus terminal
      setTimeout(() => {
        // 连接回调可能晚于用户在另一分窗中切换焦点。
        if ($activeSessionIdStore === sessionId && !commandTarget && mode === 'ssh') terminal.focus();
      }, 100);
    } catch (error) {
      console.error('Failed to start local shell:', error);

      // Display error message
      if (terminal) {
        terminal.writeln(`\r\n启动本地终端失败: ${error.message || error}`);
      }

      // Clean up failed session
      await closeSession(sessionId);
    }
  }

  // Subscribe to local output events
  function subscribeToLocalOutput(sessionId) {
    const eventName = `local:output:${sessionId}`;
    const unsubscribe = EventsOn(eventName, (encodedData) => {
      const terminal = terminalRefs[sessionId];
      if (terminal) {
        // 解码 base64 数据以获取原始二进制字节
        // ZMODEM 协议需要原始二进制数据
        const decodedData = atob(encodedData);
        const octets = new Uint8Array(decodedData.length);
        for (let i = 0; i < decodedData.length; i++) {
          octets[i] = decodedData.charCodeAt(i);
        }
        rememberTerminalOutput(sessionId, octets);
        maybeUpdateCwdFromOutput(sessionId, octets, true);
        terminal.write(octets);
      }
    });
    sessionUnsubscribers.set(sessionId, unsubscribe);
    subscribeToSessionClosed(sessionId, 'local');
  }

  function maybeUpdateCwdFromOutput(sessionId, octets, isLocal) {
    if (!sessionId || !octets || octets.length === 0) {
      return;
    }

    const { paths, pending } = extractOsc7PathsBuffered(sessionId, octets);
    osc7PendingBuffers.set(sessionId, pending);
    if (paths.length === 0) {
      return;
    }

    const latestPath = paths[paths.length - 1];
    if (!latestPath) {
      return;
    }

    const { UpdateCurrentPath } = window.wailsBindings || {};
    if (typeof UpdateCurrentPath === 'function') {
      UpdateCurrentPath(sessionId, latestPath).catch(error => {
        console.error('Failed to update current path:', error);
      });
    }
  }

  function extractOsc7PathsBuffered(sessionId, octets) {
    const pending = osc7PendingBuffers.get(sessionId);
    const combined = pending && pending.length > 0
      ? concatOctets(pending, octets)
      : octets;

    const paths = extractOsc7Paths(combined);
    const nextPending = extractOsc7Pending(combined);

    return { paths, pending: nextPending };
  }

  function concatOctets(left, right) {
    const combined = new Uint8Array(left.length + right.length);
    combined.set(left, 0);
    combined.set(right, left.length);
    return combined;
  }

  function extractOsc7Pending(octets) {
    const prefix = [0x1b, 0x5d, 0x37, 0x3b];
    let lastPrefixIndex = -1;

    for (let i = octets.length - prefix.length; i >= 0; i--) {
      if (
        octets[i] === prefix[0] &&
        octets[i + 1] === prefix[1] &&
        octets[i + 2] === prefix[2] &&
        octets[i + 3] === prefix[3]
      ) {
        lastPrefixIndex = i;
        break;
      }
    }

    if (lastPrefixIndex === -1) {
      return octets.slice(Math.max(0, octets.length - (prefix.length - 1)));
    }

    const terminatorIndex = findOsc7Terminator(octets, lastPrefixIndex + prefix.length);
    if (terminatorIndex === -1) {
      return octets.slice(lastPrefixIndex);
    }

    return octets.slice(Math.max(0, octets.length - (prefix.length - 1)));
  }

  function findOsc7Terminator(octets, startIndex) {
    for (let i = startIndex; i < octets.length; i++) {
      if (octets[i] === 0x07) {
        return i;
      }
      if (octets[i] === 0x1b && i + 1 < octets.length && octets[i + 1] === 0x5c) {
        return i;
      }
    }

    return -1;
  }

  function extractOsc7Paths(octets) {
    const paths = [];
    const prefix = [0x1b, 0x5d, 0x37, 0x3b];
    let i = 0;
    while (i <= octets.length - prefix.length) {
      if (
        octets[i] === prefix[0] &&
        octets[i + 1] === prefix[1] &&
        octets[i + 2] === prefix[2] &&
        octets[i + 3] === prefix[3]
      ) {
        i += prefix.length;
        const start = i;
        let end = -1;
        while (i < octets.length) {
          if (octets[i] === 0x07) {
            end = i;
            i += 1;
            break;
          }
          if (octets[i] === 0x1b && i + 1 < octets.length && octets[i + 1] === 0x5c) {
            end = i;
            i += 2;
            break;
          }
          i += 1;
        }

        if (end > start) {
          const content = octetsToString(octets.slice(start, end));
          const path = parseOsc7Path(content);
          if (path) {
            paths.push(path);
          }
        }
        continue;
      }
      i += 1;
    }

    return paths;
  }

  function octetsToString(octets) {
    let text = '';
    for (let i = 0; i < octets.length; i++) {
      text += String.fromCharCode(octets[i]);
    }
    return text;
  }

  function parseOsc7Path(content) {
    if (!content) {
      return '';
    }

    let value = content;
    if (value.startsWith('file://')) {
      value = value.slice('file://'.length);
      const slashIndex = value.indexOf('/');
      if (slashIndex === -1) {
        return '/';
      }
      value = value.slice(slashIndex);
    } else if (value.startsWith('file:')) {
      value = value.slice('file:'.length);
    }

    try {
      value = decodeURIComponent(value);
    } catch (error) {
      return value;
    }

    return value;
  }

  function handleLiveCharsetChange(sessionId, encoding) {
    const charset = normalizeTerminalCharset(encoding);
    const setCharset = window.wailsBindings?.SetSessionCharset;
    if (typeof setCharset === 'function') {
      setCharset(sessionId, charset);
    }

    let connectionId = '';
    connectionsStore.update((conns) => {
      const current = conns.get(sessionId);
      connectionId = current?.connection?.id || '';
      if (connectionId) {
        const applied = applyCharsetToSessionMap(conns, connectionId, charset);
        applied.sessionIds.forEach((id) => {
          if (id !== sessionId && typeof setCharset === 'function') {
            setCharset(id, charset);
          }
        });
        return applied.sessions;
      }
      return applyCharsetToSessionId(conns, sessionId, charset).sessions;
    });

    persistConnectionCharset(connectionId, charset);
  }

  async function persistConnectionCharset(connectionId, charset) {
    if (!connectionId) return;
    const api = window.wailsBindings || {};
    try {
      if (typeof api.GetConnection === 'function' && typeof api.UpdateConnection === 'function') {
        const conn = await api.GetConnection(connectionId);
        await api.UpdateConnection({
          ...conn,
          metadata: { ...(conn.metadata || {}), encoding: charset }
        });
      }
      assetsStore.update((assets) => assets.map((asset) => {
        if (asset.id !== connectionId) return asset;
        return { ...asset, metadata: { ...(asset.metadata || {}), encoding: charset } };
      }));
    } catch (error) {
      console.warn('Failed to persist terminal charset:', error);
    }
  }

  function handleTerminalData(sessionId, data) {
    if (!$connectionsStore.has(sessionId)) {
      return;
    }

    const session = $connectionsStore.get(sessionId);
    if (session?.disconnected) return;
    const { SendSSHData, SendLocalShellData, SendDockerExecData } = window.wailsBindings || {};

    if (session && session.type === 'docker-exec') {
      if (typeof SendDockerExecData === 'function') {
        SendDockerExecData(sessionId, data).catch(error => {
          console.error('Failed to send docker exec data:', error);
        });
      }
    } else if (session && session.type === 'local') {
      if (typeof SendLocalShellData === 'function') {
        SendLocalShellData(sessionId, data).catch(error => {
          console.error('Failed to send local shell data:', error);
        });
      }
    } else {
      if (typeof SendSSHData === 'function') {
        sendOrdered(sessionId, SendSSHData, data).catch(error => {
          console.error('Failed to send SSH data:', error);
        });
      }
    }
  }

  function encodeBinaryString(octets) {
    let binary = '';
    for (let i = 0; i < octets.length; i++) {
      binary += String.fromCharCode(octets[i]);
    }
    return binary;
  }

  function encodeBase64(octets) {
    return btoa(encodeBinaryString(octets));
  }

  function handleZModemTransfer(sessionId, octets) {
    if (!$connectionsStore.has(sessionId)) {
      return;
    }

    const session = $connectionsStore.get(sessionId);
    // Docker Exec 不支持 ZMODEM，避免误发到 SSH 通道
    if (session?.type === 'docker-exec') {
      return;
    }
    const {
      SendSSHData,
      SendSSHDataBinary,
      SendLocalShellData,
      SendLocalShellDataBinary
    } = window.wailsBindings || {};

    if (session && session.type === 'local') {
      if (typeof SendLocalShellDataBinary === 'function') {
        const encoded = encodeBase64(octets);
        SendLocalShellDataBinary(sessionId, encoded).catch(error => {
          console.error('Failed to send local shell binary data:', error);
        });
      } else if (typeof SendLocalShellData === 'function') {
        const binary = encodeBinaryString(octets);
        SendLocalShellData(sessionId, binary).catch(error => {
          console.error('Failed to send local shell data:', error);
        });
      }
    } else {
      if (typeof SendSSHDataBinary === 'function') {
        const encoded = encodeBase64(octets);
        sendOrdered(sessionId, SendSSHDataBinary, encoded).catch(error => {
          console.error('Failed to send SSH binary data:', error);
        });
      } else if (typeof SendSSHData === 'function') {
        const binary = encodeBinaryString(octets);
        sendOrdered(sessionId, SendSSHData, binary).catch(error => {
          console.error('Failed to send SSH data:', error);
        });
      }
    }
  }

  // 处理终端大小调整
  function handleTerminalResize(sessionId, cols, rows) {
    if (!$connectionsStore.has(sessionId)) {
      return;
    }

    const session = $connectionsStore.get(sessionId);
    if (session?.disconnected) return;
    const { ResizeSSH, ResizeLocalShell, ResizeDockerExec } = window.wailsBindings || {};

    if (session && session.type === 'docker-exec') {
      if (typeof ResizeDockerExec === 'function') {
        ResizeDockerExec(sessionId, cols, rows).catch(error => {
          console.error('Failed to resize docker exec terminal:', error);
        });
      }
    } else if (session && session.type === 'local') {
      if (typeof ResizeLocalShell === 'function') {
        ResizeLocalShell(sessionId, cols, rows).catch(error => {
          console.error('Failed to resize local terminal:', error);
        });
      }
    } else {
      if (typeof ResizeSSH === 'function') {
        ResizeSSH(sessionId, cols, rows).catch(error => {
          console.error('Failed to resize SSH terminal:', error);
        });
      }
    }
  }

  // 订阅输出事件（导出供 App.svelte 使用）
  export function subscribeToOutput(sessionId) {
    // Wails 事件系统
    const eventName = `ssh:output:${sessionId}`;
    const unsubscribe = EventsOn(eventName, (encodedData) => {
      const terminal = terminalRefs[sessionId];
      if (terminal) {
        // 解码 base64 数据以获取原始二进制字节
        // ZMODEM 协议需要原始二进制数据
        const decodedData = atob(encodedData);
        const octets = new Uint8Array(decodedData.length);
        for (let i = 0; i < decodedData.length; i++) {
          octets[i] = decodedData.charCodeAt(i);
        }
        rememberTerminalOutput(sessionId, octets);
        maybeUpdateCwdFromOutput(sessionId, octets, false);
        terminal.write(octets);
      }
    });
    sessionUnsubscribers.set(sessionId, unsubscribe);
    subscribeToSessionClosed(sessionId, 'ssh');
  }

  /** 订阅 Docker Exec 输出（base64，与 ssh:output 相同）；结束事件只标记断开，保留页签供查看输出。 */
  function subscribeToDockerExecOutput(sessionId) {
    const unsubscribe = EventsOn(`docker:exec:${sessionId}`, (encodedData) => {
      writeDockerExecChunk(sessionId, { octets: decodeBase64Output(encodedData) });
    });
    sessionUnsubscribers.set(sessionId, unsubscribe);
    const closeUnsubscribe = EventsOn(`docker:exec-closed:${sessionId}`, () => {
      markDockerExecDisconnected(sessionId);
    });
    sessionCloseUnsubscribers.set(sessionId, closeUnsubscribe);
  }

  function unsubscribeDockerExec(sessionId) {
    sessionUnsubscribers.get(sessionId)?.();
    sessionUnsubscribers.delete(sessionId);
    sessionCloseUnsubscribers.get(sessionId)?.();
    sessionCloseUnsubscribers.delete(sessionId);
    dockerExecPending.delete(sessionId);
    dockerExecClosedEarly.delete(sessionId);
  }

  /** 按到达顺序写入；页签未建或 Terminal 未挂载时排队，挂载后按序冲刷。 */
  function writeDockerExecChunk(sessionId, chunk) {
    const terminal = terminalRefs[sessionId];
    if (terminal && !dockerExecPending.has(sessionId)) {
      writeDockerExecChunkTo(terminal, sessionId, chunk);
      return;
    }
    const queue = dockerExecPending.get(sessionId) || [];
    queue.push(chunk);
    dockerExecPending.set(sessionId, queue);
    if ($connectionsStore.has(sessionId)) scheduleDockerExecFlush(sessionId);
  }

  function writeDockerExecChunkTo(terminal, sessionId, chunk) {
    if (typeof chunk.line === 'string') {
      terminal.writeln?.(chunk.line);
      return;
    }
    rememberTerminalOutput(sessionId, chunk.octets);
    terminal.write(chunk.octets);
  }

  function decodeBase64Output(encodedData) {
    const decodedData = atob(encodedData);
    const octets = new Uint8Array(decodedData.length);
    for (let i = 0; i < decodedData.length; i++) {
      octets[i] = decodedData.charCodeAt(i);
    }
    return octets;
  }

  function scheduleDockerExecFlush(sessionId) {
    if (dockerExecFlushScheduled.has(sessionId)) return;
    dockerExecFlushScheduled.add(sessionId);
    flushDockerExecPending(sessionId);
  }

  async function flushDockerExecPending(sessionId, attempt = 0) {
    await tick();
    if (!dockerExecPending.has(sessionId)) {
      dockerExecFlushScheduled.delete(sessionId);
      return;
    }
    const terminal = terminalRefs[sessionId];
    if (!terminal) {
      if (attempt < 20) {
        setTimeout(() => flushDockerExecPending(sessionId, attempt + 1), 50);
      } else {
        // 保留队列，下一个输出块到达时再冲刷
        dockerExecFlushScheduled.delete(sessionId);
      }
      return;
    }
    const queue = dockerExecPending.get(sessionId) || [];
    dockerExecPending.delete(sessionId);
    dockerExecFlushScheduled.delete(sessionId);
    for (const chunk of queue) {
      writeDockerExecChunkTo(terminal, sessionId, chunk);
    }
  }

  function markDockerExecDisconnected(sessionId) {
    if ($connectionsStore.has(sessionId)) {
      connectionsStore.update(conns => {
        const current = conns.get(sessionId);
        if (current) {
          current.connected = false;
          conns.set(sessionId, current);
        }
        return conns;
      });
    } else {
      // StartDockerExec 尚未返回、页签未建：建页签时直接标记为断开
      dockerExecClosedEarly.add(sessionId);
    }
    writeDockerExecChunk(sessionId, { line: '\r\n[容器终端已断开]' });
  }

  function subscribeToSessionClosed(sessionId, type) {
    const eventName = `${type}:closed:${sessionId}`;
    const unsubscribe = EventsOn(eventName, (payload) => {
      if (type === 'ssh' && payload?.reason === 'disconnected') {
        const auto = $connectionsStore.get(sessionId)?.connection?.metadata?.auto_reconnect === 'true';
        markSSHDisconnected(sessionId, auto);
        if (auto) scheduleRetry(sessionId);
        terminalRefs[sessionId]?.writeln('\r\n[SSH 连接已断开，可重新连接。未完成的命令不会自动重发。]');
        return;
      }
      handleBackendSessionClosed(sessionId).catch(error => {
        console.error('Failed to remove closed session:', error);
      });
    });
    sessionCloseUnsubscribers.set(sessionId, unsubscribe);
  }

  onDestroy(() => {
    for (const id of retries.keys()) forgetRetry(id);
    // 取消所有订阅
    sessionUnsubscribers.forEach(unsubscribe => {
      unsubscribe();
    });
    sessionCloseUnsubscribers.forEach(unsubscribe => {
      unsubscribe();
    });

    if (handleDatabaseTableSelectEvent) {
      window.removeEventListener('database:table-select', handleDatabaseTableSelectEvent);
    }

    if (handleDatabaseTableStructureEvent) {
      window.removeEventListener('database:table-structure', handleDatabaseTableStructureEvent);
    }

    if (handleDatabaseNewQueryEvent) {
      window.removeEventListener('database:new-query', handleDatabaseNewQueryEvent);
    }

    if (handleAppearanceUpdatedEvent) {
      window.removeEventListener('app:appearance-updated', handleAppearanceUpdatedEvent);
    }
  });


  function applyCommandSuggestSettings(settings) {
    if (!settings || typeof settings !== 'object') {
      return;
    }
    if (typeof settings.hide_ops_commands === 'boolean') hideOpsCommands = settings.hide_ops_commands;
    if (typeof settings.command_suggest_enabled === 'boolean') {
      commandSuggestEnabled = settings.command_suggest_enabled;
    }
    const limit = Number(settings.command_suggest_limit);
    if (Number.isFinite(limit) && limit > 0) {
      commandSuggestLimit = limit;
    }
    if (typeof settings.command_suggest_tab_accept === 'boolean') {
      commandSuggestTabAccept = settings.command_suggest_tab_accept;
    }
  }

  async function loadCommandSuggestSettings() {
    try {
      const GetSettings = window.wailsBindings?.GetSettings;
      if (typeof GetSettings !== 'function') {
        return;
      }
      const settings = await GetSettings();
      applyCommandSuggestSettings(settings);
    } catch (error) {
      console.warn('Failed to load command suggest settings:', error);
    }
  }

  onMount(async () => {
    // 加载 Wails 绑定到全局
    if (window.wailsBindings) {
      console.log('Wails bindings already loaded');
    }

    await loadCommandSuggestSettings();

    // 将 terminalRefs 存储到全局，供 App.svelte 访问
    window.terminalRefs = terminalRefs;

    // 将 sessionUnsubscribers 存储到全局
    if (!window.sessionUnsubscribers) {
      window.sessionUnsubscribers = sessionUnsubscribers;
    }

    console.log('TerminalPanel mounted, subscribing to events for sessions:', sessionsList);

    handleAppearanceUpdatedEvent = (event) => {
      const detail = event?.detail;
      if (detail && typeof detail === 'object') {
        applyCommandSuggestSettings(detail);
        return;
      }
      loadCommandSuggestSettings();
    };
    window.addEventListener('app:appearance-updated', handleAppearanceUpdatedEvent);

    handleDatabaseTableSelectEvent = (event) => {
      const detail = event?.detail;
      if (!detail) return;
      openDatabaseTablePanel(detail);
    };
    window.addEventListener('database:table-select', handleDatabaseTableSelectEvent);
    handleDatabaseTableStructureEvent = (event) => {
      const detail = event?.detail;
      if (!detail) return;
      openDatabaseTableDesignerPanel({ ...detail, mode: 'design' });
    };
    window.addEventListener('database:table-structure', handleDatabaseTableStructureEvent);
    handleDatabaseNewQueryEvent = (event) => {
      const detail = event?.detail;
      if (!detail) return;
      openDatabaseQueryPanel(detail);
    };
    window.addEventListener('database:new-query', handleDatabaseNewQueryEvent);

    // 聚焦当前活动的终端
    await tick();
    if ($activeSessionIdStore && terminalRefs[$activeSessionIdStore]) {
      setTimeout(() => {
        terminalRefs[$activeSessionIdStore].focus();
      }, 100);
    }
  });
</script>

<div class="h-full flex flex-col ops-workspace-chrome" class:has-session={!!activeVisibleSession} on:click={closeTabContextMenu}>
  <!-- 标签栏 -->
  <div class="session-tabbar flex items-center border-b overflow-x-auto" style="border-color: var(--glass-border);">
    {#if visibleSessions.length === 0}
      <div class="px-4 py-2 text-xs ops-muted">
        {mode === 'database' ? '没有数据库会话' : mode === 'docker' ? '没有 Docker 会话' : mode === 'tunnel' ? '隧道管理' : '没有活动连接'}
      </div>
    {:else}
      {#each visibleSessions as session (session.sessionId)}
        <div
          class="session-tab group flex items-center gap-2 px-3 py-2 border-r cursor-pointer transition-all min-w-[168px] {
            $activeSessionIdStore === session.sessionId
              ? 'session-tab--active text-gray-900 dark:text-white'
              : 'text-gray-600 dark:text-gray-300'
          }"
          style="border-color: var(--glass-border); --tab-accent: {sessionAccentColor(session.sessionId)};"
          role="button"
          tabindex="0"
          on:click={() => handleTabChange(session.sessionId)}
          on:dblclick={() => startEditTab(session.sessionId)}
          on:contextmenu={(event) => openTabContextMenu(session, event)}
          on:selectstart|preventDefault
          on:keydown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              handleTabChange(session.sessionId);
            }
          }}
        >
          <div class={`w-2 h-2 rounded-full flex-shrink-0 ${
            session.connected ? 'bg-green-500' : 'bg-gray-400 dark:bg-gray-600'
          }`} />

          {#if editingTabId === session.sessionId}
            <input
              type="text"
              bind:value={editingTabName}
              on:blur={finishEditTab}
              on:keydown={handleKeyDown}
              class="flex-1 bg-transparent text-sm outline-none px-1"
              focus
            />
          {:else}
            <div class="flex-1 min-w-0 flex flex-col leading-tight">
              <span class="text-xs font-medium truncate">{sessionTabTitle(session, tabOrdinalMap.get(session.sessionId) || 1, tabSizeMap.get(tabSizeKey(session)) || 1)}</span>
              <span class="text-[10px] ops-muted truncate">{sessionTabSubtitle(session)}</span>
            </div>
          {/if}

          <button
            on:click={(e) => handleTabClose(session.sessionId, e)}
            class="opacity-0 group-hover:opacity-100 p-0.5 hover:bg-gray-200 dark:hover:bg-gray-600 rounded transition-opacity"
          >
            <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>
      {/each}
    {/if}

    {#if mode === 'tunnel'}
      <button type="button" class="ops-icon-button px-3 py-2 text-xs whitespace-nowrap" on:click={onCreateTunnel}>＋ 新建隧道</button>
    {/if}
    {#if mode === 'ssh'}
    <button
      on:click={handleNewLocalTerminal}
      class="ops-icon-button flex items-center gap-2 px-3 py-2 transition-colors min-w-[44px]"
      title="打开本地终端"
    >
      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4" />
      </svg>
    </button>
    <button
      on:click={() => { batchOpen = true; }}
      disabled={!batchTargets.length}
      class="ops-icon-button flex items-center gap-1.5 px-3 py-2 transition-colors text-xs font-medium whitespace-nowrap disabled:opacity-40 disabled:cursor-not-allowed"
      title={batchTargets.length ? '把一条命令同时发送到多个已连接页签' : '没有已连接的 SSH 页签'}
    >
      <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6h16M4 12h10M4 18h13M17 15l3 3-3 3" transform="translate(0 -3)" />
      </svg>
      批量执行{batchTargets.length ? `（${batchTargets.length}）` : ''}
    </button>
    {/if}
  </div>

  {#if mode === 'ssh' && (sshActive || !hideOpsCommands)}
    <div class="console-actions" role="toolbar" aria-label="终端操作">
      {#if sshActive}
        <span class="endpoint" title={sessionTabSubtitle(sshActive)}><i class:online={sshActive.connected}></i>{sessionTabSubtitle(sshActive)}</span>
        {#if comparing}
          <button on:click={() => vertical = !vertical}>{vertical ? '左右排列' : '上下排列'}</button>
          <button on:click={() => splitWith('')}>退出分屏</button>
        {:else if sshActive.connected && peerSessions.length}
          <select aria-label="选择分屏会话" value="" on:change={e => splitWith(e.currentTarget.value)}>
            <option value="">分屏对照</option>
            {#each peerSessions as peer (peer.sessionId)}
              <option value={peer.sessionId}>{sessionTabTitle(peer, tabOrdinalMap.get(peer.sessionId), tabSizeMap.get(tabSizeKey(peer)))} · {sessionTabSubtitle(peer)}</option>
            {/each}
          </select>
        {/if}
        {#if sshActive.retryStatus}
          <span class="text-xs ops-muted">{sshActive.retryStatus}</span>
          <button on:click={() => stopRetry(sshActive.sessionId)}>停止重连</button>
        {:else if sshActive.disconnected}
          <button class="ops-primary-button" on:click={() => handleConnect($assetsStore.find(c => c.id === sshActive.connection.id) || sshActive.connection, sshActive.sessionId)}>重新连接</button>
        {:else}
          <button on:click={() => sshActive.type === 'local' ? handleNewLocalTerminal() : handleConnect(sshActive.connection)}>再开一个</button>
        {/if}
        <button on:click={() => { terminalRefs[sshActive.sessionId]?.clear(); terminalRefs[sshActive.sessionId]?.focus(); }}>清屏</button>
        <button on:click={() => { terminalRefs[sshActive.sessionId]?.scrollToBottom(); terminalRefs[sshActive.sessionId]?.focus(); }}>到底部</button>
      {/if}
      {#if !hideOpsCommands}
        <button class="command-trigger" on:click={() => commandTarget = { id: activeVisibleSession?.sessionId }} aria-haspopup="dialog">
          <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M2 3l5 5-5 5m6-1h6"/></svg>命令提示
        </button>
      {/if}
    </div>
  {/if}
  {#if commandTarget}
    <OperationsCommands target={activeVisibleSession} onClose={closeCommands} onInsert={fillCommand}/>
  {/if}

  {#if dockerExecError}
    <div class="px-3 py-1.5 text-xs border-b" role="alert" style="color: var(--danger, #ef4444); border-color: var(--glass-border);">{dockerExecError}</div>
  {/if}

  <!-- 终端内容：保留全部会话挂载，仅按当前活动标签显示 -->
  {#if mode === 'ssh' && !visibleSessions.length}
    <SshStart assets={$assetsStore} onLocal={handleNewLocalTerminal} onConnect={handleConnect}/>
  {/if}
  {#if sessionsList.length > 0 || showTunnelList}
    <div class="terminal-stage flex-1 min-h-0" class:parked={mode === 'ssh' && !visibleSessions.length}>
    <div bind:clientWidth={viewportWidth} bind:clientHeight={viewportHeight}
      class:vertical class:comparing style:--split-ratio={$splitRatio + '%'}
      class="terminal-content-area relative flex-1 flex flex-col ops-terminal-viewport" class:ops-terminal-viewport--console={viewportIsConsole} class:ops-terminal-viewport--panel={!viewportIsConsole} style="--session-accent: {activeVisibleSession ? sessionAccentColor(activeVisibleSession.sessionId) : 'transparent'};">
      {#if showTunnelList}
        <section class="tunnel-list" aria-label="已保存的隧道">
          <h2>SSH 隧道</h2>
          {#each $assetsStore.filter(asset => asset.type === 'tunnel') as asset (asset.id)}
            <button type="button" on:click={() => openTunnelSession({ asset, sessionId: `tunnel-${asset.id}` })}>
              <strong>{asset.name}</strong>
              <span>{asset.group} · {asset.tunnel_rules?.length || 0} 条规则</span>
              <span>管理 →</span>
            </button>
          {:else}
            <p>暂无隧道。点击上方“新建隧道”，选择 SSH 服务器并添加转发规则。</p>
          {/each}
        </section>
      {/if}
      {#if comparing}
        <div class="split-grip" role="separator" tabindex="0" aria-valuenow={$splitRatio} aria-valuemin="20" aria-valuemax="80"
          aria-orientation={vertical ? 'horizontal' : 'vertical'} aria-label="调整终端分屏" title="拖动调整，双击等分" use:resizePane={splitResize}></div>
      {/if}
      {#each sessionsList as session (session.sessionId)}
        <div
          class:first-pane={comparing && splitIds[0] === session.sessionId}
          class:second-pane={comparing && splitIds[1] === session.sessionId}
          on:pointerdown|capture={() => { if (comparing && splitIds.includes(session.sessionId)) activeSessionIdStore.set(session.sessionId); }}
          on:focusin={() => { if (comparing && splitIds.includes(session.sessionId) && $activeSessionIdStore !== session.sessionId) activeSessionIdStore.set(session.sessionId); }}
          class="terminal-wrapper {
            $activeSessionIdStore === session.sessionId && sessionMatchesMode(session, mode) ? 'active' : 'inactive'
          }"
        >
          <!-- 终端 / 数据库面板窗口：信息已在标签栏，不再重复工具条 -->
          <div class="flex-1 overflow-hidden h-full">
            {#if session.type === 'database' && session.panelType === 'database-list'}
      <SelectedDatabaseObjects
        sessionId={session.sessionId}
        dbConfig={session.connection}
        on:open-table-structure={(event) => openDatabaseTableDesignerPanel({ ...event.detail, mode: 'design' })}
        on:open-table-designer={(event) => openDatabaseTableDesignerPanel(event.detail)}
        on:open-table-data={(event) => openDatabaseTablePanel(event.detail)}
        on:database:new-query={(event) => openDatabaseQueryPanel(event.detail)}
      />
            {:else if session.type === 'database' && session.panelType === 'database-table'}
              <DatabaseTablePanel
                panelId={session.sessionId}
                on:database:new-query={(event) => openDatabaseQueryPanel(event.detail)}
                sessionId={session.dbSessionId}
                dbConfig={session.connection}
                databaseName={session.databaseName}
                schemaName={session.schemaName}
                tableName={session.tableName}
              />
            {:else if session.type === 'database' && session.panelType === 'database-query'}
              <DatabaseTablePanel
                panelId={session.sessionId}
                on:database:new-query={(event) => openDatabaseQueryPanel(event.detail)}
                sessionId={session.dbSessionId}
                dbConfig={session.connection}
                databaseName={session.databaseName}
                schemaName={session.schemaName}
                initialQuery={session.initialQuery}
              />
            {:else if session.type === 'database' && session.panelType === 'database-table-designer'}
              <TableStructurePanel
                sessionId={session.dbSessionId}
                dbConfig={session.connection}
                databaseName={session.databaseName}
                schemaName={session.schemaName}
                tableName={session.tableName}
                mode={session.designerMode}
                on:created={(event) => onTableCreated(session.sessionId, event.detail)}
              />
            {:else if session.type === 'database' && session.panelType === 'native-database'}
              <NativeDatabasePanel sessionId={session.sessionId} dbConfig={session.connection} />
            {:else if session.type === 'tunnel'}
              {#key session.tunnelRevision}
                <TunnelWorkspace
                  asset={session.connection}
                  onEdit={onEditTunnel}
                  onStatus={(ok) => handleWorkspaceStatus(session.sessionId, ok)}
                  active={$activeSessionIdStore === session.sessionId && sessionMatchesMode(session, mode)}
                />
              {/key}
            {:else if session.type === 'docker'}
              <DockerWorkspace
                active={$activeSessionIdStore === session.sessionId && sessionMatchesMode(session, mode)}
                sessionId={session.sessionId}
                connection={session.connection}
                onStatus={(ok) => handleWorkspaceStatus(session.sessionId, ok)}
                onExec={(payload) => openDockerExecSession(session.sessionId, payload)}
              />
            {:else}
              <Terminal
                bind:this={terminalRefs[session.sessionId]}
                sessionId={session.sessionId}
                connectionId={session.type === 'docker-exec' ? null : (session.connection?.id || null)}
                commandSuggestEnabled={commandSuggestEnabled && session.type !== 'docker-exec'}
                commandSuggestLimit={commandSuggestLimit}
                commandSuggestTabAccept={commandSuggestTabAccept}
                encoding={normalizeTerminalCharset(session.connection?.metadata?.encoding || session.connection?.encoding)}
                encodingEnabled={session.type !== 'local' && session.type !== 'database' && session.type !== 'docker-exec'}
                onEncodingChange={(charset) => handleLiveCharsetChange(session.sessionId, charset)}
                onData={handleTerminalData}
                onResize={handleTerminalResize}
                onZModemTransfer={handleZModemTransfer}
              />
            {/if}
          </div>
        </div>
      {/each}
    </div>
    </div>
  {:else if mode !== 'ssh'}
    <div class="terminal-stage flex-1 min-h-0 flex items-center justify-center ops-muted">
      <div class="text-center ops-glass rounded-2xl px-8 py-7">
        <div class="text-base font-medium mb-2" style="color: var(--text-primary);">未选择连接</div>
        <div class="text-xs">从左侧资产列表选择一个服务器开始连接</div>
      </div>
    </div>
  {/if}
</div>

{#if showTabContextMenu && tabContextSessionId}
  <div
    class="ops-flyout fixed z-[120] w-44 rounded-xl py-1"
    style={`top: ${tabContextPosition.y}px; left: ${tabContextPosition.x}px;`}
    role="menu"
    use:portalToBody
    on:click|stopPropagation
  >
    <button
      type="button"
      class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-gray-700 disabled:opacity-40 disabled:hover:bg-transparent disabled:cursor-not-allowed"
      disabled={!tabCloseMenuFlags.canCloseAll}
      on:click={() => requestTabCloseAction('all')}
    >
      全部关闭
    </button>
    <button
      type="button"
      class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-gray-700 disabled:opacity-40 disabled:hover:bg-transparent disabled:cursor-not-allowed"
      disabled={!tabCloseMenuFlags.canCloseLeft}
      on:click={() => requestTabCloseAction('left')}
    >
      关闭左侧
    </button>
    <button
      type="button"
      class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-gray-700 disabled:opacity-40 disabled:hover:bg-transparent disabled:cursor-not-allowed"
      disabled={!tabCloseMenuFlags.canCloseRight}
      on:click={() => requestTabCloseAction('right')}
    >
      关闭右侧
    </button>
    <button
      type="button"
      class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-gray-700 disabled:opacity-40 disabled:hover:bg-transparent disabled:cursor-not-allowed"
      disabled={!tabCloseMenuFlags.canCloseOthers}
      on:click={() => requestTabCloseAction('others')}
    >
      关闭其它
    </button>
  </div>
{/if}

<ConfirmDialog
  bind:isOpen={showCloseConfirm}
  title={closeConfirmCopy.title}
  message={closeConfirmCopy.message}
  type="warning"
  confirmText="确定关闭"
  cancelText="取消"
  onConfirm={handleConfirmClose}
  onCancel={handleCancelClose}
/>

<BatchExecuteDialog
  bind:isOpen={batchOpen}
  targets={batchTargets}
  onClose={() => { batchOpen = false; }}
  onExecute={executeBatch}
/>

<ConfirmDialog
  bind:isOpen={showSavePasswordConfirm}
  title={confirmTitle}
  message={confirmMessage}
  type={confirmType}
  confirmText="确定"
  cancelText="取消"
  onConfirm={handleSavePasswordConfirm}
  onCancel={handleSavePasswordCancel}
/>

<InputDialog
  bind:isOpen={showAuthInput}
  title={authInputTitle}
  message={authInputMessage}
  placeholder={authInputPlaceholder}
  defaultValue={authInputDefault}
  inputType={authInputType}
  allowEmpty={authInputAllowEmpty}
  trimValue={authInputTrim}
  confirmText="确定"
  cancelText="取消"
  onConfirm={handleAuthInputConfirm}
  onCancel={handleAuthInputCancel}
/>

<style>
  .session-tabbar {
    background: color-mix(in srgb, var(--glass-bg) 75%, transparent);
    backdrop-filter: blur(14px) saturate(var(--glass-saturate));
    -webkit-backdrop-filter: blur(14px) saturate(var(--glass-saturate));
  }

  .session-tab {
    background: transparent;
    border-bottom: 2px solid transparent;
    transition: background-color var(--trans-fast), border-color var(--trans-fast), color var(--trans-fast);
    user-select: none;
    -webkit-user-select: none;
    -webkit-touch-callout: none;
  }

  .session-tab:hover {
    background: color-mix(in srgb, var(--glass-highlight) 55%, transparent);
  }

  .session-tab {
    box-shadow: inset 3px 0 0 var(--tab-accent, transparent);
  }

  .session-tab--active {
    background: color-mix(in srgb, var(--glass-bg-strong) 88%, var(--accent-subtle));
    border-bottom-color: var(--tab-accent, var(--ops-signal));
    box-shadow: inset 3px 0 0 var(--tab-accent, var(--ops-signal)), inset 0 -2px 0 var(--tab-accent, var(--ops-signal));
  }

  .tunnel-list { overflow: auto; padding: 20px; color: var(--text-primary); font-size: 13px; }
  .tunnel-list h2 { margin-bottom: 12px; font-size: 16px; font-weight: 600; }
  .tunnel-list button {
    display: flex; align-items: center; gap: 10px; flex-wrap: wrap;
    width: 100%; text-align: left; padding: 12px; overflow-wrap: anywhere;
    border-bottom: 1px solid var(--border-primary); color: var(--text-secondary);
  }
  .tunnel-list strong { color: var(--text-primary); }
  .tunnel-list button:hover { background: var(--bg-hover); }
  .tunnel-list button span:last-child { color: var(--accent-hover); margin-left: auto; }

  .console-actions {
    display:flex; align-items:center; gap:4px; flex-wrap:wrap; padding:6px 12px;
    color:var(--text-secondary); font-size:12px; border-bottom:1px solid var(--glass-border);
    background:var(--glass-bg); backdrop-filter:blur(12px);
  }
  .console-actions button,.console-actions select {
    padding:4px 8px; border-radius:6px; white-space:nowrap; font-size:12px;
    color:inherit; cursor:pointer; background:transparent;
  }
  .console-actions select { max-width:114px; }
  .console-actions .command-trigger,.console-actions button:hover,.console-actions select:hover {
    color:var(--accent-hover); background:var(--accent-subtle);
  }
  .command-trigger { display:flex; align-items:center; gap:5px; margin-left:auto; }
  .endpoint { flex:1; min-width:82px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  .endpoint i { display:inline-block; width:7px; height:7px; border-radius:50%; margin-right:7px; background:var(--text-secondary); }
  .endpoint .online { background:#10b981; }
  .terminal-stage.parked { display:none; }
  .terminal-stage {
    display: flex;
    flex-direction: column;
    padding: 10px 12px 12px;
    min-height: 0;
  }

  .terminal-content-area {
    position: relative;
    flex: 1;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    min-height: 0;
  }

  /* 与活动页签同色的顶部锚点带：在哪个页签下操作一眼可辨 */
  .terminal-content-area::before {
    content: '';
    display: block;
    height: 3px;
    flex-shrink: 0;
    background: var(--session-accent, transparent);
    transition: background-color 180ms ease;
  }

  .terminal-wrapper {
    position: absolute;
    top: 0;
    left: 0;
    width: 100%;
    height: 100%;
    padding: 0;
    display: flex;
    flex-direction: column;
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.15s ease;
  }

  .terminal-wrapper.inactive {
    opacity: 0;
    pointer-events: none;
  }

  .terminal-wrapper.active {
    opacity: 1;
    pointer-events: auto;
    z-index: 1;
  }

  .comparing .terminal-wrapper:is(.first-pane,.second-pane) {
    opacity:1; pointer-events:auto; width:calc(var(--split-ratio) - 4px); transition:none;
    box-shadow:inset 0 0 0 1px var(--glass-border); padding:2px;
  }
  .comparing .terminal-wrapper.active { box-shadow:inset 0 0 0 2px var(--session-accent); }
  .comparing .terminal-wrapper.second-pane { left:calc(var(--split-ratio) + 4px); width:calc(100% - var(--split-ratio) - 4px); }
  .comparing.vertical .terminal-wrapper:is(.first-pane,.second-pane) { width:100%; left:0; height:calc(var(--split-ratio) - 4px); }
  .comparing.vertical .terminal-wrapper.second-pane { top:calc(var(--split-ratio) + 4px); height:calc(100% - var(--split-ratio) - 4px); }
  .split-grip { position:absolute; z-index:3; left:calc(var(--split-ratio) - 4px); width:8px; height:100%; background:var(--glass-border); cursor:col-resize; touch-action:none; }
  .vertical .split-grip { top:calc(var(--split-ratio) - 4px); left:0; width:100%; height:8px; cursor:row-resize; }
  .split-grip:hover,.split-grip[data-dragging] { background:var(--accent-primary); }

  @media (prefers-reduced-motion: reduce) {
    .session-tab,
    .terminal-wrapper {
      transition: none;
    }
  }
</style>
