<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';

import { Page } from '@vben/common-ui';
import { EchartsUI, useEcharts, type EchartsUIType } from '@vben/plugins/echarts';
import { usePreferences } from '@vben/preferences';
import { watchDebounced } from '@vueuse/core';
import { Button, Card, Empty, Input, Modal, Select, Table, Tag, Tree, message } from 'ant-design-vue';
import { ClearOutlined, ClockCircleOutlined, CloudServerOutlined, CodeOutlined, DatabaseOutlined, DownloadOutlined, FieldTimeOutlined, FormatPainterOutlined, MenuFoldOutlined, MenuUnfoldOutlined, PlayCircleOutlined, ReloadOutlined, SaveOutlined, TableOutlined } from '@ant-design/icons-vue';

import TrinoSqlEditor from '#/components/TrinoSqlEditor.vue';
import { api } from '#/lakehouse-api';
import { isLakehouseMockEnabled } from '#/mock-api';
import {
  compactQueueSql,
  formatQueueDuration,
  formatQueueTimestamp,
  isQueueJobPending,
  queueStatusColor,
  queueStatusLabel,
  type QueryPriority,
  type QueryQueueEntry,
} from './queryQueue';
import { queryQueueDemo } from './queryQueueDemo';
import {
  defaultSavedQueries,
  loadSqlPlaygroundState,
  saveSqlPlaygroundState,
  type SqlQueryHistoryItem,
} from './sqlPlayground';
import {
  buildSampleQuery,
  createDemoQueryResult,
  exampleCatalogTables,
  exampleTableColumns,
  mockTableColumns,
  queryCatalogTables,
} from './sqlWorkbenchDemo';
import {
  createCatalogWorkbench,
  createDemoQueryWorkbench,
  createQueryWorkbench,
  catalogKey,
  databaseKey,
  exportRowsAsCsv,
  tableKey,
  type CatalogItem,
  type WorkbenchColumn,
  type WorkbenchResult,
  type WorkbenchStatus,
} from './sqlWorkbenchQuery';

const persisted = loadSqlPlaygroundState();
const isMock = isLakehouseMockEnabled();
const loaded = isMock && !persisted.selectedCatalog && !persisted.sql;
const { isDark } = usePreferences();
const sql = ref(loaded ? buildSampleQuery() : persisted.sql);
const sqlEditor = ref<{
  getExecutionText: () => string;
}>();
const hasSqlSelection = ref(false);
const status = ref<WorkbenchStatus>('idle');
const statusText = ref('准备就绪');
const elapsed = ref('');
const catalogCollapsed = ref(typeof window !== 'undefined' && window.innerWidth < 861);
const catalogWidth = ref(persisted.catalogWidth);
const catalogResizing = ref(false);
const selectedKeys = ref<string[]>(persisted.selectedKeys);
const expandedKeys = ref<string[]>(persisted.expandedKeys);
const catalogLoading = ref(false);
const catalogError = ref('');
const catalogKeyword = ref('');
const selectedCatalog = ref(persisted.selectedCatalog || (loaded ? 'lakehouse' : ''));
const availableCatalogs = ref<string[]>([]);
const activeExpandedKeys = computed({
  get: () => expandedKeys.value.filter((key) => isCatalogExpansionKey(key, selectedCatalog.value)),
  set: (keys: string[]) => {
    expandedKeys.value = [
      ...expandedKeys.value.filter((key) => !isCatalogExpansionKey(key, selectedCatalog.value)),
      ...keys,
    ];
  },
});
const catalogTables = ref<CatalogItem[]>(
  loaded ? [...queryCatalogTables, ...exampleCatalogTables] : persisted.tables,
);
const currentCatalogTables = computed(() =>
  catalogTables.value.filter((item) => item.catalog === selectedCatalog.value),
);
const previousGeneratedTable = persisted.tables.find(
  (item) => persisted.selectedKeys.includes(tableKey(item.catalog, item.database, item.table))
    && persisted.sql === tableQuery(item),
);
const generatedSql = ref<string | null>(
  loaded
    ? sql.value
    : persisted.generatedSql === undefined && previousGeneratedTable
      ? persisted.sql
      : persisted.generatedSql ?? null,
);
let catalogRequest = 0;
const initializedCatalogs = new Set<string>();
const tableColumns = ref<Record<string, Array<{ name: string; type?: string }>>>(
  loaded
    ? { ...mockTableColumns(), ...exampleTableColumns() }
    : persisted.tableColumns,
);
const resultRows = ref<Array<Record<string, any>>>([]);
const resultColumns = ref<WorkbenchColumn[]>([]);
const resultSummary = ref<WorkbenchResult>();
const resultPage = ref(1);
const resultPageSize = ref(50);
const queryHistory = ref<SqlQueryHistoryItem[]>(
  persisted.recent.length
    ? persisted.recent
    : loaded
      ? [
          {
            duration: '42 ms',
            id: 'query-20261118-001',
            sql: 'SELECT order_id, amount FROM lakehouse.ods.orders LIMIT 50;',
            status: 'success',
            time: '11/18 18:12',
          },
          {
            duration: '118 ms',
            id: 'query-20261118-002',
            sql: 'SELECT dt, count(*) FROM lakehouse.dws.growth_day GROUP BY dt;',
            status: 'success',
            time: '11/18 17:46',
          },
        ]
      : [],
);
const savedQueries = ref<Array<{ id: string; label: string; sql: string }>>(
  persisted.savedQueries.length ? persisted.savedQueries : defaultSavedQueries(),
);
const queueFilter = ref(persisted.queueFilter);
const queueGroup = ref(persisted.queueGroup || 'adhoc');
const queuePriority = ref<QueryPriority>(persisted.queuePriority);
const queueSummary = ref(persisted.queueSummary);
const activeResultTab = ref<'queue' | 'recent' | 'result' | 'saved'>('result');
const activeQueueTab = ref<'active' | 'recent'>('active');
const activeAnalysisTab = ref<'chart' | 'table'>('table');
const selectedQueueEntry = ref<QueryQueueEntry>();
let autoSelectedQueueId: string | undefined;
const savedModalOpen = ref(false);
const savedName = ref('');
const chartRef = ref<EchartsUIType>();
const { renderEcharts: renderChart } = useEcharts(chartRef);
let chartRenderVersion = 0;
let resizeStartX = 0;
let resizeStartWidth = 320;
let chartTimer: ReturnType<typeof setTimeout> | undefined;

const wb = (isMock
  ? createDemoQueryWorkbench(
      {
        catalog: selectedCatalog,
        elapsed,
        history: queryHistory,
        onDemoFinished: () => persistExplorer(),
        page: resultPage,
        pageSize: resultPageSize,
        priority: queuePriority,
        queueGroup,
        result: resultRows,
        resultColumns,
        resultSummary,
        summary: queueSummary,
      },
      setStatus,
      (queryText, queueId) => createDemoQueryResult(queryText, queueId),
      (queryText, groupId, priority) =>
        queryQueueDemo.submit({
          catalog: selectedCatalog.value || undefined,
          groupId,
          priority,
          sql: queryText,
        }),
      () => queryQueueDemo.overview(),
      (id) => queryQueueDemo.cancel(id),
    )
  : createQueryWorkbench(
      {
        catalog: selectedCatalog,
        elapsed,
        history: queryHistory,
        page: resultPage,
        pageSize: resultPageSize,
        priority: queuePriority,
        queueGroup,
        result: resultRows,
        resultColumns,
        resultSummary,
        summary: queueSummary,
      },
      setStatus,
    ));
const activeQueries = computed(() => visibleQueueEntries(wb.active.value));
const recentQueries = computed(() => visibleQueueEntries(wb.recent.value));
const displayedQueueEntries = computed(() =>
  activeQueueTab.value === 'active' ? activeQueries.value : recentQueries.value,
);
const catalogWorkbench = createCatalogWorkbench(currentCatalogTables);
const { filteredRows: visibleCatalogRows, searchRef: catalogFilter } = catalogWorkbench;
const resultDisplayColumns = computed(() => resultColumns.value.map((column) => {
  const values = resultRows.value
    .map((row) => row[column.dataIndex])
    .filter((value) => value !== '' && value !== null && value !== undefined);
  const numeric = values.length > 0 && values.every((value) => Number.isFinite(Number(value)));
  const maxLength = Math.max(
    column.title.length,
    ...values.slice(0, 200).map((value) => String(value).length),
  );
  return {
    ...column,
    align: numeric ? 'right' as const : 'left' as const,
    width: Math.min(340, Math.max(110, maxLength * 8 + 28)),
  };
}));

function populatedExampleResult() {
  const sample = createDemoQueryResult(sql.value);
  resultColumns.value = sample.columns.map((column) => ({ dataIndex: column.name, key: column.name, title: column.name, width: 160 }));
  resultRows.value = sample.rows.map((row, index) => sample.columns.reduce<Record<string, any>>((record, column, position) => {
    record[column.name] = String(row[position] ?? '');
    return record;
  }, { __rowKey: `sample-${index}` }));
  resultSummary.value = {
    analysis: sample.stats?.analysis as WorkbenchResult['analysis'],
    columns: resultColumns.value,
    elapsedMs: sample.elapsedMs,
    queryId: sample.queryId,
    rows: resultRows.value,
    summary: sample.stats?.summary as string,
    truncated: sample.truncated,
    warnings: sample.warnings ?? [],
  };
  elapsed.value = `${sample.elapsedMs} ms · ${sample.rows.length} 行`;
  setStatus('success', '演示结果');
}

