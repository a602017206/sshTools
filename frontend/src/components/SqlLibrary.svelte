<script>
  // 两个 SQL 编辑器共用的查询库。选区只用于预览和显式保存，打开收藏另建查询页。
  import Dialog from './ui/Dialog.svelte';
  import CopyValue from './ui/CopyValue.svelte';
  import { libraryKey, readLibrary, saveQuery, updateQuery, removeQuery, sqlTemplates } from '../lib/sqlLibrary.js';
  export let scope;
  export let history;
  export let draft;
  export let onOpen;
  export let onClose;
  const key = libraryKey(scope.asset, scope.type, scope.database, scope.schema);
  const builtins = sqlTemplates(scope.type, scope.table, scope.browse);
  let saved = [];
  let search = '';
  let title = '';
  let category = '模板';
  let chosen;
  let pending;
  let error = '';
  try { saved = readLibrary(key); } catch { error = '无法读取本机收藏，请检查本地存储。'; }

  $: groups = { 模板: builtins, 收藏: saved, 本页历史: history.map((sql, i) => ({ title: sql.slice(0, 60), sql })) };
  $: rows = groups[category].filter(row => (row.title + ' ' + row.sql).toLowerCase().includes(search.trim().toLowerCase()));
  $: selected = rows.find(row => row.sql === chosen?.sql && row.title === chosen?.title) || rows[0];
  $: if (pending && pending.item !== selected) pending = null;

  function save() {
    try {
      saved = saveQuery(key, title, draft);
      title = search = error = '';
      category = '收藏';
      chosen = saved[0];
    } catch (e) { error = e.message; }
  }

  function confirmChange() {
    if (!pending || pending.item !== selected) return;
    try {
      if (pending.action === 'update') {
        saved = updateQuery(key, selected, draft);
        chosen = saved.find(item => item.title === selected.title);
        search = '';
      } else {
        saved = removeQuery(key, selected);
      }
      error = '';
      pending = null;
    } catch (e) { error = e.message; }
  }
</script>

<Dialog isOpen title="查询库" size="xl" {onClose}>
  <div class="library">
    <header>
      <strong>{scope.context}</strong>
      <input type="search" placeholder="搜索名称或 SQL" bind:value={search} aria-label="检索查询库" />
    </header>
    <nav aria-label="查询分类">
      {#each Object.keys(groups) as group}
        <button aria-pressed={group === category} on:click={() => { category = group; search = ''; chosen = null; }}>{group} · {groups[group].length}</button>
      {/each}
    </nav>
    <div class="browse">
      <div class="list">
        {#each rows as row}
          <button aria-pressed={row === selected} on:click={() => chosen = row}>
            <strong>{row.title}</strong><small>{row.sql.trim().split(/\s/)[0]} · {row.sql.length} 字符</small>
          </button>
        {:else}
          <p>暂无匹配的查询</p>
        {/each}
      </div>
      <div class="preview">
        {#if selected}
          {#if pending?.action === 'update'}
            <strong>将用以下 SQL 覆盖「{selected.title}」</strong>
            <pre>{draft}</pre>
          {:else}
            <pre>{selected.sql}</pre>
          {/if}
          <div class="buttons">
            {#if pending}
              <button on:click={() => pending = null}>取消</button>
              <button class:danger={pending.action === 'delete'} class:primary={pending.action === 'update'}
                on:click={confirmChange}>{pending.action === 'update' ? '确认更新' : '确认删除'}</button>
            {:else}
              {#if category === '收藏'}
                <button class="danger" on:click={() => pending = { action:'delete', item:selected }}>删除收藏</button>
                <button disabled={!draft.trim() || draft === selected.sql}
                  on:click={() => pending = { action:'update', item:selected }}>更新收藏</button>
              {/if}
              <CopyValue text={selected.sql}/>
              <button class="primary" on:click={() => onOpen(selected.sql)}>在新查询中打开</button>
            {/if}
          </div>
        {:else}
          <p>切换分类或更换搜索词</p>
        {/if}
      </div>
    </div>
    <form on:submit|preventDefault={save}>
      <input aria-label="收藏名称" placeholder="为编辑器中的 SQL 或选区命名" maxlength="80" bind:value={title}/>
      <button type="submit" disabled={!!pending || !draft.trim() || !title.trim() || !scope.asset}>收藏当前 SQL · {draft.length} 字符</button>
    </form>
    <p>收藏按连接和库保存在本机，内容为明文。请勿保存口令、密钥或敏感数据。</p>
    {#if error}<p role="alert" class="danger">{error}</p>{/if}
  </div>
</Dialog>

<style>
  .library { font-size:13px; color:var(--text-primary); }
  header,nav,.buttons,form { display:flex; flex-wrap:wrap; align-items:center; gap:8px; }
  header { justify-content:space-between; }
  header strong { overflow-wrap:anywhere; }
  button,input { padding:6px 11px; color:inherit; border-radius:7px; font-size:12px; }
  input { border:1px solid var(--border-primary); background:var(--bg-primary); min-width:0; }
  button { background:var(--bg-secondary); cursor:pointer; }
  button:disabled { cursor:default; opacity:.45; }
  button[aria-pressed=true],button:hover:enabled { background:var(--accent-subtle); color:var(--accent-hover); }
  button.primary { background:var(--accent-primary); color:white; }
  nav,form { margin-block:12px; }
  form input { flex:1; }
  .browse { display:grid; grid-template-columns:minmax(175px,30%) minmax(0,1fr); border:1px solid var(--border-primary); border-radius:10px; overflow:hidden; height:clamp(200px,42vh,420px); }
  .list { overflow:auto; padding:7px; }
  .list button { display:block; border-radius:6px; text-align:left; padding:10px; width:100%; background:transparent; }
  .list button[aria-pressed=true] { background:var(--accent-subtle); }
  .list strong { display:block; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
  small,p { color:var(--text-secondary); font-size:12px; }
  .preview { min-height:0; display:flex; flex-direction:column; padding:14px; background:var(--bg-primary); border-left:1px solid var(--border-primary); }
  .preview strong { overflow-wrap:anywhere; max-height:4em; overflow:auto; }
  pre { flex:1; min-height:0; margin:0 0 8px; overflow:auto; white-space:pre-wrap; overflow-wrap:anywhere; font:13px/1.7 var(--terminal-font-family); user-select:text; }
  .buttons { justify-content:flex-end; }
  .danger { margin-right:auto; color:var(--ops-danger,#dc3545); }
  @media (max-width:650px) {
    .browse { grid-template-columns:1fr; grid-template-rows:32% 68%; height:50vh; }
    .preview { padding:8px; }
  }
</style>
