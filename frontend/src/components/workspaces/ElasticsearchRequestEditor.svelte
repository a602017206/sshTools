<script>
  import { onMount } from 'svelte';
  import { minimalSetup } from 'codemirror';
  import { EditorState, Prec } from '@codemirror/state';
  import {
    EditorView, keymap, lineNumbers, highlightActiveLineGutter, highlightActiveLine,
    placeholder, gutter, GutterMarker
  } from '@codemirror/view';
  import { indentWithTab, isolateHistory } from '@codemirror/commands';
  import { StreamLanguage, HighlightStyle, syntaxHighlighting, bracketMatching } from '@codemirror/language';
  import { acceptCompletion, autocompletion, closeCompletion, startCompletion } from '@codemirror/autocomplete';
  import { tags } from '@lezer/highlight';
  import { requestSuggestions, formatRequests, prepareRequests } from '../../lib/elasticsearchConsole.js';
  import { discoverFields } from '../../lib/elasticsearchDiscover.js';
  import { parseElasticsearchIndexMetadata } from '../../lib/nativeDatabaseOperations.js';

  export let value, range, sessionId, resources, selectedResource, fields, run, report;
  let host, view;
  const cache = new Map();
  $: if (resources) cache.clear();

  async function loadFields(index) {
    if (selectedResource === index) return fields;
    if (!cache.has(index)) {
      const lookup = window.wailsBindings.DescribeNativeDatabaseResource(sessionId,'',index)
        .then(details => discoverFields(parseElasticsearchIndexMetadata(details.content).mapping))
        .catch(() => { cache.delete(index); return []; });
      if (cache.size >= 12) cache.delete(cache.keys().next().value);
      cache.set(index,lookup);
    }
    return cache.get(index);
  }

  const language = StreamLanguage.define({
    startState:() => ({depth:0}),
    token(stream,state) {
      if (stream.eatSpace()) return null;
      if (stream.match(/^(?:#|\/\/).*/)) return 'comment';
      if (stream.match(/^(?:GET|HEAD|PUT|POST)\b/i)) {
        state.depth = 0;
        return 'keyword';
      }
      if (stream.match(/^"(?:\\.|[^"\\])*"?/)) return stream.match(/^\s*:/,false) ? 'propertyName' : 'string';
      if (stream.match(/^-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/)) return 'number';
      if (stream.match(/^(?:true|false|null)\b/)) return 'atom';
      if (stream.match(/^[{\[]/)) { state.depth++; return 'punctuation'; }
      if (stream.match(/^[}\]]/)) { state.depth = Math.max(0,state.depth-1); return 'punctuation'; }
      if (stream.match(/^[,:]/)) return 'punctuation';
      stream.match(/^\S+/);
      return 'variableName';
    },
    indent(state, after, context) {
      return Math.max(0,state.depth - Number(/^[}\]]/.test(after))) * context.unit;
    }
  });
  const colors = HighlightStyle.define([
    {tag:tags.keyword,color:'var(--ops-blue)',fontWeight:'700'},
    {tag:tags.variableName,color:'var(--teal)',fontWeight:'600'},
    {tag:tags.propertyName,color:'var(--ops-blue)'},
    {tag:tags.string,color:'var(--ops-success)'},
    {tag:[tags.number,tags.atom],color:'var(--ops-violet)'},
    {tag:tags.comment,color:'var(--muted)',fontStyle:'italic'}
  ]);

  class RunMarker extends GutterMarker {
    toDOM() {
      const icon = document.createElement('span');
      icon.textContent = '▶';
      icon.title = '运行当前请求';
      return icon;
    }
  }
  const marker = new RunMarker();
  const isHeader = (editor,line) => /^\s*(GET|POST|PUT|HEAD)\s+\S+/i.test(editor.state.doc.lineAt(line.from).text);
  const actions = gutter({
    class:'cm-run-request',
    lineMarker:(editor,line) => isHeader(editor,line) ? marker : null,
    domEventHandlers:{mousedown(editor,line,event) {
      if (!isHeader(editor,line) || event.button !== 0) return false;
      editor.dispatch({selection:{anchor:line.from}});
      run(true);
      return true;
    }}
  });

  function keydown(event) {
    if (event.isComposing || !(event.metaKey || event.ctrlKey)) return false;
    if (event.key === 'Enter') {
      if (!event.repeat) run(event.shiftKey);
      return true;
    }
    if (event.shiftKey && event.key.toLowerCase() === 'f') {
      if (!event.repeat) format();
      return true;
    }
    return false;
  }

  export function requests(current) {
    closeCompletion(view);
    return prepareRequests(view.state.doc.toString(),view.state.selection.main,current);
  }
  export function complete() {
    view.focus();
    startCompletion(view);
  }
  export function format() {
    closeCompletion(view);
    report('');
    try {
      const {doc,selection} = view.state;
      const edits = formatRequests(doc.toString(),selection.main);
      const changes = view.state.changes(edits);
      const {from,to,head,empty} = selection.main;
      const block = edits.find(edit => edit.from <= head && head <= edit.to);
      const anchor = block ? changes.mapPos(block.from,-1) : changes.mapPos(head);
      view.dispatch({
        changes, annotations:isolateHistory.of('full'), scrollIntoView:true,
        selection:empty ? {anchor} : {anchor:changes.mapPos(from,-1),head:changes.mapPos(to,1)}
      });
      view.focus();
    } catch (e) { report(e.message); }
  }
  export function append(text,replace) {
    closeCompletion(view);
    const from = replace ? 0 : view.state.doc.length;
    const gap = from ? '\n\n' : '';
    view.dispatch({
      changes:{from,to:view.state.doc.length,insert:gap+text},
      selection:{anchor:from+gap.length,head:from+gap.length+text.length},
      annotations:isolateHistory.of('full'),scrollIntoView:true
    });
    view.focus();
  }

  onMount(() => {
    const state = EditorState.create({
      doc:value, selection:{anchor:range.anchor,head:range.head},
      extensions:[
        minimalSetup, lineNumbers(), actions, highlightActiveLineGutter(), highlightActiveLine(),
        bracketMatching(), language, syntaxHighlighting(colors), EditorView.lineWrapping,
        placeholder('GET /_cluster/health\n\nPOST /orders/_search\n{\n  "query": { "match_all": {} }\n}'),
        EditorView.contentAttributes.of({'aria-label':'ES 请求编辑器',spellcheck:'false'}),
        Prec.highest(EditorView.domEventHandlers({keydown})),
        autocompletion({
          override:[ctx => requestSuggestions(ctx.state.doc.toString(),ctx.pos,ctx.explicit,resources,loadFields)],
          activateOnCompletion:option => option.type === 'keyword',
          maxRenderedOptions:40
        }),
        keymap.of([{key:'Tab',run:acceptCompletion},indentWithTab]),
        EditorView.updateListener.of(update => {
          if (update.docChanged) {
            value = update.state.doc.toString();
            report('');
          }
          if (update.selectionSet || update.docChanged) range = update.state.selection.main;
        })
      ]
    });
    view = new EditorView({parent:host,state});
    return () => { view.destroy(); view = null; };
  });
</script>

<div class="request-editor" bind:this={host}></div>

<style>
  .request-editor { flex:1; min-height:160px; min-width:0; overflow:hidden; background:var(--bg-input); }
  .request-editor :global(.cm-editor) { height:100%; outline:none; color:var(--ink); }
  .request-editor :global(.cm-scroller) { font:13px/1.8 var(--mono); }
  .request-editor :global(.cm-content) { padding:10px 0; }
  .request-editor :global(.cm-line) { padding-inline:10px; }
  .request-editor :global(.cm-gutters) { background:var(--bg-tertiary); border-color:var(--line); color:var(--muted); }
  .request-editor :global(.cm-lineNumbers .cm-gutterElement) { min-width:34px; padding-right:6px; font-size:12px; }
  .request-editor :global(.cm-run-request) { width:23px; }
  .request-editor :global(.cm-run-request .cm-gutterElement) { text-align:center; color:var(--teal); font-size:11px; cursor:pointer; }
  .request-editor :global(.cm-run-request .cm-gutterElement:hover) { color:var(--bg-input); background:var(--teal); }
  .request-editor :global(.cm-activeLine),.request-editor :global(.cm-activeLineGutter) { background:var(--accent-subtle); }
  .request-editor :global(.cm-cursor) { border-left-color:var(--ink); }
  .request-editor :global(.cm-editor .cm-selectionBackground),.request-editor :global(.cm-editor.cm-focused .cm-selectionBackground) { background:color-mix(in srgb,var(--ops-blue) 24%,transparent); }
  .request-editor :global(.cm-tooltip) { background:var(--bg-elevated); color:var(--ink); border:1px solid var(--line); border-radius:5px; box-shadow:0 6px 18px #0002; }
  .request-editor :global(.cm-tooltip-autocomplete > ul) { font:12px/1.9 var(--mono); max-height:180px; }
  .request-editor :global(.cm-tooltip-autocomplete ul li[aria-selected]) { background:var(--teal); color:var(--bg-input); }
  .request-editor :global(.cm-completionDetail) { margin-inline:14px 5px; font:11px system-ui; opacity:.8; }
</style>
