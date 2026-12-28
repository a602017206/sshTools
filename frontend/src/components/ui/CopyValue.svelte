<script>
  import { onDestroy } from 'svelte';
  export let label = '复制';
  export let text;
  export let disabled = false;
  let feedback = '';
  let timer;

  async function copy() {
    try {
      const value = typeof text === 'function' ? text() : text;
      const bridge = window.wailsBindings?.ClipboardSetText || window.runtime?.ClipboardSetText;
      if (bridge) {
        if (await bridge(String(value)) === false) throw new Error();
      } else await navigator.clipboard.writeText(String(value));
      feedback = '已复制';
    } catch {
      feedback = '复制失败';
    }
    clearTimeout(timer);
    timer = setTimeout(() => feedback = '', 1700);
  }

  onDestroy(() => clearTimeout(timer));
</script>

<button type="button" class="copy-value" {disabled} title={label} on:click={copy}>
  <svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" aria-hidden="true">
    <rect x="5.5" y="5.5" width="9" height="9" rx="1.6"/><path d="M10.5 4V3A1.5 1.5 0 0 0 9 1.5H3A1.5 1.5 0 0 0 1.5 3v6A1.5 1.5 0 0 0 3 10.5h1"/>
  </svg>
  <span aria-live="polite">{feedback || label}</span>
</button>

<style>
  button.copy-value[type=button] { display:inline-flex; align-items:center; justify-content:center; gap:5px; min-height:26px;
    background:transparent; color:var(--accent-hover); border:1px solid transparent; padding:3px 6px; border-radius:5px;
    white-space:nowrap; font:12px var(--app-font-family); cursor:pointer; }
  button.copy-value[type=button]:hover:enabled { background:var(--accent-subtle); }
  button.copy-value:disabled { opacity:.5; cursor:default; }
</style>
