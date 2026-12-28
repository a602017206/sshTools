<script>
  export let label;
  export let items;
  export let value = '';
</script>

<div class="status-filters" role="group" aria-label={label}>
  {#each items as item}
    <button type="button" aria-pressed={value === item.id} on:click={() => value = item.id}>
      {#if item.tone}<i style:background={'var(--ops-' + item.tone + ')'}></i>{/if}
      {item.label} <b>{item.count}</b>
    </button>
  {/each}
</div>

<style>
  .status-filters { display: flex; align-items: center; flex-wrap: wrap; gap: 3px; }
  .status-filters button[type=button] {
    display: inline-flex; align-items: center; gap: 6px; min-height: 29px; border: 1px solid transparent;
    border-radius: 5px; background: transparent; color: var(--text-secondary); font: 12px var(--app-font-family);
    cursor: pointer; padding: 4px 8px; white-space: nowrap;
  }
  .status-filters button[type=button]:hover { background: var(--bg-hover); }
  .status-filters button[aria-pressed=true] { background: var(--accent-subtle); color: var(--accent-hover); border-color: color-mix(in srgb, currentColor 23%, transparent); }
  i { width: 7px; height: 7px; border-radius: 50%; }
  b { font-variant-numeric: tabular-nums; font-weight: 650; }
</style>
