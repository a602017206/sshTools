<script>
  import Dialog from './ui/Dialog.svelte';
  import { formatRecordJSON } from '../lib/databaseRecord.js';

  export let cell;
  export let readOnly;
  export let onApply;
  export let onClose;

  let text = String(cell.value ?? '');
  let isNull = cell.value == null;
  let error = '';
  let copied = false;

  function formatJSON() {
    try {
      text = formatRecordJSON(text);
      copied = false;
      error = '';
    } catch (cause) {
      error = 'JSON 格式有误，已保留原文。' + cause.message;
    }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      copied = true;
    } catch {
      error = '复制失败，请选中文本后复制。';
    }
  }
</script>

<Dialog isOpen={true} {onClose} title={cell.name + ' · 第 ' + (cell.row + 1) + ' 条'} size="lg">
  <div class="cell-editor">
    <div class="actions">
      <button type="button" on:click={formatJSON} disabled={isNull}>格式化 JSON</button>
      <button type="button" on:click={copy} disabled={isNull}>{copied ? '已复制' : '复制'}</button>
      {#if !readOnly}<label><input type="checkbox" bind:checked={isNull} /> 设为 NULL</label>{/if}
      <span>{isNull ? 'NULL' : text.length + ' 字符'}</span>
    </div>
    <textarea aria-label="字段内容" spellcheck="false" readonly={readOnly || isNull} value={isNull ? '' : text}
      placeholder={isNull ? 'NULL' : '空字符串'}
      on:input={event => { text = event.currentTarget.value; copied = false; error = ''; }}></textarea>
    {#if error}<p role="alert">{error}</p>{/if}
    <div class="actions">
      <span>{readOnly ? '只读' : '应用后，点击工具栏的保存才会写入数据库。'}</span>
      <button type="button" on:click={onClose}>{readOnly ? '完成' : '取消'}</button>
      {#if !readOnly}
        <button type="button" class="primary" on:click={() => onApply(isNull ? null : text)}>应用到草稿</button>
      {/if}
    </div>
  </div>
</Dialog>

<style>
  .cell-editor { display: grid; gap: 12px; color: var(--text-primary); font-size: 12px; }
  .actions, label { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
  span { flex: 1; color: var(--text-secondary); }
  .actions:first-child span { text-align: right; }
  textarea, button { background: var(--bg-primary); color: inherit; border: 1px solid var(--border-primary); border-radius: 5px; padding: 6px 10px; }
  button { cursor: pointer; }
  button:disabled { opacity: .5; }
  .primary { color: var(--bg-primary); background: var(--accent-hover); border-color: var(--accent-hover); }
  textarea { width: 100%; height: min(45vh, 420px); resize: vertical; font: 13px/1.6 Menlo, Consolas, monospace; }
  p { color: #d14b3e; overflow-wrap: anywhere; }
</style>
