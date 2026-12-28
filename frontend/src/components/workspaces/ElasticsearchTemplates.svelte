<script>
  import { onMount } from 'svelte';
  import ConfirmDialog from '../ui/ConfirmDialog.svelte';
  import JsonEditor from './JsonEditor.svelte';
  import ResourceBrowser from './ResourceBrowser.svelte';
  import { templateKinds, templateList, defaultTemplate, inspectTemplate, prettyJson } from '../../lib/elasticsearchTemplates.js';

  export let sessionId;
  export let connection;
  let kind = 'index_template';
  let list = [];
  let name = '';
  let text = '';
  let original = '';
  let creating = false;
  let busy = false;
  let error = '';
  let notice = '';
  let simulation = '';
  let simulatedText = '';
  let confirm = null;

  $: dirty = creating || text !== original;
  $: info = inspectTemplate(kind, text);

  onMount(() => { refresh(); });

  function guard(action) {
    if (busy) return;
    if (dirty) {
      confirm = { title: '放弃草稿？', message: '切换后会丢失当前模板尚未保存的修改。', label: '放弃修改', action };
    } else action();
  }

  function clear() {
    creating = false;
    name = text = original = simulation = notice = error = '';
  }

  async function request(parent, resource = '', query = '') {
    const result = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, parent, resource, query);
    return result.content;
  }

  async function loadList() {
    list = templateList(kind, await request(kind));
  }

  async function refresh(next = kind) {
    const previous = next === kind && !creating ? name : '';
    kind = next;
    clear();
    list = [];
    busy = true;
    try {
      await loadList();
      if (list.length) await select(list.some(item => item.name === previous) ? previous : list[0].name);
    } catch (e) { error = '读取模板列表失败 · ' + (e?.message || e); }
    finally { busy = false; }
  }

  async function select(next) {
    clear();
    busy = true;
    try {
      const content = await request(kind, next);
      original = text = content;
      name = next;
    } catch (e) { error = '读取模板失败 · ' + (e?.message || e); }
    finally { busy = false; }
  }

  function create(copy) {
    const previous = { name, text };
    clear();
    creating = true;
    name = copy ? previous.name + '-copy' : '';
    text = copy ? previous.text : defaultTemplate(kind);
  }

  function format() {
    error = '';
    try { text = prettyJson(text); }
    catch (e) { error = e.message; }
  }

  async function simulate() {
    if (busy || info.error) return;
    busy = true;
    const definition = text;
    error = notice = simulation = '';
    try {
      simulation = prettyJson(await request('simulate_index_template', '', definition));
      simulatedText = definition;
    } catch (e) { error = '模拟失败 · ' + (e?.message || e); }
    finally { busy = false; }
  }

  function prepareSave() {
    if (busy || !dirty || info.error) return;
    const target = name.trim();
    error = notice = '';
    if (!target) { error = '请输入模板名称'; return; }
    if (creating && list.some(item => item.name === target)) { error = '名称已存在，请换一个名称'; return; }
    const definition = text;
    confirm = {
      title: creating ? '确认创建模板' : '确认更新模板',
      label: '确认保存',
      message: connection + ' · ' + templateKinds[kind] + ' · ' + target + '。保存会影响后续匹配的新索引，不会修改已有索引。',
      action: () => save(target, definition)
    };
  }

  async function save(target, definition) {
    busy = true;
    try {
      if (!creating && await request(kind, target) !== original) {
        error = '集群上的模板已改变，未覆盖。请先复制草稿，再刷新核对。';
        return;
      }
      const op = creating ? 'create_template' : 'update_template';
      const result = await window.wailsBindings.MutateNativeDatabaseResource(sessionId, kind, target, op, definition);
      notice = result.summary;
      name = target;
      creating = false;
      original = definition;
      try {
        const current = await request(kind, target);
        if (text === definition) text = current;
        original = current;
        await loadList();
      } catch (e) { error = '保存后刷新失败 · ' + (e?.message || e); }
    } catch (e) { error = '保存失败 · ' + (e?.message || e); }
    finally { busy = false; }
  }
</script>

<div class="db-row template-toolbar">
  <div class="db-segments">
    {#each Object.entries(templateKinds) as [id, label]}
      <button class:active={kind === id} disabled={busy} on:click={() => kind !== id && guard(() => refresh(id))}>{label}</button>
    {/each}
  </div>
  <button class="db-end" disabled={busy} on:click={() => guard(() => refresh())}>刷新模板</button>
  <button disabled={busy} on:click={() => guard(() => create(false))}>新建模板</button>
</div>
{#if error}<div class="db-note" role="alert">{error}</div>{/if}
{#if notice}<div class="db-note" role="status">{notice}</div>{/if}
<div class="db-split">
  {#key kind}
    <ResourceBrowser layoutKey="esTemplates" items={list} selected={creating ? '' : name} label={templateKinds[kind]} loading={busy} disabled={busy}
      onSelect={next => (creating || next !== name) && guard(() => select(next))} />
  {/key}
  <main class="db-main">
    {#if name || creating}
      <div class="db-stack">
        <div class="db-row">
          {#if creating}
            <input class="db-grow" aria-label="模板名称" placeholder="模板名称" bind:value={name} disabled={busy} />
          {:else}
            <strong class="db-grow">{name}</strong>
            <button class="db-link" disabled={busy} on:click={() => create(true)}>复制为新模板</button>
          {/if}
          {#if dirty}<span class="db-muted">未保存</span>{/if}
        </div>
        {#if info.data}
          <div class="db-row db-muted">
            {#if info.data.index_patterns}<span>匹配 {info.data.index_patterns.join('，')}</span>{/if}
            {#if kind !== 'component_template'}<span>{kind === 'template' ? '顺序' : '优先级'} {info.data.priority ?? info.data.order ?? 0}</span>{/if}
            {#if info.data.version != null}<span>版本 {info.data.version}</span>{/if}
            {#if Array.isArray(info.data.composed_of) && info.data.composed_of.length}<span>引用组件 {info.data.composed_of.join('，')}</span>{/if}
          </div>
        {/if}
        <div class="db-row">
          <span class="db-muted">模板定义 · JSON</span>
          <button class="db-link" disabled={busy} on:click={format}>格式化</button>
          <div class="db-end"></div>
          {#if kind === 'index_template'}
            <button disabled={busy || !!info.error} on:click={simulate}>模拟模板</button>
          {/if}
          <button class="db-primary" disabled={busy || !!info.error || !dirty || !name.trim()} on:click={prepareSave}>{busy ? '处理中…' : '保存模板'}</button>
        </div>
        {#if info.error}<div class="db-note" role="alert">{info.error}</div>{/if}
        {#if simulation && simulatedText === text}
          <details open><summary>模拟结果 · 未写入集群</summary><pre>{simulation}</pre></details>
        {/if}
        <JsonEditor layoutKey="esTemplateBody" bind:value={text} label="模板定义" height="clamp(230px, 52vh, 660px)" />
      </div>
    {:else}
      <div class="db-empty">{busy ? '正在加载模板…' : '选择左侧模板，或新建一份模板。'}</div>
    {/if}
  </main>
</div>

{#if confirm}
  <ConfirmDialog isOpen title={confirm.title} message={confirm.message} confirmText={confirm.label}
    type="warning" onCancel={() => confirm = null} onConfirm={() => { const { action } = confirm; confirm = null; action(); }} />
{/if}

<style>
  .template-toolbar { padding: 10px 16px; border-bottom: 1px solid var(--line); }
  .db-muted { overflow-wrap: anywhere; }
</style>