function setStatus(next: WorkbenchStatus, text: string) {
  status.value = next;
  statusText.value = text;
}

function visibleQueueEntries(entries: QueryQueueEntry[]) {
  if (queueFilter.value === 'all') return entries;
  const own = wb.userQuery();
  const historyIds = new Set(queryHistory.value.flatMap((item) => [item.id, item.queueEntryId]));
  return entries.filter((entry) => entry.id === own?.id || entry.id === own?.queryId || historyIds.has(entry.id) || historyIds.has(entry.queryId ?? ''));
}

function quoteIdentifier(value: string) {
  return `"${value.replaceAll('"', '""')}"`;
}

function isCatalogExpansionKey(key: string, catalog: string) {
  return key === catalogKey(catalog) || key.startsWith(databaseKey(catalog, ''));
}

function tableQuery(item: CatalogItem) {
  const path = [item.catalog, item.database, item.table]
    .map((name) => /^[a-z_][a-z0-9_]*$/.test(name) ? name : quoteIdentifier(name))
    .join('.');
  return `SELECT *\nFROM ${path}`;
}

function treeTooltip(key: string, title: string) {
  if (key.startsWith('table:')) return key.slice(6).split('\x1f').join('.');
  if (key.startsWith('database:')) return key.slice(9).split('\x1f').join('.');
  return title;
}

function setGeneratedSql(value: string) {
  generatedSql.value = value;
  sql.value = value;
}

function setEditedSql(value: string) {
  generatedSql.value = null;
  sql.value = value;
}

async function loadCatalogTables(catalog: string, isCurrent: () => boolean): Promise<CatalogItem[]> {
  if (isMock) {
    return [...queryCatalogTables, ...exampleCatalogTables].filter((item) => item.catalog === catalog);
  }
  if (catalog === 'lakehouse') {
    const tables = await api.getLakehouseCatalogTables();
    return Array.isArray(tables) ? tables : [];
  }
  if (!catalog) return [];
  const result = await api.queryTrino({
    catalog,
    sql: `SHOW SCHEMAS IN ${quoteIdentifier(catalog)}`,
  });
  const schemaRows = Array.isArray(result?.rows) ? result.rows : [];
  const schemas = schemaRows.flatMap(([name]) =>
    typeof name === 'string' && name && name.toLowerCase() !== 'information_schema'
      ? [name]
      : [],
  );
  const tables: CatalogItem[] = [];
  // Limit concurrent metadata queries when a catalog has many schemas.
  for (let index = 0; index < schemas.length && isCurrent(); index += 4) {
    const batch = await Promise.all(schemas.slice(index, index + 4).map(async (database) => {
      const result = await api.queryTrino({
        catalog,
        sql: `SHOW TABLES IN ${quoteIdentifier(catalog)}.${quoteIdentifier(database)}`,
      });
      const tableRows = Array.isArray(result?.rows) ? result.rows : [];
      return tableRows.flatMap(([table]) =>
        typeof table === 'string' && table ? [{ catalog, database, table }] : [],
      );
    }));
    tables.push(...batch.flat());
  }
  return tables;
}

async function loadCatalog(discover = true) {
  const request = ++catalogRequest;
  const isCurrent = () => request === catalogRequest;
  catalogLoading.value = true;
  catalogError.value = '';
  try {
    if (discover) {
      if (isMock) {
        availableCatalogs.value = [...new Set(
          [...queryCatalogTables, ...exampleCatalogTables].map((item) => item.catalog),
        )];
      } else {
        const catalogs = await api.getTrinoCatalogs();
        if (!isCurrent()) return;
        availableCatalogs.value = Array.isArray(catalogs)
          ? catalogs.map(String).filter(Boolean)
          : [];
      }
      if (!availableCatalogs.value.includes(selectedCatalog.value)) {
        const next = availableCatalogs.value.includes('lakehouse')
          ? 'lakehouse'
          : availableCatalogs.value[0] ?? '';
        if (next !== selectedCatalog.value) setCatalog(next);
      }
    }
    const catalog = selectedCatalog.value;
    // A saved draft from an older workbench may already have mismatched SQL.
    if (previousGeneratedTable && generatedSql.value === persisted.sql
        && previousGeneratedTable.catalog !== catalog) {
      setGeneratedSql('');
    }
    const tables = await loadCatalogTables(catalog, isCurrent);
    if (!isCurrent()) return;
    catalogTables.value = tables.filter((item) => item.catalog === catalog && item.database && item.table);
    const rootKey = catalogKey(catalog);
    if (catalogTables.value.length && !initializedCatalogs.has(catalog)) {
      initializedCatalogs.add(catalog);
      if (!activeExpandedKeys.value.length) activeExpandedKeys.value = [rootKey];
    }
    if (generatedSql.value === '' && sql.value === '') {
      const table = catalogTables.value[0];
      if (table) {
        insertTable(tableKey(table.catalog, table.database, table.table));
        const keys = [rootKey, databaseKey(table.catalog, table.database)];
        expandedKeys.value = [...new Set([...expandedKeys.value, ...keys])];
      }
    }
    persistExplorer();
  } catch (cause) {
    if (isCurrent()) {
      catalogError.value = cause instanceof Error ? cause.message : '数据目录加载失败';
    }
  } finally {
    if (isCurrent()) catalogLoading.value = false;
  }
}

function setCatalog(catalog: string) {
  if (catalog === selectedCatalog.value) return;
  if (generatedSql.value !== null && sql.value === generatedSql.value) setGeneratedSql('');
  selectedCatalog.value = catalog;
  selectedKeys.value = [];
}

function changeCatalog(catalog: unknown) {
  if (typeof catalog !== 'string' || catalog === selectedCatalog.value) return;
  setCatalog(catalog);
  void loadCatalog(false);
}

async function loadTableColumns(item: CatalogItem) {
  const key = tableKey(item.catalog, item.database, item.table);
  if (tableColumns.value[key]) return;
  if (isMock) return;
  try {
    const fields = item.catalog === 'lakehouse'
      ? (await api.getLakehouseTableStructure(item.catalog, item.database, item.table))?.fields
        ?.map((field) => ({ name: field.name, type: field.dataType }))
      : ((await api.queryTrino({
          catalog: item.catalog,
          sql: `DESCRIBE ${[item.catalog, item.database, item.table].map(quoteIdentifier).join('.')}`,
        }))?.rows ?? []).flatMap(([name, type]) =>
          typeof name === 'string'
            ? [{ name, type: typeof type === 'string' ? type : undefined }]
            : [],
        );
    tableColumns.value = {
      ...tableColumns.value,
      [key]: fields ?? [],
    };
  } catch {
    // The query remains available when optional schema metadata is unavailable.
  }
}

function insertTable(key: string) {
  const item = currentCatalogTables.value.find((table) => tableKey(table.catalog, table.database, table.table) === key);
  if (!item) return;
  setGeneratedSql(tableQuery(item));
  selectedKeys.value = [key];
  activeResultTab.value = 'result';
  void loadTableColumns(item);
}

function handleTreeSelect(keys: Array<string | number>) {
  selectedKeys.value = keys.map(String);
  const key = selectedKeys.value[0];
  if (!key) return;
  if (key.startsWith('table:')) insertTable(key);
}

function handleCatalogKeyword(value: string) {
  catalogFilter.value = value;
  if (!value.trim()) return;
  expandedKeys.value = [...new Set([
    ...expandedKeys.value,
    ...visibleCatalogRows.value.flatMap((catalog) => [
      catalog.key,
      ...(catalog.children ?? []).map((database) => database.key),
    ]),
  ])];
}


const treeData = computed(() => visibleCatalogRows.value.map((catalog) => ({
  children: (catalog.children ?? []).map((database) => ({
    children: (database.children ?? []).map((table) => ({
      isLeaf: true,
      key: table.key,
      title: table.name,
    })),
    key: database.key,
    title: database.name,
  })),
  key: catalog.key,
  title: catalog.name,
})));

const catalogOptions = computed(() => [...new Set([
  selectedCatalog.value,
  ...availableCatalogs.value,
].filter(Boolean))].sort());

const trinoSchema = computed(() => currentCatalogTables.value.map((item) => ({
  ...item,
  columns: tableColumns.value[tableKey(item.catalog, item.database, item.table)],
})));

function changeQueueGroup(value: unknown) {
  const id = typeof value === 'string' ? value : '';
  if (!id || id === queueGroup.value) return;
  queueGroup.value = id;
  persistExplorer();
  void refreshQueue();
}

function formatSql() {
  const formatted = sql.value
    .replace(/\s+FROM\s+/i, '\nFROM ')
    .replace(/\s+WHERE\s+/i, '\nWHERE ')
    .replace(/\s+GROUP\s+BY\s+/i, '\nGROUP BY ')
    .replace(/\s+LIMIT\s+/i, '\nLIMIT ')
    .replace(/,\s*/g, ',\n  ')
    .trim();
  if (generatedSql.value === sql.value) setGeneratedSql(formatted);
  else setEditedSql(formatted);
}

