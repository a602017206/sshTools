<script>
  import { onMount, onDestroy } from 'svelte';
  import Dialog from '../ui/Dialog.svelte';
  import RedisJsonEditor from './RedisJsonEditor.svelte';
  import { readCollectionPage, collectionChange, isJsonContainer } from '../../lib/redisCollection.js';

  export let sessionId;
  export let database;
  export let keyName;
  export let kind;
  export let ttlSeconds;
  export let saving;
  export let commit;
  export let onDeleteKey;

  const labels = {
    hash: ['字段', '搜索字段名或值'],
    list: ['元素', '搜索元素值'],
    set: ['成员', '搜索成员'],
    zset: ['成员', '搜索成员或分数']
  };
  const [unit, placeholder] = labels[kind];
  const titles = { add:'新增' + unit, edit:'编辑' + unit, delete:'删除' + unit, ttl:'设置键过期时间' };
  let size = 20;
  let input = '';
  let search = '';
  let pages = [''];
  let rows = [];
  let next = '';
  let total = 0;
  let scanned = 0;
  let loading = false;
  let version = 0;
  let error = '';
  let stopped = false;
  let table;
  let action = '';
  let original;
  let draft;
  let initial;
  let editor;
  let formError = '';
  let discard = false;

  onMount(() => { load(); });
  onDestroy(() => { version++; });

  function stop() {
    version++;
    loading = false;
    stopped = true;
  }

  async function load(target = ['']) {
    const request = ++version;
    const current = () => request === version;
    loading = true;
    error = '';
    scanned = 0;
    stopped = false;
    try {
      const result = await readCollectionPage(
        query => window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, database, keyName, JSON.stringify(query)),
        { type:kind, size, search, cursor:target.at(-1) }, current,
        (count, length) => { scanned = count; total = length; }
      );
      if (!result) return;
      if (!result.items.length && target.length > 1) {
        // 最后一页可能只剩不匹配的记录，或者刚删除了本页最后一项。
        if (target.length > pages.length) { next = ''; return; }
        return load(target.slice(0, -1));
      }
      pages = target;
      rows = result.items;
      total = result.total;
      next = result.next;
      if (table) table.scrollTop = 0;
    } catch (e) {
      if (current()) error = e?.message || String(e);
    } finally {
      if (current()) loading = false;
    }
  }

  function restart() {
    rows = [];
    pages = [''];
    next = '';
    search = input;
    load();
  }

  function open(mode, row = null) {
    formError = '';
    discard = false;
    original = row;
    draft = { field:row?.field ?? '', value:row?.value ?? '', score:row?.score ?? '0',
      head:false, ttl:ttlSeconds > 0 ? String(ttlSeconds) : '' };
    initial = JSON.stringify(draft);
    action = mode;
  }

  function close() {
    if (saving || editor?.editingNode()) return;
    if (discard) { discard = false; return; }
    if (JSON.stringify(draft) !== initial) discard = true;
    else action = '';
  }

  async function submit(mode = action, row = original) {
    if (saving) return;
    formError = error = '';
    try {
      const change = collectionChange(kind, total, mode, row, draft);
      const removed = await commit(change);
      action = '';
      if (removed || mode === 'ttl') return;
      // 结构变化会使散列表的扫描游标失效，排序分数变化也可能跨页。
      const stay = (kind === 'list' && mode !== 'add') ||
        (kind === 'hash' && mode === 'edit' && change.field === row.field);
      if (stay) {
        rows = [];
        next = '';
        await load(pages);
      } else {
        input = search;
        restart();
      }
    } catch (e) {
      const message = e?.message || String(e);
      if (action) formError = message;
      else error = message;
    }
  }
</script>

