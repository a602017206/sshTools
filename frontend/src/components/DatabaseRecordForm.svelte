<script>
  import { formatColumnType } from '../lib/tableStructureMetadata.js';

  export let columns;
  export let values;
  export let metadata;
  export let edited;
  export let readOnly;
  export let index;
  export let count;
  export let navigate;
  export let edit;
  export let focusField;
  export let expand;

  let filter = '';
  $: fields = columns.map((name, column) => ({ name, column, info: metadata[name] }))
    .filter(field => field.name.toLowerCase().includes(filter.trim().toLowerCase()));
</script>

<section class="record" aria-label="记录表单">
  <header>
    <button type="button" disabled={index <= 0} on:click={() => navigate(index - 1)}>上一条</button>
    <strong>{count ? index + 1 : 0} / {count}</strong>
    <button type="button" disabled={index + 1 >= count} on:click={() => navigate(index + 1)}>下一条</button>
    <input type="search" placeholder="查找字段" aria-label="查找字段" bind:value={filter} />
  </header>
  {#if !count}
    <p>当前结果没有记录</p>
  {:else}
    {#each fields as {name, column, info} (column)}
      {@const value = values[column]}
      <div class="field" class:changed={edited[column]}>
        <div class="name" title={info?.description || name}>
          <strong>{name}</strong>
          <small>{info?.is_primary_key || info?.primary_key || info?.isPrimaryKey ? '主键 · ' : ''}{formatColumnType(info)}</small>
        </div>
        <textarea rows={String(value ?? '').length > 40 || String(value ?? '').includes('\n') ? 4 : 1}
          on:focus={() => focusField(column)} aria-label={name} spellcheck="false" readonly={readOnly}
          value={value ?? ''} placeholder={value == null ? 'NULL' : '空字符串'}
          on:input={event => edit(column, event.currentTarget.value)}></textarea>
        <button type="button" title={'展开 ' + name} on:click={() => expand(column)}>展开</button>
      </div>
    {:else}
      <p>没有匹配的字段</p>
    {/each}
  {/if}
</section>

<style>
  .record { background: var(--bg-primary); min-height: 100%; color: var(--text-primary); font-size: 12px; }
  header, .field { display: flex; align-items: center; gap: 10px; padding: 10px 16px; border-bottom: 1px solid var(--border-primary); }
  header { position: sticky; top: 0; z-index: 1; background: var(--bg-secondary); flex-wrap: wrap; }
  header strong { font-variant-numeric: tabular-nums; }
  input, button, textarea { min-width: 0; background: var(--bg-primary); color: inherit; border: 1px solid var(--border-primary); border-radius: 5px; padding: 6px 10px; }
  input { margin-left: auto; width: min(165px, 42%); }
  button { flex: none; cursor: pointer; }
  button:disabled { opacity: .45; cursor: default; }
  button:hover:not(:disabled), textarea:focus, input:focus { border-color: var(--accent-hover); outline: none; }
  textarea { flex: 1; resize: vertical; font: 13px/1.6 Menlo, Consolas, monospace; min-height: 35px; }
  textarea:read-only { background: var(--bg-secondary); }
  .field { align-items: start; }
  .name { flex: 0 0 25%; min-width: 0; overflow-wrap: anywhere; }
  small { color: var(--text-secondary); font-size: 11px; display: block; }
  .changed { background: var(--accent-subtle); box-shadow: inset 3px 0 var(--accent-hover); }
  p { padding: 20px; color: var(--text-secondary); }
</style>
