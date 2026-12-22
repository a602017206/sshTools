<script>
  import { onDestroy, onMount } from 'svelte';
  import { databaseHasSchemas, initialDatabaseName } from '../lib/jdbcProducts.js';
  import { buildQualifiedTableName, buildTableBrowseSQL } from '../lib/tableQueryBuilder.js';
  import { databaseSidebarCategories } from '../lib/databaseObjectTree.js';
  import { assetSupportsJdbcSidebar } from '../lib/nativeDatabaseTypes.js';
  import { selectDatabaseNavigation } from '../stores.js';
  import { databaseSchemaMenuItems } from '../lib/databaseSchemaMenu.js';
  import { portalToBody, resolveContextMenuPoint } from '../lib/contextMenu.js';

  export let asset;

  let databases = [];
  let schemas = Object.create(null);
  let filter = '';
  let generation = 0;
  let objects = {};
  let expandedDatabases = new Set();
  let expandedSchemas = new Set();
  let expandedCategories = new Set();
  let loading = false;
  let errorMessage = '';
  let contextMenu = null;
  $: sessionId = asset?.dbSessionId;
  $: databaseType = String(asset?.metadata?.db_type || asset?.dbType || '').toLowerCase();
  $: currentDatabase = initialDatabaseName(databaseType, asset?.metadata?.database);
  $: hasSchemas = databaseHasSchemas(databaseType);
  $: search = filter.trim().toLowerCase();
  $: visibleDatabases = databases.filter(db => matches(db, search) ||
    (schemas[db] || ['']).some(schema => matches(schema, search) || categories.some(category =>
      objects[key(db, schema, category.id)]?.some(name => matches(name, search)))));
  $: categories = databaseSidebarCategories(databaseType);
  $: menuItems = databaseSchemaMenuItems();
  $: jdbcSidebar = assetSupportsJdbcSidebar(asset);

  const key = (...parts) => JSON.stringify(parts);
  const matches = (text, value) => text.toLowerCase().includes(value);

  function ensureWorkspace() {
    if (asset.dbConnected) {
      window.dispatchEvent(new CustomEvent('database:connect', { detail: { asset, openPanel: true } }));
    }
  }

  function openObject(databaseName, schemaName, tableName, category, structure = false) {
    const detail = { sessionId, databaseName, schemaName, tableName };
    selectDatabaseNavigation(sessionId, databaseName, schemaName);
    ensureWorkspace();
    if (category === 'views') {
      const fromSQL = buildQualifiedTableName({ databaseType, ...detail });
      detail.initialQuery = buildTableBrowseSQL({ databaseType, fromSQL });
      window.dispatchEvent(new CustomEvent('database:new-query', { detail }));
    } else {
      window.dispatchEvent(new CustomEvent(structure ? 'database:table-structure' : 'database:table-select', { detail }));
    }
  }

  async function loadDatabases() {
    if (!jdbcSidebar) {
      errorMessage = '该连接类型请双击打开专用工作区，不支持库列表展开';
      databases = [];
      return;
    }
    if (!sessionId || !window.wailsBindings) return;
    if (loading) return;
    generation++;
    schemas = Object.create(null);
    objects = {};
    expandedDatabases = new Set();
    expandedSchemas = new Set();
    expandedCategories = new Set();
    loading = true;
    errorMessage = '';
    try {
      const names = await window.wailsBindings.ListDatabases(sessionId) || [];
      databases = names.length ? names.slice().sort() : (currentDatabase ? [currentDatabase] : []);
    } catch (error) {
      databases = currentDatabase ? [currentDatabase] : [];
      errorMessage = currentDatabase ? '' : (error?.message || '加载数据库失败');
    } finally { loading = false; }
  }

  async function toggleDatabase(database) {
    const next = new Set(expandedDatabases);
    if (next.has(database)) { next.delete(database); expandedDatabases = next; return; }
    next.add(database);
    expandedDatabases = next;
    selectDatabaseNavigation(sessionId, database);
    if (hasSchemas && !schemas[database]) {
      const request = generation;
      try {
        const names = await window.wailsBindings.ListDatabaseSchemas(sessionId, database);
        if (generation !== request) return;
        schemas[database] = names?.length ? names : [''];
      } catch (error) {
        if (request === generation) errorMessage = error?.message || String(error || '加载 Schema 失败');
      }
    }
  }

  async function toggleSchema(database, schema) {
    const nodeKey = key(database, schema);
    const next = new Set(expandedSchemas);
    next.has(nodeKey) ? next.delete(nodeKey) : next.add(nodeKey);
    expandedSchemas = next;
    selectDatabaseNavigation(sessionId, database, schema);
  }

  async function toggleCategory(database, schema, category) {
    const nodeKey = key(database, schema, category.id);
    const next = new Set(expandedCategories);
    if (next.has(nodeKey)) { next.delete(nodeKey); expandedCategories = next; return; }
    next.add(nodeKey); expandedCategories = next;
    selectDatabaseNavigation(sessionId, database, schema);
    if (objects[nodeKey]) return;
    const request = generation;
    try {
      const names = category.types
        ? await window.wailsBindings.ListDatabaseObjects(sessionId, database, schema, category.types)
        : await window.wailsBindings.ListDatabaseRoutines(sessionId, database, schema, category.functions);
      if (generation === request) objects = { ...objects, [nodeKey]: names || [] };
    } catch (error) {
      if (request === generation) errorMessage = error?.message || String(error || `加载${category.label}失败`);
    }
  }

  function closeContextMenu() {
    contextMenu = null;
  }

  function openNodeMenu(event, databaseName, schemaName = '') {
    event.preventDefault();
    event.stopPropagation();
    selectDatabaseNavigation(sessionId, databaseName, schemaName);
    contextMenu = {
      databaseName,
      schemaName,
      ...resolveContextMenuPoint(event, { menuWidth: 200, menuHeight: 168 })
    };
  }

  function handleMenuAction(item) {
    const target = contextMenu;
    closeContextMenu();
    if (!target || !item?.id) return;
    if (item.id === 'new-query') {
      ensureWorkspace();
      window.dispatchEvent(new CustomEvent('database:new-query', {
        detail: { sessionId, databaseName: target.databaseName, schemaName: target.schemaName, initialQuery: '' }
      }));
      return;
    }
    if (item.id === 'refresh') {
      loadDatabases();
      return;
    }
    if (item.id === 'disconnect') {
      window.dispatchEvent(new CustomEvent('database:disconnect', { detail: { asset } }));
      return;
    }
    if (item.id === 'run-sql-file') {
      runSQLFile(target.databaseName, target.schemaName);
    }
  }

  async function runSQLFile(databaseName, schemaName) {
    const api = window.wailsBindings || {};
    if (typeof api.SelectSQLFile !== 'function' || typeof api.StartSQLFile !== 'function') {
      errorMessage = '运行 SQL 文件不可用';
      return;
    }
    try {
      const path = await api.SelectSQLFile();
      if (!path) return;
      await api.StartSQLFile(sessionId, path, databaseName || '', schemaName || '');
    } catch (error) {
      errorMessage = error?.message || String(error || '运行 SQL 文件失败');
    }
  }

  function handleDocumentClick() {
    closeContextMenu();
  }

  onMount(loadDatabases);
  onDestroy(closeContextMenu);
