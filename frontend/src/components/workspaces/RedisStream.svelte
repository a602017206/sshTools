<script>
  import { onMount, onDestroy } from 'svelte';
  import RedisStreamDialog from './RedisStreamDialog.svelte';
  import { streamPage, formatIdle } from '../../lib/redisStream.js';
  import { isJsonContainer } from '../../lib/redisCollection.js';

  export let sessionId;
  export let database;
  export let keyName;
  export let saving;
  export let commit;
  export let onDeleteKey;
  export let onBrowse;

  const tabs = [['messages','消息'],['groups','消费组'],['consumers','消费者'],['pending','待确认消息']];
  let tab = 'messages';
  let groups = [];
  let consumers = [];
  let group = '';
  let consumer = '';
  let input = '';
  let search = '';
  let oldest = false;
  let size = 20;
  let pages = [''];
  let next = '';
  let rows = [];
  let scanned = 0;
  let total;
  let loading = false;
  let stopped = false;
  let version = 0;
  let error = '';
  let dialog;
  let table;
  $: selected = groups.find(g => g.name === group);
  $: pending = consumer ? consumers.find(c => c.name === consumer)?.pending : selected?.pending;
  $: paged = tab === 'messages' || tab === 'pending';
  $: busy = loading || saving;

  onMount(() => { reload(); });
  onDestroy(() => { version++; });

  async function query(options) {
    const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(
      sessionId, database, keyName, JSON.stringify({ mode:'stream', ...options })
    );
    return JSON.parse(response.content);
  }

  function stop() {
    version++;
    loading = false;
    stopped = true;
  }

  function browse(view, groupName = group, consumerName = '') {
    onBrowse();
    tab = view;
    group = groupName;
    consumer = consumerName;
    reload();
  }

  async function reload(target = null) {
    const request = ++version;
    const current = () => request === version;
    const reset = !target || target.length === 1;
    target ??= [''];
    loading = true;
    stopped = false;
    scanned = 0;
    error = '';
    if (reset) {
      pages = [''];
      next = '';
      rows = [];
    }
    try {
      if (tab !== 'messages') {
        const list = await query({ type:'groups' });
        if (!current()) return;
        groups = list;
        if (!list.some(g => g.name === group)) {
          group = list[0]?.name ?? '';
          consumer = '';
        }
        if (tab === 'groups' || !list.length) { consumers = []; return; }
        const members = await query({ type:'consumers', group });
        if (!current()) return;
        consumers = members;
        if (!members.some(c => c.name === consumer)) consumer = '';
        if (tab === 'consumers') return;
      }
      const params = { type:tab, count:size, cursor:target.at(-1) };
      if (tab === 'messages') Object.assign(params, { search, oldest });
      else Object.assign(params, { group, consumer });
      const page = await streamPage(query, params, current, n => scanned = n);
      if (!page) return;
      if (!page.items.length && target.length > 1) {
        if (target.length > pages.length) { next = ''; return; }
        return reload(target.slice(0,-1));
      }
      rows = page.items;
      next = page.next;
      pages = target;
      if (tab === 'messages') total = page.total;
      if (table) table.scrollTop = 0;
    } catch (e) {
      if (current()) error = e?.message || String(e);
    } finally {
      if (current()) loading = false;
    }
  }

  function find() {
    search = input;
    reload();
  }

  function show(action, args = {}) {
    if (!saving && !loading) dialog = { action, ...args };
  }

  async function submit(change) {
    await commit(change);
    dialog = null;
    if (change.action === 'add') {
      search = input = '';
      oldest = false;
    }
    if (change.action === 'create_group') group = change.group;
    if (change.action === 'delete' || change.action === 'ack' || change.action === 'claim') {
      await reload(pages);
    } else {
      await reload();
    }
  }
</script>

