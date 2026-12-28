<script>
  import EditorPane from './ui/EditorPane.svelte';
  import { onMount } from 'svelte';
  import { minimalSetup } from 'codemirror';
  import { EditorState, Prec } from '@codemirror/state';
  import { EditorView, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter, placeholder } from '@codemirror/view';
  import { indentWithTab, isolateHistory } from '@codemirror/commands';
  import { bracketMatching, HighlightStyle, syntaxHighlighting } from '@codemirror/language';
  import { keywordCompletionSource } from '@codemirror/lang-sql';
  import { acceptCompletion, autocompletion, closeCompletion, startCompletion } from '@codemirror/autocomplete';
  import { tags } from '@lezer/highlight';
  import { createQueryCompletions, formatQuery, queryDialect } from '../lib/queryEditor.js';
  import { editorSql } from '../lib/sqlBatch.js';

  export let value = '';
  export let sessionId;
  export let databaseType;
  export let databaseName;
  export let schemaName;
  export let tableName = '';
  export let tableColumns = [];
  export let run;
  export let runCurrent;
  export let focusOnMount = false;

  let host, view;
  let formatError = '';
  let formatting = false;
  const dialect = queryDialect(databaseType);
  const metadata = createQueryCompletions(window.wailsBindings, {
    sessionId, databaseType, databaseName, schemaName, tableName, tableColumns
  });
  const colors = HighlightStyle.define([
    { tag: tags.keyword, color: 'var(--ops-blue)', fontWeight: '600' },
    { tag: [tags.typeName, tags.standard(tags.name)], color: 'var(--ops-violet)' },
    { tag: tags.string, color: 'var(--accent-hover)' },
    { tag: [tags.number, tags.bool, tags.null], color: 'var(--ops-warn)' },
    { tag: tags.comment, color: 'var(--text-secondary)', fontStyle: 'italic' }
  ]);

  export function focus() { view?.focus(); }
  export function refreshMetadata() { metadata.clear(); }

  export function executionScope(current = false) {
    closeCompletion(view);
    const { doc, selection } = view.state;
    const { from, to, empty, head } = selection.main;
    if (current || !empty) focus();
    if (current) return { text: doc.toString(), cursor: head };
    return { text: editorSql(doc.toString(), from, to), selected: !empty };
  }

  export function complete() {
    focus();
    startCompletion(view);
  }

  export async function format() {
    if (!view || formatting) return;
    closeCompletion(view);
    const { doc, selection } = view.state;
    const range = selection.main;
    const from = range.empty ? 0 : range.from;
    const to = range.empty ? doc.length : range.to;
    const input = doc.sliceString(from, to);
    if (!input.trim()) return;
    formatError = '';
    formatting = true;
    try {
      const insert = await formatQuery(input, databaseType);
      if (!view || view.state.doc !== doc || !view.state.selection.eq(selection)) return;
      if (input !== insert) {
        view.dispatch({
          changes: { from, to, insert },
          selection: range.empty ? { anchor: Math.min(range.head, insert.length) } : { anchor: from, head: from + insert.length },
          annotations: isolateHistory.of('full'),
          scrollIntoView: true
        });
      }
      focus();
    } catch (error) {
      if (view?.state.doc === doc) formatError = '无法格式化，已保留原文。' + (error.message || error);
    } finally {
      formatting = false;
    }
  }

  function keydown(event) {
    if (event.isComposing || !(event.metaKey || event.ctrlKey)) return false;
    let action;
    if (event.key === 'Enter') action = event.shiftKey ? runCurrent : run;
    else if (event.shiftKey && event.key.toLowerCase() === 'f') action = format;
    if (!action) return false;
    if (!event.repeat) action();
    return true;
  }

  onMount(() => {
    const state = EditorState.create({
      doc: value,
      extensions: [
        minimalSetup, lineNumbers(), highlightActiveLineGutter(), highlightActiveLine(), bracketMatching(),
        dialect.extension, syntaxHighlighting(colors), placeholder('输入 SQL 语句'),
        EditorView.contentAttributes.of({ 'aria-label': 'SQL 语句', spellcheck: 'false' }),
        Prec.highest(EditorView.domEventHandlers({ keydown })),
        autocompletion({ override: [metadata.complete, keywordCompletionSource(dialect, true)], maxRenderedOptions: 40 }),
        keymap.of([{ key: 'Tab', run: acceptCompletion }, indentWithTab]),
        EditorView.updateListener.of(update => {
          if (update.docChanged) {
            value = update.state.doc.toString();
            formatError = '';
          }
        })
      ]
    });
    view = new EditorView({ parent: host, state });
    if (focusOnMount) focus();
    return () => {
      view.destroy();
      view = null;
    };
  });

  // 历史记录和助手都可以从面板外部替换草稿。
  $: if (view && value !== view.state.doc.toString()) {
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value }, selection: { anchor: 0 } });
  }
</script>

<EditorPane layoutKey={tableName ? 'tableSql' : 'querySql'} label="SQL 编辑器" height="clamp(150px, 29vh, 360px)" min={100} reserve={340}>
  <div class="sql-editor" bind:this={host}></div>
</EditorPane>
{#if formatError}<p role="alert">{formatError}</p>{/if}

<style>
  .sql-editor { height: 100%; overflow: hidden; border: 1px solid var(--border-primary); border-radius: 4px; background: var(--bg-input); }
  .sql-editor:focus-within { border-color: var(--accent-hover); }
  .sql-editor :global(.cm-editor) { height: 100%; color: var(--text-primary); outline: none; }
  .sql-editor :global(.cm-scroller) { font: 13px/1.65 ui-monospace, SFMono-Regular, Menlo, monospace; }
  .sql-editor :global(.cm-content) { padding-block: 8px; caret-color: var(--text-primary); }
  .sql-editor :global(.cm-line) { padding-inline: 12px; }
  .sql-editor :global(.cm-gutters) { color: var(--text-secondary); background: var(--bg-tertiary); border-color: var(--border-primary); }
  .sql-editor :global(.cm-lineNumbers .cm-gutterElement) { min-width: 42px; padding-right: 10px; font-size: 12px; }
  .sql-editor :global(.cm-activeLine), .sql-editor :global(.cm-activeLineGutter) { background: var(--accent-subtle); }
  .sql-editor :global(.cm-cursor) { border-left-color: var(--text-primary); }
  .sql-editor :global(.cm-editor .cm-selectionBackground), .sql-editor :global(.cm-editor.cm-focused .cm-selectionBackground) { background: color-mix(in srgb, var(--ops-blue) 26%, transparent); }
  .sql-editor :global(.cm-tooltip) { background: var(--bg-elevated); color: var(--text-primary); border: 1px solid var(--border-primary); border-radius: 5px; box-shadow: 0 6px 18px #0002; }
  .sql-editor :global(.cm-tooltip-autocomplete > ul) { font: 12px/1.8 ui-monospace, Menlo, monospace; max-height: 180px; }
  .sql-editor :global(.cm-tooltip-autocomplete ul li[aria-selected]) { background: var(--accent-hover); color: var(--bg-primary); }
  .sql-editor :global(.cm-completionDetail) { margin-inline: 16px 6px; font: 11px system-ui; opacity: .8; }
  p { margin: 4px 0; font-size: 12px; max-height: 60px; overflow: auto; color: var(--ops-alert); }
</style>
