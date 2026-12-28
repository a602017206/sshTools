<script>
  import { tick } from 'svelte';
  import { keyType, keyTypeCounts, buildKeyTree, visibleKeyRows } from '../../lib/redisBrowser.js';

  export let keys;
  export let selected;
  export let checked;
  export let loading;
  export let saving;
  export let hasMore;
  export let loadMore;
  export let onSelect;
  let treeMode = true;
  let separator = ':';
  let query = '';
  let type = '';
  let expanded = new Set();
  let collapsedMatches = new Set();
  let list;
  const typeLabel = id => id === 'unknown' ? '未知' : id.toUpperCase();
  $: counts = keyTypeCounts(keys);
  $: types = [...new Set([...counts.keys(), ...(type ? [type] : [])])].sort();
  $: tree = buildKeyTree(keys, query, type, treeMode ? separator : '');
  $: filtering = !!(query || type);
  $: rows = visibleKeyRows(tree, filtering ? collapsedMatches : expanded, filtering);

  $: if (checked.size) {
    const visible = new Set(rows.map(row => row.key?.name));
    const kept = [...checked].filter(name => visible.has(name));
    if (kept.length !== checked.size) checked = new Set(kept);
  }

  function filterChanged() {
    checked = new Set();
    collapsedMatches = new Set();
    if (list) list.scrollTop = 0;
  }

  function toggleGroup(path) {
    const next = new Set(filtering ? collapsedMatches : expanded);
    if (next.has(path)) next.delete(path);
    else next.add(path);
    if (filtering) collapsedMatches = next;
    else expanded = next;
  }

  function toggleAll(open) {
    if (!open) checked = new Set();
    if (filtering) collapsedMatches = new Set(open ? [] : tree.paths);
    else expanded = new Set(open ? tree.paths : []);
  }

  function toggleKey(name) {
    const next = new Set(checked);
    if (next.has(name)) next.delete(name);
    else next.add(name);
    checked = next;
  }

  export async function revealPrefix(path) {
    query = type = '';
    treeMode = true;
    separator = ':';
    filterChanged();
    expanded = new Set([path]);
    await tick();
    const target = Array.from(list?.querySelectorAll('.folder') || []).find(el => el.title === path);
    target?.scrollIntoView({ block: 'nearest' });
  }
</script>

