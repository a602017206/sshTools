<script>
  import GenericNativeWorkspace from './workspaces/GenericNativeWorkspace.svelte';
  import { resolveNativeWorkspaceKind } from '../lib/nativeDatabaseWorkspace.js';

  // 缓存、消息和搜索工作区按需加载，避免 SSH 启动时同步加载 JSON 编辑器。
  const editors = {
    memcached: () => import('./workspaces/MemcachedWorkspace.svelte'),
    mongodb: () => import('./workspaces/MongoWorkspace.svelte'),
    redis: () => import('./workspaces/RedisWorkspace.svelte'),
    elasticsearch: () => import('./workspaces/ElasticsearchWorkspace.svelte'),
    kafka: () => import('./workspaces/KafkaWorkspace.svelte')
  };

  export let sessionId = null;
  export let dbConfig = null;

  $: kind = resolveNativeWorkspaceKind(dbConfig?.metadata?.db_type || '');
</script>

{#if editors[kind]}
  {#key sessionId}
    {#await editors[kind]()}
      <div class="p-4 text-sm" role="status">正在打开工作区…</div>
    {:then workspace}
      <svelte:component this={workspace.default} {sessionId} {dbConfig} />
    {:catch error}
      <div class="p-4 text-sm" role="alert">工作区加载失败 · {error.message}</div>
    {/await}
  {/key}
{:else}
  <GenericNativeWorkspace {sessionId} {dbConfig} />
{/if}
