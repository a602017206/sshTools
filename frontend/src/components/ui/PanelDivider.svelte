<script>
  import { resizePane } from '../../lib/paneResize.js';

  export let label;
  export let value;
  export let min;
  export let max;
  export let reset;
  export let set;
  export let reverse = false;
  export let disabled = false;
  export let collapse = null;
</script>

<div class="divider" class:disabled>
  <div class="ops-split-handle ops-split-handle-col" role="separator" aria-orientation="vertical"
    aria-label={'调整' + label + '宽度'} aria-valuenow={value} aria-valuemin={min} aria-valuemax={max}
    aria-disabled={disabled} tabindex={disabled ? -1 : 0}
    title={'拖拽调整宽度，双击复位 ' + reset + 'px'}
    use:resizePane={{value,min,max,reset,set,reverse,disabled}}>
  </div>
  {#if collapse}
    <button type="button" {disabled} title={'折叠' + label} aria-label={'折叠' + label} on:click={collapse}>
      <svg width="14" height="14" fill="none" stroke="currentColor" viewBox="0 0 24 24" aria-hidden="true">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d={reverse ? 'M9 5l7 7-7 7' : 'M15 19l-7-7 7-7'} />
      </svg>
    </button>
  {/if}
</div>

<style>
  .divider { position:relative; flex:0 0 10px; margin-block:10px; z-index:5; }
  .divider.disabled { pointer-events:none; }
  .divider .ops-split-handle { position:absolute; inset:0; }
  button {
    position:absolute; z-index:6; top:calc(50% - 54px); left:calc(50% - 9px);
    width:18px; height:30px; display:grid; place-items:center; padding:0; cursor:pointer;
    border:1px solid var(--border-primary); border-radius:6px;
    color:var(--text-secondary); background:var(--bg-elevated); box-shadow:0 1px 4px #0001;
    opacity:.75; transition:opacity .12s, color .12s, border-color .12s;
  }
  .divider:hover button,button:focus-visible { opacity:1; }
  button:hover,button:focus-visible { color:var(--accent-hover); border-color:currentColor; }
  .ops-split-handle:global([data-dragging]) + button { opacity:0; pointer-events:none; }
</style>
