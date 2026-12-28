<script>
  // 快速启动只读取资产摘要，连接和认证沿用工作台现有流程。
  import { resolveAssetDomain } from '../lib/assetDomain.js';
  export let assets;
  export let onConnect;
  export let onLocal;
  let query = '';
  $: hosts = assets.filter(asset => resolveAssetDomain(asset) === 'ssh');
  $: matches = hosts.filter(asset => [asset.name, asset.host, asset.group, asset.username, asset.user]
    .join(' ').toLowerCase().includes(query.trim().toLowerCase()));
</script>

<section aria-label="SSH 快速连接">
  <div class="start">
    <header>
      <svg width="42" height="42" viewBox="0 0 40 40" fill="none" aria-hidden="true">
        <rect x="1" y="1" width="38" height="38" rx="11" fill="var(--accent-subtle)" stroke="var(--accent-primary)" stroke-opacity=".35"/>
        <path d="M11 13l7 7-7 7m10-1h9" stroke="var(--accent-hover)" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/>
      </svg>
      <div><h2>SSH 工作台</h2><p>选择服务器，或打开本地终端</p></div>
      <button class="local" on:click={onLocal}>＋ 本地终端</button>
    </header>
    <div class="list">
      <div class="search">
        <input type="search" aria-label="快速查找服务器" placeholder="搜索名称、主机、用户或分组" bind:value={query}
          on:keydown={e => { if (e.key === 'Enter' && !e.isComposing && matches.length === 1) onConnect(matches[0]); }}/>
        <span>{matches.length} 台</span>
      </div>
      <div class="hosts">
        {#each matches as host (host.id)}
          <button class="host" on:click={() => onConnect(host)}>
            <span class="mark">SSH</span>
            <div><strong>{host.name}</strong><p>{host.username || host.user ? (host.username || host.user) + '@' : ''}{host.host}:{host.port || 22}</p></div>
            <span>{host.group || '默认分组'}</span><b>连接 ↗</b>
          </button>
        {:else}
          <p class="empty">{hosts.length ? '没有匹配的服务器' : '点击左侧连接栏的「＋」添加 SSH 服务器'}</p>
        {/each}
      </div>
    </div>
  </div>
</section>

<style>
  section { height:100%; min-height:0; overflow:auto; display:grid; place-items:center; color:var(--text-primary); font-size:13px; }
  .start { width:min(620px, 92%); padding-block:24px; min-width:0; }
  header,.search,.host { display:flex; align-items:center; gap:12px; }
  header { flex-wrap:wrap; margin-bottom:20px; }
  h2 { font-weight:650; font-size:20px; letter-spacing:-.4px; }
  p,span { color:var(--text-secondary); font-size:12px; }
  .local { margin-left:auto; padding:8px 13px; color:white; font-weight:600; border-radius:8px; background:var(--accent-primary); }
  .local:hover { background:var(--accent-hover); }
  .list { background:var(--glass-bg); backdrop-filter:blur(18px); border:1px solid var(--glass-border); border-radius:14px; overflow:hidden; }
  .search { padding:12px 16px; background:var(--accent-subtle); }
  .search input { min-width:0; flex:1; background:var(--bg-primary); padding:7px 10px; border-radius:7px; border:1px solid var(--border-primary); color:inherit; }
  .hosts { max-height:min(46vh,385px); overflow:auto; }
  .host { text-align:left; width:100%; padding:12px 16px; border-top:1px solid var(--border-primary); }
  .host:hover,.host:focus-visible { background:var(--bg-hover); }
  .host div { flex:1; min-width:0; }
  strong,.host p,span { display:block; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
  .host span { max-width:24%; }
  .mark,b { font-size:11px; color:var(--accent-hover); white-space:nowrap; }
  .mark { background:var(--accent-subtle); padding:4px 6px; border-radius:5px; font-weight:600; }
  .empty { padding:28px; text-align:center; }
</style>
