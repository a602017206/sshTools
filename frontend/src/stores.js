import { writable, derived } from 'svelte/store';
import { ASSET_DOMAINS } from './lib/assetDomain.js';

export const assetsStore = writable([]);

// 按分组分组的资产
export const groupedAssetsStore = derived(assetsStore, ($assets) => {
  return $assets.reduce((acc, asset) => {
    if (!acc[asset.group]) {
      acc[asset.group] = [];
    }
    acc[asset.group].push(asset);
    return acc;
  }, {});
});

// ==================== Connections Store ====================
// SSH 连接会话状态

export const connectionsStore = writable(new Map());
export const activeSessionIdStore = writable(null);

// 左侧数据库导航与主内容区共享当前选中的数据库。
export const databaseNavigationStore = writable({});

export function selectDatabaseNavigation(sessionId, databaseName, schemaName = '') {
  if (!sessionId || !databaseName) return;
  databaseNavigationStore.update(current => ({
    ...current,
    [sessionId]: { databaseName, schemaName }
  }));
}

// ==================== Theme Store ====================

const THEME_STORAGE_KEY = 'ssh-tools-theme';

function loadSavedTheme() {
  if (typeof window === 'undefined') return null;
  try {
    return localStorage.getItem(THEME_STORAGE_KEY);
  } catch {
    return null;
  }
}

function saveTheme(theme) {
  if (typeof window === 'undefined') return;
  try {
    localStorage.setItem(THEME_STORAGE_KEY, theme);
  } catch {
  }
}

const savedTheme = loadSavedTheme();
const initialTheme = savedTheme || 'light';

export const themeStore = writable(initialTheme);

export function setTheme(theme) {
  themeStore.set(theme);
  saveTheme(theme);
  if (typeof document !== 'undefined') {
    document.documentElement.classList.toggle('dark', theme === 'dark');
  }
}

export function toggleTheme() {
  themeStore.update(current => {
    const newTheme = current === 'light' ? 'dark' : 'light';
    saveTheme(newTheme);
    if (typeof document !== 'undefined') {
      document.documentElement.classList.toggle('dark', newTheme === 'dark');
    }
    return newTheme;
  });
}

// ==================== UI Store ====================
// UI 状态

function validSize(value, min, max) {
  return Number.isFinite(value) && value >= min && value <= max;
}

// 从 localStorage 加载配置
function loadUIConfig() {
  if (typeof window === 'undefined') return null;
  try {
    const saved = localStorage.getItem('ssh-tools-ui-config');
    if (!saved) return null;

    const config = JSON.parse(saved);

    if (!config || typeof config !== 'object' || Array.isArray(config)) return null;
    // 兼容旧配置中的数字字符串，丢弃超出拖动范围的宽度。
    for (const [key, min, max] of [['sidebarWidth', 200, 420], ['rightPanelWidth', 300, 600]]) {
      const width = Number(config[key]);
      if (validSize(width, min, max)) config[key] = width;
      else delete config[key];
    }
    if (typeof config.paneSizes !== 'object' || Array.isArray(config.paneSizes)) delete config.paneSizes;
    if (config.fileManagerHeight) config.fileManagerHeight = Number(config.fileManagerHeight);

    return config;
  } catch {
    return null;
  }
}

const DOMAIN_IDS = new Set(ASSET_DOMAINS.map(({ id }) => id));

const defaultUIConfig = {
  isDevToolsOpen: false,
  isFileManagerOpen: false,
  isMonitorOpen: false,
  sidebarWidth: 260,
  rightPanelWidth: 320,
  fileManagerHeight: 50,
  activeDomain: 'all',
};

const savedConfig = loadUIConfig();
let hasSidebarWidth = savedConfig?.sidebarWidth != null;
const resolvedActiveDomain = DOMAIN_IDS.has(savedConfig?.activeDomain)
  ? savedConfig.activeDomain
  : defaultUIConfig.activeDomain;

export const uiStore = writable({
  ...defaultUIConfig,
  ...savedConfig,
  activeDomain: resolvedActiveDomain,
});

// 保存配置到 localStorage
uiStore.subscribe($ui => {
  if (typeof window !== 'undefined') {
    try {
      localStorage.setItem('ssh-tools-ui-config', JSON.stringify($ui));
    } catch {
      // 忽略存储错误
    }
  }
});

export const isDevToolsOpenStore = derived(uiStore, ($ui) => $ui.isDevToolsOpen);
export const isFileManagerOpenStore = derived(uiStore, ($ui) => $ui.isFileManagerOpen);
export const isMonitorOpenStore = derived(uiStore, ($ui) => $ui.isMonitorOpen);
export const sidebarWidthStore = derived(uiStore, ($ui) => $ui.sidebarWidth);
export const rightPanelWidthStore = derived(uiStore, ($ui) => $ui.rightPanelWidth);
export const fileManagerHeightStore = derived(uiStore, ($ui) => $ui.fileManagerHeight);

