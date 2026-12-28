<script>
  import CopyValue from '../ui/CopyValue.svelte';
  export let rows;
  export let restore;
  export let busy;
  const labels = {waiting:'等待',running:'执行中',success:'成功',error:'失败',skipped:'未执行'};
  $: success = rows.filter(r => r.state === 'success').length;
  $: failed = rows.filter(r => r.state === 'error').length;
</script>

{#if rows.length}
  <div class="series">
    <div class="bar" role="status">
      <b>执行结果 · {rows.length}</b><span>成功 {success}</span><span class:failed>失败 {failed}</span>
      <CopyValue label="复制全部结果" text={() => rows.map(r => r.item.title + ' · ' + labels[r.state] + '\n' + r.text).join('\n\n')} />
    </div>
    {#each rows as row, i (row)}
      <details open={row.state === 'error' || (row.state === 'success' && (i < 3 || rows.length <= 5))}>
        <summary><span>{i+1}</span><code title={row.item.title}>{row.item.title}</code>
          <b class:failed={row.state === 'error'} class:ok={row.state === 'success'}>{labels[row.state]}</b>
          {#if row.ms != null}<span>{row.ms} ms</span>{/if}
        </summary>
        {#if row.ms != null}
          <pre class:failed={row.state === 'error'}>{row.text}</pre>
          <div class="bar bottom">
            {#if row.item.reusable !== false}<button disabled={busy} on:click={() => restore(row.item)}>填入编辑器</button>{/if}
            <CopyValue label="复制结果" text={row.text} />
          </div>
        {/if}
      </details>
    {/each}
  </div>
{/if}

<style>
  .series { display:grid; grid-template-columns:minmax(0,1fr); gap:7px; font-size:12px; min-width:0; }
  summary,.bar { display:flex; gap:10px; align-items:center; color:var(--text-secondary); }
  .bar { flex-wrap:wrap; }
  .bar b { color:var(--text-primary); margin-right:auto; }
  .bottom { justify-content:flex-end; padding:3px 9px; }
  details { border:1px solid var(--border-primary); border-radius:6px; overflow:hidden; }
  summary { background:var(--bg-tertiary); padding:8px; cursor:pointer; }
  summary::before { content:'▸'; }
  details[open] summary::before { content:'▾'; }
  code,pre { font:12px/1.65 var(--terminal-font-family); color:var(--text-primary); user-select:text; }
  code { flex:1; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  pre { padding:10px; margin:0; max-height:300px; overflow:auto; white-space:pre-wrap; overflow-wrap:anywhere; }
  button { border:0; background:transparent; color:var(--accent-hover); font-size:12px; cursor:pointer; }
  .failed { color:var(--ops-alert); }
  .ok { color:var(--ops-success); }
</style>