</script>

<svelte:window on:click={handleDocumentClick} on:contextmenu={closeContextMenu} />

<div class="database-sidebar-tree" role="group" aria-label="数据库对象" on:contextmenu|stopPropagation>
  <div class="database-sidebar-tree__header">
    <input type="search" bind:value={filter} placeholder="筛选库和已加载对象" aria-label="筛选库和已加载对象" />
    <button type="button" on:click={loadDatabases} disabled={loading}>刷新</button>
  </div>
  {#if loading}<div class="database-sidebar-tree__hint">加载中...</div>
  {:else if errorMessage}<div class="database-sidebar-tree__error">{errorMessage}</div>
  {:else}
    {#each visibleDatabases as database}
      {@const dbOpen = expandedDatabases.has(database)}
      <button type="button" class="database-sidebar-tree__row" aria-expanded={dbOpen} on:click={() => toggleDatabase(database)} on:contextmenu={event => openNodeMenu(event, database)}>{dbOpen ? '⌄' : '›'} ▱ {database}</button>
      {#if dbOpen}
        {#each hasSchemas ? schemas[database] || [] : [''] as schema}
          {@const schemaOpen = !hasSchemas || expandedSchemas.has(key(database, schema))}
          {#if hasSchemas}
            <button type="button" class="database-sidebar-tree__row database-sidebar-tree__indent" aria-expanded={schemaOpen} on:click={() => toggleSchema(database, schema)} on:contextmenu={event => openNodeMenu(event, database, schema)}>{schemaOpen ? '⌄' : '›'} ▱ {schema || '默认 Schema'}</button>
          {/if}
          {#if schemaOpen}
            {#each categories as category}
              {@const nodeKey = key(database, schema, category.id)}
              {@const expanded = expandedCategories.has(nodeKey)}
              {@const names = objects[nodeKey]}
              <button type="button" class="database-sidebar-tree__row" style:padding-left={hasSchemas ? '32px' : '18px'} aria-expanded={expanded} on:click={() => toggleCategory(database, schema, category)}>
                {expanded ? '⌄' : '›'} {category.icon} {category.label}
                {#if names}<small>{names.length}</small>{/if}
              </button>
              {#if expanded}
                {#each (names || []).filter(name => matches(database, search) || matches(schema, search) || matches(name, search)) as name}
                  <div class="object" style:padding-left={hasSchemas ? '46px' : '32px'}>
                    {#if category.types}
                      <button type="button" class="database-sidebar-tree__row" title={category.id === 'views' ? '双击生成查询' : '双击打开表数据'}
                        on:dblclick|stopPropagation={() => openObject(database, schema, name, category.id)}
                        on:keydown={event => event.key === 'Enter' && openObject(database, schema, name, category.id)}>{name}</button>
                      {#if category.id === 'tables'}
                        <button type="button" class="structure" title={'查看 ' + name + ' 表结构'} on:click={() => openObject(database, schema, name, category.id, true)}>结构</button>
                      {/if}
                    {:else}<span>{name}</span>{/if}
                  </div>
                {:else}
                  <div class="database-sidebar-tree__hint">{!names ? '加载中…' : names.length ? '无匹配对象' : '暂无对象'}</div>
                {/each}
              {/if}
            {/each}
          {/if}
        {/each}
      {/if}
    {:else}
      <div class="database-sidebar-tree__hint">{search ? '没有匹配的库或已加载对象' : '暂无数据库'}</div>
    {/each}
  {/if}
</div>

{#if contextMenu}
  <div class="database-sidebar-tree__menu" style={`left:${contextMenu.x}px; top:${contextMenu.y}px;`} use:portalToBody role="menu" tabindex="-1" on:keydown={event => event.key === 'Escape' && closeContextMenu()}>
    {#each menuItems as item}
      <button type="button" class:database-sidebar-tree__menu-danger={item.danger} on:click={() => handleMenuAction(item)}>{item.label}</button>
    {/each}
  </div>
{/if}

<style>
  .database-sidebar-tree { font-size: 12px; color: var(--text-primary); }
  .database-sidebar-tree__header { display:flex; justify-content:space-between; padding:6px 8px; color:var(--text-secondary); }
  .database-sidebar-tree__header button { border:0; background:transparent; color:inherit; cursor:pointer; }
  .database-sidebar-tree__row { display:block; width:100%; border:0; background:transparent; color:inherit; text-align:left; padding:4px 6px; border-radius:4px; cursor:pointer; }
  .database-sidebar-tree__row:hover { background:var(--bg-secondary); }
  .database-sidebar-tree__indent { padding-left:18px; }
  .database-sidebar-tree__header input { min-width:0; width:100%; border:1px solid var(--border-primary); border-radius:5px; padding:4px 6px; color:inherit; background:var(--bg-primary); }
  .database-sidebar-tree__header button, .structure { flex-shrink:0; padding-left:6px; }
  .database-sidebar-tree__row, .object span { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  small { color:var(--text-secondary); padding-left:6px; }
  .object { display:flex; align-items:center; min-width:0; }
  .structure { border:0; background:none; color:var(--text-secondary); font-size:11px; cursor:pointer; padding-right:5px; }
  .structure:hover { color:var(--accent-color, #3684bf); }
  .database-sidebar-tree__hint, .database-sidebar-tree__error { padding:6px 8px; color:var(--text-secondary); }
  .database-sidebar-tree__error { color:#dc2626; }
  .database-sidebar-tree__menu { position:fixed; z-index:130; min-width:184px; padding:6px; border-radius:12px; border:1px solid var(--glass-border); background: var(--bg-primary); box-shadow: 0 12px 32px rgba(0,0,0,.18); }
  .database-sidebar-tree__menu button { display:block; width:100%; text-align:left; border:0; background:transparent; color:inherit; padding:7px 10px; border-radius:8px; font-size:12px; cursor:pointer; }
  .database-sidebar-tree__menu button:hover { background: var(--bg-secondary); }
  .database-sidebar-tree__menu-danger { color:#dc2626; }
</style>
