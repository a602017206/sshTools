<script>
  import { stringify } from 'lossless-json';
  import { documentRows } from '../../lib/elasticsearchDiscover.js';
  import CopyValue from '../ui/CopyValue.svelte';
  export let hit;
  export let fields;
  export let disabled;
  export let onFilter;
  let keyword = '';
  let json = false;
  $: rows = json ? [] : documentRows(hit.document, fields);
  $: needle = keyword.trim().toLowerCase();
</script>

<div class="db-row actions">
  <div class="db-segments">
    <button class:active={!json} on:click={() => json = false}>字段</button>
    <button class:active={json} on:click={() => json = true}>JSON</button>
  </div>
  {#if !json}<input class="db-grow" type="search" bind:value={keyword} placeholder="查找字段或值" aria-label="查找字段或值" />{/if}
  <CopyValue label="复制 ID" text={hit.id} disabled={!hit.id} />
  <CopyValue label="复制文档" text={() => stringify(hit.document, null, 2)} />
</div>
{#if json}
  <pre>{stringify(hit.document, null, 2)}</pre>
{:else}
  <div class="fields">
    <table class="db-table">
      <thead><tr><th>字段</th><th>当前值</th><th>添加筛选并查询</th></tr></thead>
      <tbody>
        {#each rows.filter(row => !needle || row.name.toLowerCase().includes(needle) || row.text.toLowerCase().includes(needle)) as row}
          <tr>
            <td><code>{row.name}</code><small>{row.type}</small></td>
            <td><code class="value">{row.text || '""'}</code></td>
            <td>
              {#each row.ops as op}
                <button {disabled} class="db-link" on:click={() => onFilter({ field: row.name, type: row.type, op, value: row.text })}>
                  {op === 'eq' ? '保留' : op === 'not' ? '排除' : '匹配'}
                </button>
              {/each}
            </td>
          </tr>
        {:else}<tr><td colspan="3">没有匹配字段</td></tr>{/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .actions { padding:8px 4px; }
  .fields { overflow:auto; max-height:360px; }
  .fields th { position:sticky; top:0; }
  .fields table { min-width:390px; table-layout:fixed; border-collapse:collapse; }
  .fields th:first-child { width:31%; }
  .fields th:last-child { width:132px; }
  small { display:block; color:var(--text-secondary); }
  code { user-select:text; }
  .value { white-space:pre-wrap; }
</style>
