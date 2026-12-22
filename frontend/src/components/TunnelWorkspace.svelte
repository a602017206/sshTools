<script>
  import { onDestroy, onMount } from 'svelte';
  import { tunnelRuleKindLabel, tunnelRuleStatusText, tunnelListenAddress, tunnelStatusText } from '../lib/tunnelRules.js';

  export let asset = null; // 已保存的隧道连接配置
  export let active = false;

  let state = null;
  let loading = false;
  let error = '';
  let notice = '';
  let busyKey = '';
  let noticeTimer = null;
  let pollTimer = null;

  const bindings = () => window.wailsBindings || {};
  $: tunnelId = asset?.id || '';

  function showNotice(message) {
    notice = message;
    if (noticeTimer) clearTimeout(noticeTimer);
    noticeTimer = setTimeout(() => { notice = ''; }, 4000);
  }

  async function refresh() {
    if (!tunnelId) return;
    const { GetTunnelStatus } = bindings();
    if (typeof GetTunnelStatus !== 'function') {
      error = '隧道功能不可用，请重新构建应用';
      return;
    }
    try {
      state = await GetTunnelStatus(tunnelId);
      error = '';
    } catch (e) {
      error = String(e?.message || e);
    }
  }

  async function run(key, fn) {
    if (busyKey) return;
    busyKey = key;
    try {
      await fn();
      await refresh();
    } catch (e) {
      error = String(e?.message || e);
    } finally {
      busyKey = '';
    }
  }

  async function startTunnel() {
    const { StartTunnel } = bindings();
    if (typeof StartTunnel !== 'function') { error = '隧道功能不可用'; return; }
    await run('tunnel', () => StartTunnel(tunnelId));
  }

  async function stopTunnel() {
    const { StopTunnel } = bindings();
    if (typeof StopTunnel !== 'function') { error = '隧道功能不可用'; return; }
    await run('tunnel', () => StopTunnel(tunnelId));
  }

  async function toggleRule(rule) {
    const { StartTunnelRule, StopTunnelRule } = bindings();
    const fn = rule.running ? StopTunnelRule : StartTunnelRule;
    if (typeof fn !== 'function') { error = '隧道规则功能不可用'; return; }
    await run(rule.rule.id, () => fn(tunnelId, rule.rule.id));
  }

  async function copyAddress(rule) {
    const text = tunnelListenAddress(rule.rule);
    try {
      if (window.wailsBindings?.ClipboardSetText) {
        await window.wailsBindings.ClipboardSetText(text);
      } else if (navigator.clipboard) {
        await navigator.clipboard.writeText(text);
      }
      showNotice(`已复制 ${text}`);
    } catch (e) {
      error = '复制失败：' + String(e?.message || e);
    }
  }

  onMount(() => {
    refresh();
    pollTimer = setInterval(() => { if (active) refresh(); }, 2000);
    return () => { if (pollTimer) clearInterval(pollTimer); };
  });

  onDestroy(() => {
    if (pollTimer) clearInterval(pollTimer);
    if (noticeTimer) clearTimeout(noticeTimer);
  });
</script>