<div class="collection">
  <div class="tools">
    <form on:submit|preventDefault={restart}>
      <input type="search" aria-label={placeholder} {placeholder} bind:value={input}
        on:input={event => { if (event.currentTarget.value === '' && search) { input = ''; restart(); } }} />
      <button disabled={saving} type="submit">搜索</button>
    </form>
    <button disabled={saving || loading} on:click={restart}>刷新</button>
    <button class="primary" disabled={saving || loading} on:click={() => open('add')}>＋ 新增{unit}</button>
  </div>
  <div class="summary">
    <span>共 {total.toLocaleString()} 个{unit}</span>
    {#if loading}
      <span role="status">已扫描 {scanned.toLocaleString()} 项</span>
      <button class="link" on:click={stop}>停止</button>
    {:else if stopped}
      <span>已停止查找</span>
    {:else if search}
      <span class="keyword" title={search}>包含「{search}」</span>
      <button class="link" on:click={() => { input = ''; restart(); }}>清除条件</button>
    {/if}
  </div>
  {#if error}<div role="alert">{error}</div>{/if}
  <div class="grid" bind:this={table}>
    <table aria-label={kind.toUpperCase() + ' 内容'}>
      <thead>
        <tr>
          {#if kind === 'hash'}<th class="field">字段名</th>
          {:else if kind === 'list'}<th class="index">下标</th>
          {:else if kind === 'zset'}<th class="field">分数</th>{/if}
          <th>{kind === 'hash' ? '字段值' : unit}</th>
          <th class="actions" class:wide={kind === 'list'}>操作</th>
        </tr>
      </thead>
      <tbody>
        {#each rows as row}
          <tr>
            {#if kind !== 'set'}
              {@const id = kind === 'hash' ? row.field : kind === 'list' ? row.index : row.score}
              <td title={String(id)}>{id === '' ? '""' : id}</td>
            {/if}
            <td>
              <button class="value" title={row.value.slice(0, 512)} disabled={loading || saving || row.readOnly} on:click={() => open('edit', row)}>
                {#if row.readOnly}<small title="超过 256 KiB 或含非 UTF-8 数据，无法编辑">只读预览</small>
                {:else if isJsonContainer(row.value)}<small>JSON</small>{/if}
                <code>{row.value === '' ? '""' : row.value.slice(0, 512)}</code>
              </button>
            </td>
            <td class="actions" class:wide={kind === 'list'}>
              {#if kind === 'list'}
                <button class="link" aria-label={'上移第 ' + row.index + ' 项'} disabled={row.index === 0 || row.readOnly || saving || loading} on:click={() => submit('up', row)}>↑</button>
                <button class="link" aria-label={'下移第 ' + row.index + ' 项'} disabled={row.index >= total - 1 || row.readOnly || saving || loading} on:click={() => submit('down', row)}>↓</button>
              {/if}
              <button class="link" disabled={saving || loading || row.readOnly} on:click={() => open('edit', row)}>编辑</button>
              <button class="link danger" disabled={saving || loading || row.readOnly} on:click={() => open('delete', row)}>删除</button>
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#if !rows.length && !error}
      <p class="empty">{loading ? '正在读取集合…' : stopped ? '已停止，可重新搜索' : search ? '没有匹配的' + unit : '暂无内容'}</p>
    {/if}
  </div>
  <div class="pager">
    <select aria-label="每页条数" value={size} disabled={saving || loading}
      on:change={e => { size = Number(e.currentTarget.value); restart(); }}>
      {#each [10,20,50,100] as n}<option value={n}>{n} 条 / 页</option>{/each}
    </select>
    <span>本页 {rows.length} 项</span>
    <button disabled={pages.length === 1 || saving || loading} on:click={() => load(pages.slice(0,-1))}>上一页</button>
    <span>第 {pages.length} 页</span>
    <button disabled={!next || saving || loading} on:click={() => load([...pages,next])}>下一页</button>
  </div>
  <div class="key-actions">
    <button disabled={saving} on:click={() => open('ttl')}>设置过期时间</button>
    <button class="danger" disabled={saving} on:click={onDeleteKey}>删除整个键</button>
  </div>
</div>

{#if action}
  <Dialog isOpen title={titles[action]} size={action === 'add' || action === 'edit' ? 'lg' : 'md'} onClose={close}>
    <div class="content">
      <div class="context"><b>{kind.toUpperCase()}</b> <code>{keyName}</code>
        {#if kind === 'list' && original} · 下标 {original.index}{/if}
      </div>
      {#if action === 'delete'}
        <p>确认删除这条{unit}？</p>
        <pre>{kind === 'hash' ? original.field + ' = ' : ''}{original.value || '""'}</pre>
        {#if total === 1}<p class="danger">这是最后一项，删除后 Redis 会同时移除整个键。</p>{/if}
      {:else if action === 'ttl'}
        <label>过期时间（秒）<input aria-label="过期时间（秒）" bind:value={draft.ttl} placeholder="留空表示永不过期" disabled={saving}/></label>
        <div class="buttons">
          {#each [['5 分钟','300'],['1 小时','3600'],['1 天','86400'],['7 天','604800'],['永不过期','']] as preset}
            <button disabled={saving} on:click={() => draft.ttl = preset[1]}>{preset[0]}</button>
          {/each}
        </div>
      {:else}
        {#if kind === 'hash'}
          <label>字段名<input aria-label="Hash 字段名" bind:value={draft.field} disabled={saving} autocomplete="off" /></label>
        {:else if kind === 'zset'}
          <label>分数<input aria-label="分数" bind:value={draft.score} disabled={saving} autocomplete="off" /></label>
        {:else if kind === 'list' && action === 'add'}
          <label>插入位置<select bind:value={draft.head} disabled={saving}><option value={false}>列表尾部</option><option value={true}>列表头部</option></select></label>
        {/if}
        <RedisJsonEditor bind:this={editor} bind:value={draft.value} disabled={saving} />
      {/if}
      {#if formError}<div role="alert">{formError}</div>{/if}
      <div class="buttons footer">
        {#if discard}
          <span>放弃未保存的修改？</span>
          <button on:click={() => discard = false}>继续编辑</button>
          <button class="danger" on:click={() => action = ''}>放弃修改</button>
        {:else}
          <button disabled={saving} on:click={close}>取消</button>
          <button class="primary" class:delete={action === 'delete'} disabled={saving} on:click={() => submit()}>
            {saving ? '提交中…' : action === 'delete' ? '确认删除' : '保存'}
          </button>
        {/if}
      </div>
    </div>
  </Dialog>
{/if}

<style>
  .collection,.content,label { display:grid; grid-template-columns:minmax(0,1fr); gap:10px; color:var(--text-primary); font-size:12px; }
  .collection { container:items / inline-size; }
  .content { gap:14px; }
  .tools,form,.pager,.summary,.buttons,.key-actions { display:flex; align-items:center; flex-wrap:wrap; gap:7px; }
  form { flex:1 1 180px; margin:0; }
  input,select,button { border:1px solid var(--border-primary); background:var(--bg-input); color:var(--text-primary); font:inherit; padding:6px 9px; border-radius:5px; }
  input { min-width:0; flex:1 1 110px; user-select:text; }
  input:focus,select:focus { outline:1px solid var(--accent-primary); }
  button { cursor:pointer; white-space:nowrap; }
  button:enabled:hover { background:var(--bg-hover); }
  button:disabled { opacity:.48; cursor:default; }
  .primary,.primary:enabled:hover { background:var(--accent-hover); border-color:transparent; color:var(--bg-input); }
  .primary:enabled:hover { filter:brightness(.92); }
  .summary,.pager,.context { color:var(--text-secondary); }
  .summary { min-height:22px; }
  .keyword { max-width:50%; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  .grid { border-radius:6px; border:1px solid var(--border-primary); max-height:clamp(190px,calc(100vh - 455px),68vh); overflow:auto; }
  table { border-collapse:separate; border-spacing:0; width:100%; table-layout:fixed; }
  th,td { padding:5px 10px; height:35px; text-align:left; white-space:pre; overflow:hidden; text-overflow:ellipsis; }
  td,code,pre { font:12px/1.6 var(--terminal-font-family); user-select:text; }
  th { font-size:12px; position:sticky; top:0; background:var(--bg-tertiary); font-weight:600; z-index:1; }
  td { border-top:1px solid var(--border-secondary); }
  tr:hover td { background:var(--accent-subtle); }
  .field { width:27%; }
  .index { width:66px; }
  .actions { width:96px; text-align:right; white-space:nowrap; font:12px var(--app-font-family); padding-inline:4px; }
  .wide { width:145px; }
  .link,.value { border:0; padding:4px; color:var(--accent-hover); background:transparent; }
  .value { display:flex; gap:6px; width:100%; align-items:center; color:var(--text-primary); padding:0; }
  .value code { white-space:pre; overflow:hidden; text-overflow:ellipsis; }
  .value small,.context b { color:var(--accent-hover); background:var(--accent-subtle); padding:2px 5px; border-radius:4px; }
  .empty { text-align:center; margin:32px 0; color:var(--text-secondary); }
  .pager span:first-of-type { margin-right:auto; }
  .pager { font-variant-numeric:tabular-nums; }
  .key-actions { justify-content:space-between; border-top:1px solid var(--border-primary); padding-top:12px; }
  .danger,[role=alert] { color:var(--ops-alert); overflow-wrap:anywhere; }
  .delete,.delete:enabled:hover { background:var(--ops-alert); color:white; }
  .context,pre { overflow-wrap:anywhere; white-space:pre-wrap; }
  pre { max-height:160px; overflow:auto; background:var(--bg-tertiary); padding:10px; }
  .footer { justify-content:flex-end; padding:10px 0; border-top:1px solid var(--border-primary); position:sticky; bottom:-20px; background:var(--bg-secondary); }
  .footer button { padding-inline:15px; }
  @container items (max-width:420px) {
    .pager span:first-of-type { display:none; }
    th,td { padding-inline:4px; }
    .index { width:40px; }
    .actions { width:80px; }
    .actions.wide { width:114px; }
    .actions .link { padding-inline:2px; }
  }
</style>