function saveSql() {
  saveSqlFile();
}

function openSaveModal() {
  openSaveQuery();
}

function fetchDuration(value?: string) {
  if (!value) return '-';
  return formatQueueDuration(Date.now() - new Date(value).getTime());
}

function clearSql() {
  setEditedSql('');
  resultRows.value = [];
  resultSummary.value = undefined;
  elapsed.value = '';
  activeResultTab.value = 'result';
  activeAnalysisTab.value = 'table';
  setStatus('idle', '准备就绪');
}

function setSelection(value: boolean) {
  hasSqlSelection.value = value;
}

function runQuery() {
  const queryText = (sqlEditor.value?.getExecutionText() ?? sql.value).trim().replace(/;+\s*$/, '').trim();
  if (!queryText) {
    message.warning('请输入 SQL');
    return;
  }
  if (!queueGroup.value) {
    message.warning('请选择查询资源组');
    return;
  }
  activeResultTab.value = 'result';
  activeAnalysisTab.value = 'table';
  selectedQueueEntry.value = undefined;
  void wb.submit(queryText);
}

function exportResult() {
  exportRowsAsCsv(resultRows.value, resultColumns.value, resultSummary.value?.queryId ?? '');
}

function saveSqlFile() {
  if (!sql.value.trim()) return;
  const url = URL.createObjectURL(new Blob([sql.value, '\n'], { type: 'text/plain;charset=utf-8' }));
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = 'query.sql';
  anchor.click();
  URL.revokeObjectURL(url);
}

function openSaveQuery() {
  savedName.value = sql.value.match(/FROM\s+([\w.]+)/i)?.[1]?.split('.').pop() || '未命名查询';
  savedModalOpen.value = true;
}

function saveCurrentQuery() {
  const name = savedName.value.trim();
  if (!name) return;
  const last = savedQueries.value.find((entry) => entry.label === name);
  savedQueries.value = [
    { id: last?.id ?? `saved-${Date.now()}`, label: name, sql: sql.value },
    ...savedQueries.value.filter((entry) => entry.label !== name),
  ];
  savedModalOpen.value = false;
  persistExplorer();
}

function useSaved(saved: { sql: string }) {
  setEditedSql(saved.sql);
  activeResultTab.value = 'result';
  activeAnalysisTab.value = 'table';
  setStatus('idle', '准备就绪');
}

function useHistory(entry: SqlQueryHistoryItem) {
  setEditedSql(entry.sql);
  activeResultTab.value = 'result';
  activeAnalysisTab.value = 'table';
  setStatus('idle', '已载入历史 SQL');
}

function persistExplorer() {
  saveSqlPlaygroundState({
    catalogWidth: catalogWidth.value,
    expandedKeys: expandedKeys.value,
    generatedSql: generatedSql.value,
    queue: [],
    queueFilter: queueFilter.value,
    queueGroup: queueGroup.value,
    queuePriority: queuePriority.value,
    queueSummary: queueSummary.value,
    recent: queryHistory.value,
    savedQueries: savedQueries.value,
    selectedCatalog: selectedCatalog.value,
    selectedKeys: selectedKeys.value,
    sql: sql.value,
    tableColumns: tableColumns.value as Record<string, any>,
    tables: catalogTables.value,
    version: 1,
  });
}

function firstQueueEntry() {
  return wb.active.value[0];
}



function inspectQueueEntry(entry: QueryQueueEntry) {
  autoSelectedQueueId = undefined;
  selectedQueueEntry.value = selectedQueueEntry.value?.id === entry.id ? undefined : entry;
}

async function selectQueueEntry(entry: QueryQueueEntry) {
  autoSelectedQueueId = undefined;
  selectedQueueEntry.value = entry;
  setEditedSql(entry.sqlPreview);
  await wb.open(entry);
  if (entry.status === 'success') {
    activeResultTab.value = 'result';
    activeQueueTab.value = 'recent';
    activeAnalysisTab.value = 'table';
  } else {
    activeResultTab.value = 'queue';
    activeQueueTab.value = 'active';
  }
}

async function cancelEntry(entry: QueryQueueEntry) {
  await wb.cancel(entry);
}

async function refreshQueue() {
  await wb.refresh();
}

function handleResultPageChange(current: number, size: number) {
  resultPage.value = current;
  resultPageSize.value = size;
}

function visibleResultRows() {
  const start = (resultPage.value - 1) * resultPageSize.value;
  return resultRows.value.slice(start, start + resultPageSize.value);
}


const analysis = computed(() => resultSummary.value?.analysis);

function chartNumber(value: unknown): number | null {
  if (value === null || value === undefined || typeof value === 'boolean') return null;
  if (typeof value === 'string') {
    const text = value.trim();
    if (!text) return null;
    const parsed = Number(text);
    return Number.isFinite(parsed) ? parsed : null;
  }
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  return null;
}

function isBlankChartValue(value: unknown) {
  return value === null || value === undefined || (typeof value === 'string' && !value.trim());
}

function isNumericResultColumn(rows: Array<Record<string, any>>, key: string) {
  let found = false;
  for (const row of rows) {
    const value = row[key];
    if (isBlankChartValue(value)) continue;
    if (typeof value === 'boolean' || chartNumber(value) === null) return false;
    found = true;
  }
  return found;
}

function chartUnit(metaUnit: string | undefined, metaMetric: string | undefined, column: WorkbenchColumn) {
  const explicit = metaUnit?.trim();
  if (explicit && /^(?:%|‰|ms|s|秒|分钟|min|h|小时|次|个|条|行|元|GB|MB|KB|TB|G|B)$/i.test(explicit)) {
    return explicit.toLowerCase() === 'ms' ? 'ms' : explicit.toUpperCase();
  }
  const source = `${metaMetric ?? ''} ${column.dataIndex} ${column.title}`;
  const match = source.match(/(?:^|[\s_·/])(GB|MB|KB|TB|ms|%|G)(?:$|[\s_·/])/i);
  if (!match?.[1]) return '';
  const unit = match[1];
  return unit === 'ms' || unit === '%' ? unit : unit.toUpperCase();
}

const resultChartData = computed(() => {
  const rows = resultRows.value;
  const meta = analysis.value;
  const columns: WorkbenchColumn[] = resultColumns.value.length
    ? resultColumns.value
    : (rows[0]
        ? Object.keys(rows[0])
            .filter((key) => !key.startsWith('__'))
            .map((key) => ({ dataIndex: key, key, title: key }))
        : []);
  const numericColumns = columns.filter((column) =>
    !String(column.dataIndex).startsWith('__') && isNumericResultColumn(rows, column.dataIndex),
  );
  if (!rows.length || !numericColumns.length) {
    return {
      average: undefined,
      hasChart: false,
      labels: [] as string[],
      metricLabel: '',
      peak: undefined,
      series: [] as Array<{ data: Array<number | null>; name: string }>,
      unit: '',
    };
  }
  const metricName = (meta?.metric ?? '').split('·')[0]?.trim().toLowerCase() ?? '';
  const scoreColumn = (column: WorkbenchColumn) => {
    const keys = [String(column.dataIndex), String(column.title)].map((key) => key.toLowerCase());
    if (metricName && keys.some((key) => key === metricName || (key.length >= 2 && (metricName.includes(key) || key.includes(metricName))))) return 2;
    return /max|value|metric|amount|contribution|sent|total|peak|gb|_g$/i.test(`${column.dataIndex} ${column.title}`) ? 1 : 0;
  };
  let metricColumn = numericColumns[0]!;
  let bestScore = -1;
  for (const column of numericColumns) {
    const score = scoreColumn(column);
    if (score > bestScore) {
      bestScore = score;
      metricColumn = column;
    }
  }
  const unit = chartUnit(meta?.unit, meta?.metric, metricColumn);
  const metricLabel = meta?.metric?.trim() || String(metricColumn.title || metricColumn.dataIndex);
  const otherColumns = columns.filter((column) =>
    column.dataIndex !== metricColumn.dataIndex && !String(column.dataIndex).startsWith('__'),
  );
  const categories = (meta?.categories ?? []).filter(
    (category): category is string => typeof category === 'string' && category.length > 0,
  );
  let categoryColumn: WorkbenchColumn | undefined;
  if (categories.length) {
    const expected = new Set(categories);
    let bestCategory = 0;
    for (const column of otherColumns) {
      const values = new Set(rows.map((row) => row[column.dataIndex]).filter((value) => !isBlankChartValue(value)).map(String));
      let hits = 0;
      for (const value of values) if (expected.has(value)) hits += 1;
      if (!hits) continue;
      const score = hits * 2 + (/first_name|business|category|name|channel/i.test(String(column.dataIndex)) ? 1 : 0);
      if (score > bestCategory) {
        bestCategory = score;
        categoryColumn = column;
      }
    }
  }
  const labelColumns = otherColumns.filter((column) => column.dataIndex !== categoryColumn?.dataIndex);
  const labelScore = (column: WorkbenchColumn) => {
    const values = rows.map((row) => row[column.dataIndex]).filter((value) => !isBlankChartValue(value));
    const hasText = values.some((value) => typeof value === 'string' && !Number.isFinite(Number(value)));
    const key = String(column.dataIndex);
    const dateScore = /^(dt|date|day)$/i.test(key) ? 4 : /(?:^|_)dt$|date|day/i.test(key) ? 3 : /time|timestmp|month/i.test(key) ? 2 : 0;
    if (hasText || dateScore) return Math.max(dateScore, hasText ? 1 : 0);
    return 0;
  };
  let labelColumn: WorkbenchColumn | undefined;
  let bestLabel = 0;
  for (const column of labelColumns) {
    const score = labelScore(column);
    if (score > bestLabel) {
      bestLabel = score;
      labelColumn = column;
    }
  }
  const rawLabels = rows.map((row, index) => {
    if (!labelColumn) return String(index + 1);
    const value = row[labelColumn.dataIndex];
    return isBlankChartValue(value) ? `#${index + 1}` : String(value);
  });
  const labels = labelColumn ? [...new Set(rawLabels)].sort() : rawLabels;
  let series: Array<{ data: Array<number | null>; name: string }> = [];
  if (categoryColumn && categories.length) {
    const categoryKey = categoryColumn.dataIndex;
    series = categories.map((category) => {
      const points = new Map<string, number | null>();
      rows.forEach((row, index) => {
        const value = row[categoryKey];
        if (isBlankChartValue(value) || String(value) !== category) return;
        if (!points.has(rawLabels[index]!)) {
          points.set(rawLabels[index]!, chartNumber(row[metricColumn.dataIndex]));
        }
      });
      return {
        data: labels.map((label) => points.get(label) ?? null),
        name: category,
      };
    }).filter((item) => item.data.some((value) => value !== null));
  }
  if (!series.length) {
    series = [{
      data: rows.map((row) => chartNumber(row[metricColumn.dataIndex])),
      name: metricLabel,
    }];
  }
  const summed = series.length > 1
    ? labels.map((_, index) => {
        const values = series.map((item) => item.data[index]).filter((value): value is number => value !== null);
        return values.length ? values.reduce((sum, value) => sum + value, 0) : null;
      })
    : series[0]!.data;
  const points = summed.filter((value): value is number => value !== null);
  return {
    average: points.length ? Number((points.reduce((sum, value) => sum + value, 0) / points.length).toFixed(2)) : undefined,
    hasChart: true,
    labels,
    metricLabel,
    peak: points.length ? Math.max(...points) : undefined,
    series,
    unit,
  };
});

