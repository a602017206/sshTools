<script>
  import Dialog from '../ui/Dialog.svelte';
  import { filterClause, operators, savedSearch } from '../../lib/elasticsearchDiscover.js';

  export let fields;
  export let draft;
  export let storageKey;
  export let disabled;
  export let onChange;
  export let onRestore;
  let dialog = '';
  let error = '';
  let keyword = '';
  let field = '';
  let op = '';
  let value = '';
  let timeline = '';
  let terms = '';
  let columns = [];
  let entries = [];
  let title = '';
  let pending = '';
  const titles = { filter: '添加筛选', charts: '图表设置', columns: '显示列', save: '保存查询', library: '已保存查询' };

  $: view = draft.view;
  $: available = fields.filter(f => f.name.toLowerCase().includes(keyword.trim().toLowerCase()));
  $: filterable = available.filter(f => f.filterable);
  $: selected = filterable.find(f => f.name === field);
  $: if (dialog === 'filter' && !selected && filterable.length) selectField(filterable[0]);

  function describe(item) {
    if (item.op === 'period') return item.field + ' · ' + new Date(item.value).toLocaleString() + ' – ' + new Date(item.end).toLocaleString();
    return [item.field, operators[item.op], item.value].join(' ').trim();
  }

  function selectField(item) {
    field = item.name;
    op = item.ops[0];
    value = item.type === 'boolean' ? 'true' : '';
  }

  function open(key) {
    error = pending = keyword = title = '';
    timeline = view.timeline;
    terms = view.terms;
    columns = [...view.columns];
    if (key === 'filter') {
      const first = fields.find(f => f.filterable);
      if (first) selectField(first);
    }
    dialog = key;
    if (key === 'save' || key === 'library') {
      entries = [];
      try { entries = read(); }
      catch (e) { error = '无法读取本地查询 · ' + e.message; }
    }
  }

  function read() {
    const data = JSON.parse(localStorage.getItem(storageKey) || '[]');
    if (!Array.isArray(data) || data.some(e => typeof e?.name !== 'string')) throw new Error('存储格式无效');
    return data;
  }

  function save() {
    try {
      const next = savedSearch(title, draft);
      const list = read();
      if (list.some(item => item.name === next.name)) throw new Error('同名查询已存在，请使用其他名称');
      if (list.length >= 30) throw new Error('当前索引最多保存 30 条查询，请先删除旧查询');
      localStorage.setItem(storageKey, JSON.stringify([next, ...list]));
      open('library');
    } catch (e) { error = '保存失败 · ' + e.message; }
  }

  function remove(name) {
    if (pending !== name) { pending = name; return; }
    try {
      const next = read().filter(entry => entry.name !== name);
      localStorage.setItem(storageKey, JSON.stringify(next));
      entries = next;
      pending = error = '';
    } catch (e) { error = '删除失败 · ' + e.message; }
  }

  function restore(item) {
    try {
      onRestore(savedSearch(item.name, item));
      dialog = '';
    } catch (e) { error = e.message; }
  }

  function apply() {
    const next = { ...view };
    try {
      if (dialog === 'filter') {
        const item = { field, type: selected.type, op, value: ['exists', 'missing'].includes(op) ? '' : value };
        filterClause(item);
        next.filters = [...view.filters, item];
      } else if (dialog === 'charts') {
        next.timeline = timeline;
        next.terms = terms;
        next.termsType = fields.find(f => f.name === terms)?.type || '';
      } else next.columns = columns;
      onChange(next, dialog !== 'columns');
      dialog = '';
    } catch (e) { error = e.message; }
  }
</script>

<div class="db-row controls">
  <button disabled={disabled || !fields.some(f => f.filterable)} on:click={() => open('filter')}>添加筛选</button>
  <button class:chosen={view.timeline || view.terms} {disabled} on:click={() => open('charts')}>图表设置</button>
  <button class:chosen={view.columns.length} {disabled} on:click={() => open('columns')}>显示列{view.columns.length ? ' · ' + view.columns.length : ''}</button>
  <button class="db-end db-link" {disabled} on:click={() => open('library')}>已保存查询</button>
  <button class="db-link" {disabled} on:click={() => open('save')}>保存查询</button>
