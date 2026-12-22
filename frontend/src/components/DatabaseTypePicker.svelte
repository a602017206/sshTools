<script>
  import { onMount } from 'svelte';
  import DatabaseTypeIcon from './icons/DatabaseTypeIcon.svelte';
  import { jdbcDriverId, isFileDatabase } from '../lib/jdbcProducts.js';
  import { isNativeDatabaseType } from '../lib/nativeDatabaseTypes.js';

  export let groups;
  export let selected;
  export let drivers;
  export let onSelect;
  export let onCancel;

  let filter = '';
  let category = '';
  let search;
  onMount(() => search?.focus());
  $: query = filter.trim().toLowerCase();
  $: visible = groups.filter(group => !category || category === group.id).map(group => ({
    ...group,
    types: group.types.filter(item => [item.label, item.value, group.label, item.port, jdbcDriverId(item.value)]
      .some(value => value.toLowerCase().includes(query)))
  })).filter(group => group.types.length);

  function status(type, available) {
    if (isNativeDatabaseType(type)) return '内置';
    const driver = available.find(item => item.id === jdbcDriverId(type));
    if (!driver) return 'JDBC';
    return driver.name + (driver.installed || driver.profiles?.some(p => p.installed) ? ' 已安装' : ' 待安装');
  }
</script>

<div class="picker">
  <div class="search">
    <button type="button" on:click={onCancel}>返回</button>
    <input type="search" bind:this={search} bind:value={filter} placeholder="搜索数据库、驱动或端口" aria-label="搜索数据库类型"
      on:keydown={event => { if (event.key === 'Enter' && visible.length) onSelect(visible[0].types[0].value); }} />
  </div>
  <nav aria-label="数据库分类">
    <button type="button" class:active={!category} on:click={() => category = ''}>全部</button>
    {#each groups as group}
      <button type="button" class:active={group.id === category} on:click={() => category = group.id}>{group.label}</button>
    {/each}
  </nav>
  <div class="options">
    {#each visible as group}
      <h3>{group.label} · {group.types.length}</h3>
      <div class="products">
        {#each group.types as item}
          <button type="button" class:active={selected === item.value} aria-pressed={selected === item.value} on:click={() => onSelect(item.value)}>
            <DatabaseTypeIcon databaseType={item.value} size={26} />
            <span>{item.label}<small>{isFileDatabase(item.value) ? '本地文件' : item.port} · {status(item.value, drivers)}</small></span>
          </button>
        {/each}
      </div>
    {:else}
      <p>没有匹配的数据库，请尝试产品名或端口。</p>
    {/each}
  </div>
</div>

<style>
  .picker { color: var(--text-primary); font-size: 12px; }
  .search, nav, button { display: flex; align-items: center; gap: 8px; }
  input, button { padding: 7px 10px; color: inherit; background: var(--bg-primary); border: 1px solid var(--border-primary); border-radius: 6px; }
  button { text-align: left; cursor: pointer; }
  input { flex: 1; min-width: 0; }
  nav { margin: 12px 0; gap: 4px; flex-wrap: wrap; }
  nav button { border-color: transparent; padding: 4px 6px; color: var(--text-secondary); }
  .options { height: min(48vh, 420px); overflow: auto; padding-right: 4px; }
  .products { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(180px,100%),1fr)); gap: 6px; }
  h3, small, p { color: var(--text-secondary); }
  h3 { font-weight: 600; margin: 12px 0 6px; }
  small { display: block; font-size: 11px; }
  button:hover { border-color: var(--accent-hover); }
  button.active { background: var(--accent-subtle); color: var(--accent-hover); border-color: var(--accent-hover); }
  input:focus { outline: 2px solid var(--accent-hover); outline-offset: -1px; }
</style>