const resultChartOption = computed<any>(() => {
  const chart = resultChartData.value;
  const labelColor = isDark.value ? '#94a3b8' : '#64748b';
  const axisColor = isDark.value ? '#334155' : '#e2e8f0';
  const splitColor = isDark.value ? '#1e293b' : '#f1f5f9';
  const valueText = (value: unknown) => {
    if (value === null || value === undefined || value === '' || typeof value === 'boolean') return '缺失';
    const numeric = Number(value);
    return Number.isFinite(numeric) ? `${numeric.toFixed(2)}${chart.unit ? ` ${chart.unit}` : ''}` : '缺失';
  };
  return {
    color: isDark.value ? ['#2dd4bf', '#60a5fa', '#fbbf24'] : ['#0f766e', '#2563eb', '#d97706'],
    grid: { bottom: chart.series.length > 1 ? 55 : 35, left: 54, right: 24, top: 20 },
    legend: chart.series.length > 1
      ? { bottom: 0, icon: 'roundRect', itemHeight: 7, itemWidth: 13, textStyle: { color: labelColor } }
      : undefined,
    series: chart.series.map((item) => ({
      ...(chart.series.length === 1 ? { areaStyle: { opacity: 0.16 } } : {}),
      connectNulls: false,
      data: item.data,
      name: item.name,
      showSymbol: item.data.filter((value) => value !== null).length === 1,
      type: 'line',
    })),
    tooltip: {
      backgroundColor: isDark.value ? '#1e293b' : '#ffffff',
      borderColor: axisColor,
      renderMode: 'richText',
      textStyle: { color: isDark.value ? '#e2e8f0' : '#0f172a' },
      trigger: 'axis',
      valueFormatter: valueText,
    },
    xAxis: { axisLabel: { color: labelColor, hideOverlap: true, margin: 10 }, axisLine: { lineStyle: { color: axisColor } }, boundaryGap: false, data: chart.labels, type: 'category' },
    yAxis: {
      axisLabel: {
        color: labelColor,
        formatter: (value: number) => `${value}${chart.unit ? ` ${chart.unit}` : ''}`,
      },
      splitLine: { lineStyle: { color: splitColor } },
      type: 'value',
    },
  };
});

function scheduleChart() {
  if (chartTimer) clearTimeout(chartTimer);
  if (!resultChartData.value.hasChart || activeResultTab.value !== 'result' || activeAnalysisTab.value !== 'chart') return;
  const renderVersion = ++chartRenderVersion;
  chartTimer = setTimeout(async () => {
    if (renderVersion === chartRenderVersion) await renderChart(resultChartOption.value);
  }, 60);
}

watch(activeAnalysisTab, (tab) => {
  if (tab === 'chart' && !resultChartData.value.hasChart) {
    activeAnalysisTab.value = 'table';
  }
});
watch(resultChartData, (chart) => {
  if (!chart.hasChart && activeAnalysisTab.value === 'chart') {
    activeAnalysisTab.value = 'table';
  }
});


function stopCatalogResize() {
  if (!catalogResizing.value) return;
  catalogResizing.value = false;
  document.removeEventListener('pointermove', resizeCatalog);
  document.removeEventListener('pointerup', stopCatalogResize);
  document.body.style.cursor = '';
  document.body.style.userSelect = '';
}

function resizeCatalog(event: PointerEvent) {
  catalogWidth.value = Math.min(560, Math.max(220, resizeStartWidth + event.clientX - resizeStartX));
}

function startCatalogResize(event: PointerEvent) {
  catalogResizing.value = true;
  resizeStartX = event.clientX;
  resizeStartWidth = catalogWidth.value;
  document.addEventListener('pointermove', resizeCatalog);
  document.addEventListener('pointerup', stopCatalogResize);
}

watchDebounced([sql, generatedSql, expandedKeys, selectedKeys, selectedCatalog, queuePriority, queueFilter], persistExplorer, {
  debounce: 250,
});
watch(activeResultTab, scheduleChart);
watch(activeAnalysisTab, scheduleChart);
watch(statusText, () => {
  const next = wb.userQuery();
  if (next && isQueueJobPending(next.status)) {
    selectedQueueEntry.value = next;
    autoSelectedQueueId = next.id;
    return;
  }
  if (autoSelectedQueueId && selectedQueueEntry.value?.id === autoSelectedQueueId) {
    selectedQueueEntry.value = undefined;
    autoSelectedQueueId = undefined;
  }
});
watch(queueGroup, persistExplorer);
watch(isDark, scheduleChart);
watch(() => resultRows.value.length, () => {
  scheduleChart();
  resultPage.value = 1;
});
watch(resultRows, scheduleChart, { deep: true });
watch(resultSummary, scheduleChart);

onMounted(async () => {
  wb.start();
  await loadCatalog();
  if (loaded) {
    populatedExampleResult();
  }
  await nextTick();
  scheduleChart();
  if (new URLSearchParams(window.location.search).get('panel') === 'queue') {
    activeResultTab.value = 'queue';
  }
});

onActivated(() => {
  wb.start();
  void refreshQueue();
});

onDeactivated(() => wb.stop());

onBeforeUnmount(() => {
  persistExplorer();
  catalogRequest++;
  wb.stop();
  stopCatalogResize();
  if (chartTimer) clearTimeout(chartTimer);
});
</script>

