<script>
  import { onMount } from 'svelte';
  import { EventsOn } from '../../wailsjs/runtime/runtime.js';
  import Dialog from './ui/Dialog.svelte';

  let queue = [];
  let typed = '';
  $: question = queue[0];
  $: changed = !!question?.previous;
  onMount(() => {
    if (!window.runtime?.EventsOnMultiple) return;
    const added = EventsOn('ssh:host-question', (id, details) => {
      queue = [...queue, { ...details, id }];
    });
    const removed = EventsOn('ssh:host-question-closed', id => {
      if (id === queue[0]?.id) typed = '';
      queue = queue.filter(q => q.id !== id);
    });
    return () => { added(); removed(); };
  });

  function resolve(accept) {
    if (!question || (accept && changed && typed.trim() !== question.fingerprint)) return;
    window.wailsBindings.ResolveSSHHostKey(question.id, accept, typed);
  }
</script>

{#if question}
  {#key question.id}
    <Dialog isOpen={true} title={changed ? '主机指纹已变化，连接已阻止' : '确认 SSH 主机指纹'} onClose={() => resolve(false)}>
      <div class="trust">
        <strong>{question.route.join(' → ')}</strong>
        <p>{changed ? '主机身份与上次不同。请联系管理员核对，未确认前不要替换。' : '首次连接这台主机。请通过可信渠道核对指纹后再保存。'}</p>
        {#if changed}
          <span>原指纹</span>
          <code>{question.previous}</code>
        {/if}
        <span>当前指纹 · {question.algorithm}</span>
        <code class="ssh-fingerprint">{question.fingerprint}</code>
        {#if changed}
          <label for="ssh-confirm-pin">若已确认主机换钥，请输入完整的新指纹，下次连接生效</label>
          <input id="ssh-confirm-pin" class="ops-input rounded-md px-2 py-2" autocomplete="off" bind:value={typed} />
        {/if}
        <div class="actions">
          <button class="ops-btn-glass" on:click={() => resolve(false)}>拒绝连接</button>
          <button class="accent-bg text-white" disabled={changed && typed.trim() !== question.fingerprint} on:click={() => resolve(true)}>
            {changed ? '更新指纹并断开' : '信任并保存'}
          </button>
        </div>
      </div>
    </Dialog>
  {/key}
{/if}

<style>
  .trust { display: grid; gap: 10px; font-size: 13px; overflow-wrap: anywhere; }
  span, p { color: var(--text-secondary); }
  code { font-size: 12px; padding: 10px; background: var(--glass-bg); border: 1px solid var(--glass-border); border-radius: 8px; user-select: text; }
  .actions { display: flex; justify-content: flex-end; gap: 10px; margin-top: 6px; }
  button { border-radius: 8px; padding: 8px 14px; }
  button:disabled { opacity: 0.45; }
</style>
