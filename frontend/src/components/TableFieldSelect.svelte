<script context="module">
  let nextId = 0;
</script>

<script>
  import { tick } from 'svelte';
  import { searchTableFields } from '../lib/tableQueryBuilder.js';

  export let label;
  export let columns;
  export let metadata;
  export let value;
  export let onSelect;
  export let disabled = false;
  export let allowSkip = false;

  const listId = `table-fields-${++nextId}`;
  let input, list;
  let open = false;
  let search = '';
  let active = 0;
  let above = false;
  let maxHeight = 240;

  $: filtered = open ? searchTableFields(columns, search, metadata) : [];
  $: matches = open && allowSkip && !search.trim() ? [null, ...filtered] : filtered;
  $: display = value ?? (allowSkip ? '跳过此列' : '');
  $: if (disabled || !columns.length) open = false;

  // 映射表的单元格和滚动容器都会裁切列表，把候选项放到对话框外层。
  function floatInDialog(node) {
    const dialog = input.closest('.ops-dialog-root');
    if (!dialog) return;
    const rect = input.getBoundingClientRect();
    const width = Math.min(Math.max(rect.width, 280), window.innerWidth - 16);
    dialog.appendChild(node);
    node.style.position = 'fixed';
    node.style.width = width + 'px';
    node.style.left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8)) + 'px';
    if (above) node.style.bottom = window.innerHeight - rect.top + 4 + 'px';
    else node.style.top = rect.bottom + 4 + 'px';
    function dismiss(event) {
      if (event.type === 'resize' || !node.contains(event.target)) input.blur();
    }
    dialog.addEventListener('scroll', dismiss, true);
    window.addEventListener('resize', dismiss);
    return {
      destroy() {
        dialog.removeEventListener('scroll', dismiss, true);
        window.removeEventListener('resize', dismiss);
        node.remove();
      }
    };
  }

  async function revealActive() {
    await tick();
    list?.children[active]?.scrollIntoView({ block: 'nearest' });
  }

  function expand() {
    if (open || disabled || !columns.length) return;
    const rect = input.getBoundingClientRect();
    const below = window.innerHeight - rect.bottom;
    above = below < 240 && rect.top > below;
    maxHeight = Math.min(240, (above ? rect.top : below) - 12);
    search = '';
    active = Math.max(0, columns.indexOf(value) + (allowSkip ? 1 : 0));
    open = true;
    revealActive();
  }

  function filter(event) {
    expand();
    search = event.currentTarget.value;
    active = 0;
    if (list) list.scrollTop = 0;
  }

  async function close() {
    open = false;
    await tick();
    if (document.activeElement === input) input.select();
  }

  function choose(name) {
    if (name === undefined) return;
    onSelect(name);
    close();
  }

  function keydown(event) {
    if (event.isComposing) return;
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      if (!open) return expand();
      if (!matches.length) return;
      active = (active + (event.key === 'ArrowDown' ? 1 : -1) + matches.length) % matches.length;
      revealActive();
    } else if (event.key === 'Enter' || (open && event.key === 'Escape')) {
      // 字段框也用于批量修改表单，回车不能触发写入。
      event.preventDefault();
      event.stopPropagation();
      if (event.key === 'Escape') close();
      else if (!open) expand();
      else choose(matches[active]);
    }
  }
</script>

<div class="field-select">
  <input bind:this={input} role="combobox" aria-label={label} aria-expanded={open}
    aria-autocomplete="list" aria-controls={open ? listId : undefined}
    aria-activedescendant={matches[active] !== undefined ? `${listId}-${active}` : undefined}
    autocomplete="off" spellcheck="false" disabled={disabled || !columns.length}
    value={open ? search : display} placeholder="搜索字段名或说明" title={display}
    on:focus={expand} on:click={expand} on:input={filter} on:keydown={keydown} on:blur={() => open = false} />
  <svg class:open viewBox="0 0 16 16" aria-hidden="true">
    {#if open}
      <circle cx="6.5" cy="6.5" r="4.5"/><path d="m10 10 4 4"/>
    {:else}
      <path d="m4 6 4 4 4-4"/>
    {/if}
  </svg>
  {#if open}
    <div class="options" class:above style:max-height={maxHeight + 'px'} bind:this={list} use:floatInDialog
      id={listId} role="listbox" tabindex="-1" aria-label={label} on:mousedown|preventDefault>
      {#each matches as name, index}
        {@const description = name === null ? '' : metadata[name]?.description}
        {@const text = name ?? '跳过此列'}
        <button type="button" role="option" tabindex="-1" id={`${listId}-${index}`}
          class:active={active === index} aria-selected={name === value}
          title={description ? `${text} · ${description}` : text} on:click={() => choose(name)}>
          <span aria-hidden="true">{name === value ? '✓' : ''}</span>
          <span>{text}</span>
          {#if description}<small>{description}</small>{/if}
        </button>
      {:else}
        <div class="empty" role="status">没有匹配的字段</div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .field-select { position: relative; min-width: 0; font-size: 12px; }
  input { box-sizing: border-box; width: 100%; height: 28px; padding: 4px 26px 4px 7px; border: 1px solid var(--border-primary); border-radius: 3px; outline: none; background: var(--bg-primary); color: var(--text-primary); font: inherit; text-overflow: ellipsis; }
  input:focus { border-color: var(--accent-hover); }
  input:disabled { opacity: .5; }
  svg { position: absolute; width: 14px; height: 14px; right: 7px; top: 7px; fill: none; stroke: var(--text-secondary); stroke-width: 1.5; pointer-events: none; }
  svg.open { stroke: var(--accent-hover); }
  .options { position: absolute; top: calc(100% + 4px); left: 0; z-index: 10; box-sizing: border-box; min-width: min(220px, 42cqw); width: 100%; overflow: auto; overscroll-behavior: contain; padding: 4px; border: 1px solid var(--border-primary); border-radius: 6px; background: var(--bg-elevated, var(--bg-secondary)); box-shadow: 0 6px 18px #0002; font-size: 12px; }
  .options.above { top: auto; bottom: calc(100% + 4px); }
  button { display: flex; align-items: center; gap: 6px; width: 100%; padding: 6px; text-align: left; border: 0; border-radius: 3px; background: transparent; color: var(--text-primary); cursor: pointer; font: inherit; }
  button.active { background: var(--accent-subtle); }
  button:hover { background: var(--bg-hover); }
  button[aria-selected="true"] { color: var(--accent-hover); font-weight: 600; }
  span:first-child { flex: 0 0 12px; }
  span, small { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  small { max-width: 45%; margin-left: auto; color: var(--text-secondary); font-size: 11px; }
  .empty { text-align: center; color: var(--text-secondary); padding: 10px 0; }
</style>