<section class="tunnel-workspace" aria-label="SSH 隧道管理">
  <header class="tunnel-head">
    <div class="tunnel-title">
      <span class="tunnel-name">{asset?.name || '隧道'}</span>
      <span class="tunnel-state" class:tunnel-state--up={state?.running} class:tunnel-state--down={!state?.running}>
        {tunnelStatusText(state)}
      </span>
    </div>
    <div class="tunnel-actions">
      {#if state?.running}
        <button type="button" class="tunnel-btn" disabled={busyKey === 'tunnel'} on:click={stopTunnel}>停止隧道</button>
      {:else}
        <button type="button" class="tunnel-btn tunnel-btn--primary" disabled={busyKey === 'tunnel'} on:click={startTunnel}>启动隧道</button>
      {/if}
    </div>
  </header>

  {#if error}<div class="tunnel-banner tunnel-banner--error" role="alert">{error}</div>{/if}
  {#if notice}<div class="tunnel-banner tunnel-banner--notice" role="status">{notice}</div>{/if}

  <div class="tunnel-body">
    {#if state?.rules?.length}
      <table class="tunnel-table">
        <thead>
          <tr>
            <th>规则</th>
            <th>类型</th>
            <th>监听</th>
            <th>目标</th>
            <th>状态</th>
            <th class="tunnel-col-actions">操作</th>
          </tr>
        </thead>
        <tbody>
          {#each state.rules as rule (rule.rule.id)}
            <tr>
              <td class="tunnel-cell-name">{rule.rule.name}</td>
              <td>{tunnelRuleKindLabel(rule.rule.kind)}</td>
              <td class="tunnel-mono">{tunnelListenAddress(rule.rule)}</td>
              <td class="tunnel-mono">
                {#if rule.rule.kind === 'socks5'}
                  <span class="tunnel-hint">由客户端指定</span>
                {:else}
                  {rule.rule.target_host}:{rule.rule.target_port}
                {/if}
              </td>
              <td class:tunnel-cell-error={!rule.running && rule.error}>{tunnelRuleStatusText(rule)}</td>
              <td class="tunnel-col-actions">
                <button type="button" class="tunnel-btn tunnel-btn--small" disabled={!!busyKey} on:click={() => toggleRule(rule)}>
                  {rule.running ? '停止' : '启动'}
                </button>
                <button type="button" class="tunnel-btn tunnel-btn--small" on:click={() => copyAddress(rule)}>复制地址</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {:else}
      <p class="tunnel-empty">该隧道还没有转发规则，请在编辑隧道的弹窗中添加。</p>
    {/if}
  </div>
</section>

<style>
  .tunnel-workspace { display: flex; flex-direction: column; height: 100%; padding: 16px; gap: 12px; overflow: auto; }
  .tunnel-head { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
  .tunnel-title { display: flex; flex-direction: column; gap: 4px; }
  .tunnel-name { font-size: 15px; font-weight: 600; }
  .tunnel-state { font-size: 12px; color: var(--text-secondary); }
  .tunnel-state--up { color: #0e8a6a; }
  .tunnel-state--down { color: var(--text-secondary); }
  .tunnel-actions { display: flex; gap: 8px; }
  .tunnel-btn { padding: 6px 12px; border: 1px solid var(--border-primary); border-radius: 8px; background: transparent; color: var(--text-primary); cursor: pointer; font-size: 12px; }
  .tunnel-btn--primary { border-color: transparent; background: #0e6674; color: #fff; }
  .tunnel-btn--small { padding: 3px 8px; font-size: 11px; }
  .tunnel-btn:disabled { opacity: 0.5; cursor: not-allowed; }
  .tunnel-banner { padding: 8px 10px; border-radius: 8px; font-size: 12px; }
  .tunnel-banner--error { color: #b42318; background: #fef3f2; }
  .tunnel-banner--notice { color: #0e6674; background: #eff6f5; }
  .tunnel-body { flex: 1; min-height: 0; overflow: auto; }
  .tunnel-table { width: 100%; border-collapse: collapse; font-size: 12px; }
  .tunnel-table th, .tunnel-table td { text-align: left; padding: 8px 10px; border-bottom: 1px solid var(--border-primary); }
  .tunnel-table th { font-weight: 600; color: var(--text-secondary); }
  .tunnel-mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  .tunnel-cell-error { color: #b42318; }
  .tunnel-cell-name { font-weight: 500; }
  .tunnel-col-actions { white-space: nowrap; }
  .tunnel-col-actions button + button { margin-left: 6px; }
  .tunnel-hint { color: var(--text-secondary); }
  .tunnel-empty { font-size: 12px; color: var(--text-secondary); }
</style>
