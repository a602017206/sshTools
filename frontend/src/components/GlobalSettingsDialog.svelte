<script>
  import WorkspaceScene from './WorkspaceScene.svelte';
  import Dialog from './ui/Dialog.svelte';
  import JDBCDriverManager from './JDBCDriverManager.svelte';
  import CopilotSettingsSection from './CopilotSettingsSection.svelte';
  import { GLASS_DEFAULTS, applyWorkspaceGlass, workspaceGlassSettings, WORKSPACE_STYLES, resolveWorkspaceStyle, ACCENT_PRESETS, FONT_PRESETS, TERMINAL_FONT_PRESETS, getDefaultAppSettings, resolveTheme } from '../settings/appearance.js';
  import { TERMINAL_THEME_PRESETS, getXtermTheme, resolveTerminalTheme } from '../lib/terminalTheme.js';
  import { mirrorLegacyCopilotFields, resolveActiveModelId } from '../lib/copilotModels.js';

  export let isOpen = false;
  export let value = getDefaultAppSettings();
  export let onSave = () => {};
  export let onCancel = () => {};
  export let onPreview = () => {};

  let draft = getDefaultAppSettings();
  let initializedForOpen = false;
  let activeSection = 'appearance';
  const glassGroups = [
    { key: 'terminal', label: '终端', hint: 'SSH、本地与容器终端' },
    { key: 'panel', label: '数据面板', hint: '数据库、缓存、搜索、消息、容器与隧道' }
  ];
  const glassControls = [
    { key: 'transparency', label: '背景透明度', unit: '%', max: 100 },
    { key: 'blur', label: '毛玻璃', unit: 'px', max: 32 }
  ];
  const themeModes = [
    { id: 'light', label: '浅色' },
    { id: 'dark', label: '深色' },
    { id: 'system', label: '跟随系统' }
  ];
  const sections = [
    { id: 'appearance', label: '外观', icon: 'M3 4h18v13H3z M8 21h8 M12 17v4' },
    { id: 'jdbc', label: '数据库驱动', icon: 'M4 6a8 3 0 1 0 16 0a8 3 0 1 0 -16 0 M4 6v12a8 3 0 0 0 16 0V6 M4 12a8 3 0 0 0 16 0' },
    { id: 'copilot', label: 'AI Copilot', icon: 'M10 3Q9 12 2 13Q9 14 10 22Q11 14 18 13Q11 12 10 3Z M18 2v6 M15 5h6' },
    { id: 'session-log', label: '会话与建议', icon: 'M2 4h20v16H2z M6 9l3 3-3 3 M12 15h5' }
  ];
  $: terminalPreview = getXtermTheme(resolveTerminalTheme(draft.terminal_theme,
    resolveTheme(draft.theme_mode, draft.theme)));
  let providerKeys = {};
  let providerHasKey = {};
  let providerKeyBusy = {};
  let providerKeyError = {};

  $: if (isOpen && !initializedForOpen) {
    draft = normalizeDraft({ ...getDefaultAppSettings(), ...value });
    providerKeys = {};
    providerKeyError = {};
    initializedForOpen = true;
    refreshProviderKeyStatus();
  }

  $: if (!isOpen && initializedForOpen) {
    initializedForOpen = false;
    providerKeys = {};
    providerKeyError = {};
  }

  function clampWallInterval(value) {
    const seconds = Math.floor(Number(value));
    if (!Number.isFinite(seconds) || seconds <= 0) return 15;
    return Math.min(300, Math.max(5, seconds));
  }

  function normalizeDraft(settings) {
    const rest = { ...(settings || {}) };
    delete rest.copilot_api_key;
    delete rest.copilot_provider_keys;
    const retention = Number(rest.session_log_retention_days);
    const suggestLimit = Number(rest.command_suggest_limit);
    const providers = Array.isArray(rest.copilot_providers) ? rest.copilot_providers : [];
    const activeId = resolveActiveModelId(providers, rest.copilot_active_model_id);
    const mirrored = mirrorLegacyCopilotFields(providers, activeId);
    return {
      ...rest,
      ...workspaceGlassSettings(rest),
      workspace_style: resolveWorkspaceStyle(rest.workspace_style).id,
      ambient_effects: rest.ambient_effects === true,
      font_size: Number(rest.font_size) || 14,
      terminal_theme: rest.terminal_theme === 'light' || rest.terminal_theme === 'follow' ? rest.terminal_theme : 'dark',
      terminal_font_size: Number(rest.terminal_font_size) || 14,
      copilot_provider: rest.copilot_provider || 'openai_compatible',
      copilot_providers: providers,
      copilot_active_model_id: activeId,
      copilot_base_url: mirrored.copilot_base_url || rest.copilot_base_url || '',
      copilot_model: mirrored.copilot_model || rest.copilot_model || '',
      copilot_max_tool_rounds: Number(rest.copilot_max_tool_rounds) || 4,
      copilot_max_tool_result_chars: Number(rest.copilot_max_tool_result_chars) || 8000,
      session_log_enabled: rest.session_log_enabled !== false,
      session_log_retention_days: Number.isFinite(retention) && retention > 0 ? Math.floor(retention) : 30,
      session_log_redact_enabled: rest.session_log_redact_enabled !== false,
      hide_ops_commands: rest.hide_ops_commands === true,
      command_suggest_enabled: rest.command_suggest_enabled !== false,
      command_suggest_limit: Number.isFinite(suggestLimit) && suggestLimit > 0 ? Math.floor(suggestLimit) : 8,
      command_suggest_tab_accept: rest.command_suggest_tab_accept === true,
      asset_wall_enabled: rest.asset_wall_enabled !== false,
      asset_wall_probe_interval_seconds: clampWallInterval(rest.asset_wall_probe_interval_seconds),
      asset_wall_metrics_enabled: rest.asset_wall_metrics_enabled !== false
    };
  }

  function handleSave() {
    const next = normalizeDraft(draft);
    const keys = {};
    for (const [providerId, value] of Object.entries(providerKeys || {})) {
      const trimmed = String(value || '').trim();
      if (trimmed) keys[providerId] = trimmed;
    }
    if (Object.keys(keys).length) {
      next.copilot_provider_keys = keys;
    }
    onSave(next);
  }

  async function refreshProviderKeyStatus() {
    const api = window.wailsBindings || window.go?.main?.App || {};
    const next = {};
    for (const provider of draft.copilot_providers || []) {
      if (typeof api.HasCopilotProviderAPIKey === 'function') {
        try {
          next[provider.id] = Boolean(await api.HasCopilotProviderAPIKey(provider.id));
        } catch (error) {
          console.error('Failed to check copilot provider API key:', error);
          next[provider.id] = false;
        }
      } else if (typeof api.HasCopilotAPIKey === 'function' && (draft.copilot_providers || []).length === 1) {
        try {
          next[provider.id] = Boolean(await api.HasCopilotAPIKey());
        } catch (error) {
          next[provider.id] = false;
        }
      } else {
        next[provider.id] = false;
      }
    }
    providerHasKey = next;
  }

  function handleProviderKeyChange(providerId, value) {
    providerKeys = { ...providerKeys, [providerId]: value };
  }

  async function handleClearProviderKey(providerId) {
    const api = window.wailsBindings || window.go?.main?.App || {};
    if (typeof api.ClearCopilotProviderAPIKey !== 'function') {
      return;
    }
    providerKeyBusy = { ...providerKeyBusy, [providerId]: true };
    providerKeyError = { ...providerKeyError, [providerId]: '' };
    try {
      await api.ClearCopilotProviderAPIKey(providerId);
      providerKeys = { ...providerKeys, [providerId]: '' };
      await refreshProviderKeyStatus();
    } catch (error) {
      console.error('Failed to clear copilot provider API key:', error);
      providerKeyError = { ...providerKeyError, [providerId]: '清除密钥失败' };
    } finally {
      providerKeyBusy = { ...providerKeyBusy, [providerId]: false };
    }
  }

  function getPresetMainColor(id) {
    const preset = ACCENT_PRESETS[id] || ACCENT_PRESETS.blue;
    const darkTheme = resolveTheme(draft.theme_mode, draft.theme) === 'dark';
    return darkTheme ? preset.dark.accentPrimary : preset.light.accentPrimary;
  }

  function getPresetSecondaryColor(id) {
    const preset = ACCENT_PRESETS[id] || ACCENT_PRESETS.blue;
    const darkTheme = resolveTheme(draft.theme_mode, draft.theme) === 'dark';
    const colors = darkTheme ? preset.dark : preset.light;
    return colors.accentSecondary || colors.accentHover;
  }

  function triggerPreview() {
    queueMicrotask(() => {
      onPreview(normalizeDraft(draft));
    });
  }

  function updateGlass(key, value) {
    draft[key] = value;
    applyWorkspaceGlass(draft);
  }

  function handleReset() {
    const defaults = getDefaultAppSettings();
    for (const key of [
      ...Object.keys(GLASS_DEFAULTS),
      'theme', 'theme_mode', 'use_system_theme', 'workspace_style', 'ambient_effects',
      'accent_color', 'font_family', 'font_size', 'terminal_theme', 'terminal_font_family',
      'terminal_font_size', 'compact_mode', 'reduced_motion', 'background_image_enabled',
      'background_image_path', 'background_image_data_url', 'background_image_fit', 'background_image_opacity'
    ]) draft[key] = defaults[key];
    triggerPreview();
  }

  async function handleSelectBackground() {
    try {
      const api = window.wailsBindings || {};
      if (typeof api.SelectBackgroundImage !== 'function') {
        return;
      }
      const result = await api.SelectBackgroundImage();
      if (!result) {
        return;
      }
      draft = {
        ...draft,
        background_image_enabled: true,
        background_image_path: result.path || '',
        background_image_data_url: result.data_url || '',
        background_image_fit: result.fit || draft.background_image_fit || 'cover',
        background_image_opacity: result.opacity ?? draft.background_image_opacity ?? 35
      };
      triggerPreview();
    } catch (error) {
      console.error('Failed to select background image:', error);
    }
  }

  async function handleClearBackground() {
    // Draft-only clear; file + persisted settings are removed when the user clicks Save.
    draft = {
      ...draft,
      background_image_enabled: false,
      background_image_path: '',
      background_image_data_url: ''
    };
    triggerPreview();
  }
