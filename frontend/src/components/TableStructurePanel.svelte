<script>
  import { createEventDispatcher } from 'svelte';
  import { sqlDialect, isAnalyticalDatabase, isFileDatabase } from '../lib/jdbcProducts.js';
  import { buildCreateTableSQL } from '../lib/tableDefinitionSQL.js';
  import { buildAlterTableStatements } from '../lib/tableAlterSQL.js';
  import { columnTypeOptions } from '../lib/columnTypeOptions.js';
  import { canSetLength, hydrateFields, validateDesign, columnComments, guardedMySQLFields, primaryConstraintSQL } from '../lib/tableDesign.js';
  import { transferScope } from '../lib/tableTransfer.js';
  import { indexListSQL } from '../lib/tableIndexes.js';
  import Dialog from './ui/Dialog.svelte';
  import TableIndexPanel from './TableIndexPanel.svelte';

  export let sessionId = null;
  export let dbConfig = null;
  export let databaseName = '';
  export let schemaName = '';
  export let tableName = '';
  export let mode = 'design';

  const dispatch = createEventDispatcher();
  let currentDDL = '';
  let isLoading = false;
  let isSaving = false;
  let needsReload = false;
  let errorMessage = '';
  let successMessage = '';
  let copied = false;
  let loadedRequest = '';
  let draftTableName = '';
  let fieldDrafts = [];
  let originalFields = [];
  let tab = 'fields';
  let confirm = '';
  let search = '';

  $: product = dbConfig?.metadata?.db_type || dbConfig?.dbType || '';
  $: databaseType = sqlDialect(product);
  $: local = isFileDatabase(product);
  $: isCreateMode = mode === 'create';
  $: supportsCreate = !isAnalyticalDatabase(product) && ['mysql', 'postgresql', 'kingbase', 'opengauss', 'oracle', 'sqlite', 'duckdb'].includes(databaseType);
  $: scope = { databaseType: product, databaseName, schemaName, tableName };
  $: indexSupport = !!indexListSQL(scope);
  $: requestKey = JSON.stringify([sessionId, databaseName, schemaName, tableName, mode]);
  $: if (requestKey !== loadedRequest) {
    loadedRequest = requestKey;
    tab = 'fields';
    reset();
  }
  $: busy = isLoading || isSaving;
  $: fieldsReadOnly = !supportsCreate || busy || needsReload;
  $: validation = supportsCreate && !busy ? validateDesign(draftTableName, fieldDrafts, originalFields, databaseType) : '';
  $: createSQL = isCreateMode ? buildCreateTableSQL({ databaseType, databaseName, schemaName, tableName: draftTableName, fields: fieldDrafts }) : '';
  $: statements = !supportsCreate || validation ? [] : isCreateMode
    ? [createSQL, ...columnComments({ databaseType, databaseName, schemaName, tableName: draftTableName.trim() }, fieldDrafts)].filter(Boolean)
    : buildAlterTableStatements({ databaseType, databaseName, schemaName, tableName, originalFields, fields: fieldDrafts });
  $: changed = isCreateMode || JSON.stringify(fieldDrafts) !== JSON.stringify(originalFields);
  $: displayedDDL = validation || (statements.length ? statements.join('\n\n') : currentDDL);
  $: destructive = statements.some(sql => /\bDROP (?:COLUMN|PRIMARY KEY|CONSTRAINT)\b/i.test(sql));
  $: identityIndex = fieldDrafts.findIndex(field => field.autoIncrement);
  $: firstPrimary = fieldDrafts.findIndex(field => field.primary);
  $: primaryCount = fieldDrafts.filter(field => field.primary).length;
  $: shown = fieldDrafts.map((field, i) => ({ field, i })).filter(({field}) =>
    [field.name, field.type, field.comment].some(text => text.toLowerCase().includes(search.toLowerCase().trim())));

  function newField(name = '') {
    return { _originalName: '', name, type: name === 'id' ? (databaseType === 'sqlite' ? 'INTEGER' : 'BIGINT') : databaseType === 'sqlite' ? 'TEXT' : 'VARCHAR',
      length: name === 'id' || local ? '' : '255', nullable: name !== 'id', primary: name === 'id', defaultValue: '', comment: '' };
  }

  function reset() {
    isLoading = false;
    confirm = '';
    search = '';
    errorMessage = '';
    currentDDL = '';
    needsReload = false;
    draftTableName = tableName || 'new_table';
    fieldDrafts = [];
    originalFields = [];
    if (isCreateMode) {
      fieldDrafts = [newField('id'), newField('name'), { ...newField('created_at'), type: 'TIMESTAMP', length: '' }];
    } else if (sessionId && tableName) loadDDL(loadedRequest);
  }

  async function loadDDL(request) {
    isLoading = true;
    try {
      transferScope(dbConfig, sessionId, databaseName, schemaName, tableName);
      const api = window.wailsBindings;
      const schema = await api.GetTableSchemaInSchema(sessionId, databaseName, schemaName, tableName);
      if (request !== loadedRequest) return;
      if (!schema?.columns?.length) throw new Error('没有可用字段，请检查目标表和访问权限');
      let fields = hydrateFields(schema.columns, databaseType);
      const constraintQuery = primaryConstraintSQL({ databaseType, databaseName, schemaName, tableName });
      if (constraintQuery && fields.some(field => field.primary)) {
        try {
          const result = JSON.parse(await api.ExecuteDatabaseQuery(sessionId, constraintQuery));
          if (result.rows?.length === 1) for (const field of fields) if (field.primary) field.constraintName = result.rows[0][0];
        } catch { /* 缺少系统目录权限时仍可编辑非主键字段。 */ }
        if (request !== loadedRequest) return;
      }
      try {
        const ddl = schemaName
          ? await api.GetTableDDLInSchema(sessionId, databaseName, schemaName, tableName)
          : await api.GetTableDDL(sessionId, databaseName, tableName);
        if (request === loadedRequest) currentDDL = ddl?.ddl || '';
      } catch (cause) {
        if (request === loadedRequest) errorMessage = '读取 DDL 失败 · ' + (cause?.message || cause);
      }
      if (request !== loadedRequest) return;
      if (databaseType === 'mysql') fields = guardedMySQLFields(fields, currentDDL);
      originalFields = fields;
      fieldDrafts = fields.map(field => ({ ...field }));
    } catch (error) {
      if (request !== loadedRequest) return;
      needsReload = !originalFields.length;
      errorMessage = '读取表结构失败 · ' + (error?.message || error);
    } finally { if (request === loadedRequest) isLoading = false; }
  }

  function updateField(index, patch) {
    successMessage = '';
    fieldDrafts = fieldDrafts.map((field, i) => i === index ? { ...field, ...patch } : field);
  }

  function changeType(i, type) {
    updateField(i, { type, length: canSetLength(databaseType, type) ? fieldDrafts[i].length : '' });
  }

  function move(i, by) {
    const fields = [...fieldDrafts];
    fields.splice(i + by, 0, ...fields.splice(i, 1));
    fieldDrafts = fields;
  }

  function notifyChanged() {
    window.dispatchEvent(new CustomEvent('database:structure-changed', { detail: { sessionId, databaseName, schemaName, tableName } }));
  }

  function showCreatedTable() {
    tableName = draftTableName.trim();
    mode = 'design';
    dispatch('created', tableName);
  }

  async function save() {
    if (fieldsReadOnly || validation || !statements.length) return;
    const batch = [...statements];
    errorMessage = '';
    successMessage = '';
    confirm = '';
    isSaving = true;
    let applied = 0;
    try {
      transferScope(dbConfig, sessionId, databaseName, schemaName, draftTableName);
      for (const sql of batch) {
        await window.wailsBindings.ExecuteDatabaseQuery(sessionId, sql);
        applied++;
      }
      successMessage = '已执行 ' + applied + ' 条语句';
      if (isCreateMode) {
        showCreatedTable();
      } else reset();
      notifyChanged();
    } catch (cause) {
      errorMessage = '已完成 ' + applied + ' / ' + batch.length + ' 条。' + (cause?.message || cause);
      needsReload = applied > 0;
      if (needsReload) {
        if (isCreateMode) {
          showCreatedTable();
          successMessage = '表已创建，后续语句未全部完成。' + (cause?.message || cause);
        }
        notifyChanged();
      }
    } finally { isSaving = false; }
  }

  async function copyDDL() {
    try {
      await navigator.clipboard.writeText(displayedDDL);
      copied = true;
      setTimeout(() => copied = false, 1600);
    } catch { errorMessage = '复制失败，请手动选择 SQL 复制'; }
  }
