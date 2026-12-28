<script>
  import { onMount } from 'svelte';
  import { scriptDialects, preferredScriptDialect, createInsertScript, previewInsert } from '../lib/tableScript.js';
  import Dialog from './ui/Dialog.svelte';
  import TableFieldSelect from './TableFieldSelect.svelte';
  import { matchesTableField } from '../lib/tableQueryBuilder.js';
  import { assetsStore } from '../stores.js';
  import { databaseSidebarCategories } from '../lib/databaseObjectTree.js';
  import { databaseHasSchemas, initialDatabaseName, initialSchemaName, sqlDialect } from '../lib/jdbcProducts.js';
  import {
    maxRows, productOf, canTransferTo, transferScope, loadTransferTable, mappingSourceMetadata, loadSourceMetadata,
    autoMapping, selectColumns, compareRows, selectedChanges, keyColumn, binaryColumn
  } from '../lib/tableTransfer.js';

  export let task;
  export let onClose;
  export let onWritten;

  const api = window.wailsBindings;
  const { mode, dbConfig, sessionId, databaseName, schemaName, tableName, current } = task;
  const exporting = mode === 'export';
  const syncing = mode === 'sync';
  const title = exporting ? '导出数据' : syncing ? '跨库数据同步' : '导入数据';
  const steps = exporting ? ['选择数据', '预览与导出'] : ['选择数据', '字段映射', '比对与写入'];
  const label = (asset, db, schema, table) => [asset?.name, db, schema, table].filter(Boolean).join(' / ');
  const sourceLabel = label(dbConfig, databaseName, schemaName, tableName || '查询结果');
  const hint = value => value === null ? 'NULL' : value === '' ? '空字符串' : value;
  const actionLabel = { insert: '新增', update: '更新', skip: '跳过' };
  let step = 0;
  let busy = '';
  let error = '';
  let done = '';
  let submitted = false;
  let data;
  let fields = [];
  let mapping = [];
  let sourceMetadata = {};
  let targetSearch = '';
  $: mappingRows = fields.map((field, index) => ({ field, index }))
    .filter(({ field }) => matchesTableField(field.name, field.description, targetSearch));
  let plan;
  let target;
  let format = 'csv';
  let scriptTarget = { dialect: preferredScriptDialect(productOf(dbConfig)), namespace: '', table: tableName || '' };
  $: sqlExport = exporting && format === 'sql';
  $: example = sqlExport && step === 1 && data ? previewInsert(data, selectedColumns, scriptTarget) : null;
  let range = current?.columns?.length ? 'current' : 'all';
  let selectedColumns = [];
  let strategy = syncing ? 'insert' : 'append';
  let targetID = '';
  let databases = [], schemas = [], tables = [];
  let db = '', schema = '', table = '';
  let page = 0;
  let filter = '';
  const pageSize = 30;
  $: sessions = $assetsStore.filter(asset => asset.dbConnected && asset.dbSessionId && canTransferTo(productOf(asset)));
  $: destination = sessions.find(asset => asset.dbSessionId === targetID);
  $: targetLabel = syncing ? label(destination, db, schema, table) : sourceLabel;
  $: choices = plan?.rows.filter(row => row.action !== 'skip') || [];
  $: selectedCount = choices.filter(row => row.selected).length;
  $: visible = plan?.rows.filter(row => !filter || row.action === filter) || [];
  $: shown = visible.slice(page * pageSize, page * pageSize + pageSize);
  $: ready = syncing ? !!destination && !!table : exporting ? !sqlExport || !!scriptTarget.table.trim() : !!data;

  async function run(message, action) {
    if (busy) return;
    busy = message;
    error = '';
    try { await action(); }
    catch (cause) { error = cause?.message || String(cause); }
    finally { busy = ''; }
  }

  function sourceScope() {
    return transferScope(dbConfig, sessionId, databaseName, schemaName, tableName);
  }

  function loadTarget(id, database, schemaName) {
    return run('读取目标对象…', async () => {
      const asset = sessions.find(item => item.dbSessionId === id);
      targetID = id;
      table = '';
      tables = [];
      if (database === undefined) { databases = []; db = ''; }
      if (schemaName === undefined) { schemas = []; schema = ''; }
      if (!asset) return;
      const product = productOf(asset);
      if (database === undefined) {
        const initial = initialDatabaseName(product, asset.metadata?.database);
        databases = ['postgresql', 'kingbase', 'opengauss'].includes(sqlDialect(product))
          ? [initial].filter(Boolean) : (await api.ListDatabases(id) || []);
        db = databases.includes(initial) ? initial : databases[0] || '';
      } else db = database;
      if (!db) throw new Error('没有可写入的库，请指定连接的默认数据库');
      if (databaseHasSchemas(product)) {
        if (schemaName === undefined) {
          schemas = await api.ListDatabaseSchemas(id, db) || [];
          const initial = initialSchemaName(product) || 'public';
          schema = schemas.includes(initial) ? initial : schemas[0] || '';
        } else schema = schemaName;
        if (!schema) throw new Error('未找到目标 Schema');
      }
      tables = await api.ListDatabaseObjects(id, db, schema, databaseSidebarCategories(product)[0].types.filter(type => !type.startsWith('SYSTEM'))) || [];
      table = tables.includes(tableName) ? tableName : '';
      if (!tables.length) throw new Error('当前库没有可选表，请先创建目标表');
    });
  }

  onMount(() => {
    if (syncing) {
      const first = sessions.find(item => item.dbSessionId !== sessionId) || sessions[0];
      if (first) loadTarget(first.dbSessionId);
    }
  });

  function pickFile() {
    run('正在读取文件…', async () => {
      const result = await api.SelectTableImportFile();
      if (result) data = JSON.parse(result);
    });
  }

  function next() {
    run('正在读取数据…', async () => {
      const scope = tableName && !(exporting && range === 'current') ? sourceScope() : null;
      if (syncing) {
        target = transferScope(destination, targetID, db, schema, table);
        if (targetID === sessionId && target.table === scope.table && target.schema === scope.schema &&
            (target.database === scope.database || productOf(dbConfig) === 'duckdb')) {
          throw new Error('来源与目标为同一张表，请选择其他库或表。');
        }
      } else target = scope;
      if (syncing || exporting) data = range === 'current' ? current : await loadTransferTable(api, scope);
      if (data.rows.length > maxRows) throw new Error('一次最多传输 5,000 行，请缩小范围');
      if (exporting) {
        selectedColumns = data.columns.map((_, index) => index);
      } else {
        if (!data?.rows.length) throw new Error('来源没有可写入的记录');
        const meta = await api.GetTableSchemaInSchema(target.sessionId, target.database, target.schema, target.table);
        fields = meta.columns || [];
        if (!fields.length) throw new Error('无法读取目标字段，请检查权限');
        sourceMetadata = syncing ? await loadSourceMetadata(api, scope, data.columns)
          : mappingSourceMetadata(data.columns, fields);
        targetSearch = '';
        mapping = autoMapping(data.columns, fields);
        strategy = syncing ? 'insert' : 'append';
      }
      step = 1;
    });
  }

  function preview() {
    run('正在比对主键和字段值…', async () => {
      const existing = strategy === 'append' ? null : await loadTransferTable(api, target);
      plan = compareRows(data, fields, mapping, existing, strategy);
      submitted = false;
      page = 0;
      filter = '';
      step = 2;
    });
  }

  function save() {
    run(exporting ? '正在导出…' : '写入事务中，请稍候…', async () => {
      if (exporting) {
        const result = sqlExport ? { script: createInsertScript(data, selectedColumns, scriptTarget) }
          : selectColumns(data, [...selectedColumns].sort((a, b) => a - b));
        const path = await api.SaveTableExport(format, sqlExport ? scriptTarget.table : tableName || 'query', JSON.stringify(result));
        if (path) done = '已导出 ' + data.rows.length + ' 行到 ' + path;
      } else {
        if (syncing && !destination) throw new Error('目标连接已断开，请重新比对');
        const payload = selectedChanges(target, plan);
        submitted = true;
        const count = await api.ApplyTableRows(target.sessionId, JSON.stringify(payload));
        done = '已向 ' + targetLabel + ' 写入 ' + count + ' 行';
        if (!syncing) onWritten();
      }
    });
  }

  function toggleRows(checked) {
    for (const row of visible) if (row.action !== 'skip') row.selected = checked;
    plan = { ...plan };
  }

  function toggleRow(row) {
    row.selected = !row.selected;
    plan = { ...plan };
  }