</script>

<Dialog bind:isOpen={isOpen} onClose={onCancel} title="全局设置" size="settings">
  <nav slot="navigation" class="settings-nav" aria-label="全局设置分类">
    {#each sections as section}
      <button type="button" aria-pressed={activeSection === section.id} on:click={() => activeSection = section.id}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d={section.icon} />
        </svg>
        {section.label}
      </button>
    {/each}
  </nav>

  <div class="settings-shell">
    {#key activeSection}
      <div class="settings-content" class:drivers={activeSection === 'jdbc'}>
        {#if activeSection === 'appearance'}
          <div class="appearance-settings">
            <section class="style-picker" aria-label="工作台风格">
              <div class="style-heading">
                <h3>工作台风格</h3>
                <label class="effects-switch">
                  <span class="effect-name">{resolveWorkspaceStyle(draft.workspace_style).effect}</span>
                  主题动效
                  <input type="checkbox" role="switch" aria-label="主题动效"
                    bind:checked={draft.ambient_effects} on:change={triggerPreview} />
                </label>
              </div>
              <div class="style-options">
                {#each WORKSPACE_STYLES as style}
                  <button type="button" aria-pressed={draft.workspace_style === style.id}
                    on:click={() => { draft.workspace_style = style.id; triggerPreview(); }}>
                    <span class="thumbnail">
                      <WorkspaceScene scene={style.id} selected={draft.workspace_style === style.id} />
                      <span class="mini-rail" aria-hidden="true"></span>
                    </span>
                    <span class="caption">
                      {style.label}
                      {#if draft.workspace_style === style.id}
                        <svg viewBox="0 0 20 20" aria-hidden="true">
                          <circle cx="10" cy="10" r="10" fill="currentColor" />
                          <path d="m5 10 3.3 3.3L15 6.8" fill="none" stroke="var(--bg-secondary)" stroke-linecap="round" stroke-width="2" />
                        </svg>
                      {/if}
                    </span>
                  </button>
                {/each}
              </div>
              {#if draft.background_image_enabled && draft.background_image_data_url}
                <p>正在使用自定义背景图。关闭背景图可显示主题背景和动效。</p>
              {/if}
              {#if draft.ambient_effects}
                {#if draft.reduced_motion}
                  <p>已暂停主题动效。可在下方扩展设置中关闭“减少界面动画”。</p>
                {:else}
                  <p class="system-motion">系统已开启减少动态效果，主题动效已暂停。</p>
                {/if}
              {/if}
            </section>

            <section class="workspace-glass" aria-label="工作区背景">
              <div class="style-heading">
                <h3>工作区背景</h3>
                <span>透明度越高，背景越明显。毛玻璃调到 0 即可关闭。</span>
              </div>
              <div class="settings-pair">
                {#each glassGroups as group}
                  <div class="glass-group">
                    <div class="glass-label">
                      <strong>{group.label}</strong>
                      <span>{group.hint}</span>
                      <button type="button" on:click={() => updateGlass(group.key + '_transparency', 0)}
                        aria-label={group.label + '设为不透明'}>不透明</button>
                    </div>
                    <div class="glass-preview" aria-hidden="true">
                      <WorkspaceScene scene={draft.workspace_style} />
                      <div class="glass-sample glass-sample--{group.key}">
                        {#if group.key === 'terminal'}
                          <code style:color={terminalPreview.foreground} style:font-family={draft.terminal_font_family}
                            style:font-size={draft.terminal_font_size + 'px'}>
                            <span style:color={terminalPreview.green}>dev@server</span> ~ $ pwd<br />
                            /home/dev
                          </code>
                        {:else}
                          <div class="sample-table" style:font-size={draft.font_size + 'px'}>
                            <strong>id</strong><strong>name</strong><strong>status</strong>
                            <span>01</span><span>web-api</span><span>online</span>
                          </div>
                        {/if}
                      </div>
                    </div>
                    {#each glassControls as control}
                      {@const field = group.key + '_' + control.key}
                      <label class="glass-slider">
                        {control.label}
                        <input type="range" min="0" max={control.max} step="1" value={draft[field]}
                          aria-label={group.label + control.label}
                          aria-valuetext={draft[field] + control.unit}
                          on:input={(event) => updateGlass(field, event.currentTarget.valueAsNumber)} />
                        <span>{draft[field]}{control.unit}</span>
                      </label>
                    {/each}
                  </div>
                {/each}
              </div>
            </section>

            <div class="settings-pair">
              <div class="space-y-2">
                <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">整体外观</div>
                <div class="mode-options">
                  {#each themeModes as option}
                    <button type="button" aria-pressed={draft.theme_mode === option.id}
                      on:click={() => { draft.theme_mode = option.id; triggerPreview(); }}>{option.label}</button>
                  {/each}
                </div>
              </div>

              <div class="space-y-2">
                <div class="text-sm font-semibold">终端主题</div>
                <div class="mode-options">
                  {#each TERMINAL_THEME_PRESETS as option}
                    <button type="button" aria-pressed={draft.terminal_theme === option.id}
                      on:click={() => { draft.terminal_theme = option.id; triggerPreview(); }}>{option.label}</button>
                  {/each}
                </div>
                <p class="text-[11px] leading-5 text-slate-500 dark:text-slate-400">与整体外观分开保存。跟随界面时，终端颜色随浅色/深色外观一起切换。</p>
              </div>
            </div>

            <div class="space-y-2">
                <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">强调色</div>
                <div class="accent-options">
                  {#each Object.entries(ACCENT_PRESETS) as [id, preset]}
                    <button
                      type="button"
                      aria-pressed={draft.accent_color === id}
                      style:--swatch={getPresetMainColor(id)}
                      on:click={() => { draft.accent_color = id; triggerPreview(); }}
                    >
                      <span class="inline-flex items-center gap-1.5">
                        <span class="w-2.5 h-2.5 rounded-full border border-white/30" style={`background: linear-gradient(135deg, ${getPresetMainColor(id)}, ${getPresetSecondaryColor(id)});`}></span>
                        {preset.label}
                      </span>
                    </button>
                  {/each}
                </div>
            </div>

            <div class="settings-pair">
              <label class="space-y-2 block">
                <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">界面字体</div>
                <select bind:value={draft.font_family} on:change={triggerPreview} class="w-full px-3 py-2 rounded-lg bg-slate-50 dark:bg-slate-700 border border-slate-200 dark:border-slate-600 text-sm">
                  {#each FONT_PRESETS as font}
                    <option value={font.value}>{font.label}</option>
                  {/each}
                </select>
              </label>

              <label class="space-y-2 block">
                <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">终端字体</div>
                <select bind:value={draft.terminal_font_family} on:change={triggerPreview} class="w-full px-3 py-2 rounded-lg bg-slate-50 dark:bg-slate-700 border border-slate-200 dark:border-slate-600 text-sm">
                  {#each TERMINAL_FONT_PRESETS as font}
                    <option value={font.value}>{font.label}</option>
                  {/each}
                </select>
              </label>
            </div>

            <div class="settings-pair">
              <div class="space-y-2">
                <div class="flex items-center justify-between text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <span>界面字号</span>
                  <span style="color: var(--accent-primary);">{draft.font_size}px</span>
                </div>
                <input type="range" min="12" max="18" step="1" bind:value={draft.font_size} on:input={triggerPreview} class="w-full" style="accent-color: var(--accent-primary);" />
              </div>

              <div class="space-y-2">
                <div class="flex items-center justify-between text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <span>终端字号</span>
                  <span style="color: var(--accent-primary);">{draft.terminal_font_size}px</span>
                </div>
                <input type="range" min="12" max="20" step="1" bind:value={draft.terminal_font_size} on:input={triggerPreview} class="w-full" style="accent-color: var(--accent-primary);" />
              </div>
            </div>

            <div class="rounded-lg border border-slate-200 dark:border-slate-700 p-3 space-y-3">
              <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">背景图片</div>
              <p class="text-xs text-slate-500 dark:text-slate-400">启用后将使用这张图片，保留所选风格的面板配色。</p>
              <div class="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  class="px-3 py-2 text-xs rounded-lg text-white"
                  style="background: linear-gradient(90deg, var(--accent-primary), var(--accent-secondary));"
                  on:click={handleSelectBackground}
                >
                  选择图片
                </button>
                <button
                  type="button"
                  class="px-3 py-2 text-xs rounded-lg bg-slate-100 dark:bg-slate-700 text-slate-700 dark:text-slate-200"
                  disabled={!draft.background_image_enabled && !draft.background_image_data_url}
                  on:click={handleClearBackground}
                >
                  清除背景
                </button>
                <label class="flex items-center gap-2 text-xs text-slate-600 dark:text-slate-300 ml-auto">
                  <input
                    type="checkbox"
                    bind:checked={draft.background_image_enabled}
                    disabled={!draft.background_image_path && !draft.background_image_data_url}
                    on:change={triggerPreview}
                    class="w-4 h-4"
                    style="accent-color: var(--accent-primary);"
                  />
                  启用背景图
                </label>
              </div>
              {#if draft.background_image_data_url}
                <div
                  class="h-24 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-100 dark:bg-slate-800 overflow-hidden"
                  style={`background-image: url("${draft.background_image_data_url}"); background-size: ${draft.background_image_fit === 'contain' ? 'contain' : 'cover'}; background-position: center; background-repeat: no-repeat;`}
                ></div>
              {/if}
              <div class="settings-pair">
                <div class="space-y-2">
                  <div class="text-xs font-medium text-slate-700 dark:text-slate-300">填充方式</div>
                  <div class="grid grid-cols-2 gap-2">
                    <button type="button" class="px-2 py-2 rounded-lg text-xs {draft.background_image_fit !== 'contain' ? 'text-white' : 'bg-slate-100 dark:bg-slate-700 text-slate-700 dark:text-slate-200'}" style={draft.background_image_fit !== 'contain' ? 'background: linear-gradient(90deg, var(--accent-primary), var(--accent-secondary));' : ''} on:click={() => { draft.background_image_fit = 'cover'; triggerPreview(); }}>铺满</button>
                    <button type="button" class="px-2 py-2 rounded-lg text-xs {draft.background_image_fit === 'contain' ? 'text-white' : 'bg-slate-100 dark:bg-slate-700 text-slate-700 dark:text-slate-200'}" style={draft.background_image_fit === 'contain' ? 'background: linear-gradient(90deg, var(--accent-primary), var(--accent-secondary));' : ''} on:click={() => { draft.background_image_fit = 'contain'; triggerPreview(); }}>完整显示</button>
                  </div>
                </div>
                <div class="space-y-2">
                  <div class="flex items-center justify-between text-xs font-medium text-slate-700 dark:text-slate-300">
                    <span>背景强度</span>
                    <span style="color: var(--accent-primary);">{draft.background_image_opacity}%</span>
                  </div>
                  <input type="range" min="5" max="80" step="1" bind:value={draft.background_image_opacity} on:input={triggerPreview} class="w-full" style="accent-color: var(--accent-primary);" />
                </div>
              </div>
            </div>

            <div class="rounded-lg border border-slate-200 dark:border-slate-700 p-3 space-y-3">
              <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">扩展设置</div>
              <label class="flex items-center justify-between text-sm text-slate-700 dark:text-slate-300">
                <span>紧凑模式（预留）</span>
                <input type="checkbox" bind:checked={draft.compact_mode} on:change={triggerPreview} class="w-4 h-4" style="accent-color: var(--accent-primary);" />
              </label>
              <label class="flex items-center justify-between text-sm text-slate-700 dark:text-slate-300">
                <span>减少界面动画</span>
                <input type="checkbox" bind:checked={draft.reduced_motion} on:change={triggerPreview} class="w-4 h-4" style="accent-color: var(--accent-primary);" />
              </label>
            </div>

          </div>
        {:else if activeSection === 'session-log'}
          <div class="session-settings">
            <div class="rounded-xl border border-slate-200 dark:border-slate-700 p-4 bg-slate-50/70 dark:bg-slate-900/50 space-y-4">
              <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">会话日志</div>
              <p class="text-xs text-slate-500 dark:text-slate-400">记录 SSH 输出到本机，支持按连接查看、搜索与导出。</p>
              <label class="flex items-center justify-between text-sm text-slate-700 dark:text-slate-300">
                <span>启用会话日志</span>
                <input type="checkbox" bind:checked={draft.session_log_enabled} class="w-4 h-4" style="accent-color: var(--accent-primary);" />
              </label>
              <label class="flex items-center justify-between text-sm text-slate-700 dark:text-slate-300">
                <span>写入前敏感信息脱敏</span>
                <input type="checkbox" bind:checked={draft.session_log_redact_enabled} class="w-4 h-4" style="accent-color: var(--accent-primary);" />
              </label>
              <label class="space-y-2 block">
                <div class="flex items-center justify-between text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <span>保留天数</span>
                  <span style="color: var(--accent-primary);">{draft.session_log_retention_days}</span>
                </div>
                <input
                  type="number"
                  min="1"
                  max="365"
                  bind:value={draft.session_log_retention_days}
                  class="w-full px-3 py-2 rounded-lg bg-white dark:bg-slate-700 border border-slate-200 dark:border-slate-600 text-sm"
                />
              </label>
            </div>

            <div class="rounded-xl border border-slate-200 dark:border-slate-700 p-4 bg-slate-50/70 dark:bg-slate-900/50 space-y-4">
              <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">终端命令</div>
              <label class="flex items-center justify-between gap-4 text-sm">
                <span>显示「命令提示」按钮
                  <span class="block text-xs text-slate-500 dark:text-slate-400">点击后查找端口、信号、硬件和显卡等运维命令，填入后由你确认执行。</span>
                </span>
                <input aria-label="显示命令提示按钮" type="checkbox" checked={!draft.hide_ops_commands}
                  on:change={e => draft.hide_ops_commands = !e.currentTarget.checked}
                  class="w-4 h-4 shrink-0" style="accent-color: var(--accent-primary);" />
              </label>
              <p class="text-xs text-slate-500 dark:text-slate-400">按连接记忆历史命令，在终端输入时给出前缀建议。</p>
              <label class="flex items-center justify-between text-sm text-slate-700 dark:text-slate-300">
                <span>输入时显示历史命令建议</span>
                <input type="checkbox" bind:checked={draft.command_suggest_enabled} class="w-4 h-4" style="accent-color: var(--accent-primary);" />
              </label>
              <label class="flex items-center justify-between gap-4 text-sm text-slate-700 dark:text-slate-300">
                <span>
                  <span class="block">Tab 键采纳提示</span>
                  <span class="block text-xs text-slate-500 dark:text-slate-400">默认关闭：仅鼠标点击填入，Tab 保持 Shell 原生补全；开启后 Tab 填入高亮项，↑/↓ 切换。</span>
                </span>
                <input type="checkbox" bind:checked={draft.command_suggest_tab_accept} class="w-4 h-4 shrink-0" style="accent-color: var(--accent-primary);" />
              </label>
              <label class="space-y-2 block">
                <div class="flex items-center justify-between text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <span>浮层最多条数</span>
                  <span style="color: var(--accent-primary);">{draft.command_suggest_limit}</span>
                </div>
                <input
                  type="number"
                  min="1"
                  max="30"
                  bind:value={draft.command_suggest_limit}
                  class="w-full px-3 py-2 rounded-lg bg-white dark:bg-slate-700 border border-slate-200 dark:border-slate-600 text-sm"
                />
              </label>
            </div>

            <div class="rounded-xl border border-slate-200 dark:border-slate-700 p-4 bg-slate-50/70 dark:bg-slate-900/50 space-y-4">
              <div class="text-sm font-semibold text-slate-900 dark:text-slate-100">多资产状态墙</div>
              <p class="text-xs text-slate-500 dark:text-slate-400">状态墙对服务器只有 TCP 握手级探活（不登录），已连接会话的指标采样走现有连接；对服务器的性能影响可以忽略，主要是会在 sshd / 数据库日志里留下连接记录。敏感环境可调大间隔或按资产单独关闭（在状态墙卡片上操作）。</p>
              <label class="flex items-center justify-between text-sm text-slate-700 dark:text-slate-300">
                <span>启用自动探活</span>
                <input type="checkbox" bind:checked={draft.asset_wall_enabled} class="w-4 h-4" style="accent-color: var(--accent-primary);" />
              </label>
              <label class="flex items-center justify-between gap-4 text-sm text-slate-700 dark:text-slate-300">
                <span>
                  <span class="block">采集已连接会话的 CPU / 内存</span>
                  <span class="block text-xs text-slate-500 dark:text-slate-400">关闭后状态墙只显示在线状态与延迟，不再周期采样指标。</span>
                </span>
                <input type="checkbox" bind:checked={draft.asset_wall_metrics_enabled} class="w-4 h-4 shrink-0" style="accent-color: var(--accent-primary);" />
              </label>
              <div class="space-y-2">
                <div class="flex items-center justify-between text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <span>探活间隔（秒）</span>
                  <span class="flex items-center gap-1">
                    <input
                      type="number"
                      min="5"
                      max="300"
                      bind:value={draft.asset_wall_probe_interval_seconds}
                      on:change={() => { draft.asset_wall_probe_interval_seconds = clampWallInterval(draft.asset_wall_probe_interval_seconds); }}
                      class="w-20 px-2 py-1 rounded-lg bg-white dark:bg-slate-700 border border-slate-200 dark:border-slate-600 text-sm text-right"
                      style="color: var(--accent-primary);"
                    />
                    <span class="text-xs text-slate-500 dark:text-slate-400">秒</span>
                  </span>
                </div>
                <input
                  type="range"
                  min="5"
                  max="300"
                  step="5"
                  bind:value={draft.asset_wall_probe_interval_seconds}
                  class="w-full"
                  style="accent-color: var(--accent-primary);"
                />
                <div class="flex flex-wrap gap-1.5">
                  {#each [5, 15, 30, 60, 120, 300] as preset}
                    <button
                      type="button"
                      class="px-2.5 py-1 rounded-full border text-xs transition-colors {draft.asset_wall_probe_interval_seconds === preset ? 'text-white' : 'border-slate-200 dark:border-slate-600 text-slate-600 dark:text-slate-300'}"
                      style={draft.asset_wall_probe_interval_seconds === preset ? 'background: var(--accent-primary); border-color: var(--accent-primary);' : ''}
                      on:click={() => { draft.asset_wall_probe_interval_seconds = preset; }}
                    >{preset} 秒</button>
                  {/each}
                </div>
                <span class="block text-xs text-slate-500 dark:text-slate-400">拖动滑杆或点档位快速设置（5–300 秒），也可以在上方数字框直接输入；资产越多建议间隔越大。</span>
              </div>
            </div>

          </div>
        {:else if activeSection === 'copilot'}
          <CopilotSettingsSection
            bind:draft
            {providerKeys}
            {providerHasKey}
            {providerKeyBusy}
            {providerKeyError}
            onProviderKeyChange={handleProviderKeyChange}
            onClearProviderKey={handleClearProviderKey}
          />

        {:else}
          <JDBCDriverManager />
        {/if}
      </div>
    {/key}
    {#if activeSection !== 'jdbc'}
      <footer>
        {#if activeSection === 'appearance'}
          <button type="button" class="reset" on:click={handleReset}>恢复默认</button>
        {/if}
        <button type="button" on:click={onCancel}>取消</button>
        <button type="button" class="save" on:click={handleSave}>保存设置</button>
      </footer>
    {/if}
  </div>
</Dialog>

<style>
  .settings-nav { display: flex; align-self: stretch; gap: 12px; }
  .settings-nav button {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-secondary);
    padding: 0 14px;
    border-bottom: 3px solid transparent;
    padding-top: 3px;
    white-space: nowrap;
  }
  .settings-nav svg { width: 17px; height: 17px; }
  .settings-nav button:focus-visible, .settings-shell :global(button:focus-visible) {
    outline: 2px solid var(--focus-ring);
    outline-offset: -2px;
  }
  .settings-nav button:hover { color: var(--accent-hover); background: var(--bg-hover); }
  .settings-nav button[aria-pressed=true] { color: var(--accent-hover); border-color: var(--accent-primary); }
  .settings-shell { display: flex; flex-direction: column; height: 100%; background: var(--bg-secondary); }
  .settings-content { flex: 1; min-height: 0; overflow: auto; padding: 22px clamp(16px, 4vw, 52px); container-type: inline-size; }
  .settings-content.drivers { padding: 0; container-type: normal; }
  .settings-content :global(.text-xs) { font-size: max(12px, .75rem); line-height: 1.55; }
  .settings-content :global(.text-sm) { font-size: max(13px, .875rem); line-height: 1.5; }
  .settings-content :global(input), .settings-content :global(select) { min-width: 0; max-width: 100%; }
  .appearance-settings, .session-settings { display: grid; gap: 20px; grid-template-columns: minmax(0, 1fr); }
  .mode-options { display: grid; grid-template-columns: repeat(3,minmax(0,1fr)); gap: 8px; }
  .mode-options button, .accent-options button {
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-size: max(12px, .75rem);
    font-weight: 500;
    border: 1px solid var(--border-primary);
    border-radius: 8px;
    padding: 7px 4px;
  }
  .mode-options button[aria-pressed=true], .accent-options button[aria-pressed=true] {
    color: var(--text-primary);
    font-weight: 600;
    background: color-mix(in srgb, var(--swatch,var(--accent-primary)) 16%, var(--bg-secondary));
    border-color: var(--swatch,var(--accent-primary));
  }
  .mode-options button:hover, .accent-options button:hover { border-color: var(--swatch,var(--accent-primary)); }
  .appearance-settings select { color: var(--text-primary); background: var(--bg-input); border-color: var(--border-primary); }
  :global(.dark) footer .save { color: #07141f; }
  .style-picker { display: grid; gap: 12px; }
  .style-heading, .effects-switch, .caption { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
  .style-heading { flex-wrap: wrap; }
  .style-heading h3 { font-size: max(14px, 1rem); font-weight: 700; }
  .effects-switch { font-size: 13px; font-weight: 600; cursor: pointer; }
  .effect-name, .style-picker p { font-size: 12px; font-weight: 400; color: var(--text-secondary); }
  .effect-name { padding-right: 12px; border-right: 1px solid var(--border-primary); }
  .effects-switch input {
    appearance: none;
    width: 36px;
    height: 21px;
    padding: 3px;
    background: var(--text-tertiary);
    cursor: pointer;
    border-radius: 20px;
  }
  .effects-switch input::before {
    content: "";
    display: block;
    width: 15px;
    height: 15px;
    border-radius: 50%;
    background: #fff;
    box-shadow: 0 1px 3px #0003;
  }
  .effects-switch input:checked { background: var(--accent-primary); }
  .effects-switch input:checked::before { transform: translateX(15px); }
  .effects-switch input:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: 3px; }
  .style-options { display: grid; grid-template-columns: repeat(5,minmax(0,1fr)); gap: 12px; }
  .style-options button {
    overflow: hidden;
    border: 1px solid var(--border-primary);
    border-radius: 11px;
    background: var(--bg-tertiary);
    color: var(--text-primary);
  }
  .style-options button:hover { border-color: var(--accent-hover); }
  .style-options button[aria-pressed=true] {
    border-color: var(--accent-primary);
    box-shadow: 0 0 0 1px var(--accent-primary);
    background: var(--bg-active);
  }
  .thumbnail { display: block; position: relative; height: clamp(66px, 10cqw, 104px); overflow: hidden; }
  .mini-rail {
    position: absolute;
    inset: 10% auto 10% 5%;
    width: 24%;
    border: 1px solid #ffffff70;
    border-radius: 5px;
    background: #ffffff99;
  }
  :global(.dark) .mini-rail { background: #0e182899; border-color: #ffffff35; }
  .mini-rail::before {
    content: "";
    position: absolute;
    inset: 15% 17% auto;
    height: 3px;
    border-radius: 2px;
    color: var(--text-secondary);
    background: var(--accent-primary);
    box-shadow: 0 9px 0 currentColor, 0 18px 0 currentColor;
    opacity: .65;
  }
  .caption { font-size: 13px; line-height: 18px; font-weight: 600; padding: 8px 12px; }
  .caption svg { width: 16px; color: var(--accent-hover); }
  .system-motion { display: none; }
  @media (prefers-reduced-motion: reduce) { .system-motion { display: block; } }
  @container (max-width: 580px) {
    .style-options { grid-template-columns: repeat(3,minmax(0,1fr)); gap: 8px; }
    .caption { padding: 6px; }
    .effect-name { display: none; }
  }
  @container (max-width: 340px) { .style-options { grid-template-columns: repeat(2,minmax(0,1fr)); } }
  .workspace-glass { display: grid; gap: 10px; }
  .workspace-glass .style-heading span, .glass-label span { color: var(--text-secondary); font-size: 12px; }
  .glass-group {
    min-width: 0;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    padding: 12px 14px;
    background: var(--bg-tertiary);
    border-radius: 12px;
    border: 1px solid var(--border-primary);
  }
  .glass-label { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 9px; font-size: 13px; }
  .glass-label button { margin-left: auto; color: var(--accent-hover); font-size: 12px; font-weight: 600; }
  .glass-preview { position: relative; overflow: hidden; border-radius: 7px; padding: 9px; background: var(--bg-primary); }
  :global(:root[data-bg-image=true]) .glass-preview :global(.scene) {
    background: center / var(--ops-bg-image-fit) no-repeat var(--ops-bg-image);
    opacity: var(--ops-bg-image-opacity);
  }
  :global(:root[data-bg-image=true]) .glass-preview :global(.scene > *) { display: none; }
  .glass-sample {
    display: flex;
    align-items: center;
    position: relative;
    min-height: 68px;
    border-radius: 5px;
    border: 1px solid var(--border-primary);
    padding: 5px 12px;
    overflow: hidden;
  }
  .glass-sample code { line-height: 1.4; overflow-wrap: anywhere; }
  .sample-table { width: 100%; display: grid; grid-template-columns: 1fr 2fr 2fr; }
  .sample-table > * { padding: 2px 5px; }
  .sample-table strong { border-bottom: 1px solid var(--border-primary); }
  .glass-slider { display: grid; align-items: center; grid-template-columns: 70px 1fr 44px; gap: 10px; font-size: 13px; }
  .glass-slider input { width: 100%; cursor: pointer; accent-color: var(--accent-primary); }
  .glass-slider span { font-variant-numeric: tabular-nums; text-align: right; font-weight: 600; }
  .settings-pair, .accent-options { display: grid; gap: 20px; grid-template-columns: repeat(2,minmax(0,1fr)); }
  .accent-options { grid-template-columns: repeat(auto-fit,minmax(90px,1fr)); gap: 8px; }
  .session-settings { grid-template-columns: repeat(2,minmax(0,1fr)); }
  .session-settings > :last-child { grid-column: 1/-1; }
  .session-settings label { gap: 12px; }
  .session-settings > div { display: flex; flex-direction: column; }
  .session-settings > div > label:last-child { margin-top: auto; padding-top: 16px; }
  .session-settings input[type=checkbox] { flex: none; }
  footer {
    display: flex;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: 8px;
    padding: 12px clamp(12px, 3vw, 32px);
    border-top: 1px solid var(--border-primary);
  }
  footer button {
    padding: 8px 16px;
    border: 1px solid var(--border-primary);
    border-radius: 7px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-primary);
    background: var(--bg-tertiary);
  }
  footer button:hover { filter: brightness(.95); }
  footer .reset { margin-right: auto; color: var(--text-secondary); background: transparent; }
  footer .save { background: var(--accent-primary); color: white; }
  @container (max-width: 660px) {
    .session-settings, .settings-pair { grid-template-columns: minmax(0,1fr); }
    .appearance-settings, .session-settings, .settings-pair { gap: 14px; }
  }
  @media (max-width: 720px) {
    .settings-nav { order: 3; flex: 1 0 100%; gap: 0; justify-content: space-between; }
    .settings-nav button { padding: 3px 4px 0; min-height: 42px; }
    footer button { padding: 7px 10px; }
  }
  @media (max-width: 480px) {
    .settings-nav svg { display: none; }
    .settings-nav button { font-size: 12px; padding-inline: 1px; }
    .settings-content { padding: 12px; }
    .appearance-settings .mode-options button { padding-inline: 2px; }
    .glass-group { padding: 10px; }
    .session-settings > div { padding: 12px; }
  }
</style>
