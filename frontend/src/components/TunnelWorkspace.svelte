<script>
  import { onMount } from 'svelte';
  import { assetsStore } from '../stores.js';
  import ConfirmDialog from './ui/ConfirmDialog.svelte';
  import StatusFilters from './ui/StatusFilters.svelte';
  import CopyValue from './ui/CopyValue.svelte';
  import {
    TUNNEL_RULE_KINDS, tunnelRuleKindLabel, tunnelListenAddress, tunnelStatusText,
    filterRules, ruleState, tunnelDestination, tunnelChanges, tunnelDiagnostics, tunnelClientAddress, tunnelClientExamples
  } from '../lib/tunnelRules.js';

  export let asset = null;
  export let active = false;
  export let onEdit;
  export let onStatus = () => {};

  let guideId = null;
  $: server = $assetsStore.find(item => item.id === asset?.metadata?.server_connection_id);
  let state = null;
  let loading = false;
  let error = '';
  let actionError = '';
  let busyKey = '';
  let updated = '';
  let events = [];
  let eventSearch = '';
  let retry = [];
  let batchResult = '';
  let closed = false;
  $: diagnostics = tunnelDiagnostics(state?.rules || []);
  $: failures = visible.filter(row => ruleState(row) === 'error');
  $: matchingEvents = events.filter(entry => (entry.at + ' ' + entry.message).toLowerCase().includes(eventSearch.toLowerCase()));
  $: report = visible.map(({rule,running,error}) =>
    [rule.name, tunnelRuleKindLabel(rule.kind), tunnelListenAddress(rule), tunnelDestination(rule),
      running ? '转发中' : error || '已停止', ...(diagnostics.get(rule.id) || [])].join(' · ')).join('\n');
  let search = '';
  let kind = '';
  let status = '';
  let revision = 0;
  const bindings = () => window.wailsBindings || {};
  const time = () => new Date().toLocaleTimeString('zh-CN', { hour12:false });
  const labels = { running:'转发中', stopped:'已停止', error:'异常' };
  $: tunnelId = asset?.id || '';
  $: candidates = filterRules(state?.rules || [], search, kind);
  $: filters = [
    { id:'', label:'全部规则', count:candidates.length },
    ...Object.entries(labels).map(([id, label]) => ({
      id, label, count:candidates.filter(row => ruleState(row) === id).length,
      tone:id === 'error' ? 'alert' : id === 'running' ? 'success' : ''
    }))
  ];
  $: visible = candidates.filter(row => !status || ruleState(row) === status);

  function record(messages) {
    if (messages.length) events = [...messages.map(message => ({ at:time(), message })), ...events].slice(0, 50);
  }

  async function refresh() {
    if (!tunnelId) return;
    const request = ++revision;
    loading = true;
    try {
      if (!bindings().GetTunnelStatus) throw new Error('隧道功能不可用，请重新构建应用');
      const next = await bindings().GetTunnelStatus(tunnelId);
      if (request !== revision) return;
      record(tunnelChanges(state, next));
      state = next;
      onStatus(!!next?.connected);
      updated = time();
      error = '';
    } catch (e) {
      if (request === revision) error = String(e?.message || e);
    } finally {
      if (request === revision) loading = false;
    }
  }

  async function retryVisible() {
    const ids = new Set(retry.map(row => row.rule.id));
    const targets = failures.filter(row => ids.has(row.rule.id));
    retry = [];
    if (busyKey || !state?.running || !targets.length) return;
    busyKey = 'retry';
    batchResult = actionError = '';
    revision++;
    let succeeded = 0, attempted = 0;
    try {
      for (const {rule} of targets) {
        if (closed || !state?.running) break;
        if (!state.rules.some(row => row.rule.id === rule.id && ruleState(row) === 'error')) continue;
        attempted++;
        try {
          await bindings().StartTunnelRule(tunnelId,rule.id);
          await refresh();
          if (!state?.rules?.find(r => r.rule.id === rule.id)?.running) throw new Error('尚未恢复转发');
          succeeded++;
          record([rule.name + ' · 重试成功']);
        } catch (e) { record([rule.name + ' · 重试失败 · ' + (e?.message || e)]); }
      }
      batchResult = `已重试 ${attempted} 条，恢复 ${succeeded} 条，未恢复 ${attempted - succeeded} 条`;
    } finally {
      if (!closed) await refresh();
      busyKey = '';
    }
  }

  async function run(row) {
    batchResult = '';
    if (busyKey || !state) return;
    const running = row ? row.running : state.running;
    const action = (running ? 'StopTunnel' : 'StartTunnel') + (row ? 'Rule' : '');
    busyKey = row ? row.rule.id : 'tunnel';
    actionError = '';
    revision++;
    try {
      const fn = bindings()[action];
      if (!fn) throw new Error('隧道操作不可用，请重新构建应用');
      if (row) await fn(tunnelId, row.rule.id);
      else await fn(tunnelId);
    } catch (e) {
      actionError = String(e?.message || e);
      record([(row?.rule.name || '隧道') + ' · ' + actionError]);
    } finally {
      await refresh();
      busyKey = '';
    }
  }

  onMount(() => {
    refresh();
    const timer = setInterval(() => {
      if (active && !document.hidden && !busyKey && !loading) refresh();
    }, 2000);
    return () => { closed = true; revision++; clearInterval(timer); };
  });