</div>
{#if view.filters.length}
  <div class="db-row">
    {#each view.filters as item, i}
      <button class="chip db-truncate" title={'移除筛选 · ' + describe(item)} {disabled}
        on:click={() => onChange({ ...view, filters: view.filters.filter((_, j) => j !== i) }, true)}>{describe(item)} ×</button>
    {/each}
    {#if view.filters.length > 1}
      <button class="db-link" {disabled} on:click={() => onChange({ ...view, filters: [] }, true)}>清除筛选</button>
    {/if}
  </div>
{/if}

{#if dialog}
  <Dialog isOpen title={titles[dialog]} onClose={() => dialog = ''}>
    <div class="db-form">
      {#if error}<div class="db-note" role="alert">{error}</div>{/if}
      {#if dialog === 'save'}
        <label>查询名称<input maxlength="64" bind:value={title} placeholder="例如，最近一小时的超时记录" on:keydown={e => e.key === 'Enter' && save()} /></label>
        <span class="db-muted">将 DSL、筛选、时间范围、图表和列配置明文保存在本机，仅当前连接的此索引可见。请勿保存敏感内容。</span>
        <button class="db-primary db-end" disabled={!title.trim()} on:click={save}>保存到本机</button>
      {:else if dialog === 'library'}
        <span class="db-muted">载入会替换当前查询草稿。核对后点击「执行查询」。</span>
        {#each entries as entry}
          <div class="db-row">
            <strong class="db-grow">{entry.name}</strong>
            <button on:click={() => restore(entry)}>载入</button>
            <button class="db-danger" on:click={() => remove(entry.name)}>{pending === entry.name ? '确认删除' : '删除'}</button>
          </div>
        {:else}
          <div class="db-empty">当前索引还没有保存的查询</div>
        {/each}
      {:else}
        {#if dialog === 'charts'}
          <label>时间分布<select bind:value={timeline}>
            <option value="">不显示</option>
            {#each fields.filter(f => f.date) as f}<option value={f.name}>{f.name}</option>{/each}
          </select></label>
          <label>高频值<select bind:value={terms}>
            <option value="">不显示</option>
            {#each fields.filter(f => f.terms) as f}<option value={f.name}>{f.name} · {f.type}</option>{/each}
          </select></label>
          <span class="db-muted">基于全部匹配文档聚合。时间分布使用日期字段，高频值可选关键字、数值等支持聚合的字段。</span>
          {#if !fields.some(f => f.date || f.terms)}<span class="db-muted">当前映射没有可用的聚合字段。</span>{/if}
        {:else}
          <input type="search" aria-label="查找映射字段" placeholder="查找映射字段" bind:value={keyword} />
          {#if dialog === 'filter'}
            <label>字段<select value={field} on:change={e => selectField(filterable.find(f => f.name === e.currentTarget.value))}>
              {#each filterable as f}<option value={f.name}>{f.name} · {f.type}</option>{/each}
            </select></label>
            {#if selected}
              <label>条件<select bind:value={op}>
                {#each selected.ops as id}<option value={id}>{operators[id]}</option>{/each}
              </select></label>
              {#if !['exists', 'missing'].includes(op)}
                {#if selected.type === 'boolean'}
                  <label>筛选值<select bind:value={value}><option>true</option><option>false</option></select></label>
                {:else}
                  <label>筛选值<input bind:value={value} placeholder={selected.date ? '例如 now-1h 或 ISO 时间' : '输入字段值'} /></label>
                {/if}
              {/if}
            {:else}<div class="db-muted">没有匹配的可筛选字段</div>{/if}
          {:else}
            <div class="db-row"><span class="db-muted">已选 {columns.length} / 8 · 留空显示文档原文</span>
              <button class="db-end db-link" on:click={() => columns = []}>全部清除</button></div>
            <div class="column-list">
              {#each available.filter(f => f.source) as f}
                <label><input type="checkbox" checked={columns.includes(f.name)} disabled={columns.length >= 8 && !columns.includes(f.name)}
                  on:change={e => columns = e.currentTarget.checked ? [...columns, f.name] : columns.filter(name => name !== f.name)} />
                  <code>{f.name}</code><span class="db-muted db-end">{f.type}</span></label>
              {:else}<div class="db-muted">没有匹配的源字段</div>{/each}
            </div>
          {/if}
        {/if}
        <button class="db-primary db-end" disabled={disabled || (dialog === 'filter' && !selected)} on:click={apply}>{dialog === 'columns' ? '应用列设置' : '应用并查询'}</button>
      {/if}
    </div>
  </Dialog>
{/if}

<style>
  .controls { gap: 6px; }
  .db-row button.chip, .db-row button.chosen { background: var(--accent-subtle); color: var(--teal); border-color: transparent; }
  .db-row button.chip { max-width: min(100%, 370px); }
  .column-list { overflow: auto; max-height: 340px; }
  .column-list label { display: flex; align-items: center; padding: 2px 6px; gap: 10px; cursor: pointer; color: var(--ink); }
  .column-list label:hover { background: var(--bg-hover); }
  .column-list code { overflow-wrap: anywhere; }
  .column-list input[type=checkbox] { accent-color: var(--teal); }
</style>
