<script>
  import { onMount } from 'svelte';
  import Dialog from '../ui/Dialog.svelte';
  import CopyValue from '../ui/CopyValue.svelte';
  import RedisJsonEditor from './RedisJsonEditor.svelte';
  import { isJsonContainer } from '../../lib/redisCollection.js';
  import { streamActions, streamWarnings, streamPayload } from '../../lib/redisStream.js';

  export let keyName;
  export let request;
  export let consumers;
  export let affected = null;
  export let query;
  export let onSubmit;
  export let onClose;
  export let saving;

  const action = request.action;
  const view = action === 'view';
  const adding = action === 'add';
  const position = action === 'create_group' || action === 'set_id';
  const title = view ? '消息详情' : streamActions[action];
  const targets = consumers.filter(c => c.name !== request.consumer);
  let mode = action === 'set_id' ? 'custom' : '$';
  let seconds = '60';
  let change = { ...request };
  if (action === 'claim') change.target = targets[0]?.name || '';
  let fields = adding ? [{ name:'data', value:'' }] : [];
  let fieldIndex = 0;
  let count = 0;
  let messageError = '';
  let discard = false;

  onMount(() => {
    if (!view) return;
    query({type:'message', id:request.id}).then(result => {
      fields = result.fields;
      count = result.count;
      const json = fields.findIndex(f => !f.truncated && isJsonContainer(f.value));
      fieldIndex = Math.max(0,json);
    }).catch(e => messageError = e?.message || String(e));
  });

  function close() {
    if (saving) return;
    if (discard) { discard = false; return; }
    if (adding && (fields.length > 1 || fields[0].value || fields[0].name !== 'data' || change.id !== '*')) discard = true;
    else onClose();
  }

  async function save() {
    if (saving) return;
    messageError = '';
    try {
      const payload = streamPayload(change, fields, seconds);
      if (position && mode !== 'custom') payload.id = mode;
      await onSubmit(payload);
    } catch (e) { messageError = e?.message || String(e); }
  }
</script>

