<script>
  import { tick } from 'svelte';
  import { parse, stringify } from 'lossless-json';
  import Dialog from '../ui/Dialog.svelte';
  import { jsonTree, jsonRows, jsonEditValue, patchJson } from '../../lib/redisJsonTree.js';

  export let value;
  export let nativeJson = false;
  export let disabled = false;
  export let readOnly = false;
  export let truncated = false;
  let root = null;
  let openDepth = 2;
  let toggled = new Set();
  let error = '';
  let search = '';
  let treeView;
  let position = 0;
  let target = null;
  let action = '';
  let field = '';
  let type = '';
  let input = '';
  let formError = '';
  // 外层的成员对话框收到 Escape 时，优先让节点对话框关闭。
  export function editingNode() { return !!target; }

  const titles = { edit:'编辑节点', add:'添加节点', remove:'删除节点' };
  const defaults = { string:'', number:'0', boolean:'true', null:'null', object:'{}', array:'[]' };
  const label = node => node.parent?.type === 'array' ? '[' + node.key + ']' : node.key || '""';

  function parseTree(text, report) {
    try {
      const parsed = jsonTree(text);
      if (report) error = '';
      return parsed;
    } catch (e) {
      if (report) error = e instanceof SyntaxError ? '无法识别 JSON，请检查原文。' : e.message;
      return null;
    }
  }
  if (!truncated && (nativeJson || /^\s*[\[{]/.test(value))) root = parseTree(value, nativeJson);
  let source = value;
  $: if (root && source !== value) {
    root = parseTree(value, true);
    source = value;
  }
  $: needle = search.trim().toLowerCase();
  $: rows = root ? jsonRows(root, node => !!needle || isOpen(node, openDepth, toggled)) : [];
  $: matches = needle ? rows.filter(node =>
    String(node.key).toLowerCase().includes(needle) ||
    (!node.children && jsonEditValue(value, node).toLowerCase().includes(needle))) : [];
  $: activeMatch = matches[position];
  $: if (activeMatch) revealMatch(activeMatch);

  async function revealMatch(node) {
    await tick();
    const row = treeView?.querySelector('[data-id="' + node.id + '"]');
    if (row) treeView.scrollTop += row.getBoundingClientRect().top - treeView.getBoundingClientRect().top - treeView.clientHeight / 2;
  }

  function step(direction) {
    if (matches.length) position = (position + direction + matches.length) % matches.length;
  }

  $: named = (action === 'add' ? target : target?.parent)?.type === 'object';

  function isOpen(node, depth, exceptions) {
    return (node.depth < depth) !== exceptions.has(node.id);
  }

  function toggle(node) {
    if (toggled.has(node.id)) toggled.delete(node.id);
    else toggled.add(node.id);
    toggled = toggled;
  }

  function changeDepth(depth) {
    openDepth = depth;
    toggled = new Set();
    search = '';
  }

  function showTree() {
    root = parseTree(value, true);
    source = value;
    changeDepth(2);
  }

  function format() {
    if (!parseTree(value, true)) return;
    try { value = stringify(parse(value), null, 2); }
    catch { error = '格式化失败，已保留原文。'; }
  }

  function open(node, operation) {
    target = node;
    action = operation;
    field = operation === 'edit' ? String(node.key) : '';
    type = operation === 'add' ? 'string' : node.type;
    input = operation === 'add' ? '' : jsonEditValue(value, node);
    formError = '';
  }

  function apply() {
    if (disabled || truncated || !target) return;
    try {
      const next = patchJson(value, target, { action, key:field, type, value:input });
      if (new TextEncoder().encode(next).length > 256 * 1024) throw new Error('修改后超过 256 KiB，请缩小内容。');
      root = jsonTree(next);
      if (action === 'add') {
        for (let node = target; node; node = node.parent) {
          if (!isOpen(node, openDepth, toggled)) toggle(node);
        }
      }
      source = value = next;
      target = null;
      search = error = '';
    } catch (e) { formError = e.message; }
  }
</script>

<div class="editor">
  <div class="tools">
    <div class="switch">
      <button type="button" aria-pressed={!!root} disabled={truncated} on:click={showTree}>JSON 树</button>
      <button type="button" aria-pressed={!root} on:click={() => { root = null; error = search = ''; }}>原文</button>
    </div>
    {#if root}
      <input type="search" aria-label="搜索 JSON 字段或值" placeholder="查找字段或值" bind:value={search} on:input={() => position = 0}
        on:keydown={event => { if (event.key === 'Enter') step(event.shiftKey ? -1 : 1); }} />
      {#if needle}
        <small aria-live="polite">{activeMatch ? position + 1 : 0} / {matches.length}</small>
        <button type="button" disabled={!matches.length} aria-label="上一处" on:click={() => step(-1)}>↑</button>
        <button type="button" disabled={!matches.length} aria-label="下一处" on:click={() => step(1)}>↓</button>
      {/if}
      <button type="button" on:click={() => changeDepth(Infinity)}>全部展开</button>
      <button type="button" on:click={() => changeDepth(1)}>收起子项</button>
    {:else}
      {#if !readOnly}<button type="button" disabled={disabled || truncated} on:click={format}>格式化 JSON</button>{/if}
    {/if}
    <small>{new TextEncoder().encode(value).length.toLocaleString()} 字节</small>
  </div>
  {#if error}<p role="alert">{error}</p>{/if}
  {#if root}
    <div class="nodes" bind:this={treeView}>
      {#each rows as node (node.id)}
        {@const raw = node.children ? '' : value.slice(node.from, node.to)}
        <div class="node" data-id={node.id} class:match={node === activeMatch} style:--indent={Math.min(12, node.depth) * 17 + 'px'}>
          {#if node.children}
            <button type="button" class="branch" aria-expanded={!!needle || isOpen(node, openDepth, toggled)}
              disabled={!!needle} on:click={() => toggle(node)}>
              <svg width="12" height="12" viewBox="0 0 12 12" class:expanded={!!needle || isOpen(node, openDepth, toggled)} aria-hidden="true"><path d="m4 2 4 4-4 4" fill="none" stroke="currentColor" stroke-width="1.6"/></svg>
              <code>{label(node)}</code><span>{node.type === 'array' ? '[' + node.children.length + ']' : '{' + node.children.length + '}'}</span>
            </button>
          {:else}
            <div class="property">
              <code>{label(node)}</code><span>:</span>
              <code class="value" data-kind={node.type} title={raw}>{raw}</code>
            </div>
          {/if}
          {#if !readOnly}
          <div class="actions">
            {#if node.children}<button type="button" {disabled} title="添加子节点" aria-label={'添加到 ' + label(node)} on:click={() => open(node, 'add')}>＋</button>{/if}
            <button type="button" {disabled} aria-label={'编辑 ' + label(node)} on:click={() => open(node, 'edit')}>编辑</button>
            {#if node.parent}<button type="button" {disabled} class="remove" aria-label={'删除 ' + label(node)} on:click={() => open(node, 'remove')}>删除</button>{/if}
          </div>
          {/if}
        </div>
      {/each}
    </div>
    {#if !readOnly}<small>节点修改暂存于本页，点击下方「保存」写入 Redis。</small>{/if}
  {:else}
    <textarea aria-label="值" bind:value rows="9" spellcheck="false" readonly={readOnly || disabled || truncated} on:input={() => error = ''}></textarea>
  {/if}
</div>

{#if target}
  <Dialog isOpen title={titles[action]} onClose={() => target = null}>
    <form on:submit|preventDefault={apply}>
      {#if action === 'remove'}
        <p>从草稿中删除「{label(target)}」{target.children ? '及其所有子项' : ''}？</p>
      {:else}
        {#if named}
          <label>字段名<input aria-label="字段名" autocomplete="off" bind:value={field} /></label>
        {:else}
          <span>{action === 'add' ? '追加到数组末尾' : '当前节点 ' + label(target)}</span>
        {/if}
        <label>值类型
          <select aria-label="值类型" bind:value={type} on:change={event => input = defaults[event.currentTarget.value]}>
            {#each Object.keys(defaults) as kind}<option value={kind}>{kind}</option>{/each}
          </select>
        </label>
        {#if type === 'boolean'}
          <label>布尔值<select bind:value={input}><option value="true">true</option><option value="false">false</option></select></label>
        {:else if type !== 'null'}
          <label>{type === 'string' ? '字符串内容，无需引号' : '节点值'}
            <textarea aria-label="节点值" rows={type === 'number' ? 2 : 6} bind:value={input} spellcheck="false"></textarea>
          </label>
        {/if}
      {/if}
      {#if formError}<p role="alert">{formError}</p>{/if}
      <div class="actions">
        <button type="button" on:click={() => target = null}>取消</button>
        <button type="submit" class="apply" class:danger={action === 'remove'}>{action === 'remove' ? '确认删除节点' : '应用修改'}</button>
      </div>
    </form>
  </Dialog>
{/if}

<style>
  .editor, form, label { display:grid; grid-template-columns:minmax(0,1fr); gap:9px; min-width:0; }
  form { gap:14px; font-size:13px; color:var(--text-primary); overflow-wrap:anywhere; }
  .tools, .switch, .actions, .node, .branch, .property { display:flex; align-items:center; gap:6px; }
  .tools { flex-wrap:wrap; }
  .switch { background:var(--bg-tertiary); padding:3px; border-radius:6px; gap:2px; }
  button { color:var(--accent-hover); font-size:12px; cursor:pointer; padding:5px 7px; border-radius:5px; border:0; background:transparent; }
  button:hover:enabled { background:var(--bg-hover); }
  button:disabled { cursor:default; }
  button[aria-pressed] { color:var(--text-secondary); padding-inline:11px; }
  button[aria-pressed=true] { color:var(--accent-hover); font-weight:600; background:var(--bg-input); box-shadow:var(--shadow-sm); }
  small { font-size:11px; color:var(--text-secondary); }
  .tools small,.actions { margin-left:auto; }
  input,textarea,select { border:1px solid var(--border-primary); color:var(--text-primary); background:var(--bg-input); padding:7px; min-width:0; border-radius:5px; font-size:12px; }
  textarea, code,.branch span { font:12px/1.7 var(--terminal-font-family); }
  textarea { resize:vertical; width:100%; }
  input[type=search] { flex:1 1 130px; max-width:300px; }
  .nodes { border-radius:6px; border:1px solid var(--border-primary); max-height:clamp(160px, calc(100vh - 420px), 60vh); overflow:auto; }
  .node { min-width:max-content; padding:3px 6px 3px calc(8px + var(--indent)); border-bottom:1px solid var(--border-secondary); }
  .node:hover,.node:focus-within,.node.match { background:var(--accent-subtle); }
  .node.match { box-shadow:inset 3px 0 var(--accent-hover); }
  .branch { padding:4px 0; }
  .branch span,.property span { color:var(--text-tertiary); }
  .property { padding-left:18px; }
  code { white-space:pre; user-select:text; color:var(--text-primary); }
  code.value { max-width:min(480px,45vw); overflow:hidden; text-overflow:ellipsis; color:var(--ops-violet); }
  code[data-kind=string] { color:var(--accent-hover); }
  code[data-kind=number] { color:var(--ops-blue); }
  code[data-kind=null] { color:var(--text-secondary); }
  .expanded { transform:rotate(90deg); }
  .actions button { padding:4px; }
  .node .actions { gap:2px; }
  .remove,[role=alert] { color:var(--ops-alert); }
  form .actions button { padding:7px 14px; }
  form .apply { background:var(--accent-hover); color:var(--bg-input); }
  form .apply.danger { background:var(--ops-alert); color:white; }
  form .apply:hover:enabled { background:var(--accent-active); }
</style>