</script>

<Dialog isOpen={true} {title} size="xl" onClose={() => { if (!busy) onClose(); }}>
  <div class="transfer">
    <div class="steps">
      {#each steps as text, i}<span class:active={i === step} class:past={i < step}>{i + 1}　{text}</span>{/each}
    </div>
    <div class="route">
      <strong>{mode === 'import' ? data?.name || '本地文件' : sourceLabel}</strong>
      <span aria-hidden="true">⟶</span>
      <strong>{exporting ? format.toUpperCase() + ' 文件' : targetLabel || '选择目标'}</strong>
    </div>
    {#if done}
      <p class="done" role="status">{done}</p>
    {:else}
      <fieldset disabled={!!busy}>
        {#if step === 0}
          {#if syncing}
            <div class="settings">
              <label>目标连接<select value={targetID} on:change={e => loadTarget(e.currentTarget.value)}>
                {#each sessions as asset}<option value={asset.dbSessionId}>{asset.name} · {productOf(asset)}</option>{/each}
              </select></label>
              <label>目标数据库<select value={db} on:change={e => loadTarget(targetID, e.currentTarget.value)}>
                {#each databases as item}<option>{item}</option>{/each}
              </select></label>
              {#if schemas.length}
                <label>目标 Schema<select value={schema} on:change={e => loadTarget(targetID, db, e.currentTarget.value)}>
                  {#each schemas as item}<option>{item}</option>{/each}
                </select></label>
              {/if}
              <label>目标表<select bind:value={table}><option value="">请选择已有表</option>
                {#each tables as item}<option>{item}</option>{/each}
              </select></label>
            </div>
            <p>从已连接的数据库中选择目标。按完整主键单向比对，保留目标独有行。两个表各限 5,000 行。</p>
            {#if !sessions.length}<p class="error">请先连接一个支持写入的目标库。</p>{/if}
          {:else if !exporting}
            <div class="line"><button type="button" on:click={pickFile}>选择 CSV 或 JSON 文件</button>
              {#if data}<strong>{data.name} · {data.rows.length} 行 · {data.columns.length} 列</strong>{/if}
            </div>
            <p>使用 UTF-8，单次最多 5,000 行、8 MiB。CSV 首行为列名，<code>\N</code> 表示 NULL，双反斜杠开头的文本会去掉首个反斜杠。JSON 使用字段一致的对象数组。</p>
          {:else}
            <div class="settings">
              <label>导出格式<select bind:value={format}><option value="csv">CSV · UTF-8 BOM</option><option value="json">JSON · 对象数组</option><option value="sql">SQL · INSERT 脚本</option></select></label>
              {#if sqlExport}
                <label>目标方言<select bind:value={scriptTarget.dialect}>
                  {#each Object.entries(scriptDialects) as [key, text]}<option value={key}>{text}</option>{/each}
                </select></label>
                <label>{scriptTarget.dialect === 'mysql' ? '数据库' : 'Schema'}<input type="text" placeholder="可选" bind:value={scriptTarget.namespace} /></label>
                <label>目标表名<input type="text" placeholder="填写目标表" bind:value={scriptTarget.table} /></label>
              {/if}
            </div>
            <p>{sqlExport ? '仅保存 INSERT 脚本，不连接目标库。非空值按文本生成，执行前请核对目标字段类型和主键冲突。' : format === 'csv' ? 'CSV 保留原文，打开不可信文件时请关闭电子表格的公式计算。' : '非空值按文本导出，保留长整数精度。'}</p>
          {/if}
          {#if syncing || exporting}
            <div class="line">
              <strong>来源范围</strong>
              {#if current?.columns?.length}<label><input type="radio" bind:group={range} value="current" />{current.name} · {current.rows.length} 行</label>{/if}
              {#if tableName}<label><input type="radio" bind:group={range} value="all" />整表 · 最多 5,000 行</label>{/if}
            </div>
          {/if}
        {:else if exporting}
          <div class="line"><strong>导出 {data.rows.length} 行 · 已选 {selectedColumns.length} 列</strong>
            <button type="button" on:click={() => selectedColumns = data.columns.map((_, i) => i)}>全选</button>
            <button type="button" on:click={() => selectedColumns = []}>清空</button>
          </div>
          <div class="scroll"><table><thead><tr>{#each data.columns as name, i}<th><label><input type="checkbox" value={i} bind:group={selectedColumns} /> {name}</label></th>{/each}</tr></thead>
            <tbody>{#each data.rows.slice(0, 8) as row}<tr>{#each row as value, i}<td class:muted={!selectedColumns.includes(i)}>{hint(value)}</td>{/each}</tr>{/each}</tbody>
          </table></div>
          {#if sqlExport}
            {#if example?.error}<p class="error" role="alert">{example.error}</p>
            {:else}<p>{scriptDialects[scriptTarget.dialect]} · 首行 SQL 预览 · 文件上限 8 MiB</p><pre>{example?.sql}</pre>{/if}
          {:else}<p>仅预览前 8 行。单次导出最多 8 MiB。</p>{/if}
        {:else if step === 1}
          <div class="line">
            <label>写入方式<select bind:value={strategy}>
              {#if !syncing}<option value="append">追加全部 · 不比对</option>{/if}
              <option value="insert">仅新增缺失行</option><option value="merge">新增并更新</option><option value="update">仅更新已有行</option>
            </select></label>
            <button type="button" title="重新匹配全部目标字段" on:click={() => mapping = autoMapping(data.columns, fields)}>按名称匹配</button>
            <span>已映射 {mapping.filter(i => i >= 0).length} / {fields.length} 列</span>
            {#if targetSearch.trim()}<span>显示 {mappingRows.length} 列，预览包含全部映射</span>{/if}
            <input class="target-search" type="search" placeholder="搜索目标字段名或说明" aria-label="搜索目标字段名或说明" bind:value={targetSearch} />
          </div>
          <div class="scroll"><table>
            <thead><tr><th>来源字段</th><th>首行样例</th><th></th><th>目标字段</th><th>类型</th></tr></thead>
            <tbody>{#each mappingRows as { field, index: i } (i)}
              <tr class:muted={mapping[i] < 0}>
                <td class="source-field">
                  <TableFieldSelect label={'映射到 ' + field.name} columns={data.columns} metadata={sourceMetadata}
                    value={data.columns[mapping[i]] ?? null} allowSkip disabled={binaryColumn(field.type)}
                    onSelect={name => mapping[i] = name === null ? -1 : data.columns.indexOf(name)} />
                </td>
                <td>{mapping[i] >= 0 ? hint(data.rows[0][mapping[i]]) : '—'}</td>
                <td class="arrow">→</td>
                <td><strong>{field.name}</strong> {#if keyColumn(field)}<b>主键</b>{:else if !field.nullable && !field.has_default} *{/if}
                  {#if field.description}<small title={field.description}>{field.description}</small>{/if}
                </td>
                <td>{field.type}{binaryColumn(field.type) ? ' · 不支持二进制' : ''}</td>
              </tr>
            {:else}
              <tr><td colspan="5" class="muted">没有匹配的目标字段</td></tr>
            {/each}</tbody>
          </table></div>
          <p>{strategy === 'append' ? '追加模式将尝试插入每行。自增主键可跳过，主键冲突会中止写入。' : '按目标主键比对，字段值按文本精确比较。不会删除任何行。'}</p>
        {:else}
          <div class="line">
            {#each [['', '全部'], ...Object.entries(actionLabel)] as [key, text]}
              <button type="button" class:current={filter === key} on:click={() => { filter = key; page = 0; }}>{text} {key ? plan.counts[key] : plan.rows.length}</button>
            {/each}
            <span>已选 {selectedCount} 行</span>
          </div>
          <div class="scroll"><table>
            <thead><tr><th><input aria-label="全选筛选结果" type="checkbox" checked={visible.some(r => r.selected) && visible.every(r => r.action === 'skip' || r.selected)} on:change={e => toggleRows(e.currentTarget.checked)} /></th>
              <th>源行</th><th>操作</th>{#each plan.columns as col}<th>{col} {#if plan.keys.includes(col)}<b>PK</b>{/if}</th>{/each}</tr></thead>
            <tbody>{#each shown as row}
              <tr class:muted={!row.selected}>
                <td><input type="checkbox" aria-label={'选中第 ' + row.number + ' 行'} disabled={row.action === 'skip'} checked={row.selected} on:change={() => toggleRow(row)} /></td>
                <td>{row.number}</td><td>{row.reason || actionLabel[row.action]}</td>
                {#each row.values as value, i}
                  <td title={row.before ? hint(row.before[i]) + ' → ' + hint(value) : hint(value)}>
                    {#if row.action === 'update' && row.before[i] !== value}<del>{hint(row.before[i])}</del> <b>→ {hint(value)}</b>{:else}{hint(value)}{/if}
                  </td>
                {/each}
              </tr>
            {:else}<tr><td colspan={plan.columns.length+3}>此分类下没有记录</td></tr>{/each}</tbody>
          </table></div>
          <div class="line">
            <button type="button" disabled={!page} on:click={() => page--}>上一页</button>
            <span>{page + 1} / {Math.max(1, Math.ceil(visible.length / pageSize))}</span>
            <button type="button" disabled={(page + 1) * pageSize >= visible.length} on:click={() => page++}>下一页</button>
          </div>
          <p>点击确认后写入目标表。单次请求限 3 MiB。失败时尝试回滚，非事务表可能保留部分改动。</p>
        {/if}
      </fieldset>
    {/if}
    {#if error}<p role="alert" class="error">{error}{submitted && step === 2 ? ' 请核对目标数据后返回上一步重新预览。' : ''}</p>{/if}
    <footer>
      <span role="status">{busy}</span>
      <button type="button" disabled={!!busy} on:click={onClose}>{done ? '完成' : '取消'}</button>
      {#if !done}
        {#if step > 0}<button type="button" disabled={!!busy} on:click={() => { error = ''; step--; }}>上一步</button>{/if}
        {#if step === 0}
          <button type="button" class="primary" disabled={!!busy || !ready} on:click={next}>{exporting ? '预览数据' : '下一步'}</button>
        {:else if !exporting && step === 1}
          <button type="button" class="primary" disabled={!!busy} on:click={preview}>预览变更</button>
        {:else}
          <button type="button" class="primary" disabled={!!busy || (exporting ? !selectedColumns.length || !!example?.error : !selectedCount || submitted)} on:click={save}>{exporting ? '保存文件' : '确认写入 ' + selectedCount + ' 行'}</button>
        {/if}
      {/if}
    </footer>
  </div>
</Dialog>

<style>
  .transfer { font-size: 12px; color: var(--text-primary); }
  .steps, footer, .route, .line, label { display: flex; align-items: center; gap: 8px; }
  .steps span { color: var(--text-secondary); flex: 1; border-bottom: 2px solid var(--border-primary); padding: 0 0 10px; }
  .steps .active, .steps .past { border-color: var(--accent-hover); }
  .steps .active, b, .arrow, .done { color: var(--accent-hover); font-weight: 650; }
  .route { background: var(--bg-secondary); border-radius: 5px; padding: 14px; margin: 16px 0; overflow-wrap: anywhere; }
  .route span { font-size: 18px; padding: 0 8px; color: var(--accent-hover); }
  .line { flex-wrap: wrap; margin: 12px 0; }
  fieldset { border: 0; margin: 0; padding: 0; min-width: 0; }
  .settings { display: grid; grid-template-columns: repeat(auto-fit,minmax(165px,1fr)); gap: 12px; }
  .settings label { display: grid; gap: 6px; min-width: 0; }
  p, .line span { color: var(--text-secondary); }
  p { margin: 12px 0; line-height: 1.6; overflow-wrap: anywhere; }
  .scroll { border: 1px solid var(--border-primary); border-radius: 5px; max-height: min(38vh, 420px); overflow: auto; }
  table { width: 100%; border-spacing: 0; }
  th, td { padding: 7px 12px; border-bottom: 1px solid var(--border-primary); white-space: nowrap; max-width: 265px; overflow: hidden; text-overflow: ellipsis; text-align: left; }
  th { position: sticky; top: 0; background: var(--bg-secondary); z-index: 1; font-weight: 600; }
  tr:hover, .current, button:hover:not(:disabled) { background: var(--accent-subtle); }
  .muted, del { color: var(--text-secondary); }
  .error { color: #ce5843; }
  pre { max-height: 95px; overflow: auto; padding: 10px; background: var(--bg-primary); border: 1px solid var(--border-primary); white-space: pre-wrap; overflow-wrap: anywhere; font: 12px/1.5 Menlo, monospace; }
  .settings input { width: 100%; }
  button, select, .settings input { padding: 6px 10px; border-radius: 5px; font: inherit; color: inherit; background: var(--bg-primary); border: 1px solid var(--border-primary); cursor: pointer; }
  .settings input { cursor: text; }
  select { min-width: 0; max-width: 100%; }
  .source-field { min-width: 190px; width: 30%; }
  td small { display: block; color: var(--text-secondary); font-size: 11px; overflow: hidden; text-overflow: ellipsis; }
  .target-search { margin-left: auto; width: min(220px, 100%); padding: 6px 8px; font: inherit; color: inherit; border: 1px solid var(--border-primary); border-radius: 5px; background: var(--bg-primary); }
  .target-search:focus { outline: 1px solid var(--accent-hover); }
  input, input[type=checkbox] { accent-color: var(--accent-hover); }
  button:disabled { opacity: .5; cursor: not-allowed; }
  footer { justify-content: flex-end; border-top: 1px solid var(--border-primary); margin-top: 18px; padding-top: 14px; }
  @media (max-height: 620px) {
    .route { margin: 6px 0; padding: 4px 0; }
    .steps span { padding-bottom: 4px; }
    footer { margin-top: 6px; padding-top: 8px; }
    .line, p { margin: 6px 0; }
    .scroll { max-height: max(115px, calc(90vh - 340px)); }
  }
  footer span { margin-right: auto; }
  button.primary, button.primary:hover { background: var(--accent-hover); border-color: var(--accent-hover); color: var(--bg-primary); }
  :is(button, select):focus-visible { outline: 2px solid var(--accent-hover); outline-offset: 1px; }
</style>