<Dialog isOpen {title} size={adding || view ? 'lg' : 'md'} onClose={close}>
  <div class="stream-form">
    <div class="context"><strong>STREAM</strong><code>{keyName}</code></div>
    {#if request.group}<p>消费组　<code>{request.group}</code></p>{/if}
    {#if request.consumer}<p>消费者　<code>{request.consumer}</code></p>{/if}
    {#if request.id && !adding && !position}
      <div class="bar"><span>消息 ID</span><code>{request.id}</code><CopyValue label="复制 ID" text={request.id} /></div>
    {/if}
    {#if view}
      {#if fields.length}
        <div class="bar">
          <label class="grow">消息字段（{count}）
            <select aria-label="消息字段" bind:value={fieldIndex}>
              {#each fields as f, i}<option value={i}>{i+1} · {f.name || '""'}{isJsonContainer(f.value) ? '　JSON' : ''}</option>{/each}
            </select>
          </label>
          <CopyValue label={fields[fieldIndex].truncated ? '复制预览' : '复制值'} text={fields[fieldIndex].value} />
        </div>
        {#if count > fields.length || fields[fieldIndex].truncated}
          <p class="warn">内容过大或包含非 UTF-8 数据，仅显示预览。</p>
        {/if}
        {#key fieldIndex}
          <RedisJsonEditor readOnly value={fields[fieldIndex].value} truncated={fields[fieldIndex].truncated} />
        {/key}
      {:else if !messageError}
        <p role="status">正在读取消息…</p>
      {/if}
    {:else if adding}
      <label>消息 ID<input bind:value={change.id} placeholder="* 自动生成，或填写毫秒值-序号" disabled={saving} /></label>
      {#each fields as field,i}
        <div class="pair">
          <div class="bar">
            <input class="grow" aria-label={'字段名 ' + (i+1)} bind:value={field.name} placeholder="字段名" disabled={saving} />
            {#if isJsonContainer(field.value)}<strong>JSON</strong>{/if}
            <button class="danger" disabled={saving || fields.length === 1} on:click={() => fields = fields.filter((_,index) => index !== i)}>移除</button>
          </div>
          <textarea aria-label={'字段值 ' + (i+1)} rows="4" bind:value={field.value} placeholder="字段值，支持 JSON 和多行文本" spellcheck="false" disabled={saving}></textarea>
        </div>
      {/each}
      <button class="append" disabled={saving} on:click={() => fields = [...fields, {name:'',value:''}]}>＋ 添加字段</button>
    {:else if action === 'create_group'}
      <label>消费组名称<input bind:value={change.group} disabled={saving} /></label>
    {:else if action === 'create_consumer'}
      <label>消费者名称<input bind:value={change.consumer} disabled={saving} /></label>
    {:else if action === 'claim'}
      <label>目标消费者
        <select bind:value={change.target} disabled={saving}>
          {#each targets as t}<option value={t.name}>{t.name}</option>{/each}
        </select>
      </label>
      {#if !targets.length}<p class="warn">请先在「消费者」中新建接收方。</p>{/if}
      <label>最短空闲时间（秒）<input bind:value={seconds} disabled={saving} /></label>
    {/if}
    {#if position}
      <label>投递起点
        <select bind:value={mode} disabled={saving}>
          <option value="$">只接收后续消息（$）</option>
          <option value="0-0">从最早的消息开始（0-0）</option>
          <option value="custom">指定最后投递的 ID</option>
        </select>
      </label>
      {#if mode === 'custom'}<label>最后投递的 ID<input bind:value={change.id} placeholder="毫秒值-序号" disabled={saving} /></label>{/if}
    {/if}
    {#if action === 'destroy_group' && affected}
      <p>当前组有 {affected.consumers} 个消费者，{affected.pending} 条消息尚未确认。</p>
    {/if}
    {#if streamWarnings[action]}<p class="warn">{streamWarnings[action]}</p>{/if}
    {#if messageError}<p role="alert">{messageError}</p>{/if}
    <div class="bar footer">
      {#if discard}
        <span>放弃未提交的消息？</span>
        <button on:click={() => discard = false}>继续编辑</button>
        <button class="danger" on:click={onClose}>放弃修改</button>
      {:else}
        <button disabled={saving} on:click={close}>{view ? '关闭详情' : '取消'}</button>
        {#if !view}
          <button class="primary" class:destructive={title.startsWith('删除')} disabled={saving || (action === 'claim' && !targets.length)} on:click={save}>
            {saving ? '提交中…' : title.startsWith('删除') ? '确认删除' : title}
          </button>
        {/if}
      {/if}
    </div>
  </div>
</Dialog>

<style>
  .stream-form, label,.pair { display:grid; gap:10px; grid-template-columns:minmax(0,1fr); }
  .stream-form { gap:14px; font-size:13px; color:var(--text-primary); overflow-wrap:anywhere; }
  .bar,.context { display:flex; align-items:center; flex-wrap:wrap; gap:8px; }
  .grow { flex:1 1 160px; min-width:0; }
  p { margin:0; }
  .context, label { color:var(--text-secondary); font-size:12px; }
  code,textarea { font:12px/1.6 var(--terminal-font-family); user-select:text; white-space:pre-wrap; min-width:0; }
  strong { background:var(--accent-subtle); color:var(--accent-hover); font-size:11px; border-radius:4px; padding:3px 6px; }
  button,input,select,textarea { border-radius:5px; border:1px solid var(--border-primary); padding:7px 10px; background:var(--bg-input); color:var(--text-primary); font-size:12px; min-width:0; }
  button { cursor:pointer; }
  button:enabled:hover { filter:brightness(.94); }
  button:disabled { opacity:.5; cursor:default; }
  textarea { resize:vertical; }
  .pair { gap:6px; }
  .append { color:var(--accent-hover); justify-self:start; }
  .footer { justify-content:flex-end; position:sticky; bottom:-20px; background:var(--bg-secondary); padding:12px 0; border-top:1px solid var(--border-primary); }
  .primary { background:var(--accent-hover); color:var(--bg-input); border-color:transparent; }
  .destructive { background:var(--ops-alert); color:white; }
  .danger,[role=alert] { color:var(--ops-alert); }
  .warn { color:var(--ops-warn); font-size:12px; line-height:1.65; }
</style>
