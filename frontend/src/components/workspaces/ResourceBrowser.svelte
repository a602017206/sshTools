<script>
  export let items = [];
  export let selected = '';
  export let label;
  export let loading = false;
  export let disabled = false;
  export let onSelect;
  let search = '';
  let width = 224;
  let sidebar;
  $: keyword = search.trim().toLowerCase();
  $: visible = items.filter(item => !keyword || [item.name, item.hint].some(value => value?.toLowerCase().includes(keyword)));

  function resize(event) {
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    width = Math.max(172, Math.min(420, event.clientX - sidebar.getBoundingClientRect().left));
  }
</script>

<aside bind:this={sidebar} style:width={width+'px'} aria-label={label}>
  <div class="filters">
    <div class="db-row">
      <strong>{label}</strong><span class="db-muted">{visible.length}{keyword ? ' / ' + items.length : ''}</span>
      <div class="db-end"><slot /></div>
    </div>
    <input type="search" placeholder={'搜索' + label} aria-label={'搜索' + label} bind:value={search} />
    <select aria-label={'选择' + label} {disabled} value={selected} on:change={e => onSelect(e.currentTarget.value)}>
      <option value="" disabled>{loading ? '加载中…' : '选择' + label}</option>
      {#each visible as item}<option value={item.name}>{item.name}</option>{/each}
    </select>
  </div>
  <div class="list">
    {#each visible as item}
      <button type="button" title={item.name} class:current={selected === item.name} aria-pressed={selected === item.name} {disabled} on:click={() => onSelect(item.name)}>
        <span class="db-truncate">{item.name}</span>
        {#if item.hint}<small class="db-truncate">{item.hint}</small>{/if}
      </button>
    {:else}
      <div class="db-empty">{loading ? '加载中…' : keyword ? '没有匹配项' : '暂无' + label}</div>
    {/each}
  </div>
  <button class="resize" type="button" aria-label="调整资源栏宽度" title="拖动调整宽度，双击还原"
    on:pointerdown={e => e.currentTarget.setPointerCapture(e.pointerId)} on:pointermove={resize} on:dblclick={() => width = 224}
    on:keydown={e => {
      if (e.key === 'ArrowLeft') width = Math.max(172, width - 12);
      if (e.key === 'ArrowRight') width = Math.min(420, width + 12);
    }}></button>
</aside>

<style>
  aside { display: flex; flex-direction: column; position: relative; max-width: 39%; background: var(--bg-tertiary); border-right: 1px solid var(--line); flex: none; }
  .filters { display: grid; gap: 10px; padding: 14px 12px 10px; align-items: center; }
  .filters .db-row { min-height: 24px; }
  .filters select { display: none; }
  .list { padding: 0 7px 8px; overflow: auto; }
  .list button[type=button] { display: grid; width: 100%; padding: 8px 10px; text-align: left; border: 0; background: transparent; gap: 2px; }
  .list button.current[type=button] { background: var(--accent-subtle); color: var(--teal); font-weight: 600; box-shadow: inset 3px 0 var(--accent-primary); }
  small { font-size: 11px; color: var(--muted); }
  aside button.resize[type=button] { position: absolute; top: 0; bottom: 0; right: -3px; border: 0; padding: 0; width: 6px; cursor: col-resize; background: transparent; z-index: 2; touch-action: none; }
  aside button.resize[type=button]:hover { background: var(--accent-subtle); }
  @container db (max-width: 660px) {
    aside { width: 100% !important; max-width: none; border-right: 0; border-bottom: 1px solid var(--line); }
    .list, .resize { display: none; }
    .filters { grid-template-columns: minmax(0, 1fr) minmax(0, 2fr); padding: 8px 10px; gap: 6px; }
    .filters .db-row { grid-column: 1 / -1; }
    .filters select { display: block; width: 100%; }
  }
</style>
