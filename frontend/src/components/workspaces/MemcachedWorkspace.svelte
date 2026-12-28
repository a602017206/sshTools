<script>
  // 文本协议只按精确键读取，写入使用 add / cas，列表区只展示服务端报告的统计项。
  import { onMount } from 'svelte';
  import { cacheStats, validMemcachedKey } from '../../lib/memcached.js';
  import CopyValue from '../ui/CopyValue.svelte';
  import ConfirmDialog from '../ui/ConfirmDialog.svelte';
  import DatabaseTypeIcon from '../icons/DatabaseTypeIcon.svelte';
  import './workspace.css';

  export let sessionId;
  export let dbConfig;
  const api = window.wailsBindings;
  let stats = cacheStats([]);
  let busy = false;
  let pending = '';
  let query = '';
  let key = '';
  let item;
  let text = '';
  let ttl = 0;
  let error = '';
  let notice = '';
  let statsError = '';
  let refreshing = false;
  let revision = 0;
  let loadedKey = '';
  let stamp = '';
  $: bytes = new TextEncoder().encode(text).length;
  $: visible = stats.entries.filter(pair => pair.join(' ').toLowerCase().includes(query.trim().toLowerCase()));
  $: valid = validMemcachedKey(key);
  $: editable = !!item && !item.binary && (!item.found || item.token !== '0');
  $: dirty = !!item && (item.value !== text || ttl !== 0);
  $: canWrite = editable && key === loadedKey && valid && !busy && bytes <= 1048576 && Number.isInteger(ttl) && ttl >= 0 && ttl <= 2592000;

  async function refresh() {
    const token = ++revision;
    refreshing = true;
    statsError = '';
    try {
      const result = await api.ListNativeDatabaseResources(sessionId);
      if (token !== revision) return;
      stats = cacheStats(result);
      stamp = new Date().toLocaleTimeString();
    } catch (e) { if (token === revision) statsError = e.message || String(e); }
    finally { if (token === revision) refreshing = false; }
  }
  onMount(() => { refresh(); });

  function reset() {
    item = null;
    text = notice = error = '';
    ttl = 0;
  }

  async function lookup(discard = false) {
    if (!valid || busy) return;
    if (dirty && discard !== true) {
      pending = 'reload';
      return;
    }
    busy = true;
    error = notice = '';
    try {
      const result = await api.ExecuteNativeDatabaseQuery(sessionId, '', key, 'gets');
      item = JSON.parse(result.content);
      loadedKey = key;
      ttl = 0;
      text = item.value;
    } catch (e) { error = e.message || String(e); }
    finally { busy = false; }
  }

  async function submit() {
    const op = pending;
    pending = '';
    if (op === 'reload') return lookup(true);
    if (!op || busy || !item || key !== loadedKey || !valid || (op !== 'delete' && !canWrite)) return;
    busy = true;
    error = notice = '';
    try {
      const payload = op === 'delete' ? '' : JSON.stringify({ value: text, ttl, token: item.token, flags: item.flags });
      const result = await api.MutateNativeDatabaseResource(sessionId, '', key, op, payload);
      reset();
      notice = result.summary;
      await refresh();
    } catch (e) { error = e.message || String(e); }
    finally { busy = false; }
  }
</script>

