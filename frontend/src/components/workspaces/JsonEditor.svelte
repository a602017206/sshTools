<script>
  import EditorPane from '../ui/EditorPane.svelte';
  import { onMount } from 'svelte';
  import { basicSetup } from 'codemirror';
  import { EditorView, keymap } from '@codemirror/view';
  import { EditorState, Prec } from '@codemirror/state';
  import { json, jsonParseLinter } from '@codemirror/lang-json';
  import { linter } from '@codemirror/lint';
  import { syntaxHighlighting, HighlightStyle } from '@codemirror/language';
  import { tags } from '@lezer/highlight';

  export let layoutKey;
  export let value = '';
  export let label = 'JSON';
  export let height = '180px';
  export let run = null;
  let host, view;
  const colors = HighlightStyle.define([
    { tag: tags.propertyName, color: 'var(--ops-blue)' },
    { tag: tags.string, color: 'var(--accent-hover)' },
    { tag: [tags.number, tags.bool, tags.null], color: 'var(--ops-violet)' }
  ]);
  const check = jsonParseLinter();
  function state(doc) {
    return EditorState.create({
      doc, extensions: [
        basicSetup, json(), syntaxHighlighting(colors),
        EditorView.contentAttributes.of({ 'aria-label': label }),
        EditorView.lineWrapping,
        linter(editor => editor.state.doc.length ? check(editor) : []),
        Prec.highest(keymap.of([{ key: 'Mod-Enter', run: () => {
          if (!run) return false;
          run();
          return true;
        } }])),
        EditorView.updateListener.of(update => {
          if (update.docChanged) value = update.state.doc.toString();
        })
      ]
    });
  }
  onMount(() => {
    view = new EditorView({ state: state(value), parent: host });
    return () => view.destroy();
  });
  // 外部切换对象时重置编辑历史，撤销不会带出另一份文档的内容。
  $: if (view && value !== view.state.doc.toString()) view.setState(state(value));
</script>
<EditorPane {layoutKey} {label} {height}>
  <div class="json-editor" bind:this={host}></div>
</EditorPane>

<style>
  div { height: 100%; overflow: hidden; border-radius: 7px; border: 1px solid var(--line); background: var(--bg-input); }
  div:focus-within { border-color: var(--focus-ring); }
  div :global(.cm-editor) { height: 100%; color: var(--ink); outline: none; }
  div :global(.cm-scroller) { font: 12px/1.7 var(--mono); }
  div :global(.cm-gutters) { background: var(--bg-tertiary); border-color: var(--line); color: var(--muted); }
  div :global(.cm-activeLine), div :global(.cm-activeLineGutter) { background: var(--bg-hover); }
  div :global(.cm-cursor) { border-left-color: var(--ink); }
  div :global(.cm-editor .cm-selectionBackground), div :global(.cm-editor.cm-focused .cm-selectionBackground) { background: var(--accent-glow); }
  div :global(.cm-line) { padding-inline: 10px; }
  div :global(.cm-tooltip), div :global(.cm-panels) { background: var(--bg-elevated); color: var(--ink); }
</style>
