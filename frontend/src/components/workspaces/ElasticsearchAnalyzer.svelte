<script>
  import Dialog from '../ui/Dialog.svelte';
  export let sessionId;
  export let index;
  export let fields;

  let mode = '';
  let analyzer = 'standard';
  let field = '';
  let text = '';
  let busy = false;
  let tokens = null;
  let error = '';
  let visible = 80;
  $: candidates = fields.filter(f => ['keyword', 'text', 'match_only_text', 'search_as_you_type'].includes(f.type));
  $: request = JSON.stringify({ text, ...(mode === 'field' ? { field } : mode === 'analyzer' ? { analyzer: analyzer.trim() } : {}) });
  $: if (request) { tokens = null; error = ''; }

  function open() {
    field = field || candidates[0]?.name || '';
    mode = 'default';
  }

  async function run() {
    if (busy || !text.trim()) return;
    const body = request;
    error = '';
    tokens = null;
    visible = 80;
    if (new TextEncoder().encode(text).length > 16384) { error = '测试文本不能超过 16 KiB'; return; }
    busy = true;
    try {
      const response = await window.wailsBindings.ExecuteNativeDatabaseQuery(sessionId, 'analyze', index, body);
      const data = JSON.parse(response.content);
      if (!Array.isArray(data.tokens)) throw new Error('未返回词元列表');
      if (body === request) tokens = data.tokens;
    } catch (e) { if (body === request) error = '分词失败 · ' + (e.message || e); }
    finally { busy = false; }
  }
</script>

<button on:click={open}>分词测试</button>
{#if mode}
  <Dialog isOpen size="lg" title={'分词测试 · ' + index} onClose={() => mode = ''}>
    <div class="db-form">
      <div class="db-row">
        <select aria-label="分词方式" bind:value={mode} disabled={busy}>
          <option value="default">索引默认</option>
          <option value="field" disabled={!candidates.length}>按映射字段</option>
          <option value="analyzer">指定分析器</option>
        </select>
        {#if mode === 'field'}
          <select class="db-grow" aria-label="分析字段" bind:value={field} disabled={busy}>
            {#each candidates as f}<option value={f.name}>{f.name} · {f.type}</option>{/each}
          </select>
        {:else if mode === 'analyzer'}
          <input class="db-grow" aria-label="分析器名称" bind:value={analyzer} placeholder="standard 或索引自定义分析器" disabled={busy} />
        {/if}
        <button class="db-primary db-end" disabled={busy || !text.trim() || (mode === 'analyzer' && !analyzer.trim()) || (mode === 'field' && !field)}
          on:click={run}>{busy ? '分析中…' : '开始分词'}</button>
      </div>
      <textarea rows="4" aria-label="测试文本" bind:value={text} disabled={busy} placeholder="输入要发送至当前索引的测试文本，最多 16 KiB"></textarea>
      {#if error}<div class="db-note" role="alert">{error}</div>{/if}
      {#if tokens}
        <strong>{tokens.length} 个词元</strong>
        {#if tokens.length}
          <div class="tokens">
            <table class="db-table">
              <thead><tr><th>词元</th><th>位置</th><th>字符区间</th><th>类型</th></tr></thead>
              <tbody>
                {#each tokens.slice(0, visible) as token}
                  <tr><td><code>{token.token}</code></td><td>{token.position}</td><td>[{token.start_offset}, {token.end_offset})</td><td>{token.type}</td></tr>
                {/each}
              </tbody>
            </table>
          </div>
          {#if tokens.length > visible}<button on:click={() => visible += 80}>查看更多词元</button>{/if}
        {/if}
      {/if}
    </div>
  </Dialog>
{/if}

<style>
  .tokens { max-height: 350px; overflow: auto; }
  table { width: 100%; font-size: 12px; text-align: left; }
  th { position: sticky; top: 0; background: var(--bg-tertiary); }
  td, th { padding: 8px; overflow-wrap: anywhere; }
  tr { border-bottom: 1px solid var(--line); }
  code { color: var(--teal); }
</style>