<div class="tools">
  <div class="bar">
    <div class="switch">
      <button aria-pressed={treeMode} on:click={() => { treeMode = true; filterChanged(); }}>树形</button>
      <button aria-pressed={!treeMode} on:click={() => { treeMode = false; filterChanged(); }}>列表</button>
    </div>
    {#if treeMode}
      <label>分隔符
        <select aria-label="键名分隔符" bind:value={separator} on:change={() => { expanded = new Set(); filterChanged(); }}>
          {#each [':','/','.','-','_'] as sep}<option value={sep}>{sep}</option>{/each}
        </select>
      </label>
    {/if}
  </div>
  <div class="bar">
    <input type="search" aria-label="过滤已加载的键" placeholder="搜索键名" bind:value={query} on:input={filterChanged} />
    <select aria-label="按类型筛选" bind:value={type} on:change={filterChanged}>
      <option value="">全部类型</option>
      {#each types as id}<option value={id}>{typeLabel(id)} · {counts.get(id) || 0}</option>{/each}
    </select>
  </div>
  <div class="bar counts">
    <span title="仅统计已加载的键">{filtering ? tree.root.count + ' / ' : '已加载 '}{keys.length}{hasMore ? '+' : ''} 个键</span>
    {#if tree.paths.length}
      <button on:click={() => toggleAll(true)}>全部展开</button>
      <button on:click={() => toggleAll(false)}>收起</button>
    {/if}
  </div>
</div>
<div class="list" bind:this={list}>
  {#each rows as row (row.id)}
    <div class="line" class:current={row.key && selected === row.key.name} style:padding-left={Math.min(row.depth, 8) * 14 + 4 + 'px'}>
      {#if row.path}
        <button class="folder" title={row.path} aria-expanded={row.open} on:click={() => toggleGroup(row.path)}>
          <svg width="12" height="12" viewBox="0 0 12 12" class:open={row.open} aria-hidden="true"><path d="m4 2 4 4-4 4" fill="none" stroke="currentColor" stroke-width="1.6"/></svg>
          <svg width="16" height="16" viewBox="0 0 18 16" fill="none" stroke="currentColor" stroke-width="1.4" aria-hidden="true"><path d="M1.5 3Q1.5 2 3 2H7L9 4H15Q16.5 4 16.5 5V13Q16.5 14 15 14H3Q1.5 14 1.5 13Z"/></svg>
          <span>{row.label}</span><small>{row.count}</small>
        </button>
      {:else}
        {@const kind = keyType(row.key)}
        <input type="checkbox" aria-label={'选择 ' + row.key.name} checked={checked.has(row.key.name)} disabled={saving} on:change={() => toggleKey(row.key.name)} />
        <button class="leaf" aria-label={row.key.name} aria-pressed={selected === row.key.name} title={row.key.name} disabled={saving} on:click={() => onSelect(row.key)}>
          <span>{row.label}</span><b data-kind={kind}>{typeLabel(kind)}</b>
        </button>
      {/if}
    </div>
  {:else}
    <p>{loading ? '正在扫描键…' : hasMore ? '已加载的键中暂无匹配，可继续加载。' : '没有匹配的键。'}</p>
  {/each}
  {#if hasMore}<button class="more" disabled={loading || saving} on:click={loadMore}>{loading ? '加载中…' : '加载更多'}</button>{/if}
</div>

<style>
  .tools { display:grid; gap:8px; padding:10px; border-bottom:1px solid var(--border-primary); }
  .bar,.switch,label,.line,.line button { display:flex; align-items:center; gap:6px; min-width:0; }
  .tools,.list { color:var(--text-secondary); font-size:12px; }
  .bar { flex-wrap:wrap; }
  label,.counts span { margin-right:auto; }
  label { margin:0 0 0 auto; }
  button { color:var(--accent-hover); cursor:pointer; border-radius:5px; padding:4px; border:0; background:transparent; }
  button:focus-visible,select:focus-visible,input:focus-visible { outline:2px solid var(--focus-ring); outline-offset:-2px; }
  .switch { gap:2px; background:var(--bg-hover); border-radius:6px; padding:2px; }
  .switch button { padding:4px 10px; color:var(--text-secondary); }
  .switch button[aria-pressed=true] { background:var(--bg-input); color:var(--accent-hover); box-shadow:var(--shadow-sm); font-weight:600; }
  input[type=search],select { min-width:0; background:var(--bg-input); color:var(--text-primary); border:1px solid var(--border-primary); padding:5px 7px; border-radius:5px; height:30px; }
  input[type=search] { flex:1 1 80px; }
  select { max-width:125px; }
  .list { overflow:auto; flex:1; padding:6px 7px; }
  .line { border-radius:5px; min-height:32px; }
  .line:hover, .tools button:hover { background:var(--bg-hover); }
  .current, .current:hover { background:var(--accent-subtle); box-shadow:inset 3px 0 var(--accent-primary); }
  .line button { flex:1; text-align:left; padding:6px; font:12px/1.5 var(--terminal-font-family); }
  .line span { flex:1; white-space:pre; overflow:hidden; text-overflow:ellipsis; }
  .folder svg { flex:none; }
  .open { transform:rotate(90deg); }
  .leaf { color:var(--text-primary); }
  .line small { color:var(--text-secondary); font-size:11px; }
  b { background:color-mix(in srgb,currentColor 10%, transparent); color:var(--text-secondary); border-radius:4px; padding:2px 5px; font:600 10px var(--app-font-family); max-width:96px; overflow:hidden; text-overflow:ellipsis; }
  [data-kind=string] { color:var(--ops-blue); }
  [data-kind=hash],[data-kind=zset] { color:var(--ops-violet); }
  [data-kind=json],[data-kind=set] { color:var(--accent-hover); }
  [data-kind=list],[data-kind=stream] { color:var(--ops-warn); }
  p { padding:14px 6px; text-align:center; }
  .more { width:100%; padding:7px; background:var(--bg-input); margin-top:8px; border:1px solid var(--border-primary); }
</style>