</script>

<section class="table-designer" aria-label={isCreateMode ? '新建表' : '设计表'}>
  <header>
    <div class="location">
      <small>{[dbConfig?.name || product, databaseName, schemaName].filter(Boolean).join(' / ')}</small>
      {#if isCreateMode}<input aria-label="表名" bind:value={draftTableName} disabled={fieldsReadOnly} placeholder="表名" />{:else}<h2>{tableName}</h2>{/if}
    </div>
    <nav>
      <button type="button" class:active={tab === 'fields'} on:click={() => tab = 'fields'}>字段 <small>{fieldDrafts.length}</small></button>
      {#if indexSupport}
        <button type="button" class:active={tab === 'indexes'} disabled={changed || busy || needsReload}
          title={changed ? '保存字段后可管理索引' : '索引管理'} on:click={() => tab = 'indexes'}>索引</button>
      {/if}
      <button type="button" class:active={tab === 'ddl'} on:click={() => tab = 'ddl'}>SQL 预览</button>
    </nav>
    {#if tab !== 'indexes'}
      <div class="actions">
        <button type="button" disabled={busy} on:click={() => { successMessage = ''; if (changed && !needsReload) confirm = 'reset'; else reset(); }}>{changed && !needsReload ? '还原' : '刷新'}</button>
        <button type="button" disabled={!displayedDDL || !!validation} on:click={copyDDL}>{copied ? '已复制' : '复制 DDL'}</button>
        {#if supportsCreate}<button type="button" class="primary" disabled={fieldsReadOnly || !statements.length || !!validation} on:click={() => confirm = 'save'}>{isSaving ? '保存中…' : '保存'}</button>{/if}
      </div>
    {/if}
  </header>

  {#if errorMessage}<p class="notice error" role="alert">{errorMessage}{needsReload ? ' 请刷新后再操作。' : ''}</p>{/if}
  {#if successMessage}<p class="notice" role="status">{successMessage}</p>{/if}
  {#if !supportsCreate}<p class="notice">完整字段编辑当前仅支持 MySQL、PostgreSQL、人大金仓和 Oracle 兼容方言。当前表只读。</p>{/if}
  {#if validation && !needsReload}<p class="notice error" role="alert">{validation}</p>{/if}

  {#if tab === 'indexes'}
    <div class="index-area">
      <TableIndexPanel {scope} {dbConfig} {sessionId} columns={originalFields.map(field => field.name)} onChanged={() => { notifyChanged(); loadDDL(loadedRequest); }} />
    </div>
  {:else if tab === 'ddl'}
    <div class="ddl">
      <strong>{changed ? '待执行的 SQL' : '当前表定义'}</strong>
      <pre>{displayedDDL || (busy ? '正在读取…' : '暂无表定义')}</pre>
    </div>
  {:else}
    <div class="tools">
      {#if supportsCreate}<button type="button" disabled={fieldsReadOnly} on:click={() => { search = ''; fieldDrafts = [...fieldDrafts, newField()]; successMessage = ''; }}>＋ 添加字段</button>{/if}
      <span>主键 {primaryCount} 列</span>
      {#if isCreateMode && databaseType === 'mysql'}
        <label title="使用主键首列作为整数自增列">
          <input type="checkbox" checked={identityIndex >= 0} disabled={busy || firstPrimary < 0 && identityIndex < 0}
            on:change={e => updateField(identityIndex >= 0 ? identityIndex : firstPrimary, { autoIncrement: e.currentTarget.checked })} />
          自增主键 {fieldDrafts[identityIndex]?.name || ''}
        </label>
      {/if}
      <input type="search" bind:value={search} placeholder="查找字段、类型或注释" aria-label="查找设计字段" />
    </div>
    <div class="grid-wrap">
      <table><thead><tr><th>#</th><th>字段名</th><th>类型</th>{#if databaseType !== 'sqlite'}<th>长度 / 精度</th>{/if}<th>非空</th><th>主键</th><th>默认值 · SQL</th>{#if !local}<th>注释</th>{/if}<th></th></tr></thead>
        <tbody>
          {#each shown as {field, i}}
            {@const fixed = (local && !!field._originalName) || field.guarded}
            {@const locked = fieldsReadOnly || fixed}
            <tr title={field.guarded ? '原列有特殊属性或无法完整还原，请使用 SQL 编辑定义。改名需数据库支持 RENAME COLUMN。' : undefined} class:added={!field._originalName} class:changed={field._originalName && JSON.stringify(field) !== JSON.stringify(originalFields.find(item => item.name === field._originalName))}>
              <td>{i + 1}{#if field.guarded} · 受保护{/if}</td>
              <td><input aria-label={'字段名 ' + (i + 1)} value={field.name} on:input={e => updateField(i, { name: e.currentTarget.value })} disabled={fieldsReadOnly} /></td>
              <td><select aria-label={'类型 ' + (i + 1)} value={field.type} on:change={e => changeType(i, e.currentTarget.value)} disabled={locked}>
                {#each columnTypeOptions(databaseType, field.type) as type}<option value={type}>{type}</option>{/each}
              </select></td>
              {#if databaseType !== 'sqlite'}<td><input aria-label={'长度 ' + (i + 1)} value={field.length} disabled={locked || !canSetLength(databaseType, field.type)} on:input={e => updateField(i, { length: e.currentTarget.value })} /></td>{/if}
              <td><input aria-label={'非空 ' + (i + 1)} type="checkbox" checked={!field.nullable || field.primary} disabled={locked || field.primary} on:change={e => updateField(i, { nullable: !e.currentTarget.checked })} /></td>
              <td><input aria-label={'主键 ' + (i + 1)} type="checkbox" checked={field.primary} disabled={fieldsReadOnly || (local && !isCreateMode) || field.guarded} on:change={e => updateField(i, { primary: e.currentTarget.checked, nullable: false })} /></td>
              <td><input aria-label={'默认值 ' + (i + 1)} value={field.defaultValue} disabled={locked} on:input={e => updateField(i, { defaultValue: e.currentTarget.value })} /></td>
              {#if !local}<td><input aria-label={'注释 ' + (i + 1)} value={field.comment} disabled={locked || local} on:input={e => updateField(i, { comment: e.currentTarget.value })} /></td>{/if}
              <td>{#if !fieldsReadOnly}
                {#if isCreateMode}
                  <button type="button" title="上移" disabled={i === 0 || !!search} on:click={() => move(i, -1)}>↑</button>
                  <button type="button" title="下移" disabled={i === fieldDrafts.length - 1 || !!search} on:click={() => move(i, 1)}>↓</button>
                {/if}
                <button type="button" class="remove" title="删除字段" disabled={originalFields.some(item => item.name === field._originalName && item.primary)} on:click={() => fieldDrafts = fieldDrafts.filter((_, index) => index !== i)}>移除</button>
              {/if}</td>
            </tr>
          {:else}<tr><td colspan="9">{busy ? '正在读取字段…' : '没有可显示的字段'}</td></tr>{/each}
        </tbody>
      </table>
    </div>
  {/if}
  <footer>
    <span>{product.toUpperCase()} · {isCreateMode ? '新建表' : '表设计'}</span>
    {#if tab !== 'indexes'}<span>{local && !isCreateMode ? '已有字段支持改名和移除' : '默认值支持 SQL 表达式'}</span>
      <strong>{changed ? '待执行 ' + statements.length + ' 条' : '无待保存修改'}</strong>{/if}
  </footer>
</section>

{#if confirm}
  <Dialog isOpen={true} title={confirm === 'reset' ? '还原表结构' : '确认表结构变更'} size="lg" onClose={() => confirm = ''}>
    <div class="review">
      {#if confirm === 'reset'}还原会放弃未保存的修改。
      {:else}
        <strong>{[databaseName, schemaName, draftTableName].filter(Boolean).join(' / ')} · {statements.length} 条语句</strong>
        <pre>{displayedDDL}</pre>
        <p class:error={destructive}>{destructive ? '包含删除字段、主键或约束的操作，可能永久丢失数据。' : '请核对类型、默认值及约束。'}DDL 逐条执行，部分数据库会立即提交。</p>
      {/if}
      <div class="actions">
        <button type="button" on:click={() => confirm = ''}>取消</button>
        <button type="button" class="primary" on:click={() => confirm === 'reset' ? reset() : save()}>{confirm === 'reset' ? '确认还原' : '确认执行'}</button>
      </div>
    </div>
  </Dialog>
{/if}

<style>
  .table-designer, .review { color: var(--text-primary); font-size: 12px; }
  .table-designer { display: flex; flex-direction: column; height: 100%; min-height: 0; background: var(--bg-primary); }
  header, .actions, nav, .tools, footer { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  header, footer, .tools, .notice { padding: 10px 15px; border-bottom: 1px solid var(--border-primary); background: var(--bg-secondary); }
  .location { min-width: 135px; max-width: 32%; }
  small, footer, .tools span, th, td:first-child { font-size: 11px; color: var(--text-secondary); }
  h2, .location small { display: block; margin: 0; font-size: 14px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .location small { font-size: 11px; margin-bottom: 3px; }
  .tools label { display: inline-flex; align-items: center; gap: 5px; }
  .actions, .tools input[type=search], footer strong { margin-left: auto; }
  .review .actions { margin-top: 15px; justify-content: flex-end; }
  button, input:not([type=checkbox]), select { padding: 6px 9px; border: 1px solid var(--border-primary); border-radius: 5px; background: var(--bg-primary); color: inherit; font: inherit; }
  input { min-width: 0; accent-color: var(--accent-hover); }
  button, select { cursor: pointer; }
  button:hover:not(:disabled), button.active { border-color: var(--accent-hover); color: var(--accent-hover); background: var(--accent-subtle); }
  button.primary { color: var(--bg-primary); background: var(--accent-hover); }
  button:disabled { cursor: not-allowed; opacity: .48; }
  nav { gap: 3px; }
  nav button { border-color: transparent; background: transparent; }
  :is(button,input,select):focus-visible { outline: 2px solid var(--accent-hover); }
  .notice, footer strong { color: var(--accent-hover); }
  .error, .remove { color: #cc5443; }
  .grid-wrap { background: var(--bg-secondary); }
  .grid-wrap, .index-area, .ddl { overflow: auto; flex: 1; min-height: 0; }
  .index-area, .ddl { padding: 16px; }
  table { width: 100%; text-align: left; border-spacing: 0; }
  th, td { white-space: nowrap; border-bottom: 1px solid var(--border-primary); padding: 5px 7px; }
  th { position: sticky; top: 0; background: var(--bg-tertiary); padding: 9px 10px; z-index: 1; }
  td:first-child, th:first-child { text-align: right; }
  td:has(input[type=checkbox]) { text-align: center; }
  td :is(input:not([type=checkbox]),select) { width: 100%; min-width: 100px; border-color: transparent; background: transparent; }
  td :is(input:not([type=checkbox]),select):hover:not(:disabled) { border-color: var(--border-primary); }
  td + td, th + th { border-left: 1px solid var(--border-primary); }
  td:nth-child(4) input { min-width: 60px; }
  td:nth-child(3) select { min-width: 122px; }
  td button { padding: 3px 6px; background: transparent; border-color: transparent; }
  tr:hover, tr:focus-within { background: var(--accent-subtle); }
  .added td:first-child, .changed td:first-child { box-shadow: inset 3px 0 var(--accent-hover); }
  pre { font: 12px/1.65 Menlo, monospace; white-space: pre-wrap; overflow-wrap: anywhere; background: var(--bg-secondary); padding: 15px; margin: 12px 0; max-height: 50vh; overflow: auto; }
  footer { border-top: 1px solid var(--border-primary); gap: 18px; }
</style>