// 同一用途的分栏共用本机尺寸。默认值为 null 时由页面的 CSS 决定高度。
export function paneSize(name, reset, min, max) {
  const { subscribe } = derived(uiStore, ui => {
    const size = ui.paneSizes?.[name];
    return validSize(size, min, max) ? size : reset;
  });
  function set(value) {
    if (value !== reset && !validSize(value, min, max)) return;
    uiStore.update(ui => {
      const paneSizes = { ...ui.paneSizes };
      if (value === reset) delete paneSizes[name];
      else paneSizes[name] = value;
      return { ...ui, paneSizes };
    });
  }
  return { subscribe, set };
}

// UI 动作
export function toggleDevTools() {
  uiStore.update($ui => ({ ...$ui, isDevToolsOpen: !$ui.isDevToolsOpen }));
}

export function toggleFileManager() {
  uiStore.update($ui => ({ ...$ui, isFileManagerOpen: !$ui.isFileManagerOpen }));
}

export function toggleMonitor() {
  uiStore.update($ui => ({ ...$ui, isMonitorOpen: !$ui.isMonitorOpen }));
}

export function restoreSidebarWidth(width) {
  if (!hasSidebarWidth && validSize(width, 200, 420)) setSidebarWidth(width);
}

export function setSidebarWidth(width) {
  hasSidebarWidth = true;
  uiStore.update($ui => ({ ...$ui, sidebarWidth: width }));
}

export function setRightPanelWidth(width) {
  uiStore.update($ui => ({ ...$ui, rightPanelWidth: width }));
}

export function setFileManagerHeight(height) {
  uiStore.update($ui => ({ ...$ui, fileManagerHeight: height }));
}

export function setActiveDomain(domainId) {
  const next = DOMAIN_IDS.has(domainId) ? domainId : 'all';
  uiStore.update($ui => ({ ...$ui, activeDomain: next }));
}

// ==================== Table Structure Store ====================
// 表结构面板状态

export const tableStructureStore = writable({
  isOpen: false,
  sessionId: null,
  databaseName: '',
  schemaName: '',
  tableName: '',
  dbConfig: null,
  mode: 'design'
});

export function showTableStructure({ sessionId, databaseName, schemaName = '', tableName, dbConfig, mode = 'design' }) {
  tableStructureStore.set({
    isOpen: true,
    sessionId,
    databaseName,
    schemaName,
    tableName,
    dbConfig,
    mode
  });
}

export function hideTableStructure() {
  tableStructureStore.update($state => ({ ...$state, isOpen: false }));
}
// ==================== File Manager Config Store ====================
// 文件管理器配置存储（通过后端持久化到 ~/.ahasshtools/config.json）
// 文件管理器配置存储（通过后端持久化到 ~/.ahasshtools/config.json）

const FILEMANAGER_CONFIG_KEY = 'ssh-tools-filemanager-config-temp';

// 文件管理器配置（临时缓存，实际值从后端加载）
const defaultFileManagerConfig = {
  directoryTracking: false,
  historyEnabled:    true,
  historyLimit:     5,
  history:          [],
  favorites:        [],
};

export const fileManagerConfigStore = writable({
  ...defaultFileManagerConfig,
});

// 辅助函数：获取当前会话的配置
export async function loadFileManagerConfig(connectionId) {
  if (typeof window === 'undefined' || !window.wailsBindings) return null;

  try {
    const { GetFileManagerSettings } = window.wailsBindings;
    if (typeof GetFileManagerSettings !== 'function') return null;

    const config = await GetFileManagerSettings(connectionId);
    // Map snake_case backend response to camelCase frontend state
    const mappedConfig = {
      directoryTracking: config?.directory_tracking ?? true,
      historyEnabled: config?.history_enabled ?? true,
      historyLimit: config?.history_limit ?? 5,
      history: config?.history ?? [],
      favorites: config?.favorites ?? [],
    };
    fileManagerConfigStore.set(mappedConfig);
    return mappedConfig;
  } catch (error) {
    console.error('Failed to load file manager config:', error);
    return null;
  }
}

// 辅助函数：更新文件管理器配置
export async function updateFileManagerConfig(connectionId, settings) {
  if (typeof window === 'undefined' || !window.wailsBindings) return;
  
  try {
    const { UpdateFileManagerSettings } = window.wailsBindings;
    if (typeof UpdateFileManagerSettings !== 'function') return;
    
    await UpdateFileManagerSettings(connectionId, settings);
    
    fileManagerConfigStore.update($config => ({ ...$config, ...settings }));
  } catch (error) {
    console.error('Failed to update file manager config:', error);
  }
}

// 辅助函数：获取当前活动的连接 ID
export function getActiveConnectionId() {
  if (typeof window === 'undefined') return null;
  
  // 从 connectionsStore 获取当前会话的连接信息
  const activeSessionId = window.activeSessionIdStoreValue;
  if (!activeSessionId) return null;
  
  const connectionsStore = window.connectionsStoreValue;
  if (!connectionsStore || !connectionsStore.has) return null;
  
  const session = connectionsStore.get(activeSessionId);
  if (!session) return null;
  
  return session.connection?.id || null;
}
