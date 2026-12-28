<script>
  import RedisJsonEditor from './workspaces/RedisJsonEditor.svelte';

  export let state = null;
  export let ttlInput = '';
  export let saving = false;
  export let saveDisabled = false;
  export let onSave = () => {};
  export let onDelete = () => {};

  $: validTTL = state?.type === 'json' || ttlInput === '' ||
    (/^[1-9]\d*$/.test(ttlInput) && Number(ttlInput) <= 9223372036) ||
    (state?.type === 'string' && state.ttlSeconds === 0 && ttlInput === '0');

</script>

{#if state}
  <div class="redis-key-editor">
    {#if state.truncated}
      <p class="redis-key-editor__hint">预览已截断，已禁用保存，避免用预览覆盖完整值。</p>
    {/if}

    {#if state.type === 'string' || state.type === 'json'}
      <RedisJsonEditor bind:value={state.value} nativeJson={state.type === 'json'} disabled={saving} truncated={state.truncated} />
      {#if state.type === 'json' && !state.truncated && saveDisabled}
        <span role="alert">原文不是有效的 JSON，请修正后保存。</span>
      {/if}
    {:else}
      <p class="redis-key-editor__hint">暂不支持编辑 {state.type} 类型。</p>
    {/if}

    {#if state.type === 'json'}
      <p class="redis-key-editor__hint">更新 JSON 时保留现有过期时间。</p>
    {:else}
      <label>
        <span>TTL（秒，可选）</span>
        <input disabled={saving || state.truncated} bind:value={ttlInput} placeholder="留空表示永不过期" />
      </label>

      <div class="redis-key-editor__actions">
        {#each [['5 分钟', '300'],['1 小时','3600'],['1 天','86400'],['7 天','604800'],['永不过期','']] as ttl}
          <button disabled={saving || state.truncated} aria-pressed={ttlInput === ttl[1]} on:click={() => ttlInput = ttl[1]}>{ttl[0]}</button>
        {/each}
        {#if !validTTL}<span role="alert">请输入有效的正整数秒数，或留空。</span>
        {:else if state.type === 'string' && ttlInput === String(state.ttlSeconds)}<span>保留原过期时间</span>
        {:else}<span>保存后生效</span>{/if}
      </div>
    {/if}
    <div class="redis-key-editor__actions footer">
      {#if ['string', 'json'].includes(state.type)}
        <button class="save" type="button" on:click={onSave} disabled={saving || !validTTL || saveDisabled || state.truncated}>保存</button>
      {/if}
      <button type="button" class="danger" on:click={onDelete} disabled={saving}>删除键</button>
    </div>
  </div>
{/if}

<style>
  .redis-key-editor { display: grid; grid-template-columns: minmax(0,1fr); gap: 10px; }
  .footer { position:sticky; bottom:-12px; padding:9px 0; background:var(--bg-secondary); border-top:1px solid var(--border-primary); }
  .footer .save { background:var(--accent-hover); color:var(--bg-input); border-color:transparent; padding-inline:20px; }
  .footer button.danger { margin-left:auto; }
  button:enabled { cursor:pointer; }
  [role=alert] { font-size:12px; color:var(--ops-alert); }
  .redis-key-editor__hint { margin: 0; font-size: 11px; color: var(--text-secondary); }
  .redis-key-editor label { display: grid; gap: 4px; font-size: 11px; color: var(--text-secondary); }
  .redis-key-editor input {
    background: var(--bg-input); color: var(--text-primary); width: 100%; border: 1px solid var(--border-primary); border-radius: 4px; padding: 8px;
    font: 12px/1.5 ui-monospace, SFMono-Regular, Menlo, monospace; box-sizing: border-box;
  }
  .redis-key-editor__actions span { color:var(--text-secondary); font-size:12px; }
  .redis-key-editor__actions span[role=alert] { color:var(--ops-alert); }
  .redis-key-editor__actions button[aria-pressed=true] { background:var(--accent-subtle); color:var(--accent-hover); border-color:var(--border-active); }
  .redis-key-editor__actions { display: flex; align-items:center; gap: 8px; flex-wrap: wrap; }
  button { color: var(--text-primary); background: var(--bg-secondary); border: 1px solid var(--border-primary); padding: 5px 10px; border-radius: 5px; }
  button:disabled { opacity: .5; }
  button.danger { color: var(--ops-alert); }
</style>
