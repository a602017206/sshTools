<script>
  // 手动打开的命令速查。父组件固定打开时的目标，只有确认填入才会通知终端。
  import { onMount } from 'svelte';
  import Dialog from './ui/Dialog.svelte';
  import CopyValue from './ui/CopyValue.svelte';
  import { commandSystems, operationsCommands, commandPreview, initialCommandSystem } from '../lib/operationsCommands.js';

  export let target;
  export let onClose;
  export let onInsert;
  let system = initialCommandSystem(target?.type === 'local', navigator.platform);
  let query = '';
  let category = '';
  let search;
  let favorites = [];
  let values = {};
  let warning = '';
  const storageKey = 'ssh-ops-favorites-v1';

  onMount(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(storageKey));
      if (Array.isArray(saved)) favorites = saved.filter(id => typeof id === 'string');
    } catch { /* 存储不可用时仍可浏览。 */ }
    search.focus();
  });
  $: groups = [...new Set(operationsCommands(system).map(row => row.group))];
  $: matches = operationsCommands(system, category, query, favorites);
  function favorite(id) {
    favorites = favorites.includes(id) ? favorites.filter(key => key !== id) : [...favorites, id];
    try { localStorage.setItem(storageKey, JSON.stringify(favorites)); }
    catch { warning = '当前环境无法保存收藏，关闭后将丢失。'; }
  }
</script>

<Dialog isOpen title="运维命令提示" size="lg" {onClose}>
  <section>
    <div class="filter">
      <input type="search" aria-label="搜索命令" bind:this={search} bind:value={query} placeholder="搜索用途、命令或工具名…" />
      <select aria-label="命令系统" bind:value={system} on:change={() => {category = '';}}>
        {#each Object.keys(commandSystems) as os}<option>{os}</option>{/each}
      </select>
    </div>
    <nav aria-label="命令分类">
      {#each ['', '收藏', ...groups] as group}
        <button type="button" aria-pressed={category === group} on:click={() => category = group}>{group || '全部'}</button>
      {/each}
    </nav>
    <div class="entries">
      {#each matches as row (row.id)}
        <!-- 示例只用于初次预览。用户主动清空的参数必须保持无效。 -->
        {@const cmd = commandPreview(row, values[row.id] ?? row.parameter?.example)}
        <article>
          <header>
            <strong>{row.title}</strong>
            <button class="star" aria-label={'收藏 ' + row.title} aria-pressed={favorites.includes(row.id)}
              on:click={() => favorite(row.id)}>{favorites.includes(row.id) ? '★' : '☆'}</button>
            {#if row.parameter}
              <label>{row.parameter.label}<input placeholder={row.parameter.example} inputmode="numeric"
                bind:value={values[row.id]} /></label>
            {/if}
            <span class="actions">
              <CopyValue text={cmd} disabled={!cmd} />
              <button class="insert" disabled={!cmd || !target?.connected} on:click={() => { if (!onInsert(cmd)) warning = '终端当前不可填入，请返回普通命令行后重试。'; }}>填入终端</button>
            </span>
          </header>
          <code>{cmd || '请输入 ' + row.parameter.min + ' 至 ' + row.parameter.max + ' 的整数'}</code>
          <p>{row.help}</p>
        </article>
      {:else}
        <p class="empty">{category === '收藏' && !query ? '点击命令旁的星标即可收藏' : '没有匹配的命令，请更换关键词或系统。'}</p>
      {/each}
    </div>
    <footer>{warning || (target?.connected ? '填入 ' + (target.tabName || target.connection.name) + ' 的光标位置，按回车执行。' : '连接终端后可填入命令，当前可直接复制。')}</footer>
  </section>
</Dialog>

<style>
  section { color:var(--text-primary); font-size:13px; }
  .filter,header,nav,.actions,label { display:flex; align-items:center; gap:7px; flex-wrap:wrap; }
  input,select,button { font:inherit; border-radius:7px; }
  input,select { background:var(--bg-primary); color:var(--text-primary); border:1px solid var(--border-primary); padding:7px 9px; }
  input[type=search] { flex:1; min-width:140px; }
  label { font-size:12px; color:var(--text-secondary); }
  label input { width:78px; padding:3px 6px; font-family:var(--terminal-font-family); }
  button { padding:4px 9px; color:var(--text-secondary); cursor:pointer; white-space:nowrap; font-size:12px; }
  button:hover:enabled,button[aria-pressed=true],.insert { background:var(--accent-subtle); color:var(--accent-hover); }
  button:disabled { cursor:default; opacity:.45; }
  .star { font-size:18px; line-height:1; padding:4px; }
  .star[aria-pressed=true] { color:#d9981c; background:none; }
  nav { margin:11px 0; gap:4px; }
  .entries { height:clamp(152px,48vh,490px); overflow:auto; overscroll-behavior:contain; border-block:1px solid var(--border-primary); }
  article { padding:12px 6px; }
  article + article { border-top:1px solid var(--border-primary); }
  .actions { margin-left:auto; }
  code { display:block; margin:6px 0; padding:7px 9px; border-radius:6px; font:12px/1.5 var(--terminal-font-family); background:var(--bg-secondary); overflow-wrap:anywhere; user-select:text; }
  p,footer { font-size:12px; color:var(--text-secondary); }
  footer { padding-top:10px; overflow-wrap:anywhere; }
  .empty { padding:40px 10px; text-align:center; }
</style>
