<script>
  import { createEventDispatcher, onDestroy, onMount, tick } from 'svelte';
  import { activeSessionIdStore } from '../stores.js';
  import SqlLibrary from './SqlLibrary.svelte';
  import { currentEditorSql, splitEditorSql, runSqlBatch } from '../lib/sqlBatch.js';
  import { sqlExecutionMessage, sqlVerb } from '../lib/sqlExecution.js';
  import { COPILOT_APPLY_SQL, COPILOT_EXECUTE_SQL, COPILOT_PEEK_SQL } from '../lib/copilotApply.js';
  import {
    buildQualifiedTableName as buildQualifiedTableSQL,
    buildTableBrowseSQL,
    operationNeedsValue,
    operationUsesList,
    tableFilterOperations
  } from '../lib/tableQueryBuilder.js';
  import { formatColumnDescription, formatColumnLength, formatColumnType } from '../lib/tableStructureMetadata.js';
  import { CONNECTION_LOST_MESSAGE, isConnectionLostError } from '../lib/databaseConnectionError.js';
  import { buildGridTemplateColumns, clampColumnWidth, formatStatusValue, getCellTitle, getInitialColumnWidth } from '../lib/tableGridColumns.js';
  import { buildDeleteSQL, buildDeleteStatements, buildInsertSQL, buildInsertStatements, buildUpdateSQL, buildBatchUpdateStatements } from '../lib/tableDataMutations.js';
  import { allRowsSelected, rowsFromIndexes, toggleAllRowSelection, toggleRowSelection } from '../lib/tableRowSelection.js';
  import { formatRowsAsTsv } from '../lib/tableGridSelection.js';
  import { formatConnectionError } from '../lib/formatConnectionError.js';
  import { getRowContextMenuPosition, shouldCloseRowContextMenu } from '../lib/databaseRowContextMenu.js';
  import { clearWindowSelection, portalToBody } from '../lib/contextMenu.js';
  import { copilotStore } from '../stores/copilot.js';
  import { isAnalyticalDatabase, usesEditorQuerySession } from '../lib/jdbcProducts.js';
  import { withObjectSession } from '../lib/databaseObjectSession.js';
  import { displayCell, editRecordCell } from '../lib/databaseRecord.js';
  import TableTransferActions from './TableTransferActions.svelte';
  import TableFieldSelect from './TableFieldSelect.svelte';
  import DatabaseRecordForm from './DatabaseRecordForm.svelte';
  import DatabaseCellEditor from './DatabaseCellEditor.svelte';
  import ConfirmDialog from './ui/ConfirmDialog.svelte';

  export let panelId;
  export let sessionId = null;
  export let dbConfig = null;
  export let databaseName = '';
  export let schemaName = '';
  export let tableName = '';
  export let initialQuery = '';

  const dispatch = createEventDispatcher();
  let editorModule;
  let editorSessionId;
  let lastBrowseSql = '';
  let sqlEditor;
  let query = '';
  $: if (sessionId && $activeSessionIdStore === panelId) {
    copilotStore.setWorkspaceFocus(sessionId, {
      database: databaseName || '',
      schema: schemaName || '',
      objectKind: tableName ? 'table' : 'query',
      objectName: tableName || '',
      editorContent: query || ''
    });
  }
  let resultData = null;
  let execution = null;
  let batch = null;
  let resultIndex = 0;
  let resultTabs;
  let gridWrap;
  let disposed = false;
  let isLoading = false;
  let errorMessage = '';
  let warningMessage = '';
  let queryHistory = [];
  let libraryDraft = null;
  let sortState = { key: '', direction: 'desc' };
  let activeMode = 'data';
  $: if (activeMode === 'sql' && !editorModule) editorModule = import('./QuerySqlEditor.svelte');
  let browsingTable = false;
  let cellEditor = null;
  let filterText = '';
  let selectedCell = { row: -1, column: -1 };
  let queryBuilderOpen = false;
  let filterRules = [];
  let sortRules = [];
  let columnMetadata = {};
  let columnWidths = {};
  let resizingColumn = '';
  let resizeStartX = 0;
  let resizeStartWidth = 0;
  let pageSize = 100;
  let currentPage = 1;
  let editedCells = {};
  let contextMenu = null;
  let isMutating = false;
  let pendingDelete = null;
  let bulkUpdateOpen = false;
  let bulkUpdateColumn = '';
  let bulkUpdateValue = '';
  let selectedRowIndexes = new Set();
  let contextMenuElement;

  const historyLimit = 50;

  function buildQualifiedTableName() {
    return buildQualifiedTableSQL({
      databaseType: String(dbConfig?.metadata?.db_type || dbConfig?.dbType || '').toLowerCase(),
      databaseName,
      schemaName,
      tableName
    });
  }

  function buildBrowseQuery(page = 1) {
    const qualifiedName = buildQualifiedTableName();
    if (!qualifiedName) return '';
    const size = Number(pageSize) > 0 ? Number(pageSize) : 100;
    return buildTableBrowseSQL({
      fromSQL: qualifiedName,
      databaseType: String(dbConfig?.metadata?.db_type || dbConfig?.dbType || '').toLowerCase(),
      filters: filterRules,
      sorters: sortRules,
      limit: size,
      offset: Math.max(0, (page - 1) * size)
    });
  }

  async function refreshTableData(page = currentPage, initial = false) {
    if (isLoading || cellEditor || !tableName || !window.wailsBindings || !sessionId || !allowResultChange()) return;
    const returnToGrid = !initial && activeMode === 'sql';
    const browseSql = buildBrowseQuery(page);
    const sql = normalizeSql(browseSql);
    if (!sql) return;
    // 刷新和翻页只更新自动生成的查询，保留手写草稿及其选区。
    if (query === lastBrowseSql) query = browseSql;
    lastBrowseSql = browseSql;
    isLoading = true;
    errorMessage = '';
    warningMessage = '';
    try {
      const result = await inTableSession(id => executeStatement(sql, id));
      if (disposed) return;
      clearResult();
      resultData = result;
      browsingTable = true;
      currentPage = page;
      addToHistory(sql);
      if (returnToGrid && activeMode === 'sql') activeMode = 'data';
    } catch (error) {
      errorMessage = `表数据加载失败: ${formatConnectionError(error, '未知错误')}`;
    } finally {
      isLoading = false;
    }
  }

  function allowResultChange() {
    if (!Object.keys(editedCells).length) return true;
    warningMessage = '请先保存或放弃单元格修改。';
    return false;
  }

  function createFilterRule() {
    return {
      connector: 'AND',
      field: availableColumns[0] || '',
      operation: 'contains',
      value: ''
    };
  }

  function createSortRule() {
    return {
      field: availableColumns[0] || '',
      direction: 'ASC'
    };
  }

  function addFilterRule() {
    filterRules = [...filterRules, createFilterRule()];
  }

  function updateFilterRule(index, changes) {
    filterRules = filterRules.map((rule, ruleIndex) => ruleIndex === index ? { ...rule, ...changes } : rule);
  }

  function removeFilterRule(index) {
    filterRules = filterRules.filter((_, ruleIndex) => ruleIndex !== index);
  }

  function updateFilterOperation(index, operation) {
    updateFilterRule(index, { operation, value: operationNeedsValue(operation) ? filterRules[index]?.value || '' : '' });
  }

  function addSortRule() {
    sortRules = [...sortRules, createSortRule()];
  }

  function updateSortRule(index, changes) {
    sortRules = sortRules.map((rule, ruleIndex) => ruleIndex === index ? { ...rule, ...changes } : rule);
  }

  function removeSortRule(index) {
    sortRules = sortRules.filter((_, ruleIndex) => ruleIndex !== index);
  }

  async function applyQueryBuilder() {
    const qualifiedName = buildQualifiedTableName();
    if (!qualifiedName) return;
    sortState = { key: '', direction: 'desc' };
    await refreshTableData(1);
  }

  async function resetQueryBuilder() {
    filterRules = [];
    sortRules = [];
    sortState = { key: '', direction: 'desc' };
    await refreshTableData(1);
  }

  function hasOrderBy(sql) {
    return /\border\s+by\b/i.test(sql);
  }

  function addToHistory(statement) {
    const normalized = statement.trim();
    if (!normalized) return;
    queryHistory = [normalized, ...queryHistory.filter(item => item !== normalized)].slice(0, historyLimit);
  }

  function toSortableValue(value) {
    if (value === null || value === undefined || value === '') return null;
    if (typeof value === 'number') return value;
    const text = String(value).trim();
    if (!text) return null;
    const numeric = Number(text);
    if (!Number.isNaN(numeric) && /^[-+]?\d+(\.\d+)?$/.test(text)) return numeric;
    const timestamp = Date.parse(text);
    if (!Number.isNaN(timestamp) && /[-/:T]/.test(text)) return timestamp;
    return text.toLowerCase();
  }

  function compareValues(left, right) {
    if (left === null && right === null) return 0;
    if (left === null) return 1;
    if (right === null) return -1;
    if (typeof left === 'number' && typeof right === 'number') return left - right;
    return String(left).localeCompare(String(right), undefined, { numeric: true, sensitivity: 'base' });
  }

  function clearSelection() {
    selectedRowIndexes = new Set();
    selectedCell = { row: -1, column: -1 };
    contextMenu = null;
  }

  function handleSort(nextKey) {
    clearSelection();
    sortState = sortState.key === nextKey
      ? { key: nextKey, direction: sortState.direction === 'asc' ? 'desc' : 'asc' }
      : { key: nextKey, direction: 'desc' };
  }

  function getColumnWidth(column) {
    return columnWidths[column] ?? getInitialColumnWidth(column, browsingTable ? columnMetadata[column] : null);
  }

  function resizeColumn(event) {
    if (!resizingColumn) return;
    const nextWidth = clampColumnWidth(resizeStartWidth + event.clientX - resizeStartX);
    columnWidths = { ...columnWidths, [resizingColumn]: nextWidth };
  }

  function stopColumnResize() {
    window.removeEventListener('pointermove', resizeColumn);
    window.removeEventListener('pointerup', stopColumnResize);
    resizingColumn = '';
  }

  function startColumnResize(event, column) {
    event.preventDefault();
    resizingColumn = column;
    resizeStartX = event.clientX;
    resizeStartWidth = getColumnWidth(column);
    window.addEventListener('pointermove', resizeColumn);
    window.addEventListener('pointerup', stopColumnResize);
  }

  function openSqlEditor() {
    activeMode = 'sql';
    tick().then(() => {
      if (!disposed && $activeSessionIdStore === panelId && activeMode === 'sql') sqlEditor?.focus();
    });
  }

  function runEditor() {
    if (activeMode !== 'sql') return openSqlEditor();
    if (sqlEditor) return executeQuery(sqlEditor.executionScope());
  }

  function runCurrentStatement() {
    if (activeMode === 'sql' && sqlEditor) return executeQuery(sqlEditor.executionScope(true));
  }

  function showResult(index) {
    if (cellEditor) return;
    resultIndex = index;
    const entry = batch.entries[index];
    execution = entry;
    resultData = entry.result ?? null;
    errorMessage = entry.error ? `SQL 执行失败: ${entry.error}` : '';
    warningMessage = entry.warning;
    filterText = '';
    if (!browsingTable) sortState = { key: '', direction: 'desc' };
    clearSelection();
    gridWrap?.scrollTo(0, 0);
  }

  async function executeStatement(sql, connectionId = sessionId) {
    return JSON.parse(await window.wailsBindings.ExecuteDatabaseQuery(connectionId, sql));
  }

  function inTableSession(run) {
    return withObjectSession(window.wailsBindings, dbConfig, sessionId, databaseName, schemaName, run);
  }

  function writeRows(statements) {
    return inTableSession(async id => {
      let affected = 0;
      for (const sql of statements) {
        const result = await executeStatement(sql, id);
        affected += Number(result?.affected || 0);
      }
      return affected;
    });
  }

  async function executeEditorStatement(sql) {
    if (!usesEditorQuerySession(databaseType, databaseName, schemaName)) return executeStatement(sql);
    if (!editorSessionId) {
      const id = await window.wailsBindings.OpenDatabaseQuerySession(sessionId, databaseName, schemaName);
      if (!id) throw new Error('无法创建独立查询会话');
      if (disposed) {
        await window.wailsBindings.CloseDatabase(id);
        throw new Error('查询页已关闭');
      }
      editorSessionId = id;
    }
    return executeStatement(sql, editorSessionId);
  }

  async function executeQuery(scope = null) {
    if (isLoading || isMutating || cellEditor || !window.wailsBindings || !sessionId || !allowResultChange()) return;
    const source = query;
    const sql = normalizeSql(source);
    if (!scope && !sql) return;
    isLoading = true;
    try {
      clearResult();
      const current = scope && 'cursor' in scope;
      let statements = [sql];
      if (current) {
        const statement = currentEditorSql(scope.text, scope.cursor, databaseType);
        if (!statement) {
          warningMessage = '光标所在位置没有可执行的 SQL';
          return false;
        }
        statements = [statement];
      } else if (scope) {
        statements = splitEditorSql(scope.text, databaseType);
      }
      if (!statements.length) {
        warningMessage = scope.selected ? '选区中没有可执行的 SQL' : '没有可执行的 SQL';
        return false;
      }
      batch = { source, current, selected: !!scope?.selected, total: statements.length, entries: [] };
      for await (const entry of runSqlBatch(statements, executeEditorStatement)) {
        if (disposed) return false;
        if (!entry.error) addToHistory(entry.sql);
        // 多结果中的任何一页都可能是其他表或写入前的快照。
        browsingTable = !!tableName && !entry.error && !current && !batch.selected && batch.total === 1
          && entry.sql === normalizeSql(buildBrowseQuery(currentPage));
        entry.verb = sqlVerb(entry.sql);
        if (!entry.error && ['CREATE', 'ALTER', 'DROP', 'RENAME'].includes(entry.verb)) sqlEditor?.refreshMetadata();
        entry.message = entry.error ? '' : sqlExecutionMessage(entry.sql, entry.result);
        entry.warning = !browsingTable && entry.result?.rows?.length && !hasOrderBy(entry.sql) && entry.verb === 'SELECT'
          ? '当前查询未包含 ORDER BY，结果行顺序可能不稳定。' : '';
        batch.entries = [...batch.entries, entry];
        showResult(batch.entries.length - 1);
        if (batch.total > 1) {
          await tick();
          if (disposed) return false;
          if (resultTabs) resultTabs.scrollLeft = resultTabs.scrollWidth;
        }
        if (entry.error) return false;
      }
      return true;
    } catch (error) {
      errorMessage = `SQL 执行失败: ${formatConnectionError(error, '未知错误')}`;
      return false;
    } finally {
      isLoading = false;
    }
  }

  function mutationBaseInput() {
    return { databaseType, table: titleName, columns: resultData.columns, primaryKeys: primaryKeys() };
  }

  function selectedRows() {
    return rowsFromIndexes(filteredRows, selectedRowIndexes);
  }

  function handleToggleRowSelection(rowIndex) {
    selectedRowIndexes = toggleRowSelection(selectedRowIndexes, rowIndex);
  }

  function handleToggleAllRows(event) {
    selectedRowIndexes = toggleAllRowSelection(selectedRowIndexes, filteredRows.length, event.currentTarget.checked);
  }

  function copySelectedRows() {
    const rows = selectedRows();
    if (!rows.length) return;
    copyText(formatRowsAsTsv(rows));
  }

  function copySelectedRowsAsInsert() {
    const rows = selectedRows();
    if (!rows.length) return;
    copyText(buildInsertStatements(mutationBaseInput(), rows).join('\n'));
  }

  async function reconnect() {
    await refreshTableData();
    if (!errorMessage) await loadColumnMetadata();
  }

  async function loadColumnMetadata() {
    if (!window.wailsBindings || !sessionId || !tableName) return;
    const dbType = String(dbConfig?.metadata?.db_type || dbConfig?.dbType || '').toLowerCase();
    // Oracle/达梦在无 schema 时全库扫列元数据极慢，且会与查询争用同一连接。
    if (['oracle', 'dm'].includes(dbType) && !String(schemaName || '').trim()) {
      columnMetadata = {};
      return;
    }
    try {
      const schema = await window.wailsBindings.GetTableSchemaInSchema(sessionId, databaseName, schemaName, tableName);
      columnMetadata = Object.fromEntries((schema?.columns || []).map(column => [column.name, column]));
    } catch (error) {
      console.warn('Failed to load table column metadata:', error);
      columnMetadata = {};
    }
  }

  function clearResult() {
    if (!allowResultChange()) return;
    batch = null;
    resultIndex = 0;
    resultData = null;
    browsingTable = false;
    execution = null;
    errorMessage = '';
    warningMessage = '';
    clearSelection();
  }

  function editCell(sourceIndex, columnIndex, value) {
    if (!canEdit) return;
    editedCells = editRecordCell(editedCells, sourceIndex, columnIndex, resultData.rows[sourceIndex][columnIndex], value);
  }

  function selectRecord(index) {
    selectedCell = { row: index, column: Math.max(0, selectedCell.column) };
  }

  function expandCell(row, column) {
    if (isLoading || isMutating || !filteredRows[row] || column < 0) return;
    contextMenu = null;
    selectedCell = { row, column };
    const sourceIndex = sourceIndexes.get(filteredRows[row]);
    const value = displayCell(filteredRows[row][column], editedCells, sourceIndex, column);
    cellEditor = { row, column, sourceIndex, name: availableColumns[column], value };
  }

  function applyCell(value) {
    editCell(cellEditor.sourceIndex, cellEditor.column, value);
    cellEditor = null;
  }

  function primaryKeys() {
    return Object.values(columnMetadata)
      .filter(column => column.is_primary_key || column.primary_key || column.isPrimaryKey)
      .map(column => column.name);
  }

  async function copyText(value) {
    await navigator.clipboard?.writeText(String(value ?? ''));
    contextMenu = null;
  }

  function openContextMenu(event, rowIndex, row, columnIndex) {
    if (isMutating || isLoading) return;
    event.preventDefault();
    clearWindowSelection();
    const { x, y } = getRowContextMenuPosition(event.currentTarget.getBoundingClientRect());
    contextMenu = { x, y, rowIndex, row, columnIndex };
    tick().then(() => contextMenuElement?.focus());
  }

  function closeContextMenuOnPointerDown(event) {
    if (contextMenu && shouldCloseRowContextMenu({ menuContainsTarget: contextMenuElement?.contains(event.target) })) {
      contextMenu = null;
    }
  }

  onMount(() => {
    window.addEventListener('pointerdown', closeContextMenuOnPointerDown, true);
    return () => window.removeEventListener('pointerdown', closeContextMenuOnPointerDown, true);
  });

  function mutationInput(row, changes = {}) {
    return { databaseType, table: titleName, columns: resultData.columns, row, primaryKeys: primaryKeys(), changes };
  }

  function requestDelete(row) {
    if (!allowResultChange()) return;
    const sql = buildDeleteSQL(mutationInput(row));
    const message = hasPrimaryKey
      ? '删除当前记录？此操作无法撤销。'
      : '当前表未识别到主键，将按整行原始值删除；重复行可能会同时受影响。是否继续？';
    if (!sql) {
      errorMessage = '无法为当前记录生成删除条件。';
      return;
    }
    pendingDelete = { statements: [sql], message };
    contextMenu = null;
  }

  function requestBatchDelete() {
    if (!allowResultChange()) return;
    const rows = selectedRows();
    const statements = buildDeleteStatements(mutationBaseInput(), rows);
    if (!statements.length) {
      errorMessage = '无法为选中记录生成删除条件。';
      return;
    }
    const message = hasPrimaryKey
      ? `删除选中的 ${statements.length} 条记录？此操作无法撤销。`
      : `当前表未识别到主键，将按整行原始值删除选中的 ${statements.length} 条记录；重复行可能会同时受影响。是否继续？`;
    pendingDelete = { statements, message };
  }

  function openBulkUpdateDialog() {
    if (!selectedRowIndexes.size || !availableColumns.length || !allowResultChange()) return;
    bulkUpdateColumn = availableColumns[0];
    bulkUpdateValue = '';
    bulkUpdateOpen = true;
  }

  async function applyBulkUpdate() {
    if (!canEdit) return;
    const rows = selectedRows();
    const statements = buildBatchUpdateStatements(mutationBaseInput(), rows, bulkUpdateColumn, bulkUpdateValue);
    if (!statements.length) {
      errorMessage = '请选择字段并确保选中记录有效。';
      return;
    }
    isMutating = true;
    try {
      const affected = await writeRows(statements);
      editedCells = {};
      bulkUpdateOpen = false;
      await refreshTableData(currentPage);
      warningMessage = `批量更新完成：已更新 ${affected} 条记录。`;
    } catch (error) {
      errorMessage = `批量更新失败: ${formatConnectionError(error, '未知错误')}`;
    } finally {
      isMutating = false;
    }
  }

  async function deleteRow() {
    if (!canEdit) return;
    const statements = pendingDelete?.statements || [];
    if (!statements.length) return;
    isMutating = true;
    try {
      const affected = await writeRows(statements);
      await refreshTableData(currentPage);
      warningMessage = affected > 0
        ? `删除结果：已删除 ${affected} 条记录。`
        : '删除结果：未匹配到记录，数据未发生变化。';
    } catch (error) {
      errorMessage = `删除记录失败: ${formatConnectionError(error, '未知错误')}`;
    } finally {
      isMutating = false;
      pendingDelete = null;
    }
  }

  async function saveChanges() {
    if (!canEdit) return;
    const groups = new Map();
    for (const [key, value] of Object.entries(editedCells)) {
      const [sourceIndex, columnIndex] = key.split(':').map(Number);
      if (!groups.has(sourceIndex)) groups.set(sourceIndex, Object.create(null));
      groups.get(sourceIndex)[resultData.columns[columnIndex]] = value;
    }
    const statements = [...groups].map(([sourceIndex, changes]) =>
      buildUpdateSQL(mutationInput(resultData.rows[sourceIndex], changes))
    );
    if (statements.some(sql => !sql)) {
      errorMessage = '无法定位原记录，请检查结果中是否包含完整主键。';
      return;
    }
    isMutating = true;
    try {
      await writeRows(statements);
      editedCells = {};
      await refreshTableData(currentPage);
    } catch (error) {
      errorMessage = '保存失败 · ' + formatConnectionError(error, '未知错误');
    } finally { isMutating = false; }
  }

  function discardChanges() {
    editedCells = {};
    warningMessage = '';
  }

  function useHistory(statement) {
    query = statement;
    openSqlEditor();
  }

  function openQuery() {
    dispatch('database:new-query', { sessionId, databaseName, schemaName });
  }

  onMount(() => {
    const handleApplySql = (event) => {
      if (!event?.detail || event.detail.sessionId !== sessionId || $activeSessionIdStore !== panelId) return;
      query = String(event.detail.content ?? '');
      activeMode = 'sql';
    };

    // peek/execute 用捕获阶段，确保表面板在 DatabasePanel 之前同步认领。
    const handlePeekSql = (event) => {
      if (!event?.detail || event.detail.sessionId !== sessionId) return;
      if ($activeSessionIdStore !== panelId) return;
      // 在任何 await 之前同步置位，调用方据此判断面板已认领。
      event.detail.out.found = true;
      event.detail.out.query = String(query ?? '');
    };

    const handleExecuteSql = async (event) => {
      if (!event?.detail || event.detail.sessionId !== sessionId) return;
      if ($activeSessionIdStore !== panelId) return;
      if (event.detail.handled) event.detail.handled.value = true;
      await executeQuery();
    };

    window.addEventListener(COPILOT_APPLY_SQL, handleApplySql);
    window.addEventListener(COPILOT_PEEK_SQL, handlePeekSql, true);
    window.addEventListener(COPILOT_EXECUTE_SQL, handleExecuteSql, true);

    // JDBC Connection 非线程安全：必须先完成元数据再跑查询，避免 Oracle 等驱动并发挂死超时。
    if (tableName) {
      lastBrowseSql = buildBrowseQuery(1);
      query = lastBrowseSql;
      isLoading = true;
      loadColumnMetadata().then(() => {
        if (disposed) return;
        isLoading = false;
        refreshTableData(1, true);
      });
    } else {
      query = initialQuery;
      activeMode = 'sql';
    }

    return () => {
      disposed = true;
      if (editorSessionId) {
        window.wailsBindings.CloseDatabase(editorSessionId).catch(error => console.warn('关闭独立查询会话失败', error));
      }
      window.removeEventListener(COPILOT_APPLY_SQL, handleApplySql);
      window.removeEventListener(COPILOT_PEEK_SQL, handlePeekSql, true);
      window.removeEventListener(COPILOT_EXECUTE_SQL, handleExecuteSql, true);
    };
  });

  onDestroy(stopColumnResize);

  $: titleName = buildQualifiedTableName();
  function normalizeSql(value) {
    return value.trim().replace(/;+$/, '').trimEnd();
  }

  $: batchFailed = batch?.entries.at(-1)?.error;
  $: executableSql = normalizeSql(query);
  $: databaseContext = [dbConfig?.name, databaseName || '当前数据库', schemaName].filter(Boolean).join(' / ');
  $: databaseType = String(dbConfig?.metadata?.db_type || dbConfig?.dbType || '').toLowerCase();
  $: dbTypeLabel = String(dbConfig?.metadata?.db_type || dbConfig?.dbType || '').toUpperCase();
  $: availableColumns = resultData?.columns || [];
  $: if (availableColumns.length && filterRules.some(rule => !rule.field)) {
    filterRules = filterRules.map(rule => rule.field ? rule : { ...rule, field: availableColumns[0] });
  }
  $: if (availableColumns.length && sortRules.some(rule => !rule.field)) {
    sortRules = sortRules.map(rule => rule.field ? rule : { ...rule, field: availableColumns[0] });
  }
  $: sortColumnIndex = resultData?.columns?.findIndex(column => column === sortState.key) ?? -1;
  // 排序和过滤只改变视图顺序，编辑键始终指向查询结果中的原始行。
  $: sourceIndexes = new Map((resultData?.rows || []).map((row, index) => [row, index]));
  $: sortedRows = !resultData?.rows ? [] : sortColumnIndex < 0
    ? resultData.rows
    : resultData.rows.slice().sort((leftRow, rightRow) => {
      const difference = compareValues(toSortableValue(leftRow?.[sortColumnIndex]), toSortableValue(rightRow?.[sortColumnIndex]));
      return sortState.direction === 'asc' ? difference : -difference;
    });
  $: filteredRows = !filterText.trim() ? sortedRows : sortedRows.filter(row => row.some(cell => String(cell ?? '').toLowerCase().includes(filterText.trim().toLowerCase())));
  $: analytical = isAnalyticalDatabase(databaseType);
  $: canEdit = !!tableName && browsingTable && !analytical && !isLoading && !isMutating;
  $: recordIndex = Math.max(0, Math.min(selectedCell.row, filteredRows.length - 1));
  $: recordSource = sourceIndexes.get(filteredRows[recordIndex]);
  $: recordValues = (filteredRows[recordIndex] || []).map((value, column) => displayCell(value, editedCells, recordSource, column));
  $: editedFields = recordValues.map((_, column) => Object.hasOwn(editedCells, recordSource + ':' + column));
  $: selectedValue = recordValues[selectedCell.column];
  $: gridTemplateColumns = buildGridTemplateColumns(availableColumns, columnWidths, browsingTable ? columnMetadata : {});
  $: hasPrimaryKey = Object.values(columnMetadata).some(column => column.is_primary_key || column.primary_key || column.isPrimaryKey);
  $: hasEdits = Object.keys(editedCells).length > 0;
  $: selectionCount = selectedRowIndexes.size;
  $: transferData = resultData?.columns?.length ? {
    columns: availableColumns,
    name: selectionCount ? '选中行' : '当前结果',
    rows: selectionCount ? rowsFromIndexes(filteredRows, selectedRowIndexes) : filteredRows
  } : null;
  $: allVisibleRowsSelected = allRowsSelected(selectedRowIndexes, filteredRows.length);
  $: gridWithSelection = `36px ${gridTemplateColumns}`;
