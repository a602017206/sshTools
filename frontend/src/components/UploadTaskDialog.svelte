<script>
  import Dialog from './ui/Dialog.svelte';
  import { uploadStore, activeTransfers, completedTransfers, formatFileSize, formatSpeed, getTransferPercentage } from '../stores/uploadStore.js';
  import { onMount } from 'svelte';
  import { EventsOn } from '../../wailsjs/runtime/runtime.js';
  import { activeSessionIdStore, connectionsStore } from '../stores.js';
  import { CancelTransfer, DiscardPausedTransfer, PauseTransfer, ResumeTransfer } from '../../wailsjs/go/main/App.js';

  onMount(() => {
    if (window.runtime?.EventsOnMultiple) return EventsOn('sftp:all-progress', uploadStore.recordProgress);
  });

  const labels = { completed: '完成', failed: '失败', cancelled: '已取消', paused: '已暂停' };
  let busy = '';
  let error = '';
  $: active = $uploadStore.activeTab === 'active';
  $: transfers = active ? $activeTransfers : $completedTransfers;
  $: online = $connectionsStore.get($activeSessionIdStore)?.connected;
  async function act(transfer, action) {
    error = '';
    busy = transfer.id;
    try {
      if (action === 'resume') {
        await ResumeTransfer(transfer.id, $activeSessionIdStore);
        uploadStore.removeTransfer(transfer.id);
      } else if (action === 'discard') {
        await DiscardPausedTransfer(transfer.id, $activeSessionIdStore);
        uploadStore.cancelTransfer(transfer.id);
      } else if (action === 'pause') {
        await PauseTransfer(transfer.id);
      } else {
        await CancelTransfer(transfer.id);
      }
    } catch (err) {
      error = err.message || String(err);
    } finally {
      busy = '';
    }
  }
</script>

<Dialog
  isOpen={$uploadStore.isPanelOpen}
  onClose={() => { error = ''; uploadStore.setPanelOpen(false); }}
  title="传输任务"
  size="md"
>
  <div class="w-full h-[min(620px,calc(100vh-10rem))] flex flex-col" style="color: var(--text-primary);">
    <div class="p-4 border-b" style="border-color: var(--glass-border);">
      <div class="flex gap-2 p-1 rounded-full" style="border: 1px solid var(--glass-border); background: var(--glass-bg);">
        <button on:click={() => uploadStore.setActiveTab('active')} class="flex-1 py-1.5 px-3 text-xs font-medium rounded-full transition-colors {$uploadStore.activeTab === 'active' ? 'text-white' : 'ops-muted'}" style={$uploadStore.activeTab === 'active' ? 'background: var(--ops-signal);' : ''}>
          进行中 ({$activeTransfers.length})
        </button>
        <button on:click={() => uploadStore.setActiveTab('history')} class="flex-1 py-1.5 px-3 text-xs font-medium rounded-full transition-colors {$uploadStore.activeTab === 'history' ? 'text-white' : 'ops-muted'}" style={$uploadStore.activeTab === 'history' ? 'background: var(--ops-signal);' : ''}>
          历史 ({$completedTransfers.length})
        </button>
      </div>
    </div>

    {#if error}<p class="text-xs text-red-500 px-4 pt-3" role="alert">{error}</p>{/if}
    {#if !active && transfers.length}
      <div class="px-4 pt-3 flex items-center justify-between gap-3 text-xs">
        <span class="ops-muted">暂停的任务会保留，连接原主机后可继续。</span>
        <button class="shrink-0 text-red-500" on:click={() => uploadStore.clearCompleted()}>清空历史记录</button>
      </div>
    {/if}
    <div class="flex-1 min-h-0 overflow-y-auto p-4 space-y-3">
      {#each transfers as transfer (transfer.id)}
        <div class="rounded-xl border p-3" style="background: var(--glass-bg); border-color: var(--glass-border);">
          <div class="flex items-center gap-3">
            <div class="flex-1 min-w-0">
              <div class="text-sm font-medium truncate" title={transfer.filename} data-resumed-at={transfer.resumedAt || 0}>{transfer.filename}</div>
              <div class="text-xs ops-muted mt-1">
                {#if !active}{labels[transfer.status]} · {/if}
                {#if active || transfer.status === 'paused'}{formatFileSize(transfer.bytesSent)} / {/if}{formatFileSize(transfer.totalBytes)}
                {#if active && transfer.speed} · {formatSpeed(transfer.speed)}{/if}
                {#if transfer.resumedAt} · 从 {formatFileSize(transfer.resumedAt)} 续传{/if}
              </div>
              {#if transfer.status === 'failed' || (transfer.status === 'paused' && !online)}
                <p class="text-xs mt-1 break-words" style="color: var(--ops-alert);">{transfer.status === 'paused' ? '等待原 SSH 连接恢复' : transfer.error}</p>
              {/if}
            </div>
            {#if active}
              <button class="ops-button text-xs" title="暂停传输" disabled={!!busy} on:click={() => act(transfer, 'pause')}>暂停</button>
              <button class="text-xs text-red-500" title="取消传输" disabled={!!busy} on:click={() => act(transfer, 'cancel')}>取消</button>
            {:else if transfer.status === 'paused'}
              <button class="ops-button text-xs" disabled={!!busy || !online} on:click={() => act(transfer, 'resume')}>继续传输</button>
              <button class="text-xs text-red-500" title="取消并删除断点" disabled={!!busy || !online} on:click={() => act(transfer, 'discard')}>取消</button>
            {:else}
              <button class="ops-icon-button" title="删除记录" on:click={() => uploadStore.removeTransfer(transfer.id)}>×</button>
            {/if}
          </div>
          {#if active || transfer.status === 'paused'}
            <div class="mt-2 h-2 rounded-full overflow-hidden" style="background: color-mix(in srgb, var(--glass-bg) 60%, #94a3b8);">
              <div class="h-full transition-all duration-300" style={`width: ${Math.min(100, Math.max(0, getTransferPercentage(transfer)))}%; background: var(--ops-signal);`}></div>
            </div>
          {/if}
        </div>
      {:else}
        <div class="h-full grid place-items-center ops-muted text-sm">{active ? '暂无传输任务' : '暂无历史记录'}</div>
      {/each}
    </div>
  </div>
</Dialog>