<template>
  <Page auto-content-height content-class="sql-content">
    <div class="sql-workbench">
      <aside
        class="catalog-pane"
        :class="{ 'is-collapsed': catalogCollapsed }"
        :style="{ width: catalogCollapsed ? '40px' : `${catalogWidth}px` }"
      >
        <Card :bordered="false" :body-style="{ padding: '0' }" class="pane-card catalog-card">
          <div v-if="catalogCollapsed" class="catalog-collapsed-bar">
            <Button size="small" type="text" title="展开数据目录" aria-label="展开数据目录" @click="catalogCollapsed = false">
              <MenuUnfoldOutlined />
            </Button>
          </div>
          <template v-else>
            <div class="catalog-head">
              <div class="catalog-heading">
                <DatabaseOutlined class="heading-icon" />
                <strong>数据目录</strong>
              </div>
              <div class="catalog-actions">
                <Button size="small" type="text" title="刷新数据目录" aria-label="刷新数据目录" :loading="catalogLoading" @click="loadCatalog()">
                  <ReloadOutlined />
                </Button>
                <Button size="small" type="text" title="收起数据目录" aria-label="收起数据目录" @click="catalogCollapsed = true">
                  <MenuFoldOutlined />
                </Button>
              </div>
            </div>
            <div class="catalog-search">
              <Input
                v-model:value="catalogKeyword"
                placeholder="搜索库 / 表"
                allow-clear
                size="small"
                @input="handleCatalogKeyword(($event.target as HTMLInputElement).value)"
              />
            </div>
            <div v-if="catalogError" class="catalog-error">{{ catalogError }}</div>
            <div v-else-if="!catalogLoading && !treeData.length" class="tree-empty">暂无可用数据表</div>
            <div v-else class="catalog-tree-wrap">
              <Tree
                :key="selectedCatalog"
                v-model:expanded-keys="activeExpandedKeys"
                v-model:selected-keys="selectedKeys"
                :loading="catalogLoading"
                :tree-data="treeData"
                :field-names="{ children: 'children', key: 'key', title: 'title' }"
                block-node
                class="catalog-tree"
                @select="handleTreeSelect"
                @select-all="(keys: Array<string | number>) => keys.length && handleTreeSelect(keys)"
              >
                <template #title="{ title, key }">
                  <span class="tree-title" :title="treeTooltip(String(key), String(title))">
                    <TableOutlined v-if="String(key).startsWith('table:')" class="tree-node-icon" />
                    <DatabaseOutlined v-else class="tree-node-icon" />
                    <span class="tree-title-text">{{ title }}</span>
                  </span>
                </template>
              </Tree>
            </div>
          </template>
        </Card>
      </aside>
      <div
        v-if="!catalogCollapsed"
        class="catalog-resize"
        role="separator"
        aria-label="调整数据目录宽度"
        :aria-valuemax="560"
        :aria-valuemin="220"
        :aria-valuenow="catalogWidth"
        @pointerdown="startCatalogResize"
      >
        <span :class="{ active: catalogResizing }"></span>
      </div>

      <main class="workbench-main">
        <Card :bordered="false" :body-style="{ padding: '0' }" class="pane-card editor-panel">
          <div class="editor-toolbar">
            <div class="editor-heading">
              <CodeOutlined class="heading-icon" />
              <strong>查询编辑器</strong>
              <Tag class="sql-mode-tag">{{ isMock ? '演示数据' : '只读查询' }}</Tag>
            </div>
            <div class="editor-actions">
              <Select
                :value="selectedCatalog || undefined"
                class="catalog-choice"
                :options="catalogOptions.map((catalog) => ({ label: catalog, value: catalog }))"
                size="small"
                title="查询 Catalog"
                @update:value="changeCatalog"
              />
              <Button size="small" type="text" @click="formatSql">
                <template #icon><FormatPainterOutlined /></template>格式化
              </Button>
              <Button size="small" type="text" @click="clearSql">
                <template #icon><ClearOutlined /></template>清空
              </Button>
              <Button size="small" type="text" :disabled="!sql" @click="openSaveModal">
                <template #icon><SaveOutlined /></template>保存
              </Button>
              <Button size="small" type="text" :disabled="!sql" @click="saveSql">
                <template #icon><DownloadOutlined /></template>下载
              </Button>
            </div>
          </div>
          <div class="editor-body">
            <TrinoSqlEditor
              ref="sqlEditor"
              :model-value="sql"
              :schema="trinoSchema"
              height="100%"
              @execute="runQuery"
              @selection-change="setSelection"
              @update:model-value="setEditedSql"
            />
          </div>
          <div class="editor-submit">
            <div class="editor-status">
              <span class="status-dot" :class="`is-${status}`"></span>
              <span class="status-text">{{ statusText }}</span>
              <span v-if="hasSqlSelection" class="selection-hint">仅执行选中内容</span>
              <span class="shortcut-hint"><kbd>Ctrl/⌘</kbd><kbd>Enter</kbd> 运行</span>
            </div>
            <div class="queue-controls">
              <Select
                :value="queueGroup || undefined"
                class="queue-group-select"
                placeholder="查询资源组"
                @update:value="changeQueueGroup"
              >
                <Select.Option
                  v-for="group in queueSummary?.groups ?? []"
                  :key="group.id"
                  :value="group.id"
                  :disabled="!group.available"
                >
                  <span class="queue-group-option">
                    <span>{{ group.name }}</span>
                    <small>{{ group.available ? `等待 ${group.waiting} · 约 ${group.estimatedWaitSeconds} 秒` : '暂不可用' }}</small>
                  </span>
                </Select.Option>
              </Select>
              <Select v-model:value="queuePriority" class="priority-select">
                <Select.Option value="interactive"><FieldTimeOutlined /> 交互优先</Select.Option>
                <Select.Option value="normal"><ClockCircleOutlined /> 普通队列</Select.Option>
              </Select>
              <Button type="primary" :disabled="!queueGroup" :loading="wb.submitting.value" @click="runQuery">
                <template #icon><PlayCircleOutlined /></template>
                {{ hasSqlSelection ? '运行选中 SQL' : '运行 SQL' }}
              </Button>
            </div>
          </div>
        </Card>

        <Card :bordered="false" :body-style="{ padding: '0' }" class="pane-card result-panel">
          <div class="result-toolbar">
            <div class="panel-tabs">
              <button type="button" :class="{ active: activeResultTab === 'result' }" @click="activeResultTab = 'result'">
                查询结果<span v-if="resultRows.length" class="result-count">{{ resultRows.length }}</span>
              </button>
              <button type="button" :class="{ active: activeResultTab === 'queue' }" @click="activeResultTab = 'queue'">
                查询队列<span v-if="activeQueries.length" class="result-count">{{ activeQueries.length }}</span>
              </button>
              <button type="button" :class="{ active: activeResultTab === 'saved' }" @click="activeResultTab = 'saved'">
                已保存<span v-if="savedQueries.length" class="result-count">{{ savedQueries.length }}</span>
              </button>
              <button type="button" :class="{ active: activeResultTab === 'recent' }" @click="activeResultTab = 'recent'">
                最近查询<span v-if="queryHistory.length" class="result-count">{{ queryHistory.length }}</span>
              </button>
            </div>
            <div class="result-tools">
              <template v-if="activeResultTab === 'result'">
                <Tag v-if="resultSummary?.queryId" class="query-id">{{ resultSummary.queryId }}</Tag>
                <Button size="small" type="text" :disabled="!resultRows.length" @click="exportResult">
                  <template #icon><DownloadOutlined /></template>导出 CSV
                </Button>
              </template>
              <template v-else-if="activeResultTab === 'queue'">
                <Button size="small" type="text" :loading="wb.activeLoading.value" @click="refreshQueue">
                  <template #icon><ReloadOutlined /></template>刷新
                </Button>
              </template>
              <template v-else-if="activeResultTab === 'saved'">
                <Button size="small" type="text" :disabled="!sql" @click="openSaveModal">
                  <template #icon><SaveOutlined /></template>保存当前 SQL
                </Button>
              </template>
            </div>
          </div>

          <div v-show="activeResultTab === 'result'" class="result-content">
            <div v-if="status === 'queued' || status === 'running'" class="execution-state">
              <span class="execution-spinner"><ReloadOutlined /></span>
              <div class="execution-copy">
                <strong>{{ statusText }}</strong>
                <p>{{ status === 'queued' ? '等待资源组空闲后自动执行。' : '正在读取数据，完成后会显示结果。' }}</p>
              </div>
              <Button
                v-if="firstQueueEntry()"
                size="small"
                danger
                :loading="wb.cancelling.value === firstQueueEntry()?.id"
                @click="cancelEntry(firstQueueEntry() as QueryQueueEntry)"
              >取消查询</Button>
            </div>
            <div v-else-if="status === 'failed'" class="result-error">
              <div>
                <strong>查询未完成</strong>
                <p>{{ wb.error.value || statusText }}</p>
              </div>
            </div>
            <template v-else-if="resultRows.length">
              <div class="result-summary-row">
                <span class="summary-message" :title="resultSummary?.summary">{{ resultSummary?.summary || `共 ${resultRows.length} 行结果` }}</span>
                <div v-if="resultChartData.hasChart" class="result-tab-switch">
                  <button type="button" :class="{ active: activeAnalysisTab === 'table' }" @click="activeAnalysisTab = 'table'">明细</button>
                  <button type="button" :class="{ active: activeAnalysisTab === 'chart' }" @click="activeAnalysisTab = 'chart'">趋势图</button>
                </div>
              </div>
              <div v-if="activeAnalysisTab === 'chart' && resultChartData.hasChart" class="chart-box">
                <div class="chart-title">
                  <div>
                    <span class="chart-label">{{ analysis?.filters || '查询结果' }}</span>
                    <small>{{ resultChartData.metricLabel || '指标值' }}{{ resultChartData.unit && !resultChartData.metricLabel.toLowerCase().includes(resultChartData.unit.toLowerCase()) ? ` · ${resultChartData.unit}` : '' }}</small>
                  </div>
                  <div v-if="resultChartData.average !== undefined || resultChartData.peak !== undefined" class="chart-metrics">
                    <span>平均 <strong>{{ resultChartData.average?.toFixed(2) ?? '-' }}</strong></span>
                    <span>峰值 <strong>{{ resultChartData.peak?.toFixed(2) ?? '-' }}</strong></span>
                    <span>数据点 <strong>{{ resultRows.length }}</strong></span>
                  </div>
                </div>
                <div class="chart-canvas">
                  <EchartsUI ref="chartRef" height="100%" />
                </div>
                <div v-if="resultSummary?.warnings?.length" class="chart-note">{{ resultSummary.warnings.join(' ') }}</div>
              </div>
              <div v-else class="result-table-wrap">
                <Table
                  :columns="resultDisplayColumns"
                  :data-source="visibleResultRows()"
                  :pagination="false"
                  :scroll="{ x: 'max-content' }"
                  class="result-table"
                  row-key="__rowKey"
                  size="small"
                />
              </div>
              <div class="result-footer">
                <span class="result-footer-meta">{{ elapsed }} · 数据按当前环境权限过滤</span>
                <a-pagination
                  v-if="activeAnalysisTab === 'table'"
                  v-model:current="resultPage"
                  v-model:page-size="resultPageSize"
                  :total="resultRows.length"
                  :page-size-options="['20', '50', '100', '200']"
                  show-size-changer
                  size="small"
                  @change="handleResultPageChange"
                />
              </div>
            </template>
            <div v-else class="result-empty">
              <Empty :image="Empty.PRESENTED_IMAGE_SIMPLE" description="运行 SQL 后显示结果" />
            </div>
          </div>

          <div v-show="activeResultTab === 'queue'" class="queue-panel">
            <div class="queue-head">
              <div class="sub-tabs">
                <button type="button" :class="{ active: activeQueueTab === 'active' }" @click="activeQueueTab = 'active'">
                  执行中 <span>{{ wb.active.value.length }}</span>
                </button>
                <button type="button" :class="{ active: activeQueueTab === 'recent' }" @click="activeQueueTab = 'recent'; wb.loadRecent()">
                  最近完成 <span>{{ wb.recent.value.length }}</span>
                </button>
              </div>
              <div class="queue-filters">
                <button type="button" :class="{ active: queueFilter === 'all' }" @click="queueFilter = 'all'">所有</button>
                <button type="button" :class="{ active: queueFilter === 'mine' }" @click="queueFilter = 'mine'">我的</button>
              </div>
            </div>
            <details class="queue-stats">
              <summary>
                <span class="queue-stats-title">资源与队列概览</span>
                <span class="queue-stats-brief">运行 {{ queueSummary?.stats.running ?? '-' }} · 等待 {{ queueSummary?.stats.waiting ?? '-' }} · P95 {{ queueSummary?.stats.p95WaitSeconds ?? '-' }} 秒 · 今日成功 {{ queueSummary?.stats.successToday ?? '-' }}</span>
              </summary>
              <div class="queue-stats-body">
                <div class="queue-stat-grid">
                  <div class="queue-stat"><span>运行中</span><strong>{{ queueSummary?.stats.running ?? '-' }}</strong></div>
                  <div class="queue-stat"><span>等待中</span><strong>{{ queueSummary?.stats.waiting ?? '-' }}</strong></div>
                  <div class="queue-stat"><span>P95 等待</span><strong>{{ queueSummary?.stats.p95WaitSeconds ?? '-' }}<small> 秒</small></strong></div>
                  <div class="queue-stat"><span>今日成功</span><strong>{{ queueSummary?.stats.successToday ?? '-' }}</strong></div>
                </div>
                <div v-if="queueSummary?.groups?.length" class="queue-group-usage">
                  <div v-for="group in queueSummary?.groups ?? []" :key="group.id" class="queue-group-usage-row">
                    <span class="queue-group-name">{{ group.name }}</span>
                    <span>并发 {{ group.running }}/{{ group.concurrency }}</span>
                    <span>等待 {{ group.waiting }}</span>
                  </div>
                </div>
              </div>
            </details>
            <div v-if="selectedQueueEntry" class="queue-detail">
              <div class="queue-detail-head">
                <strong>当前队列项</strong>
                <span>{{ selectedQueueEntry.id }} · {{ queueStatusLabel(selectedQueueEntry.status) }}</span>
              </div>
              <p>{{ selectedQueueEntry.sqlPreview }}</p>
              <p v-if="selectedQueueEntry.errorSummary" class="queue-error">{{ selectedQueueEntry.errorSummary }}</p>
            </div>
            <div v-if="wb.error.value && displayedQueueEntries.length" class="queue-warning">{{ wb.error.value }}</div>
            <div class="queue-scroll">
              <div class="queue-table-head">
                <span>查询</span><span>资源组</span><span>提交者</span><span>状态</span><span>耗时 / 提交时间</span><span></span>
              </div>
              <div
                v-for="entry in displayedQueueEntries"
                :key="entry.id"
                class="queue-row"
                :class="{ selected: selectedQueueEntry?.id === entry.id }"
              >
                <div class="queue-query">
                  <span class="queue-status-marker" :class="`is-${entry.status}`"></span>
                  <button type="button" @click="inspectQueueEntry(entry)">
                    <strong>{{ compactQueueSql(entry.sqlPreview) }}</strong>
                    <span>{{ entry.id }} · {{ entry.priority === 'interactive' ? '交互优先' : '普通队列' }}</span>
                  </button>
                </div>
                <div><Tag class="resource-tag">{{ entry.groupName }}</Tag></div>
                <div class="queue-submitter">{{ entry.submitter }}</div>
                <div>
                  <Tag :color="queueStatusColor(entry.status)">
                    {{ queueStatusLabel(entry.status) }}<template v-if="entry.status === 'queued' && entry.position"> · {{ entry.position }}</template>
                  </Tag>
                </div>
                <div class="queue-time">
                  {{ entry.status === 'queued' || entry.status === 'running' ? fetchDuration(entry.startedAt ?? entry.submittedAt) : formatQueueDuration(entry.durationMs) }}
                  <small>{{ formatQueueTimestamp(entry.submittedAt) }}</small>
                </div>
                <div class="queue-row-actions">
                  <Button
                    v-if="isQueueJobPending(entry.status)"
                    size="small"
                    type="text"
                    danger
                    :loading="wb.cancelling.value === entry.id"
                    @click="cancelEntry(entry)"
                  >取消</Button>
                  <Button v-else-if="entry.status === 'success'" size="small" type="link" @click="selectQueueEntry(entry)">结果</Button>
                  <Button size="small" type="text" @click="inspectQueueEntry(entry)">详情</Button>
                </div>
              </div>
              <div v-if="!displayedQueueEntries.length" class="panel-empty">
                <CloudServerOutlined class="empty-icon" />
                <strong>{{ queueFilter === 'mine' ? '当前没有你的查询' : '队列为空' }}</strong>
                <p>{{ wb.error.value || (queueFilter === 'mine' ? '切换到“所有”可查看同租户查询。' : '运行查询后，排队和执行状态会显示在这里。') }}</p>
              </div>
            </div>
          </div>

          <div v-show="activeResultTab === 'saved'" class="list-panel">
            <div v-if="savedQueries.length" class="switch-list">
              <button v-for="saved in savedQueries" :key="saved.id" type="button" @click="useSaved(saved)">
                <strong>{{ saved.label }}</strong>
                <small>{{ compactQueueSql(saved.sql, 140) }}</small>
              </button>
            </div>
            <div v-else class="panel-empty">暂无保存的查询</div>
          </div>

          <div v-show="activeResultTab === 'recent'" class="list-panel">
            <div v-if="queryHistory.length" class="switch-list history-list">
              <button v-for="entry in queryHistory" :key="entry.id" type="button" @click="useHistory(entry)">
                <span class="history-time">{{ entry.time }}</span>
                <span class="history-copy">
                  <strong>{{ compactQueueSql(entry.sql, 140) }}</strong>
                  <small>{{ entry.duration }}</small>
                </span>
              </button>
            </div>
            <div v-else class="panel-empty">暂无查询历史</div>
          </div>
        </Card>
      </main>
    </div>

    <Modal v-model:open="savedModalOpen" title="保存查询" ok-text="保存" cancel-text="取消" @ok="saveCurrentQuery">
      <a-form-item label="查询名称"><Input v-model:value="savedName" placeholder="例如：KA 日峰贡献" @press-enter="saveCurrentQuery" /></a-form-item>
      <div class="saved-modal-preview">{{ compactQueueSql(sql, 160) }}</div>
    </Modal>
  </Page>