</script>

<div class="table-workspace">
  <header class="table-workspace__header table-workspace__context">
    <div class="table-workspace__identity">
      <svg width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" aria-hidden="true"><rect x="1.5" y="2.5" width="15" height="13" rx="2"/><path d="M2 7h14M2 11h14M7 7v8"/></svg>
      <div>
        <strong>{tableName || 'SQL 查询'}</strong>
        <span title={databaseContext}>{databaseContext}</span>
      </div>
    </div>
    <nav class="table-workspace__modes" aria-label="表工作区模式">
      <button type="button" class:table-workspace__mode--active={activeMode === 'data'} class="table-workspace__mode" on:click={() => activeMode = 'data'}>表格</button>
      <button type="button" class:table-workspace__mode--active={activeMode === 'form'} class="table-workspace__mode" on:click={() => { activeMode = 'form'; selectRecord(recordIndex); }}>表单</button>
      <button type="button" class:table-workspace__mode--active={activeMode === 'sql'} class="table-workspace__mode" on:click={openSqlEditor}>SQL</button>
    </nav>
    <TableTransferActions {sessionId} {dbConfig} {databaseName} {schemaName} {tableName}
      current={transferData} queryOnly={!tableName || (!!batch && !browsingTable)}
      disabled={isLoading || isMutating || hasEdits} onWritten={() => refreshTableData(currentPage)} />
    <div class="table-workspace__header-meta">{dbTypeLabel || 'JDBC'}{analytical ? ' · 分析库只读浏览' : availableColumns.length && !browsingTable ? ' · 查询结果只读' : hasEdits ? ' · ' + Object.keys(editedCells).length + ' 处待保存' : ''}</div>
  </header>

  <div class="table-workspace__toolbar table-workspace__query-strip">
    <button type="button" class="table-workspace__tool table-workspace__tool--primary" on:click={runEditor}
      disabled={isLoading || isMutating || (activeMode === 'sql' && (!sqlEditor || !executableSql))}>
      {activeMode === 'sql' ? '运行' : '编辑 SQL'}
    </button>
    {#if activeMode === 'sql'}
      <button type="button" class="table-workspace__tool" title="运行光标所在的语句（Ctrl / ⌘ + Shift + Enter）"
        aria-keyshortcuts="Control+Shift+Enter Meta+Shift+Enter" on:click={runCurrentStatement}
        disabled={isLoading || isMutating || !sqlEditor || !executableSql}>运行当前语句</button>
      <button type="button" class="table-workspace__tool" title="格式化选区或全部 SQL（Ctrl / ⌘ + Shift + F）" on:click={() => sqlEditor?.format()} disabled={!sqlEditor || isLoading || !query.trim()}>格式化 SQL</button>
      <button type="button" class="table-workspace__tool" title="显示补全候选（Ctrl + 空格）" on:click={() => sqlEditor?.complete()} disabled={!sqlEditor}>补全</button>
    {/if}
    <button type="button" class="table-workspace__tool" title="模板、收藏和本页历史" disabled={isLoading || isMutating}
      on:click={() => libraryDraft = sqlEditor?.executionScope().text ?? query}>查询库</button>
    <button type="button" class="table-workspace__tool" title="新建查询" on:click={openQuery}>新建查询</button>
    {#if tableName}
      <button type="button" class="table-workspace__tool" title="重新加载当前页" on:click={() => refreshTableData(currentPage)} disabled={isLoading || isMutating}>刷新</button>
      <button type="button" class:table-workspace__tool--active={queryBuilderOpen} class="table-workspace__tool" title="筛选与排序" on:click={() => queryBuilderOpen = !queryBuilderOpen}>筛选与排序</button>
    {/if}
    <button type="button" class="table-workspace__tool" title="清空结果" on:click={clearResult} disabled={isLoading || isMutating}>清空</button>
    {#if tableName}
      <button type="button" class="table-workspace__tool" title={hasEdits ? '保存' : '修改单元格后可保存'} disabled={!hasEdits || isLoading || isMutating} on:click={saveChanges}>保存{hasEdits ? ' (' + Object.keys(editedCells).length + ')' : ''}</button>
      <button type="button" class="table-workspace__tool" title={hasEdits ? '放弃修改' : '当前没有待放弃的修改'} disabled={!hasEdits || isLoading || isMutating} on:click={discardChanges}>放弃</button>
    {/if}
    {#if selectionCount > 0}
      <div class="table-workspace__selection-bar">
        <span class="table-workspace__selection-count">已选 {selectionCount} 行</span>
        <button type="button" class="table-workspace__selection-action" title="复制选中行" on:click={copySelectedRows}>复制</button>
        <button type="button" class="table-workspace__selection-action" title="复制为 INSERT 语句" disabled={!browsingTable} on:click={copySelectedRowsAsInsert}>INSERT</button>
        <button type="button" class="table-workspace__selection-action" title="批量修改字段" disabled={!canEdit || hasEdits} on:click={openBulkUpdateDialog}>改字段</button>
        <button type="button" class="table-workspace__selection-action table-workspace__selection-action--danger" title="删除选中行" disabled={!canEdit || hasEdits} on:click={requestBatchDelete}>删除</button>
      </div>
    {/if}
    <span class="table-workspace__toolbar-title">{isLoading ? '正在执行…' : canEdit && !hasPrimaryKey ? '无主键 · 按原行匹配' : ''}</span>
    {#if availableColumns.length}
      <span class="table-workspace__divider"></span>
      <button type="button" class="table-workspace__tool" title="展开当前单元格" disabled={!filteredRows.length || selectedCell.column < 0 || isLoading || isMutating} on:click={() => expandCell(recordIndex, selectedCell.column)}>展开字段</button>
      <label class="table-workspace__filter">
        <span aria-hidden="true">⌕</span>
        <input bind:value={filterText} on:input={clearSelection} placeholder="在当前结果中查找" aria-label="在当前结果中查找" />
      </label>
    {/if}
  </div>

  {#if queryBuilderOpen}
    <section class="table-workspace__query-builder" aria-label="筛选与排序">
      <div class="table-workspace__query-builder-head">
        <div>
          <strong>筛选与排序</strong>
          <span>应用后按当前筛选与排序重新读取数据</span>
        </div>
        <div class="table-workspace__query-builder-actions">
          <button type="button" on:click={resetQueryBuilder} disabled={isLoading}>重置</button>
          <button type="button" class="table-workspace__query-builder-apply" on:click={applyQueryBuilder} disabled={isLoading || !titleName}>应用</button>
        </div>
      </div>

      <div class="table-workspace__query-builder-section">
        <div class="table-workspace__query-builder-section-head">
          <strong>筛选条件</strong>
          <button type="button" on:click={addFilterRule} disabled={!availableColumns.length}>添加条件</button>
        </div>
        {#if !filterRules.length}
          <p class="table-workspace__query-builder-empty">暂无筛选条件</p>
        {:else}
          <div class="table-workspace__query-builder-rules">
            {#each filterRules as rule, index}
              <div class="table-workspace__filter-rule">
                {#if index === 0}
                  <span class="table-workspace__rule-connector">WHERE</span>
                {:else}
                  <select aria-label="条件连接符" value={rule.connector} on:change={(event) => updateFilterRule(index, { connector: event.currentTarget.value })}>
                    <option value="AND">AND</option>
                    <option value="OR">OR</option>
                  </select>
                {/if}
                <TableFieldSelect label="筛选字段" value={rule.field} columns={availableColumns}
                  metadata={browsingTable ? columnMetadata : {}} onSelect={field => updateFilterRule(index, { field })} />
                <select aria-label="比较方式" value={rule.operation} on:change={(event) => updateFilterOperation(index, event.currentTarget.value)}>
                  {#each tableFilterOperations as operation}<option value={operation.value}>{operation.label}</option>{/each}
                </select>
                {#if operationNeedsValue(rule.operation)}
                  {#if operationUsesList(rule.operation)}
                    <textarea aria-label="筛选值" value={rule.value} placeholder="用逗号或换行分隔" on:input={(event) => updateFilterRule(index, { value: event.currentTarget.value })}></textarea>
                  {:else}
                    <input aria-label="筛选值" value={rule.value} placeholder="输入值" on:input={(event) => updateFilterRule(index, { value: event.currentTarget.value })} />
                  {/if}
                {:else}
                  <span class="table-workspace__rule-null-value">无需输入值</span>
                {/if}
                <button type="button" class="table-workspace__rule-remove" title="移除条件" on:click={() => removeFilterRule(index)}>×</button>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div class="table-workspace__query-builder-section">
        <div class="table-workspace__query-builder-section-head">
          <strong>排序规则</strong>
          <button type="button" on:click={addSortRule} disabled={!availableColumns.length}>添加排序</button>
        </div>
        {#if !sortRules.length}
          <p class="table-workspace__query-builder-empty">暂无排序规则</p>
        {:else}
          <div class="table-workspace__query-builder-rules">
            {#each sortRules as rule, index}
              <div class="table-workspace__sort-rule">
                <span>ORDER BY</span>
                <TableFieldSelect label="排序字段" value={rule.field} columns={availableColumns}
                  metadata={browsingTable ? columnMetadata : {}} onSelect={field => updateSortRule(index, { field })} />
                <select aria-label="排序方向" value={rule.direction} on:change={(event) => updateSortRule(index, { direction: event.currentTarget.value })}>
                  <option value="ASC">升序</option>
                  <option value="DESC">降序</option>
                </select>
                <button type="button" class="table-workspace__rule-remove" title="移除排序" on:click={() => removeSortRule(index)}>×</button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </section>
  {/if}

  {#if editorModule}
    <section class="table-workspace__sql-panel" aria-label="SQL 编辑器" hidden={activeMode !== 'sql'}>
      {#await editorModule}
        <span role="status">正在加载 SQL 编辑器…</span>
      {:then editor}
        <svelte:component this={editor.default} bind:this={sqlEditor} bind:value={query}
          {sessionId} {databaseType} {databaseName} {schemaName} {tableName}
          tableColumns={Object.values(columnMetadata)} run={runEditor} runCurrent={runCurrentStatement}
          focusOnMount={$activeSessionIdStore === panelId && activeMode === 'sql'} />
      {:catch error}
        <span role="alert">SQL 编辑器加载失败 · {error.message}</span>
      {/await}
      <div class="sql-hints">
        <span>Ctrl / ⌘ + Enter 运行选区或全部</span>
        <span>Ctrl / ⌘ + Shift + Enter 运行当前语句</span>
        <span>Ctrl + 空格补全 · 用分号分隔，遇错停止</span>
      </div>
    </section>
  {/if}

  {#if libraryDraft !== null}
    <SqlLibrary scope={{asset: dbConfig?.id, type: databaseType, database: databaseName, schema: schemaName,
        context: databaseContext, table: tableName ? titleName : '', browse: tableName ? buildBrowseQuery(1) : ''}}
      draft={libraryDraft} history={queryHistory} onClose={() => libraryDraft = null}
      onOpen={initialQuery => {
        libraryDraft = null;
        dispatch('database:new-query', { sessionId, databaseName, schemaName, initialQuery });
      }}/>
  {/if}
  {#if batch?.total > 1}
    <div class="table-workspace__batch">
      <nav aria-label="SQL 执行结果" bind:this={resultTabs}>
        {#each batch.entries as entry, index}
          <button type="button" title={entry.sql} aria-pressed={resultIndex === index}
            class:failed={entry.error} disabled={isLoading || !!cellEditor} on:click={() => showResult(index)}>
            结果 {index + 1} · {entry.verb}{entry.error ? ' 失败' : ''} · {entry.elapsed} ms
          </button>
        {/each}
      </nav>
      <span role="status" class:failed={batchFailed}>
        {batch.selected ? '选区' : '全部'} ·
        {#if batchFailed}
          第 {batch.entries.length} 条失败，{batch.total - batch.entries.length} 条未执行
        {:else if isLoading}
          正在执行 {Math.min(batch.entries.length + 1, batch.total)} / {batch.total}
        {:else}
          {batch.total} 条成功
        {/if}
      </span>
    </div>
  {/if}

  {#if execution && !errorMessage}
    <div class="table-workspace__notice table-workspace__notice--success" role="status">
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
        <circle cx="8" cy="8" r="6.5"/><path d="m5 8 2 2 4-4"/>
      </svg>
      <strong>{batch.source !== query ? '上次执行 · ' : ''}{batch.current ? '当前语句 · ' : batch.total === 1 && batch.selected ? '选区 · ' : ''}{execution.message}</strong>
      <span>耗时 {execution.elapsed} ms</span>
      {#if availableColumns.length && (batch.total > 1 || batch.selected || batch.current)}
        <code title={execution.sql}>{execution.sql}</code>
      {/if}
    </div>
  {/if}
  {#if errorMessage}
    {#if tableName && !batch && isConnectionLostError(errorMessage)}
      <div class="table-workspace__notice table-workspace__notice--error table-workspace__notice--reconnect" title={errorMessage}>
        <span>{CONNECTION_LOST_MESSAGE}</span>
        <button type="button" disabled={isLoading} on:click={reconnect}>重连并刷新表格</button>
      </div>
    {:else}
      <div class="table-workspace__notice table-workspace__notice--error" role="alert">{errorMessage}{execution?.error ? ` · 耗时 ${execution.elapsed} ms` : ''}</div>
    {/if}
  {/if}
  {#if warningMessage}<div class="table-workspace__notice table-workspace__notice--warning">{warningMessage}</div>{/if}

  <div class="table-workspace__content">
    <main class="table-workspace__grid-wrap" bind:this={gridWrap}>
      {#if execution && !availableColumns.length}
        <section class="table-workspace__executed">
          <h2>{execution.error ? '失败的 SQL' : '已执行的 SQL'}</h2>
          <pre>{execution.sql}</pre>
        </section>
      {:else if activeMode === 'form'}
        <DatabaseRecordForm columns={availableColumns} values={recordValues} metadata={browsingTable ? columnMetadata : {}}
          edited={editedFields} readOnly={!canEdit} index={recordIndex} count={filteredRows.length}
          navigate={selectRecord} focusField={column => selectedCell = { row: recordIndex, column }} edit={(column, value) => editCell(recordSource, column, value)}
          expand={column => expandCell(recordIndex, column)} />
      {:else}
      <div class="table-workspace__grid" role="table" aria-label="表数据结果">
        {#if resultData?.columns?.length}
          <div class="table-workspace__grid-head" role="row" style={`grid-template-columns: ${gridWithSelection};`}>
            <label class="table-workspace__check-head" title="全选当前页">
              <input type="checkbox" class="table-workspace__check" checked={allVisibleRowsSelected} on:change={handleToggleAllRows} aria-label="全选当前页" />
            </label>
            <span class="table-workspace__row-number" role="columnheader">#</span>
            {#each resultData.columns as column}
              {@const metadata = browsingTable && columnMetadata[column]}
              <div class:table-workspace__column--sorted={sortState.key === column} class="table-workspace__column" role="columnheader">
                <button type="button" class="table-workspace__column-sort" on:click={() => handleSort(column)}>
                  <span class="table-workspace__column-name">{column}<span aria-hidden="true">{sortState.key === column ? (sortState.direction === 'asc' ? ' ↑' : ' ↓') : ''}</span></span>
                  {#if metadata}
                    <span class="table-workspace__column-metadata" title={`${formatColumnType(metadata)} · 长度 ${formatColumnLength(metadata)} · ${formatColumnDescription(metadata)}`}>
                      {#if metadata.is_primary_key || metadata.primary_key || metadata.isPrimaryKey}<b>PK</b>{/if}
                      <span>{formatColumnType(metadata)}</span>
                    </span>
                  {/if}
                  <span class="table-workspace__column-accent" aria-hidden="true"></span>
                </button>
                <button type="button" class="table-workspace__column-resizer" aria-label={`调整 ${column} 列宽`} title={`调整 ${column} 列宽`} on:pointerdown={(event) => startColumnResize(event, column)}></button>
              </div>
            {/each}
          </div>
          {#each filteredRows as row, rowIndex}
            {@const sourceIndex = sourceIndexes.get(row)}
            <div class="table-workspace__grid-row" class:table-workspace__grid-row--selected={selectedRowIndexes.has(rowIndex)} role="row" style={`grid-template-columns: ${gridWithSelection};`}>
              <label class="table-workspace__check-cell">
                <input type="checkbox" class="table-workspace__check" checked={selectedRowIndexes.has(rowIndex)} on:change={() => handleToggleRowSelection(rowIndex)} aria-label={`选择第 ${rowIndex + 1} 行`} />
              </label>
              <span class="table-workspace__row-number" role="cell">{rowIndex + 1}</span>
              {#each row as original, columnIndex}
                {@const cell = displayCell(original, editedCells, sourceIndex, columnIndex)}
                <input
                  class:table-workspace__cell--active={selectedCell.row === rowIndex && selectedCell.column === columnIndex}
                  class:table-workspace__cell--edited={editedCells[sourceIndex + ':' + columnIndex] !== undefined}
                  readonly={!canEdit || /[\r\n]/.test(String(cell ?? ''))}
                  class:table-workspace__cell--null={cell === null || cell === undefined}
                  class:table-workspace__cell--empty={cell === ''}
                  class="table-workspace__cell"
                  role="cell"
                  value={cell ?? ''}
                  placeholder={cell === null || cell === undefined ? 'NULL' : cell === '' ? '∅' : ''}
                  title={getCellTitle(cell, browsingTable ? columnMetadata[resultData.columns[columnIndex]] : null)}
                  on:focus={() => selectedCell = { row: rowIndex, column: columnIndex }}
                  on:input={(event) => editCell(sourceIndex, columnIndex, event.currentTarget.value)}
                  on:dblclick={() => expandCell(rowIndex, columnIndex)}
                  on:keydown={event => event.key === 'F2' && expandCell(rowIndex, columnIndex)}
                  on:contextmenu={(event) => openContextMenu(event, rowIndex, row, columnIndex)}
                />
              {/each}
            </div>
          {/each}
        {:else if !errorMessage}
          <div class="table-workspace__empty">{isLoading ? '正在执行…' : '运行 SQL 后，执行结果将在这里显示'}</div>
        {/if}
      </div>
      {/if}
    </main>

    <aside class="table-workspace__details table-workspace__inspector">
      <section>
        <h2>对象信息</h2>
        <dl>
          {#if tableName}<div><dt>表</dt><dd>{tableName}</dd></div>{/if}
          <div><dt>数据库</dt><dd>{databaseName || '-'}</dd></div>
          {#if schemaName}<div><dt>Schema</dt><dd>{schemaName}</dd></div>{/if}
          {#if availableColumns.length}<div><dt>返回行</dt><dd>{filteredRows.length}</dd></div>{/if}
        </dl>
      </section>
      <section>
        <h2>查询历史</h2>
        {#if queryHistory.length === 0}<p class="table-workspace__muted">暂无历史</p>{:else}
          {#each queryHistory as item}
            <button type="button" class="table-workspace__history" on:click={() => useHistory(item)}>{item}</button>
          {/each}
        {/if}
      </section>
    </aside>
  </div>

  {#if availableColumns.length}
    <footer class="table-workspace__status">
      <span>{filteredRows.length} / {resultData?.rows?.length || 0} 行</span>
      {#if tableName && browsingTable}
        <div class="table-workspace__pagination">
          <button type="button" title="上一页" disabled={currentPage <= 1 || isLoading || isMutating || hasEdits} on:click={() => refreshTableData(currentPage - 1)}>‹</button>
          <span>{currentPage}</span>
          <button type="button" title="下一页" disabled={(resultData?.rows?.length || 0) < pageSize || isLoading || isMutating || hasEdits} on:click={() => refreshTableData(currentPage + 1)}>›</button>
          <select aria-label="每页显示条数" value={pageSize} disabled={isLoading || isMutating || hasEdits} on:change={async event => {
            const previous = pageSize;
            pageSize = Number(event.currentTarget.value);
            await refreshTableData(1);
            if (errorMessage) pageSize = previous;
          }}>
            {#each [25,50,100,200] as size}<option value={size}>{size} / 页</option>{/each}
          </select>
        </div>
      {/if}
      <span class="table-workspace__status-value">{analytical || !browsingTable ? '只读 · ' : ''}{selectionCount > 0 ? `已选 ${selectionCount} 行 · ` : ''}{selectedCell.row < 0 ? '未选择单元格' : `当前值：${formatStatusValue(selectedValue)}`}</span>
    </footer>
  {/if}

  {#if cellEditor}
    <DatabaseCellEditor cell={cellEditor} readOnly={!canEdit} onApply={applyCell} onClose={() => cellEditor = null} />
  {/if}

  {#if contextMenu}
    <div bind:this={contextMenuElement} use:portalToBody class="table-workspace__context-menu" style={`left:${contextMenu.x}px; top:${contextMenu.y}px;`} role="menu" tabindex="-1">
      <button type="button" on:click={() => expandCell(contextMenu.rowIndex, contextMenu.columnIndex)}>展开字段</button>
      <button type="button" on:click={() => copyText(contextMenu.row.join('\t'))}>复制行</button>
      {#if browsingTable}<button type="button" on:click={() => copyText(buildInsertSQL(mutationInput(contextMenu.row)))}>复制为 INSERT</button>{/if}
      {#if selectionCount > 1}
        <button type="button" on:click={copySelectedRows}>复制选中 {selectionCount} 行</button>
        {#if browsingTable}<button type="button" on:click={copySelectedRowsAsInsert}>复制选中为 INSERT</button>{/if}
      {/if}
      <button type="button" disabled={!canEdit || hasEdits} on:click={() => requestDelete(contextMenu.row)}>删除记录</button>
      {#if selectionCount > 1}
        <button type="button" disabled={!canEdit || hasEdits} on:click={requestBatchDelete}>删除选中 {selectionCount} 行</button>
      {/if}
    </div>
  {/if}

  <ConfirmDialog
    isOpen={Boolean(pendingDelete)}
    title={pendingDelete?.statements?.length > 1 ? '批量删除记录' : '删除记录'}
    message={pendingDelete?.message || ''}
    confirmText="删除"
    type="danger"
    onConfirm={deleteRow}
    onCancel={() => pendingDelete = null}
  />

  {#if bulkUpdateOpen}
    <div class="table-workspace__bulk-modal" role="dialog" aria-modal="true" aria-label="批量修改字段">
      <button type="button" class="table-workspace__bulk-backdrop" aria-label="关闭批量编辑" disabled={isMutating} on:click={() => bulkUpdateOpen = false}></button>
      <form class="table-workspace__bulk-panel" on:submit|preventDefault={applyBulkUpdate}>
        <h2>批量修改字段</h2>
        <p>将选中的 {selectionCount} 行同一字段更新为新值。</p>
        <div class="table-workspace__bulk-field">
          <span>字段</span>
          <TableFieldSelect label="批量更新字段" value={bulkUpdateColumn} columns={availableColumns}
            metadata={columnMetadata} onSelect={field => bulkUpdateColumn = field} />
        </div>
        <label>
          <span>新值</span>
          <input bind:value={bulkUpdateValue} placeholder="留空表示写入空字符串" />
        </label>
        <div class="table-workspace__bulk-actions">
          <button type="button" on:click={() => bulkUpdateOpen = false} disabled={isMutating}>取消</button>
          <button type="submit" disabled={isMutating || !bulkUpdateColumn}>应用</button>
        </div>
      </form>
    </div>
  {/if}
</div>

<style>
  .table-workspace { height: 100%; min-height: 0; display: flex; flex-direction: column; background: var(--bg-primary); color: var(--text-primary); }
  .table-workspace__header { min-height: 64px; padding: 0 18px; display: flex; align-items: stretch; gap: 22px; border-bottom: 1px solid var(--border-primary); }
  .table-workspace__identity { min-width: 210px; display: flex; align-items: center; gap: 10px; }
  .table-workspace__identity div { min-width: 0; display: grid; gap: 2px; }
  .table-workspace__identity strong { font-size: 15px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .table-workspace__identity span, .table-workspace__header-meta { color: var(--text-secondary); font-size: 12px; }
  .table-workspace__modes { display: flex; align-items: stretch; }
  .table-workspace__mode { min-width: 64px; border: 0; border-bottom: 3px solid transparent; background: transparent; color: var(--text-secondary); cursor: pointer; font-size: 13px; }
  .table-workspace__mode:hover { color: var(--text-primary); background: var(--bg-secondary); }
  .table-workspace__mode--active { color: #1586d1; border-bottom-color: #1586d1; font-weight: 650; }
  .table-workspace__header-meta { margin-left: auto; display: flex; align-items: center; }
  .table-workspace__toolbar { min-height: 44px; padding: 0 12px; display: flex; align-items: center; gap: 5px; border-bottom: 1px solid var(--border-primary); background: var(--bg-secondary); }
  .table-workspace__tool { width: 28px; height: 28px; border: 1px solid transparent; background: transparent; color: var(--text-secondary); cursor: pointer; font-size: 15px; }
  .table-workspace__tool:hover:not(:disabled) { color: #1586d1; border-color: var(--border-primary); background: var(--bg-primary); }
  .table-workspace__tool--primary { color: #fff; background: #1687d4; border-color: #1687d4; }
  .table-workspace__selection-bar { display: inline-flex; align-items: center; gap: 6px; margin-left: 4px; padding: 3px 8px 3px 10px; border: 1px solid var(--border-primary); border-radius: 999px; background: var(--bg-tertiary); }
  .table-workspace__selection-count { color: var(--text-secondary); font-size: 11px; font-weight: 600; white-space: nowrap; }
  .table-workspace__selection-action { min-height: 24px; padding: 0 10px; border: 1px solid var(--border-primary); border-radius: 999px; background: var(--bg-secondary); color: var(--text-primary); cursor: pointer; font-size: 11px; font-weight: 600; }
  .table-workspace__selection-action:hover:not(:disabled) { border-color: var(--accent-hover); color: var(--accent-hover); background: var(--accent-subtle); }
  .table-workspace__selection-action--danger { border-color: #fecaca; color: var(--ops-alert); background: color-mix(in srgb, var(--ops-alert) 8%, transparent); }
  .table-workspace__selection-action--danger:hover:not(:disabled) { border-color: #ef4444; color: #fff; background: #ef4444; }
  .table-workspace__tool--active { color: #1586d1; border-color: #1586d1; background: color-mix(in srgb, #1586d1 8%, transparent); }
  .table-workspace__tool:disabled { opacity: .5; cursor: not-allowed; }
  .table-workspace__divider { width: 1px; height: 20px; margin: 0 5px; background: var(--border-primary); }
  .table-workspace__toolbar-title { margin-left: 5px; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-secondary); font-size: 12px; }
  .table-workspace__filter { margin-left: auto; width: min(260px, 35%); height: 28px; padding: 0 8px; display: flex; align-items: center; gap: 6px; border: 1px solid var(--border-primary); background: var(--bg-primary); color: var(--text-secondary); }
  .table-workspace__filter:focus-within { border-color: #1586d1; }
  .table-workspace__filter input { min-width: 0; flex: 1; border: 0; outline: 0; background: transparent; color: inherit; font-size: 12px; }
  .table-workspace__query-builder { padding: 12px; display: grid; gap: 14px; border-bottom: 1px solid var(--border-primary); background: var(--bg-secondary); }
  .table-workspace__query-builder-head, .table-workspace__query-builder-section-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .table-workspace__query-builder-head > div:first-child { display: grid; gap: 3px; }
  .table-workspace__query-builder-head strong, .table-workspace__query-builder-section-head strong { font-size: 13px; }
  .table-workspace__query-builder-head span { color: var(--text-secondary); font-size: 11px; }
  .table-workspace__query-builder-actions, .table-workspace__query-builder-section-head { display: flex; align-items: center; gap: 8px; }
  .table-workspace__query-builder button { min-height: 26px; padding: 0 9px; border: 1px solid var(--border-primary); border-radius: 3px; background: var(--bg-primary); color: var(--text-primary); cursor: pointer; font-size: 12px; }
  .table-workspace__query-builder button:hover:not(:disabled) { border-color: #1586d1; color: #1586d1; }
  .table-workspace__query-builder button:disabled { opacity: .5; cursor: not-allowed; }
  .table-workspace__query-builder .table-workspace__query-builder-apply { border-color: #1687d4; background: #1687d4; color: #fff; }
  .table-workspace__query-builder-section { display: grid; gap: 8px; }
  .table-workspace__query-builder-rules { display: grid; gap: 6px; }
  .table-workspace__filter-rule, .table-workspace__sort-rule { display: grid; align-items: center; gap: 7px; }
  .table-workspace__filter-rule { grid-template-columns: 72px minmax(120px, 1fr) 128px minmax(160px, 2fr) 28px; }
  .table-workspace__sort-rule { grid-template-columns: 72px minmax(120px, 1fr) 100px 28px; max-width: 500px; }
  .table-workspace__filter-rule select, .table-workspace__filter-rule input, .table-workspace__filter-rule textarea, .table-workspace__sort-rule select { box-sizing: border-box; width: 100%; min-width: 0; min-height: 28px; padding: 4px 7px; border: 1px solid var(--border-primary); border-radius: 3px; outline: 0; background: var(--bg-primary); color: var(--text-primary); font-size: 12px; }
  .table-workspace__filter-rule textarea { height: 46px; resize: vertical; }
  .table-workspace__filter-rule select:focus, .table-workspace__filter-rule input:focus, .table-workspace__filter-rule textarea:focus, .table-workspace__sort-rule select:focus { border-color: #1586d1; }
  .table-workspace__rule-connector, .table-workspace__sort-rule > span, .table-workspace__rule-null-value { color: var(--text-secondary); font-size: 11px; }
  .table-workspace__rule-remove { width: 28px; padding: 0 !important; font-size: 17px !important; line-height: 1; }
  .table-workspace__query-builder-empty { margin: 0; padding: 8px 9px; border: 1px dashed var(--border-primary); color: var(--text-secondary); font-size: 12px; }
  .table-workspace__sql-panel { padding: 10px 12px; border-bottom: 1px solid var(--border-primary); background: var(--bg-secondary); }
  .sql-hints { padding-top: 7px; flex-wrap: wrap; gap: 4px 12px; display: flex; justify-content: space-between; color: var(--text-secondary); font-size: 11px; }
  .table-workspace__notice--success { display: flex; align-items: center; gap: 8px; padding: 10px 16px; background: color-mix(in srgb, var(--ops-success) 8%, var(--bg-secondary)); }
  .table-workspace__notice--success svg { color: var(--ops-success); }
  .table-workspace__notice--success span { color: var(--text-secondary); margin-left: 8px; }
  .table-workspace__batch { display: flex; align-items: center; gap: 12px; padding: 0 14px; border-bottom: 1px solid var(--border-primary); background: var(--bg-secondary); font-size: 12px; color: var(--text-secondary); }
  .table-workspace__batch nav { display: flex; flex: 1; min-width: 0; overflow-x: auto; scrollbar-width: thin; }
  .table-workspace__batch button { white-space: nowrap; padding: 10px 12px 8px; background: transparent; color: inherit; border: 0; border-bottom: 2px solid transparent; cursor: pointer; }
  .table-workspace__batch button[aria-pressed="true"] { color: var(--accent-hover); border-color: currentColor; font-weight: 600; }
  .table-workspace__batch button:hover:not(:disabled) { background: var(--bg-hover); }
  .table-workspace__batch .failed, .table-workspace__batch button.failed { color: var(--ops-alert); }
  .table-workspace__notice--success code { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin-left: 10px; color: var(--text-secondary); }
  .table-workspace__executed { padding: 16px; }
  .table-workspace__executed h2 { color: var(--text-secondary); font-size: 12px; margin: 0 0 8px; }
  .table-workspace__executed pre { white-space: pre-wrap; overflow-wrap: anywhere; font: 12px/1.6 ui-monospace, Menlo, monospace; }
  .table-workspace__notice { padding: 7px 12px; border-bottom: 1px solid var(--border-primary); font-size: 12px; }
  .table-workspace__notice--error { color: var(--ops-alert); background: color-mix(in srgb, var(--ops-alert) 10%, transparent); }
  .table-workspace__notice--reconnect { display: flex; align-items: center; gap: 12px; }
  .table-workspace__notice--reconnect button { padding: 2px 10px; border: 1px solid var(--ops-alert); border-radius: 3px; background: var(--bg-secondary); color: var(--ops-alert); cursor: pointer; font-size: 12px; }
  .table-workspace__notice--reconnect button:disabled { opacity: 0.6; cursor: default; }
  .table-workspace__notice--warning { color: var(--ops-warn); background: color-mix(in srgb, var(--ops-warn) 10%, transparent); }
  .table-workspace__content { min-height: 0; flex: 1; display: grid; grid-template-columns: minmax(0, 1fr) 236px; overflow: hidden; }
  .table-workspace__grid-wrap { min-width: 0; min-height: 0; overflow: auto; scrollbar-gutter: stable; }
  .table-workspace__grid-wrap::-webkit-scrollbar { width: 12px; height: 12px; }
  .table-workspace__grid-wrap::-webkit-scrollbar-track { background: var(--bg-secondary); }
  .table-workspace__grid-wrap::-webkit-scrollbar-thumb { background: #a7b4c7; border: 3px solid var(--bg-secondary); border-radius: 8px; }
  .table-workspace__grid { min-width: max-content; }
  .table-workspace__grid-head, .table-workspace__grid-row { display: grid; min-height: 32px; }
  .table-workspace__grid-head { position: sticky; top: 0; z-index: 2; background: var(--bg-secondary); border-bottom: 1px solid var(--border-primary); }
  .table-workspace__grid-row { border-bottom: 1px solid var(--border-primary); }
  .table-workspace__grid-row:hover { background: var(--bg-hover); }
  .table-workspace__grid-row--selected { background: var(--accent-subtle); }
  .table-workspace__check-head, .table-workspace__check-cell { position: sticky; left: 0; z-index: 1; display: flex; align-items: center; justify-content: center; background: inherit; border-right: 1px solid var(--border-primary); }
  .table-workspace__check-head { z-index: 3; background: var(--bg-secondary); }
  .table-workspace__grid-head .table-workspace__check-head { background: var(--bg-secondary); }
  .table-workspace__grid-row .table-workspace__check-cell { background: inherit; }
  .table-workspace__check { width: 14px; height: 14px; margin: 0; accent-color: var(--accent-hover); cursor: pointer; }
  .table-workspace__row-number { position: sticky; left: 36px; z-index: 1; padding: 8px 9px; text-align: right; color: var(--text-secondary); background: inherit; border-right: 1px solid var(--border-primary); font: 11px ui-monospace, SFMono-Regular, Menlo, monospace; }
  .table-workspace__grid-head .table-workspace__row-number { z-index: 3; background: var(--bg-secondary); }
  .table-workspace__grid-row--selected .table-workspace__row-number,
  .table-workspace__grid-row--selected .table-workspace__check-cell { background: var(--accent-subtle); }
  .table-workspace__column { position: relative; min-width: 0; min-height: 54px; border-right: 1px solid var(--border-primary); }
  .table-workspace__column-sort { width: 100%; min-height: 54px; padding: 6px 10px; display: grid; align-content: center; gap: 3px; overflow: hidden; border: 0; background: transparent; color: var(--text-secondary); text-align: left; cursor: pointer; font-size: 12px; font-weight: 650; }
  .table-workspace__column-name { overflow: hidden; color: var(--text-primary); text-overflow: ellipsis; white-space: nowrap; }
  .table-workspace__column-metadata { display: flex; gap: 6px; overflow: hidden; color: var(--text-secondary); font-size: 10px; font-weight: 500; line-height: 1.25; white-space: nowrap; }
  .table-workspace__column-metadata b { color: var(--accent-hover); }
  .table-workspace__column-metadata span { overflow: hidden; text-overflow: ellipsis; }
  .table-workspace__column:hover .table-workspace__column-sort, .table-workspace__column--sorted .table-workspace__column-sort { color: #1586d1; background: color-mix(in srgb, #1586d1 6%, transparent); }
  .table-workspace__column-resizer { position: absolute; top: 0; right: -5px; z-index: 4; width: 9px; height: 100%; padding: 0; border: 0; background: transparent; cursor: col-resize; }
  .table-workspace__column-resizer:hover, .table-workspace__column-resizer:focus-visible { background: color-mix(in srgb, #1586d1 42%, transparent); outline: 0; }
  .table-workspace__cell { min-width: 0; overflow: hidden; padding: 8px 10px; border: 0; border-right: 1px solid var(--border-primary); background: transparent; color: var(--text-primary); text-align: left; text-overflow: ellipsis; white-space: nowrap; cursor: cell; font-size: 12px; width: 100%; outline: 0; }
  .table-workspace__cell--active { box-shadow: inset 0 0 0 2px #2563eb; background: var(--bg-hover); z-index: 1; }
  .table-workspace__cell--null::placeholder,
  .table-workspace__cell--empty::placeholder {
    color: var(--text-tertiary);
    font-style: italic;
    opacity: 0.7;
  }
  .table-workspace__empty { min-height: 180px; display: flex; align-items: center; justify-content: center; color: var(--text-secondary); font-size: 13px; }
  .table-workspace__details { padding: 15px; border-left: 1px solid var(--border-primary); background: var(--bg-secondary); overflow-y: auto; }
  .table-workspace__details section + section { margin-top: 24px; }
  .table-workspace__details h2 { margin: 0 0 12px; font-size: 12px; font-weight: 700; }
  .table-workspace__details dl { margin: 0; display: grid; gap: 12px; }
  .table-workspace__details dl div { display: grid; gap: 3px; }
  .table-workspace__details dt { color: var(--text-secondary); font-size: 11px; }
  .table-workspace__details dd { margin: 0; overflow-wrap: anywhere; font-size: 12px; }
  .table-workspace__history { display: block; width: 100%; margin-bottom: 5px; padding: 7px; overflow: hidden; border: 1px solid transparent; background: transparent; color: var(--text-secondary); text-align: left; text-overflow: ellipsis; white-space: nowrap; cursor: pointer; font: 11px ui-monospace, SFMono-Regular, Menlo, monospace; }
  .table-workspace__history:hover { border-color: var(--border-primary); background: var(--bg-primary); color: var(--text-primary); }
  .table-workspace__muted { color: var(--text-secondary); font-size: 12px; }
  .table-workspace__status { min-height: 28px; padding: 0 12px; display: flex; align-items: center; justify-content: space-between; gap: 16px; overflow: hidden; border-top: 1px solid var(--border-primary); color: var(--text-secondary); background: var(--bg-secondary); font-size: 11px; }
  .table-workspace__status > * { flex-shrink: 0; }
  .table-workspace__status > .table-workspace__status-value { flex: 1 1 auto; min-width: 0; overflow: hidden; text-align: right; text-overflow: ellipsis; white-space: nowrap; }
  @media (max-width: 900px) { .table-workspace__content { grid-template-columns: 1fr; } .table-workspace__details { display: none; } .table-workspace__header { padding: 0 12px; gap: 8px; } .table-workspace__identity { min-width: 0; } .table-workspace__header-meta { display: none; } .table-workspace__filter-rule { grid-template-columns: 64px minmax(100px, 1fr) 110px minmax(130px, 2fr) 28px; } }
  @media (max-width: 640px) { .table-workspace__toolbar-title { display: none; } .table-workspace__filter { width: 190px; } }

  /* 查询台账：让上下文、操作与数据承担明确的层级。 */
  .table-workspace { container: table-panel / inline-size; }
  .table-workspace__context { min-height: 58px; padding: 0 20px; gap: 18px; background: var(--bg-secondary); border-bottom-color: var(--border-primary); }
  .table-workspace__identity { min-width: 190px; max-width: 38%; }
  .table-workspace__identity svg { color: var(--accent-hover); flex: none; }
  .table-workspace__identity strong { font-size: 14px; letter-spacing: 0; }
  .table-workspace__identity span, .table-workspace__header-meta { color: var(--text-secondary); font-size: 11px; }
  .table-workspace__modes { gap: 2px; }
  .table-workspace__mode { min-width: 54px; font-size: 12px; }
  .table-workspace__mode--active { color: var(--accent-hover); border-bottom-color: var(--accent-hover); }
  .table-workspace__query-strip { min-height: 48px; padding: 0 16px; gap: 6px; background: var(--bg-secondary); border-bottom-color: var(--border-primary); }
  .table-workspace__tool { width: auto; padding: 0 9px; height: 29px; border-radius: 5px; font-size: 12px; color: var(--text-primary); background: var(--bg-primary); border-color: var(--border-primary); }
  .table-workspace__tool:disabled { opacity: .52; }
  .table-workspace__filter { min-width: 146px; }
  .table-workspace__identity > div { min-width: 0; overflow: hidden; }
  .table-workspace__identity > div span { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .table-workspace__query-strip { flex-wrap: wrap; padding-block: 8px; flex: none; }
  .table-workspace__tool:hover:not(:disabled) { color: var(--accent-hover); border-color: #bdd1d4; background: var(--accent-subtle); }
  .table-workspace__tool--primary { background: var(--accent-hover); color: var(--bg-primary); border-color: var(--accent-hover); }
  .table-workspace__tool--active { color: var(--accent-hover); border-color: #9fc5c8; background: var(--accent-subtle); }
  .table-workspace__filter { height: 30px; border-radius: 4px; border-color: var(--border-primary); background: var(--bg-tertiary); }
  .table-workspace__content { grid-template-columns: minmax(0, 1fr) 250px; background: var(--bg-secondary); }
  .table-workspace__grid-head { background: var(--bg-tertiary); border-bottom-color: var(--border-primary); }
  .table-workspace__row-number { background: var(--bg-tertiary); border-right-color: var(--border-primary); color: var(--text-secondary); }
  .table-workspace__column { min-height: 46px; border-right-color: var(--border-primary); }
  .table-workspace__column-sort { min-height: 46px; padding: 6px 12px; gap: 4px; }
  .table-workspace__column-name { font-size: 12px; }
  .table-workspace__column-metadata { color: var(--text-secondary); font-size: 10px; }
  .table-workspace__column-accent { position: absolute; right: 0; bottom: 0; left: 0; height: 2px; background: var(--accent-hover); }
  .table-workspace__column:not(.table-workspace__column--sorted) .table-workspace__column-accent { display: none; }
  .table-workspace__grid-row { border-bottom-color: var(--border-primary); }
  .table-workspace__grid-row:hover { background: var(--bg-hover); }
  .table-workspace__grid-row--selected { background: var(--accent-subtle); }
  .table-workspace__cell { padding: 9px 12px; border-right-color: var(--border-primary); font: 12px "SFMono-Regular", Menlo, Consolas, monospace; }
  .table-workspace__cell--active { background: var(--bg-hover); box-shadow: inset 0 0 0 2px #2563eb; }
  .table-workspace__cell--edited { background: color-mix(in srgb, var(--ops-warn) 12%, transparent); color: var(--ops-warn); }
  .table-workspace__pagination { display: flex; align-items: center; gap: 5px; }
  .table-workspace__pagination button, .table-workspace__pagination select { min-width: 26px; height: 24px; border: 1px solid var(--border-primary); border-radius: 3px; background: var(--bg-secondary); color: var(--text-primary); font: inherit; }
  .table-workspace__pagination select { padding: 0 5px; }
  .table-workspace__context-menu {
    position: fixed;
    z-index: 20;
    min-width: 146px;
    padding: 4px;
    border: 1px solid var(--glass-border);
    border-radius: 12px;
    background: var(--glass-bg-strong);
    box-shadow: var(--shadow-lg), var(--shadow-glass);
    backdrop-filter: blur(calc(var(--glass-blur) + 6px)) saturate(var(--glass-saturate));
    -webkit-backdrop-filter: blur(calc(var(--glass-blur) + 6px)) saturate(var(--glass-saturate));
  }
  .table-workspace__context-menu button {
    display: block;
    width: 100%;
    padding: 7px 9px;
    border: 0;
    background: transparent;
    color: var(--text-primary);
    text-align: left;
    cursor: pointer;
    font-size: 12px;
    border-radius: 8px;
  }
  .table-workspace__context-menu button:hover:not(:disabled) {
    background: var(--accent-subtle);
    color: var(--ops-signal);
  }
  .table-workspace__bulk-modal { position: fixed; inset: 0; z-index: 40; display: grid; place-items: center; }
  .table-workspace__bulk-backdrop { position: absolute; inset: 0; background: rgba(15, 23, 42, 0.35); }
  .table-workspace__bulk-panel { position: relative; width: min(420px, calc(100vw - 32px)); padding: 18px; display: grid; gap: 12px; border: 1px solid var(--border-primary); border-radius: 12px; background: var(--bg-primary); box-shadow: var(--shadow-lg); }
  .table-workspace__bulk-panel h2 { margin: 0; font-size: 15px; }
  .table-workspace__bulk-panel p { margin: 0; color: var(--text-secondary); font-size: 12px; }
  .table-workspace__bulk-field, .table-workspace__bulk-panel label { display: grid; gap: 6px; font-size: 12px; color: var(--text-secondary); }
  .table-workspace__bulk-panel input { min-height: 32px; padding: 6px 8px; border: 1px solid var(--border-primary); border-radius: 4px; background: var(--bg-secondary); color: var(--text-primary); font-size: 13px; }
  .table-workspace__bulk-actions { display: flex; justify-content: flex-end; gap: 8px; }
  .table-workspace__bulk-actions button { min-height: 30px; padding: 0 12px; border: 1px solid var(--border-primary); border-radius: 4px; background: var(--bg-secondary); cursor: pointer; font-size: 12px; }
  .table-workspace__bulk-actions button[type="submit"] { border-color: #1687d4; background: #1687d4; color: #fff; }
  .table-workspace__inspector { padding: 18px 16px; border-left-color: var(--border-primary); background: var(--bg-tertiary); }
  .table-workspace__details h2 { margin-bottom: 10px; color: var(--text-primary); font-size: 11px; letter-spacing: .04em; }
  .table-workspace__details section + section { margin-top: 28px; }
  .table-workspace__details dl { gap: 10px; }
  .table-workspace__details dt { color: var(--text-secondary); }
  .table-workspace__details dd { color: var(--text-primary); }
  .table-workspace__status { min-height: 30px; padding: 7px 14px; background: var(--bg-secondary); border-top-color: var(--border-primary); color: var(--text-secondary); font: 11px "SFMono-Regular", Menlo, Consolas, monospace; }
  .table-workspace__toolbar { overflow-x: auto; }
  .table-workspace__toolbar > button { flex: none; }
  .table-workspace__pagination button:disabled { opacity: .45; }
  @container table-panel (max-width: 850px) {
    .table-workspace__content { grid-template-columns: minmax(0, 1fr); }
    .table-workspace__inspector, .table-workspace__header-meta { display: none; }
    .table-workspace__identity { min-width: 0; }
  }
  @container table-panel (max-width: 660px) {
    .table-workspace__filter-rule { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 28px; }
    .table-workspace__filter-rule > :last-child { grid-column: 3; grid-row: 1 / span 2; }
    .table-workspace__sort-rule { grid-template-columns: 64px minmax(0, 1fr) 76px 28px; }
    .table-workspace__header { gap: 8px; flex-wrap: wrap; padding: 6px 10px; flex: none; }
    .table-workspace__modes { min-height: 34px; }
    .table-workspace__query-strip { gap: 4px; padding-inline: 10px; }
    .table-workspace__tool { padding-inline: 6px; }
    .table-workspace__filter { flex: 1 1 135px; min-width: 135px; }
    .table-workspace__toolbar-title:empty, .table-workspace__divider { display: none; }
  }
</style>