<section class="db-workspace" aria-label="Memcached 缓存">
  <header class="db-top">
    <div class="db-identity db-grow"><DatabaseTypeIcon databaseType="memcached" size={22}/><strong>{dbConfig.name}</strong><span class="db-muted">Memcached</span></div>
    <span class="db-muted">{stamp ? '更新于 ' + stamp : ''}</span>
    <button on:click={refresh} disabled={busy || refreshing}>刷新统计</button>
  </header>
  <main class="db-main db-stack">
    {#if statsError}<p role="alert">{statsError}</p>{/if}
    <div class="metrics">
      {#each [['缓存条目',stats.items],['命中率',stats.hitRate],['内存使用率',stats.usage],['累计淘汰',stats.evicted],['当前连接',stats.clients]] as pair}
        <div><small>{pair[0]}</small><strong>{pair[1]}</strong></div>
      {/each}
    </div>
    <div class="columns">
      <section class="db-stack">
        <h3>键值管理</h3>
        <form class="db-row" on:submit|preventDefault={lookup}>
          <input class="db-grow" aria-label="完整键名" placeholder="输入完整键名，按回车读取" bind:value={key} disabled={busy}/>
          <button class="db-primary" disabled={busy || !valid}>读取</button>
        </form>
        {#if key && !valid}<p role="alert">键名最多 250 字节，不能包含空格和控制字符。</p>{/if}
        {#if error}<p role="alert">{error}</p>{/if}
        {#if notice}<p role="status">{notice}</p>{/if}
        {#if item && key !== loadedKey}
          <div class="db-row"><span class="db-muted">{dirty ? '未保存的修改仍保留在原键中' : '请读取新键'}</span>
            <button on:click={() => key = loadedKey} disabled={busy}>返回 {loadedKey}</button>
          </div>
        {:else if item}
          <div class="db-row">
            <strong>{item.found ? item.binary ? '二进制 · Base64 只读' : '已命中' : '未命中，可新增'}</strong>
            {#if item.found}<span class="db-muted">Flags {item.flags} · CAS {item.token}</span>{/if}
            <CopyValue text={text}/>
          </div>
          <textarea aria-label="缓存值" readonly={!editable || busy} spellcheck="false" bind:value={text} placeholder="输入文本或 JSON"></textarea>
          {#if editable}
            <div class="db-row">
              <label>过期秒数 <input aria-label="过期秒数" type="number" min="0" max="2592000" step="1" disabled={busy} bind:value={ttl}/></label>
              <span class="db-muted">{bytes} / 1048576 字节</span>
            </div>
            <p class="db-muted">保存会重新设置过期时间。0 表示不主动过期，最长可设 30 天。</p>
          {:else if !item.binary}<p class="db-muted">服务未提供可用的 CAS 版本，已禁用修改。</p>{/if}
          <div class="db-row">
            {#if editable}<button class="db-primary" disabled={!canWrite} on:click={() => pending = item.found ? 'cas' : 'add'}>{item.found ? '保存修改' : '新增键'}</button>{/if}
            {#if item.found}<button class="remove" disabled={busy} on:click={() => pending = 'delete'}>删除键</button>{/if}
          </div>
        {:else}
          <p class="db-muted">使用精确键名查询。Memcached 统计信息不包含完整键列表。</p>
        {/if}
      </section>
      <section class="db-stack">
        <h3>服务统计 · {stats.entries.length}</h3>
        <input type="search" bind:value={query} aria-label="筛选统计项" placeholder="搜索统计项或值"/>
        <div class="stats">{#each visible as [label, value]}
          <div><span>{label}</span><b>{value}</b><CopyValue text={value}/></div>
        {:else}<p class="db-muted">没有匹配的统计项</p>{/each}</div>
      </section>
    </div>
  </main>
</section>
{#if pending === 'reload'}
  <ConfirmDialog isOpen title="放弃缓存修改" message={'读取成功后将丢弃「' + loadedKey + '」的未保存修改。'} type="warning"
    confirmText="继续读取" onCancel={() => pending = ''} onConfirm={submit}/>
{:else if pending}
  <ConfirmDialog isOpen title={pending === 'delete' ? '删除缓存键' : '确认写入缓存'}
    message={pending === 'delete' ? '将按名称删除「' + key + '」当前的值，包括读取后发生的变化。' :
      '写入「' + key + '」，' + (ttl ? ttl + ' 秒后过期。' : '不设置过期时间。')}
    type={pending === 'delete' ? 'danger' : 'warning'} confirmText={pending === 'delete' ? '确认删除' : '确认写入'}
    onCancel={() => pending = ''} onConfirm={submit}/>
{/if}

<style>
  .metrics,.columns { display:grid; gap:12px; grid-template-columns:repeat(auto-fit,minmax(112px,1fr)); }
  .metrics div,.columns section { padding:14px; border:1px solid var(--line); border-radius:10px; background:var(--bg-primary); min-width:0; }
  .metrics strong { display:block; font-size:20px; font-variant-numeric:tabular-nums; overflow-wrap:anywhere; }
  small { color:var(--muted); }
  .columns { grid-template-columns:minmax(0,3fr) minmax(285px,2fr); align-items:start; }
  h3 { font-weight:650; }
  .stats { max-height:46vh; overflow:auto; }
  .stats div { display:flex; align-items:center; gap:6px; padding:6px 1px; border-bottom:1px solid var(--line); font:12px var(--mono); overflow-wrap:anywhere; }
  .stats b { margin-left:auto; }
  .db-workspace textarea { width:100%; min-height:190px; resize:vertical; font:13px/1.5 var(--mono); }
  input[type=number] { width:96px; }
  .remove,[role=alert] { color:var(--ops-danger,#d54858); overflow-wrap:anywhere; }
  @container db (max-width:760px) { .columns { grid-template-columns:minmax(0,1fr); } }
</style>