</template>

<style scoped>
:global(.sql-content) {
  padding: 10px !important;
  overflow-x: hidden !important;
  overflow-y: auto !important;
}

.sql-workbench {
  --sql-bg: hsl(var(--card));
  --sql-border: hsl(var(--border));
  --sql-ink: hsl(var(--foreground));
  --sql-muted: hsl(var(--muted-foreground));
  --sql-subtle: hsl(var(--muted));
  --sql-primary: hsl(var(--primary));
  --sql-destructive: hsl(var(--destructive));
  position: relative;
  display: flex;
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  gap: 6px;
  color: var(--sql-ink);
}

.pane-card {
  overflow: hidden;
  border: 1px solid var(--sql-border) !important;
  border-radius: 10px !important;
  background: var(--sql-bg);
  box-shadow: none;
}

.pane-card :deep(.ant-card-body) {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-width: 0;
  min-height: 0;
}

.catalog-pane {
  flex: 0 0 auto;
  height: 100%;
  min-width: 0;
  transition: width 160ms ease;
}

.catalog-card {
  height: 100%;
}

.catalog-collapsed-bar {
  display: flex;
  justify-content: center;
  padding-top: 5px;
}

.catalog-head {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  height: 38px;
  padding: 0 5px 0 10px;
  border-bottom: 1px solid var(--sql-border);
}

.catalog-heading {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 6px;
}