<div class="stream">
  <div class="bar nav">
    {#each tabs as [id,label]}
      <button aria-pressed={tab === id} disabled={saving} on:click={() => browse(id)}>{label}</button>
    {/each}
    <button class="refresh" aria-label="刷新 Stream" disabled={busy} on:click={() => reload()}>刷新</button>
  </div>

  {#if tab === 'messages'}
    <div class="bar">
      <form on:submit|preventDefault={find}>
        <input type="search" aria-label="搜索 Stream 消息" placeholder="搜索消息 ID、字段名或值" bind:value={input}
          on:input={e => { if (!e.currentTarget.value && search) { input = ''; find(); } }} />
        <button type="submit" disabled={saving}>搜索</button>
      </form>
      <select aria-label="消息顺序" disabled={saving} value={oldest ? 'asc' : 'desc'} on:change={e => { oldest = e.currentTarget.value === 'asc'; reload(); }}>
        <option value="desc">最新在前</option><option value="asc">最早在前</option>
      </select>
      <button class="primary" disabled={busy} on:click={() => show('add',{id:'*'})}>＋ 新增消息</button>
    </div>
    <div class="bar meta">
      {#if total != null}<span>共 {total.toLocaleString()} 条消息</span>{/if}
      {#if search}<span class="keyword" title={search}>包含「{search}」</span><button class="link" on:click={() => { input = ''; find(); }}>清除条件</button>{/if}
      {#if stopped}已停止查找{/if}
    </div>
  {:else if tab === 'groups'}
    <div class="bar meta">
      <span>共 {groups.length} 个消费组</span>
      <button class="primary right" disabled={busy} on:click={() => show('create_group',{group:''})}>＋ 新建消费组</button>
    </div>
  {:else if groups.length}
    <div class="bar meta">
      <label>消费组
        <select aria-label="选择消费组" value={group} disabled={busy} on:change={e => browse(tab,e.currentTarget.value)}>
          {#each groups as g}<option value={g.name}>{g.name}</option>{/each}
        </select>
      </label>
      {#if tab === 'consumers'}
        <span>{consumers.length} 个消费者</span>
        <button class="primary right" disabled={busy} on:click={() => show('create_consumer',{group,consumer:''})}>＋ 新建消费者</button>
      {:else}
        <label>消费者
          <select aria-label="筛选消费者" value={consumer} disabled={busy} on:change={e => browse(tab,group,e.currentTarget.value)}>
            <option value="">全部消费者</option>
            {#each consumers as c}<option value={c.name}>{c.name}</option>{/each}
          </select>
        </label>
        <span>待确认 {pending ?? '—'} 条</span>
      {/if}
    </div>
  {/if}
  {#if loading}
    <div class="bar meta" role="status">
      {tab === 'messages' && search ? '已扫描 ' + scanned + ' 条' : '正在读取…'}
      {#if tab === 'messages'}<button class="link" on:click={stop}>停止</button>{/if}
    </div>
  {/if}
  {#if error}
    <div class="bar" role="alert">{error}<button disabled={busy} on:click={() => reload()}>重试</button></div>
  {:else if tab !== 'messages' && !groups.length}
    {#if !loading}
      <div class="empty">当前 Stream 暂无消费组。{#if tab !== 'groups'}<button class="link" on:click={() => browse('groups')}>管理消费组</button>{/if}</div>
    {/if}
  {:else}
    <div class="grid" bind:this={table}>
      {#if tab === 'messages'}
        <table class="messages" aria-label="Stream 消息">
          <thead><tr><th class="id">消息 ID</th><th>消息内容</th><th class="actions">操作</th></tr></thead>
          <tbody>
            {#each rows as row}
              <tr>
                <td><button class="link mono" title={row.id} disabled={busy} on:click={() => show('view',{id:row.id})}>{row.id}</button></td>
                <td>
                  <button class="preview" disabled={busy} on:click={() => show('view',{id:row.id})}>
                    {#each row.fields as f}
                      <span><b title={f.name}>{f.name || '""'}</b>{#if isJsonContainer(f.value)}<small>JSON</small>{/if}<code>{f.value || '""'}</code></span>
                    {/each}
                    {#if row.count > row.fields.length}<em>另有 {row.count - row.fields.length} 个字段</em>{/if}
                  </button>
                </td>
                <td class="actions"><button class="link" disabled={busy} on:click={() => show('view',{id:row.id})}>查看</button>
                  <button class="link danger" disabled={busy} on:click={() => show('delete',{id:row.id})}>删除</button></td>
              </tr>
            {:else}
              {#if !loading}<tr><td colspan="3" class="empty">{stopped ? '查找已停止' : search ? '没有匹配的消息' : '暂无消息'}</td></tr>{/if}
            {/each}
          </tbody>
        </table>
      {:else if tab === 'groups'}
        <table aria-label="消费组列表">
          <thead><tr><th>消费组</th><th>消费者</th><th>待确认</th><th>未投递</th><th>最后投递 ID</th><th class="actions">操作</th></tr></thead>
          <tbody>
            {#each groups as g}
              <tr><td class="name">{g.name}</td>
                <td><button class="link" disabled={busy} on:click={() => browse('consumers',g.name)}>{g.consumers} 人</button></td>
                <td><button class="link" disabled={busy} on:click={() => browse('pending',g.name)}>{g.pending} 条</button></td>
                <td>{g.lag >= 0 ? g.lag : '—'}</td>
                <td><code>{g.lastID}</code></td>
                <td class="actions">
                  <button class="link" disabled={busy} on:click={() => show('set_id',{group:g.name,id:g.lastID})}>设置位置</button>
                  <button class="link danger" disabled={busy} on:click={() => show('destroy_group',{group:g.name})}>删除</button>
                </td></tr>
            {/each}
          </tbody>
        </table>
      {:else if tab === 'consumers'}
        <table aria-label="消费者列表">
          <thead><tr><th>消费者</th><th>空闲时间</th><th>待确认</th><th class="actions">操作</th></tr></thead>
          <tbody>
            {#each consumers as c}
              <tr><td class="name">{c.name}</td><td>{formatIdle(c.idle)}</td>
                <td><button class="link" disabled={busy} on:click={() => browse('pending',group,c.name)}>{c.pending} 条</button></td>
                <td class="actions">
                  {#if c.pending}<button class="link" disabled={busy} on:click={() => browse('pending',group,c.name)}>处理待确认</button>
                  {:else}<button class="link danger" disabled={busy} on:click={() => show('delete_consumer',{group,consumer:c.name})}>删除</button>{/if}
                </td></tr>
            {:else}<tr><td colspan="4" class="empty">此组暂无消费者</td></tr>{/each}
          </tbody>
        </table>
      {:else}
        <table aria-label="待确认列表">
          <thead><tr><th>消息 ID</th><th>消费者</th><th>空闲时间</th><th>投递次数</th><th class="actions">操作</th></tr></thead>
          <tbody>
            {#each rows as row}
              <tr><td><button class="link mono" title={row.id} disabled={busy} on:click={() => show('view',{id:row.id})}>{row.id}</button></td>
                <td class="name">{row.consumer}</td><td>{formatIdle(row.idle)}</td><td>{row.deliveries}</td>
                <td class="actions">
                  <button class="link" disabled={busy} on:click={() => show('claim',{group,consumer:row.consumer,id:row.id})}>转交</button>
                  <button class="link" disabled={busy} on:click={() => show('ack',{group,consumer:row.consumer,id:row.id})}>确认</button>
                </td></tr>
            {:else}{#if !loading}<tr><td colspan="5" class="empty">没有待确认消息</td></tr>{/if}{/each}
          </tbody>
        </table>
      {/if}
    </div>
    {#if paged}
      <div class="bar meta">
        <select aria-label="每页条数" value={size} disabled={busy} on:change={e => { size = Number(e.currentTarget.value); reload(); }}>
          {#each [10,20,50,100] as n}<option value={n}>{n} 条 / 页</option>{/each}
        </select>
        <span>本页 {rows.length} 条</span>
        <button class="right" disabled={busy || pages.length < 2} on:click={() => reload(pages.slice(0,-1))}>上一页</button>
        <span>第 {pages.length} 页</span>
        <button disabled={busy || !next} on:click={() => reload([...pages,next])}>下一页</button>
      </div>
    {/if}
  {/if}
  <div class="bar bottom">
    <span>{tab === 'pending' ? '确认消息后，Stream 中的正文仍保留。' : '浏览不会触发消费。'}</span>
    <button class="danger right" disabled={busy} on:click={onDeleteKey}>删除整个键</button>
  </div>
</div>

{#if dialog}
  <RedisStreamDialog affected={groups.find(g => g.name === dialog.group)} {keyName} request={dialog} {consumers} {query} {saving}
    onSubmit={submit} onClose={() => dialog = null} />
{/if}

<style>
  .stream { display:grid; grid-template-columns:minmax(0,1fr); gap:10px; font-size:12px; color:var(--text-primary); container:stream / inline-size; }
  .bar,form,label { display:flex; align-items:center; flex-wrap:wrap; gap:7px; }
  label { min-width:0; }
  .nav { padding-bottom:8px; border-bottom:1px solid var(--border-primary); gap:3px; }
  .meta,.bottom,.empty,em { color:var(--text-secondary); }
  .right,.refresh { margin-left:auto; }
  form { flex:1 1 180px; margin:0; }
  button,input,select { font:inherit; border-radius:5px; border:1px solid var(--border-primary); background:var(--bg-input); color:var(--text-primary); padding:6px 9px; min-width:0; }
  input { flex:1 1 110px; }
  select { max-width:184px; }
  button { cursor:pointer; white-space:nowrap; }
  button:hover:enabled { background:var(--bg-hover); }
  button:disabled { opacity:.5; cursor:default; }
  button[aria-pressed] { background:transparent; border:0; color:var(--text-secondary); }
  button[aria-pressed=true],small { color:var(--accent-hover); background:var(--accent-subtle); font-weight:600; }
  .primary,.primary:enabled:hover { background:var(--accent-hover); color:var(--bg-input); border-color:transparent; }
  .link,.preview { background:transparent; border:0; padding:4px; color:var(--accent-hover); }
  .danger,[role=alert] { color:var(--ops-alert); overflow-wrap:anywhere; }
  .grid { max-height:clamp(180px,calc(100vh - 484px),64vh); overflow:auto; border:1px solid var(--border-primary); border-radius:6px; }
  table { width:100%; border-collapse:separate; border-spacing:0; font-size:12px; }
  .messages { table-layout:fixed; min-width:420px; }
  .id { width:167px; }
  .messages .actions { width:100px; }
  th,td { padding:6px 9px; text-align:left; white-space:nowrap; height:35px; }
  th { position:sticky; top:0; z-index:1; font-size:12px; background:var(--bg-tertiary); }
  td { border-top:1px solid var(--border-secondary); font-variant-numeric:tabular-nums; }
  tr:hover td { background:var(--accent-subtle); }
  .name,code,.mono { font:12px/1.6 var(--terminal-font-family); user-select:text; white-space:pre; }
  .name { max-width:220px; overflow:auto; }
  .actions { text-align:right; }
  .preview { display:grid; width:100%; grid-template-columns:minmax(0,1fr); gap:3px; padding-inline:0; text-align:left; color:var(--text-primary); }
  .preview span { display:flex; align-items:center; gap:6px; min-width:0; }
  b { flex:none; font-weight:500; color:var(--text-secondary); max-width:42%; }
  small { flex:none; padding:1px 4px; border-radius:3px; }
  .keyword { max-width:50%; }
  .keyword,.preview code,b,.mono { text-overflow:ellipsis; overflow:hidden; white-space:nowrap; }
  .mono { max-width:100%; }
  .preview code { min-width:0; }
  .empty { text-align:center; padding:28px 10px; }
  .bottom { border-top:1px solid var(--border-primary); padding-top:9px; font-size:11px; }
  @container stream (max-width:500px) {
    .bar { gap:4px; }
    .messages { min-width:345px; }
    .id { width:130px; }
    .messages .actions { width:82px; }
    td,th { padding-inline:4px; }
    button,select { padding-inline:6px; }
  }
</style>
