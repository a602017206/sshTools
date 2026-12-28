<script>
  import EditorPane from '../ui/EditorPane.svelte';
  import { onMount } from 'svelte';
  import { minimalSetup } from 'codemirror';
  import { EditorState, Prec } from '@codemirror/state';
  import { EditorView, keymap, lineNumbers, highlightActiveLine } from '@codemirror/view';
  import { StreamLanguage, syntaxHighlighting, HighlightStyle } from '@codemirror/language';
  import { autocompletion, startCompletion, acceptCompletion, closeCompletion } from '@codemirror/autocomplete';
  import { tags } from '@lezer/highlight';
  import { buildRedisCLIQuery } from '../../lib/nativeDatabaseOperations.js';
  import { describeCommand, redisLines, redisSuggestions, renderRedisReply, recordCommand } from '../../lib/redisConsole.js';
  import { runSeries } from '../../lib/operationSeries.js';
  import ConfirmDialog from '../ui/ConfirmDialog.svelte';
  import OperationResults from './OperationResults.svelte';

  export let sessionId, database, keys, value, saving, history, results, onStart;
  let host, view, current = '', selected = false, pending = [], stopped = false;
  let showHistory = false, query = '', error = '';
  $: hint = describeCommand(current);
  $: recent = history.filter(h => h.database === database && h.command.toLowerCase().includes(query.trim().toLowerCase()));

  const language = StreamLanguage.define({
    token(stream) {
      if (stream.eatSpace()) return null;
      if (!stream.string.slice(0,stream.pos).trim()) {
        if (stream.match(/^#.*/)) return 'comment';
        stream.match(/^\S+/);
        return 'keyword';
      }
      if (stream.match(/^(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')/)) return 'string';
      if (stream.match(/^-?\d+(?:\.\d+)?(?=\s|$)/)) return 'number';
      if (stream.match(/^(?:MATCH|COUNT|EX|PX|NX|XX|WITHSCORES|LIMIT|BYSCORE|REV|STREAM|GROUPS|CONSUMERS)\b/i)) return 'operator';
      stream.match(/^\S+/);
      return null;
    }
  });
  const colors = HighlightStyle.define([
    {tag:tags.keyword,color:'var(--ops-blue)',fontWeight:'bold'},
    {tag:tags.string,color:'var(--ops-success)'},
    {tag:tags.number,color:'var(--ops-violet)'},
    {tag:tags.operator,color:'var(--accent-hover)'},
    {tag:tags.comment,color:'var(--text-secondary)',fontStyle:'italic'}
  ]);
  function complete(ctx) {
    const before = ctx.state.sliceDoc(ctx.state.doc.lineAt(ctx.pos).from, ctx.pos);
    const token = before.match(/\S*$/)[0];
    if (!token && !ctx.explicit && !before.trim()) return null;
    const options = redisSuggestions(before,keys);
    return options.length ? {from:ctx.pos-token.length,options} : null;
  }
  function track(state) {
    const range = state.selection.main;
    current = state.doc.lineAt(range.head).text;
    selected = !range.empty;
  }
  function state(doc) {
    const next = EditorState.create({doc,extensions:[
      minimalSetup,lineNumbers(),highlightActiveLine(),language,syntaxHighlighting(colors),
      EditorView.lineWrapping,EditorView.contentAttributes.of({'aria-label':'Redis 命令'}),
      autocompletion({override:[complete],activateOnCompletion:option => option.apply?.endsWith(' ') || false}),
      Prec.highest(keymap.of([
        {key:'Mod-Enter',run:() => { request(); return true; }},
        {key:'Mod-Shift-Enter',run:() => { request('line'); return true; }},
        {key:'Ctrl-Space',run:startCompletion},
        {key:'Tab',run:acceptCompletion}
      ])),
      EditorView.updateListener.of(update => {
        if (update.docChanged) value = update.state.doc.toString();
        if (update.docChanged || update.selectionSet) track(update.state);
      })
    ]});
    track(next);
    return next;
  }
  onMount(() => {
    view = new EditorView({state:state(value),parent:host});
    return () => { stopped = true; view.destroy(); };
  });
  $: if (view && value !== view.state.doc.toString()) view.setState(state(value));

  function restore({command}) {
    showHistory = false;
    view.dispatch({changes:{from:0,to:view.state.doc.length,insert:command},selection:{anchor:command.length}});
    view.focus();
  }
  export function runReadOnly() { return request('all',true); }
  function request(scope = 'selection', readOnly = false) {
    if (saving || pending.length || !database) return;
    error = '';
    closeCompletion(view);
    const range = view.state.selection.main;
    const source = scope === 'line' ? current : scope === 'selection' && !range.empty
      ? view.state.sliceDoc(range.from,range.to) : value;
    let items;
    try { items = redisLines(source); }
    catch (e) { error = e.message; return; }
    if (!items.length) { error = '请输入命令，每行一条'; return; }
    if (!readOnly && items.some(item => item.write)) { pending = items; return; }
    return execute(items,true);
  }
  async function execute(items,readOnly) {
    pending = [];
    saving = true;
    stopped = false;
    showHistory = false;
    onStart();
    try {
      await runSeries(items,async item => {
        history = recordCommand(history,database,item);
        const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(
          sessionId,database,'',buildRedisCLIQuery(item.command,{readOnly:readOnly || !item.write})
        );
        return renderRedisReply(response.content);
      },rows => results = rows,() => stopped);
    } finally {
      saving = false;
    }
  }
</script>

<section aria-label="Redis CLI">
  <div class="tools">
    <button class="primary" disabled={saving || !database} on:click={() => request()}>{selected ? '执行选区' : '执行全部'}</button>
    <button disabled={saving} on:click={() => request('line')}>执行当前行</button>
    <button disabled={saving} on:click={() => request('selection',true)}>只读执行</button>
    {#if saving}<button disabled={stopped} on:click={() => stopped = true}>{stopped ? '正在停止' : '停止后续'}</button>{/if}
    <button on:click={() => { view.focus(); startCompletion(view); }}>补全</button>
    <button class:active={showHistory} aria-expanded={showHistory} on:click={() => showHistory = !showHistory}>历史记录</button>
    {#if results.length}<button class="link" disabled={saving} on:click={() => results = []}>清空结果</button>{/if}
  </div>
  {#if showHistory}
    <div class="history">
      <div class="tools">
        <input aria-label="搜索历史命令" placeholder="搜索当前库历史命令" bind:value={query}/>
        <span>{recent.length} 条 · 仅本次会话</span>
        <button class="link" disabled={saving} on:click={() => history = history.filter(h => h.database !== database)}>清空历史</button>
      </div>
      {#each recent as entry}
        <button class="entry" disabled={saving} title="填入编辑器" on:click={() => restore(entry)}>{entry.command}</button>
      {:else}<span>暂无匹配记录</span>{/each}
    </div>
  {/if}
  <EditorPane layoutKey="redisCLI" label="Redis CLI" height="180px">
    <div class="editor" bind:this={host}></div>
  </EditorPane>
  <div class="help">
    {#if hint}<code>{hint.usage}</code><span>{hint.info}</span>
    {:else}<span>每行一条命令，行首 # 表示注释。带空格的参数请加引号。</span>{/if}
  </div>
  <div class="tools shortcuts">
    <span>Ctrl / ⌘ + Enter 执行选区或全部</span><span>加 Shift 执行当前行</span><span>Tab 补全</span>
  </div>
  {#if error}<span role="alert">{error}</span>{/if}
  {#if !results.length}
    <div class="tools presets">
      <span>常用命令</span>
      {#each ['PING','DBSIZE','INFO memory','INFO stats','INFO replication','SCAN 0 COUNT 50'] as command}
        <button disabled={saving} on:click={() => restore({command})}>{command}</button>
      {/each}
    </div>
    <p>每行一条命令，按顺序执行。单条失败后继续，结果分开显示。</p>
  {:else}
    <OperationResults rows={results} {restore} busy={saving}/>
  {/if}
</section>
<ConfirmDialog isOpen={pending.length > 0} title="确认执行 Redis 命令" type="warning"
  message={`库 ${database} · 共 ${pending.length} 条，其中 ${pending.filter(i => i.write).length} 条可能写入或未识别。失败后继续，已执行的操作不会回滚。`}
  confirmText="确认执行" onCancel={() => pending = []} onConfirm={() => execute(pending,false)}>
  <pre>{pending.filter(i => i.write).map(i => i.title).join('\n')}</pre>
</ConfirmDialog>

<style>
  section { display:grid; grid-template-columns:minmax(0,1fr); gap:10px; font-size:12px; color:var(--text-secondary); }
  .tools,.help { display:flex; align-items:center; flex-wrap:wrap; gap:7px; }
  button,input { color:var(--text-primary); border:1px solid var(--border-primary); background:var(--bg-tertiary); border-radius:5px; font:inherit; padding:5px 9px; }
  button { cursor:pointer; }
  button:hover,.active { color:var(--accent-hover); border-color:var(--accent-hover); }
  button:disabled { opacity:.5; cursor:default; }
  .primary { color:var(--bg-input); background:var(--accent-hover); border-color:transparent; }
  .primary:hover { color:var(--bg-input); filter:brightness(1.08); }
  .link { margin-left:auto; background:transparent; color:var(--accent-hover); border:0; }
  .history { max-height:210px; overflow:auto; padding:8px; border:1px solid var(--border-primary); border-radius:6px; }
  input { min-width:120px; flex:1; }
  .entry { display:block; max-width:100%; text-align:left; white-space:nowrap; text-overflow:ellipsis; overflow:hidden; background:transparent; border:0; font-family:var(--terminal-font-family); }
  .editor { height:100%; overflow:hidden; border:1px solid var(--border-primary); border-radius:6px; background:var(--bg-input); }
  .editor:focus-within { border-color:var(--focus-ring); }
  .editor :global(.cm-editor) { height:100%; outline:none; color:var(--text-primary); }
  .editor :global(.cm-scroller) { font:13px/1.7 var(--terminal-font-family); }
  .editor :global(.cm-gutters) { background:var(--bg-tertiary); border-color:var(--border-primary); color:var(--text-secondary); }
  .editor :global(.cm-activeLine) { background:var(--bg-hover); }
  .editor :global(.cm-cursor) { border-left-color:var(--text-primary); }
  .editor :global(.cm-tooltip) { background:var(--bg-elevated); color:var(--text-primary); border-color:var(--border-primary); }
  .editor :global(.cm-selectionBackground) { background:var(--accent-glow) !important; }
  code,.presets button,pre { font:12px/1.6 var(--terminal-font-family); }
  .help { background:var(--accent-subtle); border-radius:5px; padding:6px 9px; overflow-wrap:anywhere; }
  code { color:var(--accent-hover); }
  pre { max-height:160px; overflow:auto; white-space:pre-wrap; overflow-wrap:anywhere; }
  .shortcuts { gap:5px 16px; }
  [role=alert] { color:var(--ops-alert); }
  .presets { margin-top:8px; border-top:1px solid var(--border-primary); padding-top:14px; }
  p { margin:0; }
</style>