</script>

<section class="tunnel-workspace" aria-label="SSH 隧道管理">
  <header>
    <div class="identity">
      <strong>{asset?.name || 'SSH 隧道'}</strong>
      <span class:running={state?.connected}>{state ? (state.error && !state.running ? '配置异常' : tunnelStatusText(state)) : loading ? '读取中…' : '暂无状态'}</span>
    </div>
    <small class="updated">{updated ? '更新于 ' + updated : ''}</small>
    <button class="btn" disabled={!!busyKey} on:click={() => onEdit(asset)}>编辑隧道</button>
    <button class="btn" disabled={loading || !!busyKey} on:click={refresh}>刷新</button>
    <button class="btn" class:primary={!state?.running} disabled={!state || !!busyKey || (!state.running && !!state.error)} on:click={() => run()}>
      {busyKey === 'tunnel' ? '处理中…' : state?.running ? '停止隧道' : '启动隧道'}
    </button>
  </header>
  {#if error || actionError || state?.error}
    <div class="alert" role="alert">
      {error || actionError || state?.error}
      {#if actionError && !error}<button class="btn" on:click={() => actionError = ''}>知道了</button>{/if}
    </div>
  {/if}
  <div class="tools">
    <StatusFilters label="规则状态" items={filters} bind:value={status} />
    <input type="search" bind:value={search} placeholder="搜索规则、地址、端口或错误" aria-label="搜索转发规则" />
    <select aria-label="转发类型" bind:value={kind}>
      <option value="">全部类型</option>
      {#each TUNNEL_RULE_KINDS as item}<option value={item.id}>{item.label}</option>{/each}
    </select>
  </div>
  {#if state?.rules?.length}
    <div class="tools diagnosis">
      <span>{visible.length} 条可见 · {visible.filter(r => diagnostics.has(r.rule.id)).length} 条提示</span>
      <CopyValue label="复制规则报告" text={report} disabled={!visible.length} />
      {#if failures.length}
        <button class="btn" disabled={!state.running || !!busyKey} on:click={() => retry = failures}>重试可见异常 ({failures.length})</button>
      {/if}
      {#if batchResult}<span role="status">{batchResult}</span>{/if}
    </div>
  {/if}
  <div class="body">
    {#each visible as row (row.rule.id)}
      {@const rule = row.rule}
      {@const local = rule.kind !== 'remote'}
      {@const socks = rule.kind === 'socks5'}
      {@const listen = tunnelListenAddress(rule)}
      <article>
        <div class="identity">
          <b>{rule.name}</b>
          <small>{tunnelRuleKindLabel(rule.kind)}</small>
        </div>
        <div class="route">
          <div>
            <small>{local ? '本机监听' : '服务器监听'}</small>
            <code>{listen}</code>
          </div>
          <svg viewBox="0 0 54 20" aria-hidden="true" class:running={row.running} width="54" height="20" fill="none" stroke="currentColor" stroke-width="1.6">
            <circle cx="5" cy="10" r="3"/><path d="M8 10h42m-6-6 6 6-6 6" stroke-dasharray={row.running ? 'none' : '4 3'}/>
          </svg>
          <div>
            <small>{socks ? '动态目标' : local ? '服务器访问' : '本机访问'}</small>
            <code>{tunnelDestination(rule)}</code>
          </div>
        </div>
        <span class="status" class:running={row.running} class:failed={ruleState(row) === 'error'}>{labels[ruleState(row)]}</span>
        <div class="actions">
          <button class="btn" aria-expanded={guideId === rule.id} on:click={() => guideId = guideId === rule.id ? null : rule.id}>使用指南</button>
          <CopyValue label="复制监听" text={listen} />
          <CopyValue label={socks ? '复制代理' : '复制目标'} text={socks ? 'socks5://' + tunnelClientAddress(rule) : tunnelDestination(rule)} />
          <button class="btn" disabled={!!busyKey || !state.running} title={state.running ? rule.name : '请先启动隧道'} on:click={() => run(row)}>
            {busyKey === rule.id ? '处理中…' : row.running ? '停止' : row.error ? '重试' : '启动'}
          </button>
        </div>
        {#if guideId === rule.id}
          <section class="client-guide" aria-label="连接示例">
            <b>{local ? '本机' : 'SSH 服务器'}连接 · {tunnelClientAddress(rule)}</b>
            <small>{row.running ? '转发中' : '请先启动转发'}。{socks ? '代理地址使用远端 DNS 解析。' : '按目标端口推荐客户端，请替换示例中的用户名或库名。'} OpenSSH 示例可在本机单独建立转发，避免重复占用端口。</small>
            {#each tunnelClientExamples(rule, server) as [label, command]}
              <div><span>{label}</span><code>{command}</code><CopyValue text={command}/></div>
            {:else}
              <small>请检查规则中的主机名和端口。</small>
            {/each}
          </section>
        {/if}
        {#if diagnostics.has(rule.id)}
          <div class="guidance">{diagnostics.get(rule.id).join(' · ')}</div>
        {/if}
        {#if row.error}<div class="failure">{row.error} <CopyValue label="复制错误" text={row.error} /></div>{/if}
      </article>
    {:else}
      {#if state?.rules?.length}
        <p>没有符合条件的转发规则。<button class="btn" on:click={() => search = status = kind = ''}>清除筛选</button></p>
      {:else if state}<p>请在编辑隧道的弹窗中添加转发规则。</p>{/if}
    {/each}
  </div>
  <details>
    <summary>状态变化 · {events.length} <small>仅记录本页观察到的最近 50 条变化</small></summary>
    {#if events.length}
      <div class="history">
        <div class="actions">
          <input type="search" placeholder="查找时间、规则或错误" aria-label="搜索状态记录" bind:value={eventSearch} />
          <CopyValue label="复制记录" disabled={!matchingEvents.length} text={() => matchingEvents.map(e => e.at + ' ' + e.message).join('\n')} />
        </div>
        {#each matchingEvents as entry}<div><time>{entry.at}</time>{entry.message}</div>{/each}
        <button class="btn" on:click={() => events = []}>清空记录</button>
      </div>
    {:else}<p>尚未观察到变化。</p>{/if}
  </details>
  <footer>{state?.running ? '关闭标签页后仍会继续转发。' : '启动隧道会尝试开启全部规则，之后可单独启停。'}</footer>
</section>

{#if retry.length}
  <ConfirmDialog isOpen title="重试异常规则" message={'将重新启动以下转发规则：' + retry.map(r=>r.rule.name).join('、')}
    onCancel={() => retry = []} confirmText="确认重试" onConfirm={retryVisible} />
{/if}

<style>
  .diagnosis { font-size:12px; color:var(--text-secondary); }
  .client-guide { grid-column:1/-1; background:var(--bg-primary); padding:12px; display:grid; min-width:0; gap:8px; border:1px solid var(--border-primary); border-radius:8px; overflow-wrap:anywhere; }
  .client-guide div { display:grid; grid-template-columns:minmax(70px,100px) minmax(0,1fr) auto; align-items:center; gap:9px; }
  .client-guide span { font-size:12px; color:var(--text-secondary); }
  .guidance { grid-column:1/-1; font-size:12px; color:var(--ops-warn); overflow-wrap:anywhere; }
  .tunnel-workspace { container:tunnel / inline-size; display:flex; flex-direction:column; height:100%; min-height:0; overflow:auto; background:var(--bg-secondary); color:var(--text-primary); font:13px/1.5 var(--app-font-family); }
  header,.tools,.actions,.alert { display:flex; align-items:center; gap:8px; flex-wrap:wrap; }
  header,.tools,article { padding:12px 16px; border-bottom:1px solid var(--border-primary); }
  .identity { display:grid; gap:3px; overflow-wrap:anywhere; }
  header .identity { flex:1 1 160px; }
  strong { font-size:15px; }
  small,.identity span,.status,footer,time { font-size:12px; color:var(--text-secondary); }
  .tools,footer { padding:9px 16px; background:var(--bg-tertiary); }
  .btn,input,select { padding:6px 10px; min-width:0; font-size:12px; background:var(--bg-input); border:1px solid var(--border-primary); border-radius:6px; color:var(--text-primary); }
  .btn,select,summary { cursor:pointer; }
  .btn:disabled { opacity:.5; cursor:default; }
  .btn:hover:enabled { border-color:var(--border-active); }
  .primary { background:var(--accent-hover); color:var(--bg-input); }
  input { flex:1 1 180px; max-width:330px; margin-left:auto; }
  .body { overflow:auto; min-height:140px; flex:1; }
  article { display:grid; align-items:center; gap:14px; grid-template-columns:minmax(95px,1fr) minmax(300px,3fr) auto auto; }
  article:hover { background:var(--bg-hover); }
  .route { display:grid; grid-template-columns:1fr auto 1fr; gap:12px; align-items:center; }
  code { display:block; font:12px/1.6 var(--terminal-font-family); overflow-wrap:anywhere; user-select:text; }
  svg { color:var(--text-tertiary); }
  .status { white-space:nowrap; }
  .status::before { content:''; display:inline-block; width:7px; height:7px; border-radius:50%; margin-right:6px; background:currentColor; }
  .running,.identity .running { color:var(--ops-success); }
  .failed,.failure,.alert { color:color-mix(in srgb,var(--ops-alert) 65%,var(--text-primary)); }
  .failure,.alert { grid-column:1/-1; background:color-mix(in srgb,currentColor 6%, transparent); font-size:12px; padding:6px 12px; overflow-wrap:anywhere; user-select:text; }
  details,footer { flex:none; border-top:1px solid var(--border-primary); }
  summary { padding:10px 16px; font-weight:600; }
  summary small { font-weight:400; margin-left:10px; }
  .history { max-height:180px; overflow:auto; padding:0 16px 10px; font-size:12px; line-height:2; user-select:text; overflow-wrap:anywhere; }
  time { font-variant-numeric:tabular-nums; margin-right:14px; }
  p { padding:18px; text-align:center; color:var(--text-secondary); }
  @container tunnel (max-width:900px) {
    article { grid-template-columns:1fr auto; gap:9px; }
    .route { grid-column:1/-1; grid-row:2; }
    .actions { grid-column:1/-1; justify-content:flex-end; }
    .updated { display:none; }
  }
  @container tunnel (max-width:600px) {
    input { margin-left:0; max-width:none; }
    .tools :global(.status-filters) { width:100%; }
  }
</style>
