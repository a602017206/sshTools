<script>
  import { paneSize } from '../../stores.js';
  import { resizePane } from '../../lib/paneResize.js';
  export let layoutKey;
  export let items = [];
  export let selected = '';
  export let label;
  export let loading = false;
  export let disabled = false;
  export let onSelect;
  let search = '';
  $: widthStore = paneSize(layoutKey, 224, 172, 420);
  $: width = $widthStore;
  let sidebar;
  $: keyword = search.trim().toLowerCase();
  $: visible = items.filter(item => !keyword || [item.name, item.hint].some(value => value?.toLowerCase().includes(keyword)));

  const visibleWidth = () => sidebar.getBoundingClientRect().width;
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
  <div class="resize ops-split-handle ops-split-handle-col" role="separator" tabindex="0"
    aria-label="调整资源栏宽度" aria-orientation="vertical" aria-valuenow={width} aria-valuemin="172" aria-valuemax="420"
    title="拖动调整宽度，双击还原"
    use:resizePane={{value:width,measure:visibleWidth,min:172,max:420,reset:224,step:12,set:widthStore.set}}></div>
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
  aside .resize { position:absolute; top:0; bottom:0; right:-4px; width:8px; }
  @container db (max-width: 660px) {
    aside { width: 100% !important; max-width: none; border-right: 0; border-bottom: 1px solid var(--line); }
    .list, .resize { display: none; }
    .filters { grid-template-columns: minmax(0, 1fr) minmax(0, 2fr); padding: 8px 10px; gap: 6px; }
    .filters .db-row { grid-column: 1 / -1; }
    .filters select { display: block; width: 100%; }
  }
</style>