.catalog-heading strong {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.heading-icon {
  flex: 0 0 auto;
  color: var(--sql-muted);
  font-size: 14px;
}

.catalog-actions {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
}

.catalog-actions :deep(.ant-btn) {
  width: 26px;
  height: 26px;
  padding: 0;
}

.catalog-search {
  flex: 0 0 auto;
  padding: 7px 8px 6px;
}

.catalog-error {
  margin: 8px;
  padding: 8px 10px;
  border: 1px solid hsl(var(--destructive) / 30%);
  border-radius: 6px;
  background: hsl(var(--destructive) / 10%);
  color: var(--sql-destructive);
  font-size: 12px;
  word-break: break-word;
}

.tree-empty {
  padding: 24px 10px;
  color: var(--sql-muted);
  font-size: 12px;
  text-align: center;
}

.catalog-tree-wrap {
  flex: 1;
  min-height: 0;
  padding: 0 4px 6px;
  overflow: auto;
}

.catalog-tree-wrap :deep(.ant-tree) {
  width: 100%;
  min-width: 0;
  max-width: 100%;
  background: transparent;
}

.catalog-tree-wrap :deep(.ant-tree-list-holder),
.catalog-tree-wrap :deep(.ant-tree-list),
.catalog-tree-wrap :deep(.ant-tree-list-holder-inner),
.catalog-tree-wrap :deep(.ant-tree-treenode) {
  width: 100%;
  min-width: 0;
  max-width: 100%;
}

.catalog-tree-wrap :deep(.ant-tree-list),
.catalog-tree-wrap :deep(.ant-tree-list-holder),
.catalog-tree-wrap :deep(.ant-tree-list-holder-inner) {
  overflow-x: hidden !important;
}

.catalog-tree-wrap :deep(.ant-tree-treenode) {
  display: flex;
  padding-bottom: 1px;
}

.catalog-tree-wrap :deep(.ant-tree-node-content-wrapper) {
  flex: 1 1 0%;
  min-width: 0;
  overflow: hidden;
}

.catalog-tree-wrap :deep(.ant-tree-title) {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tree-title {
  display: flex;
  width: 100%;
  min-width: 0;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  line-height: 22px;
}

.tree-node-icon {
  flex: 0 0 auto;
  color: var(--sql-muted);
  font-size: 12px;
}

.tree-title-text {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.catalog-resize {
  display: flex;
  flex: 0 0 6px;
  align-items: center;
  justify-content: center;
  cursor: col-resize;
  touch-action: none;
}

.catalog-resize span {
  width: 2px;
  height: 28px;
  border-radius: 2px;
  background: var(--sql-border);
  transition: background 150ms ease;
}

.catalog-resize:hover span,
.catalog-resize span.active {
  background: var(--sql-primary);
}

.workbench-main {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  min-height: 0;
}

.editor-panel {
  flex: 0 0 auto;
  height: clamp(260px, 38vh, 330px);
  min-width: 0;
}

.editor-toolbar {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  min-height: 40px;
  padding: 4px 10px;
  border-bottom: 1px solid var(--sql-border);
}

.editor-heading {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 6px;
}

.editor-heading strong {
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
}

.sql-mode-tag {
  margin: 0;
  padding-inline: 6px;
  border-color: var(--sql-border);
  background: hsl(var(--muted) / 60%);
  color: var(--sql-muted);
  font-size: 10px;
  line-height: 18px;
}

.editor-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 1px;
  min-width: 0;
}

.editor-actions :deep(.ant-btn) {
  padding-inline: 6px;
}

.catalog-choice {
  width: 112px;
}

.editor-body {
  flex: 1;
  min-height: 0;
  padding: 6px 8px;
}

.editor-body :deep(.trino-sql-editor) {
  height: 100% !important;
  border-radius: 6px;
}

.editor-submit {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 10px;
  min-height: 42px;
  padding: 4px 8px 4px 10px;
  border-top: 1px solid var(--sql-border);
  background: hsl(var(--muted) / 25%);
}

.editor-status {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 6px;
  color: var(--sql-muted);
  font-size: 11px;
}

.status-dot {
  flex: 0 0 auto;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--sql-muted);
}

.status-dot.is-running,
.status-dot.is-queued {
  background: #d97706;
}

.status-dot.is-success {
  background: #16a34a;
}

.status-dot.is-failed {
  background: var(--sql-destructive);
}

.status-text {
  overflow: hidden;
  max-width: 150px;
  color: var(--sql-ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.selection-hint,
.shortcut-hint {
  color: var(--sql-muted);
  white-space: nowrap;
}

kbd {
  display: inline-block;
  margin-right: 2px;
  padding: 0 4px;
  border: 1px solid var(--sql-border);
  border-radius: 3px;
  background: var(--sql-bg);
  font-family: inherit;
  font-size: 9px;
  line-height: 15px;
}

.queue-controls {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.queue-group-select {
  width: 196px;
}

.priority-select {
  width: 128px;
}

.queue-group-option {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.queue-group-option small {
  color: var(--sql-muted);
  font-size: 10px;
}

.result-panel {
  flex: 1;
  min-width: 0;
  min-height: 0;
}

.result-toolbar {
  display: flex;
  flex: 0 0 auto;
  align-items: stretch;
  justify-content: space-between;
  gap: 8px;
  min-height: 40px;
  padding-right: 6px;
  border-bottom: 1px solid var(--sql-border);
}

.panel-tabs {
  display: flex;
  min-width: 0;
  align-items: stretch;
  gap: 2px;
  padding-left: 8px;
  overflow-x: auto;
}

.panel-tabs button {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 0 10px;
  border: 0;
  background: transparent;
  color: var(--sql-muted);
  font-size: 12px;
  white-space: nowrap;
  cursor: pointer;
}

.panel-tabs button:hover {
  color: var(--sql-ink);
}

.panel-tabs button.active {
  color: var(--sql-ink);
  font-weight: 600;
}

.panel-tabs button.active::after {
  position: absolute;
  right: 8px;
  bottom: 0;
  left: 8px;
  height: 2px;
  border-radius: 2px 2px 0 0;
  background: var(--sql-primary);
  content: "";
}

.result-count {
  display: inline-flex;
  min-width: 16px;
  height: 16px;
  align-items: center;
  justify-content: center;
  padding: 0 4px;
  border-radius: 8px;
  background: var(--sql-subtle);
  color: var(--sql-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 10px;
}

.result-tools {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 2px;
}

.query-id {
  max-width: 170px;
  margin: 0 2px 0 0;
  overflow: hidden;
  border-color: var(--sql-border);
  background: transparent;
  color: var(--sql-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 10px;
  line-height: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.result-content {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.result-summary-row {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 34px;
  padding: 4px 12px;
  border-bottom: 1px solid var(--sql-border);
}

.summary-message {
  min-width: 0;
  overflow: hidden;
  color: var(--sql-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.result-tab-switch {
  display: flex;
  flex: 0 0 auto;
  padding: 2px;
  border-radius: 6px;
  background: hsl(var(--muted) / 60%);
}

.result-tab-switch button {
  padding: 3px 10px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--sql-muted);
  font-size: 11px;
  cursor: pointer;
}

.result-tab-switch button.active {
  background: var(--sql-bg);
  color: var(--sql-ink);
  font-weight: 500;
  box-shadow: 0 1px 2px rgb(15 23 42 / 10%);
}

.result-table-wrap {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.result-table :deep(.ant-table) {
  background: transparent;
  font-size: 12px;
}

.result-table :deep(.ant-table-thead > tr > th) {
  padding: 6px 10px;
  border-color: var(--sql-border);
  background: hsl(var(--muted) / 45%);
  color: var(--sql-muted);
  font-size: 11px;
  font-weight: 500;
  white-space: nowrap;
}

.result-table :deep(.ant-table-tbody > tr > td) {
  padding: 6px 10px;
  border-color: hsl(var(--border) / 60%);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.result-table :deep(.ant-table-tbody > tr:hover > td) {
  background: hsl(var(--muted) / 35%);
}

.result-table :deep(.ant-table-placeholder:hover > td) {
  background: transparent !important;
}

.result-footer {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 10px;
  min-height: 38px;
  padding: 3px 12px;
  border-top: 1px solid var(--sql-border);
}

.result-footer-meta {
  color: var(--sql-muted);
  font-size: 11px;
}

.result-empty {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.result-empty :deep(.ant-empty) {
  margin: 0;
}

.result-empty :deep(.ant-empty-description) {
  color: var(--sql-muted);
  font-size: 12px;
}

.execution-state {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 16px;
}

.execution-copy {
  min-width: 0;
  flex: 1;
  max-width: 420px;
}

.execution-copy strong {
  font-size: 13px;
}

.execution-copy p {
  margin: 3px 0 0;
  color: var(--sql-muted);
  font-size: 12px;
}

.execution-spinner {
  display: grid;
  flex: 0 0 auto;
  width: 30px;
  height: 30px;
  place-items: center;
  border-radius: 50%;
  background: hsl(var(--primary) / 12%);
  color: var(--sql-primary);
}

.execution-spinner :deep(svg) {
  animation: query-spin 1.4s linear infinite;
}

@keyframes query-spin {
  to {
    transform: rotate(360deg);
  }
}

.result-error {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  padding: 16px;
  text-align: center;
}

.result-error strong {
  color: var(--sql-destructive);
  font-size: 13px;
}

.result-error p {
  margin: 4px 0 0;
  color: var(--sql-muted);
  font-size: 12px;
  word-break: break-word;
}

.chart-box {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  padding: 8px 14px 6px;
}

.chart-title {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 6px 12px;
  margin-bottom: 4px;
}

.chart-label {
  color: var(--sql-ink);
  font-size: 12px;
  font-weight: 600;
}

.chart-title small {
  display: block;
  margin-top: 2px;
  color: var(--sql-muted);
  font-size: 11px;
}

.chart-metrics {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  color: var(--sql-muted);
  font-size: 11px;
}

.chart-metrics strong {
  color: var(--sql-ink);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}

.chart-canvas {
  flex: 1;
  min-height: 130px;
}

.chart-note {
  flex: 0 0 auto;
  padding-top: 4px;
  border-top: 1px dashed var(--sql-border);
  color: var(--sql-muted);
  font-size: 11px;
}

.queue-panel {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.queue-head {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 10px;
  padding: 5px 12px;
}

.sub-tabs {
  display: flex;
  gap: 14px;
}

.sub-tabs button {
  padding: 3px 0;
  border: 0;
  background: transparent;
  color: var(--sql-muted);
  font-size: 12px;
  cursor: pointer;
}

.sub-tabs button.active {
  color: var(--sql-ink);
  font-weight: 600;
}

.sub-tabs button span {
  margin-left: 3px;
  color: var(--sql-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 10px;
}

.queue-filters {
  display: flex;
  padding: 2px;
  border-radius: 5px;
  background: hsl(var(--muted) / 60%);
}

.queue-filters button {
  padding: 2px 8px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--sql-muted);
  font-size: 11px;
  cursor: pointer;
}

.queue-filters button.active {
  background: var(--sql-bg);
  color: var(--sql-ink);
  font-weight: 500;
}

.queue-stats {
  flex: 0 0 auto;
  margin: 0 12px 6px;
  border: 1px solid var(--sql-border);
  border-radius: 6px;
  background: hsl(var(--muted) / 20%);
  font-size: 11px;
}

.queue-stats summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 4px 8px;
  padding: 5px 9px;
  cursor: pointer;
  list-style: none;
}

.queue-stats summary::-webkit-details-marker {
  display: none;
}

.queue-stats-title {
  color: var(--sql-ink);
  font-weight: 500;
}

.queue-stats-title::before {
  display: inline-block;
  margin-right: 4px;
  color: var(--sql-muted);
  content: "▸";
  transition: transform 120ms ease;
}

.queue-stats[open] .queue-stats-title::before {
  transform: rotate(90deg);
}

.queue-stats-brief {
  color: var(--sql-muted);
  font-size: 10px;
}

.queue-stats-body {
  padding: 0 9px 8px;
  border-top: 1px solid hsl(var(--border) / 60%);
}

.queue-stat-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 6px;
  padding: 7px 0;
}

.queue-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.queue-stat span {
  color: var(--sql-muted);
  font-size: 10px;
}

.queue-stat strong {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
}

.queue-stat small {
  color: var(--sql-muted);
  font-size: 10px;
  font-weight: 400;
}

.queue-group-usage {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding-top: 6px;
  border-top: 1px dashed hsl(var(--border) / 60%);
}

.queue-group-usage-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 8px;
  color: var(--sql-muted);
  font-size: 10px;
}

.queue-group-name {
  overflow: hidden;
  color: var(--sql-ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.queue-detail {
  flex: 0 0 auto;
  margin: 0 12px 6px;
  padding: 7px 10px;
  border: 1px solid var(--sql-border);
  border-radius: 6px;
  background: hsl(var(--muted) / 28%);
}

.queue-detail-head {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 4px 8px;
  color: var(--sql-muted);
  font-size: 11px;
}

.queue-detail-head strong {
  color: var(--sql-ink);
  font-size: 12px;
}

.queue-detail p {
  max-height: 56px;
  margin: 5px 0 0;
  overflow: auto;
  color: var(--sql-ink);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11px;
  white-space: pre-wrap;
  word-break: break-word;
}

.queue-detail .queue-error {
  color: var(--sql-destructive);
}

.queue-warning {
  flex: 0 0 auto;
  margin: 0 12px 6px;
  padding: 6px 9px;
  border: 1px solid hsl(var(--destructive) / 35%);
  border-radius: 6px;
  background: hsl(var(--destructive) / 10%);
  color: var(--sql-destructive);
  font-size: 11px;
}

.queue-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.queue-table-head,
.queue-row {
  display: grid;
  grid-template-columns: minmax(140px, 1fr) 72px 60px 80px 92px 84px;
  align-items: center;
  gap: 6px;
  min-width: 560px;
  padding: 0 8px;
}

.queue-table-head {
  position: sticky;
  top: 0;
  z-index: 1;
  height: 28px;
  border-top: 1px solid hsl(var(--border) / 60%);
  border-bottom: 1px solid hsl(var(--border) / 60%);
  background: var(--sql-bg);
  color: var(--sql-muted);
  font-size: 10px;
}

.queue-row {
  min-height: 46px;
  border-bottom: 1px solid hsl(var(--border) / 55%);
}

.queue-row.selected {
  background: hsl(var(--muted) / 40%);
}

.queue-query {
  display: flex;
  min-width: 0;
  align-items: flex-start;
  gap: 7px;
}

.queue-status-marker {
  display: block;
  flex: 0 0 auto;
  width: 6px;
  height: 6px;
  margin-top: 7px;
  border-radius: 50%;
  background: #16a34a;
}

.queue-status-marker.is-queued {
  background: #2563eb;
}

.queue-status-marker.is-running {
  background: #d97706;
}

.queue-status-marker.is-failed {
  background: var(--sql-destructive);
}

.queue-status-marker.is-cancelled {
  background: var(--sql-muted);
}

.queue-query button {
  display: block;
  min-width: 0;
  padding: 0;
  overflow: hidden;
  border: 0;
  background: transparent;
  color: var(--sql-ink);
  text-align: left;
  cursor: pointer;
}

.queue-query strong {
  display: block;
  overflow: hidden;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.queue-query span,
.queue-time small {
  display: block;
  margin-top: 2px;
  overflow: hidden;
  color: var(--sql-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.queue-submitter {
  overflow: hidden;
  color: var(--sql-muted);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.resource-tag {
  margin: 0;
  border-color: var(--sql-border);
  border-radius: 4px;
  background: hsl(var(--muted) / 40%);
  color: var(--sql-muted);
  font-size: 10px;
}

.queue-time {
  color: var(--sql-ink);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 10px;
}

.queue-row-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 1px;
}

.queue-row-actions :deep(.ant-btn) {
  padding-inline: 4px;
  font-size: 11px;
}

.panel-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 5px;
  padding: 20px 14px;
  color: var(--sql-muted);
  font-size: 12px;
  text-align: center;
}

.panel-empty strong {
  color: var(--sql-ink);
  font-size: 13px;
  font-weight: 600;
}

.panel-empty p {
  max-width: 360px;
  margin: 0;
  font-size: 11px;
  word-break: break-word;
}

.empty-icon {
  color: var(--sql-muted);
  font-size: 22px;
}

.list-panel {
  flex: 1;
  min-height: 0;
  padding: 6px 8px;
  overflow: auto;
}

.switch-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.switch-list button {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  width: 100%;
  padding: 7px 9px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--sql-ink);
  text-align: left;
  cursor: pointer;
}

.switch-list button:hover {
  background: hsl(var(--muted) / 45%);
}

.switch-list strong {
  font-size: 12px;
  font-weight: 500;
}

.switch-list small {
  width: 100%;
  overflow: hidden;
  color: var(--sql-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.history-list button {
  flex-direction: row;
  align-items: center;
  gap: 10px;
}

.history-time {
  flex: 0 0 auto;
  width: 48px;
  color: var(--sql-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 10px;
}

.history-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 2px;
}

.history-copy strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.saved-modal-preview {
  padding: 10px;
  border-radius: 5px;
  background: hsl(var(--muted) / 55%);
  color: var(--sql-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 10px;
  word-break: break-all;
}

@media (max-width: 860px) {
  .catalog-pane:not(.is-collapsed) {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    z-index: 20;
    box-shadow: 0 8px 28px rgb(0 0 0 / 28%);
  }

  .catalog-pane.is-collapsed {
    position: relative;
  }

  .catalog-resize {
    display: none;
  }

  .sql-workbench {
    gap: 6px;
  }

  .editor-panel {
    height: clamp(230px, 36vh, 300px);
  }
}

@media (max-width: 640px) {
  .editor-toolbar,
  .editor-submit {
    align-items: flex-start;
    flex-direction: column;
  }

  .editor-actions,
  .queue-controls {
    width: 100%;
  }

  .queue-group-select {
    flex: 1;
    width: auto;
    min-width: 140px;
  }

  .result-toolbar {
    flex-wrap: wrap;
    padding: 4px 6px 4px 0;
  }

  .panel-tabs {
    width: 100%;
    padding-left: 4px;
  }

  .result-tools {
    padding-left: 8px;
  }

  .shortcut-hint {
    display: none;
  }
}

@media (max-height: 660px) {
  .editor-panel {
    height: 230px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .catalog-pane {
    transition: none;
  }

  .execution-spinner :deep(svg) {
    animation: none;
  }
}
</style>
