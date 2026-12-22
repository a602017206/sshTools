<script>
  import TableTransferDialog from './TableTransferDialog.svelte';
  import { canTransferTo, productOf } from '../lib/tableTransfer.js';

  export let dbConfig;
  export let sessionId;
  export let databaseName;
  export let schemaName;
  export let tableName;
  export let current = null;
  export let disabled = false;
  export let onWritten = () => {};
  export let queryOnly = false;
  let task;

  function start(mode) {
    task = { mode, dbConfig, sessionId, databaseName, schemaName, tableName: queryOnly ? '' : tableName, current };
  }
</script>

<div class="transfer-actions" role="group" aria-label="数据传输">
  {#if !queryOnly}
    <button type="button" disabled={disabled || !tableName || !canTransferTo(productOf(dbConfig))} on:click={() => start('import')}>导入</button>
  {/if}
  <button type="button" disabled={disabled || ((queryOnly || !tableName) && !current?.columns?.length)} on:click={() => start('export')}>导出</button>
  {#if !queryOnly}
    <button type="button" disabled={disabled || !tableName} on:click={() => start('sync')}>数据同步</button>
  {/if}
</div>

{#if task}
  <TableTransferDialog {task} onClose={() => task = null} {onWritten} />
{/if}

<style>
  .transfer-actions { display: inline-flex; flex: none; border: 1px solid var(--border-primary); border-radius: 5px; overflow: hidden; align-self: center; }
  button { font-size: 12px; line-height: 26px; padding: 0 9px; color: var(--text-primary); background: var(--bg-primary); border: 0; cursor: pointer; white-space: nowrap; }
  button + button { border-left: 1px solid var(--border-primary); }
  button:hover:not(:disabled) { color: var(--accent-hover); background: var(--accent-subtle); }
  button:disabled { opacity: .45; cursor: not-allowed; }
  button:focus-visible { outline: 2px solid var(--accent-hover); outline-offset: -2px; }
</style>
