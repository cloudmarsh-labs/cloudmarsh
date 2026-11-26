<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';

import { Page } from '@vben/common-ui';
import { EchartsUI, useEcharts, type EchartsUIType } from '@vben/plugins/echarts';
import { watchDebounced } from '@vueuse/core';
import { Button, Card, Input, Modal, Select, Space, Table, Tag, Tree, message } from 'ant-design-vue';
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
const sql = ref(loaded ? buildSampleQuery() : persisted.sql);
const sqlEditor = ref<{
  getExecutionText: () => string;
}>();
const hasSqlSelection = ref(false);
const status = ref<WorkbenchStatus>('idle');
const statusText = ref('准备就绪');
const elapsed = ref('');
const catalogCollapsed = ref(false);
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
const activeResultTab = ref<'queue' | 'result'>('result');
const activeQueueTab = ref<'active' | 'recent'>('active');
const activeAnalysisTab = ref<'chart' | 'table'>('chart');
const selectedQueueEntry = ref<QueryQueueEntry>();
const queueDrawerOpen = ref(false);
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
const catalogWorkbench = createCatalogWorkbench(currentCatalogTables);
const { filteredRows: visibleCatalogRows, searchRef: catalogFilter } = catalogWorkbench;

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

function queueHealthLabel() {
  if (wb.error.value) return '队列暂不可用';
  if (!queueSummary.value) return '正在连接';
  return `${queueSummary.value.stats.running} 个查询运行中`;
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

function setGeneratedSql(value: string) {
  generatedSql.value = value;
  sql.value = value;
}

function setEditedSql(value: string) {
  generatedSql.value = null;
  sql.value = value;
}

async function loadCatalogTables(catalog: string, isCurrent: () => boolean): Promise<CatalogItem[]> {
  if (catalog === 'lakehouse') {
    const tables = await api.getLakehouseCatalogTables();
    return isMock ? [...queryCatalogTables, ...(tables ?? [])] : tables ?? [];
  }
  if (!catalog) return [];
  const result = await api.queryTrino({
    catalog,
    sql: `SHOW SCHEMAS IN ${quoteIdentifier(catalog)}`,
  });
  const schemas = result.rows.flatMap(([name]) =>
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
      return result.rows.flatMap(([table]) =>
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
      const catalogs = await api.getTrinoCatalogs();
      if (!isCurrent()) return;
      availableCatalogs.value = catalogs ?? [];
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
  try {
    const fields = item.catalog === 'lakehouse'
      ? (await api.getLakehouseTableStructure(item.catalog, item.database, item.table))?.fields
        .map((field) => ({ name: field.name, type: field.dataType }))
      : (await api.queryTrino({
          catalog: item.catalog,
          sql: `DESCRIBE ${[item.catalog, item.database, item.table].map(quoteIdentifier).join('.')}`,
        })).rows.flatMap(([name, type]) =>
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

function selectGroup(value: string) {
  selectQueueGroup(value);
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
  activeResultTab.value = 'result';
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
    queueDrawerOpen.value = true;
    return;
  }
  activeResultTab.value = 'result';
  activeAnalysisTab.value = analysis.value ? 'chart' : 'table';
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
  selectedQueueEntry.value = entry;
  queueDrawerOpen.value = true;
}

async function selectQueueEntry(entry: QueryQueueEntry) {
  selectedQueueEntry.value = entry;
  setEditedSql(entry.sqlPreview);
  await wb.open(entry);
  if (entry.status === 'success') {
    activeResultTab.value = 'result';
    activeQueueTab.value = 'recent';
    activeAnalysisTab.value = wb.selectedSql.value === entry.sqlPreview && analysis.value ? 'chart' : 'table';
  } else {
    activeResultTab.value = 'queue';
    activeQueueTab.value = 'active';
  }
  queueDrawerOpen.value = false;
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

const resultChartOption = computed<any>(() => {
  const meta = analysis.value;
  const dataset = resultRows.value;
  const isSeries = Boolean(meta?.categories?.length);
  const labels = isSeries
    ? [...new Set(dataset.map((row) => String(row.dt)))].sort()
    : dataset.map((row) => String(row.dt ?? row.date ?? ''));
  const values = (category?: string) => (isSeries
    ? labels.map((date) => Number(dataset.find((row) => String(row.dt) === date && row.first_name === category)?.dp_sent_g ?? 0))
    : dataset.map((row) => Number(row.metric_g ?? 0)));
  return {
    color: ['#0f766e', '#2563eb', '#d97706'],
    grid: { bottom: 35, left: 54, right: 24, top: 20 },
    legend: isSeries ? { bottom: 0, icon: 'roundRect', itemHeight: 7, itemWidth: 13 } : undefined,
    series: isSeries
      ? (meta?.categories ?? []).map((category) => ({
          data: values(category),
          name: category,
          showSymbol: false,
          type: 'line',
        }))
      : [{ areaStyle: { opacity: 0.16 }, data: values(), name: meta?.filters ?? '趋势', showSymbol: false, type: 'line' }],
    tooltip: { trigger: 'axis', valueFormatter: (value: number) => `${Number(value).toFixed(2)} G` },
    xAxis: { axisLabel: { color: '#64748b', margin: 10 }, axisLine: { lineStyle: { color: '#e2e8f0' } }, boundaryGap: false, data: labels, type: 'category' },
    yAxis: { axisLabel: { color: '#64748b', formatter: '{value} G' }, splitLine: { lineStyle: { color: '#f1f5f9' } }, type: 'value' },
  };
});

function scheduleChart() {
  if (chartTimer) clearTimeout(chartTimer);
  if (!resultRows.value.length || activeResultTab.value !== 'result' || activeAnalysisTab.value !== 'chart') return;
  const renderVersion = ++chartRenderVersion;
  chartTimer = setTimeout(async () => {
    if (renderVersion === chartRenderVersion) await renderChart(resultChartOption.value);
  }, 60);
}

function openQueuePage() {
  activeResultTab.value = 'queue';
  activeQueueTab.value = 'active';
  queueDrawerOpen.value = true;
  void refreshQueue();
}

function selectQueueGroup(id: string) {
  queueGroup.value = id;
  persistExplorer();
  void refreshQueue();
}

watch(activeAnalysisTab, (tab) => {
  if (tab === 'chart' && resultRows.value.length && !analysis.value) {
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

watchDebounced([sql, generatedSql, expandedKeys, selectedKeys, selectedCatalog], persistExplorer, {
  debounce: 250,
});
watch(activeResultTab, scheduleChart);
watch(activeAnalysisTab, scheduleChart);
watch(statusText, () => {
  const next = wb.userQuery();
  if (next) selectedQueueEntry.value = next;
});
watch(queueGroup, persistExplorer);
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
    queueDrawerOpen.value = true;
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
  <Page title="SQL 工作台">
    <template #extra>
      <Space :size="8">
        <Tag class="sql-mode-tag" :color="isMock ? 'gold' : 'green'">
          <span class="status-dot"></span>{{ isMock ? '演示数据' : '只读查询' }}
        </Tag>
        <Button @click="queueDrawerOpen = true">
          <template #icon><CloudServerOutlined /></template>
          查询队列<span class="queue-count" v-if="activeQueries.length">{{ activeQueries.length }}</span>
        </Button>
        <Button type="primary" :disabled="!queueGroup" :loading="wb.submitting.value" @click="runQuery">
          <template #icon><PlayCircleOutlined /></template>
          {{ hasSqlSelection ? '运行选中 SQL' : '运行 SQL' }}
        </Button>
      </Space>
    </template>

    <div class="sql-workbench">
      <section class="resource-strip" aria-label="查询资源与使用概览">
        <button class="resource-identity" type="button" @click="queueDrawerOpen = true">
          <span class="resource-icon"><CloudServerOutlined /></span>
          <span class="resource-copy"><span class="resource-kicker">QUERY ENGINE</span><strong>Trino{{ selectedCatalog ? ` · ${selectedCatalog}` : '' }}</strong></span>
          <span class="resource-health" :class="{ degraded: wb.error.value }"><span class="status-dot"></span>{{ queueHealthLabel() }}</span>
        </button>
        <div class="resource-metric">
          <span>运行中</span>
          <strong>{{ queueSummary?.stats.running ?? '-' }}</strong>
        </div>
        <div class="resource-metric">
          <span>等待中</span>
          <strong>{{ queueSummary?.stats.waiting ?? '-' }}</strong>
        </div>
        <div class="resource-metric resource-p95">
          <span>P95 等待</span>
          <strong>{{ queueSummary?.stats.p95WaitSeconds ?? '-' }}<small> 秒</small></strong>
        </div>
        <button class="open-queue" type="button" @click="openQueuePage">
          队列监控 <span aria-hidden="true">↗</span>
        </button>
      </section>

      <div class="workbench-layout" :class="{ 'catalog-collapsed': catalogCollapsed }">
        <aside class="catalog-pane desktop-catalog" :style="{ width: catalogCollapsed ? '46px' : `${catalogWidth}px` }">
          <Card v-if="catalogCollapsed" :bordered="false" :body-style="{ padding: '8px' }" class="catalog-card collapsed-card">
            <Button class="w-full" size="small" title="展开数据目录" type="text" @click="catalogCollapsed = false"><MenuUnfoldOutlined /></Button>
          </Card>
          <Card v-else :body-style="{ padding: '13px' }" :bordered="false" class="catalog-card catalog-visible">
            <div class="catalog-head">
              <div><span class="panel-kicker">EXPLORE</span><strong>数据目录</strong></div>
              <Button size="small" type="text" title="收起数据目录" @click="catalogCollapsed = true"><MenuFoldOutlined /></Button>
            </div>
            <Input v-model:value="catalogKeyword" class="catalog-search" placeholder="搜索库 / 表" allow-clear @input="handleCatalogKeyword(($event.target as HTMLInputElement).value)" />
            <div class="tree-caption"><span>SCHEMAS & TABLES</span><span>{{ currentCatalogTables.length }}</span></div>
            <div v-if="catalogError" class="catalog-error">{{ catalogError }}</div>
            <div v-else-if="!catalogLoading && !treeData.length" class="tree-empty">暂无可用数据表</div>
            <Tree
              v-else
              :key="selectedCatalog"
              v-model:expanded-keys="activeExpandedKeys"
              v-model:selected-keys="selectedKeys"
              :loading="catalogLoading"
              :tree-data="treeData"
              :field-names="{ children: 'children', key: 'key', title: 'title' }"
              block-node
              class="catalog-tree"
              show-icon
              @select="handleTreeSelect"
              @select-all="(keys: Array<string | number>) => keys.length && handleTreeSelect(keys)"
            >
              <template #icon="{ key }">
                <span v-if="String(key).startsWith('table:')" class="tree-table-icon"><TableOutlined /></span>
                <span v-else class="tree-db-icon"><DatabaseOutlined /></span>
              </template>
              <template #title="{ title, key }">
                <span class="tree-title" :title="String(title)">
                  <span class="truncate">{{ title }}</span>
                  <span v-if="String(key).startsWith('table:')" class="tree-use">查询</span>
                </span>
              </template>
            </Tree>
            <button class="catalog-footer" type="button" :disabled="catalogLoading" @click="loadCatalog()"><ReloadOutlined /> 刷新元数据</button>
          </Card>
        </aside>
        <div
          v-if="!catalogCollapsed"
          class="resize-handle desktop-catalog"
          role="separator"
          aria-label="调整数据目录宽度"
          :aria-valuemax="560"
          :aria-valuemin="220"
          :aria-valuenow="catalogWidth"
          @pointerdown="startCatalogResize"
        ><span :class="{ active: catalogResizing }"></span></div>

        <main class="workbench-main">
          <Card :bordered="false" :body-style="{ padding: '0' }" class="editor-panel">
            <div class="editor-toolbar">
              <div class="editor-heading"><span class="editor-icon"><CodeOutlined /></span><strong>查询编辑器</strong><Tag class="editor-type-tag">Trino SQL</Tag></div>
              <div class="editor-actions">
                <Select :value="selectedCatalog || undefined" class="catalog-choice" :options="catalogOptions.map((catalog) => ({ label: catalog, value: catalog }))" size="small" @update:value="changeCatalog" />
                <Button size="small" type="text" @click="formatSql"><template #icon><FormatPainterOutlined /></template>格式化</Button>
                <Button size="small" type="text" @click="clearSql"><template #icon><ClearOutlined /></template>清空</Button>
                <Button size="small" type="text" :disabled="!sql" @click="openSaveModal"><template #icon><SaveOutlined /></template>保存</Button>
                <Button size="small" type="text" :disabled="!sql" @click="saveSql"><template #icon><DownloadOutlined /></template>下载</Button>
              </div>
            </div>
            <TrinoSqlEditor
              ref="sqlEditor"
              :model-value="sql"
              :schema="trinoSchema"
              height="268px"
              @execute="runQuery"
              @selection-change="setSelection"
              @update:model-value="setEditedSql"
            />
            <div class="editor-submit">
              <div class="editor-shortcut"><span><kbd>⌘</kbd><kbd>↵</kbd> 运行</span><span v-if="hasSqlSelection">仅执行选中内容</span></div>
              <Space :size="8" class="queue-controls">
                <Select v-model:value="queueGroup" class="queue-group-select" placeholder="选择查询资源">
                  <Select.Option v-for="group in queueSummary?.groups ?? []" :key="group.id" :value="group.id" :disabled="!group.available">
                    <span class="queue-group-option"><span>{{ group.name }}</span><small>{{ group.available ? `等待 ${group.waiting} · 约 ${group.estimatedWaitSeconds} 秒` : '暂不可用' }}</small></span>
                  </Select.Option>
                </Select>
                <Select v-model:value="queuePriority" class="priority-select">
                  <Select.Option value="interactive"><FieldTimeOutlined /> 交互优先</Select.Option>
                  <Select.Option value="normal"><ClockCircleOutlined /> 普通队列</Select.Option>
                </Select>
                <Button type="primary" :loading="wb.submitting.value" @click="runQuery"><template #icon><PlayCircleOutlined /></template>运行</Button>
              </Space>
            </div>
          </Card>

          <Card :bordered="false" :body-style="{ padding: '0' }" class="result-panel">
            <div class="result-toolbar">
              <div class="result-tabs">
                <button type="button" :class="{ active: activeResultTab === 'result' }" @click="activeResultTab = 'result'"><TableOutlined />查询结果<span v-if="resultRows?.length" class="result-count">{{ resultRows.length }}</span></button>
                <button type="button" :class="{ active: activeResultTab === 'queue' }" @click="activeResultTab = 'queue'"><CloudServerOutlined />查询队列<span v-if="activeQueries.length" class="result-count accent">{{ activeQueries.length }}</span></button>
              </div>
              <div class="result-tools">
                <Tag v-if="resultSummary?.queryId" class="query-id"><span class="status-dot"></span>{{ resultSummary.queryId }}</Tag>
                <Button size="small" type="text" :disabled="!resultRows?.length" @click="exportResult"><template #icon><DownloadOutlined /></template>导出 CSV</Button>
                <Button size="small" type="text" :loading="wb.activeLoading.value" @click="refreshQueue"><template #icon><ReloadOutlined /></template></Button>
              </div>
            </div>

            <div v-show="activeResultTab === 'result'" class="result-content">
              <div v-if="status === 'queued' || status === 'running'" class="execution-state">
                <span class="execution-spinner"><ReloadOutlined /></span>
                <div><strong>{{ statusText }}</strong><p>{{ status === 'queued' ? '查询将在所选资源组有空闲槽位时自动执行。' : '正在读取数据，完成后会显示结果。' }}</p></div>
                <Button v-if="firstQueueEntry()" size="small" danger @click="cancelEntry(firstQueueEntry() as QueryQueueEntry)">取消查询</Button>
              </div>
              <template v-else-if="resultRows?.length">
                <div class="result-summary-row">
                  <div class="summary-message"><span class="summary-indicator">✓</span><span>{{ resultSummary?.summary || '查询完成，结果已返回。' }}</span></div>
                  <div class="result-tab-switch"><button v-if="analysis" :class="{ active: activeAnalysisTab === 'chart' }" type="button" @click="activeAnalysisTab = 'chart'">趋势图</button><button :class="{ active: activeAnalysisTab === 'table' }" type="button" @click="activeAnalysisTab = 'table'">明细</button></div>
                </div>
                <div v-if="activeAnalysisTab === 'chart'" class="chart-box">
                  <div class="chart-title"><div><span class="chart-label">{{ analysis?.filters || '查询结果' }}</span><small>{{ analysis?.metric || (analysis?.categories ? '节点流入流量 G' : analysis?.unit || '指标值') }}</small></div><div class="chart-metrics"><span>平均 <strong>{{ analysis?.average?.toFixed(2) ?? '-' }}</strong></span><span>峰值 <strong>{{ analysis?.peak?.toFixed(2) ?? '-' }}</strong></span><span>数据点 <strong>{{ resultRows.length }}</strong></span></div></div>
                  <EchartsUI ref="chartRef" height="212px" />
                  <div v-if="resultSummary?.warnings?.length" class="chart-note">{{ resultSummary.warnings.join(' ') }}</div>
                </div>
                <Table v-else :columns="resultColumns" :data-source="visibleResultRows()" :pagination="false" :scroll="{ x: 720 }" class="result-table" row-key="__rowKey" size="small" />
                <div v-if="activeAnalysisTab === 'table'" class="table-pagination"><span>{{ elapsed }}</span><a-pagination v-model:current="resultPage" v-model:page-size="resultPageSize" :total="resultRows.length" show-size-changer :page-size-options="['20', '50', '100', '200']" size="small" @change="handleResultPageChange" /></div>
              </template>
              <div v-else class="result-empty">
                <span class="empty-illustration"><CodeOutlined /></span>
                <strong>查询结果将在这里展示</strong>
                <p>选择资源组并运行 SQL，执行完成后可查看趋势和导出数据。</p>
              </div>
              <div v-if="resultRows?.length && activeAnalysisTab === 'chart'" class="result-footer"><span>{{ elapsed }}</span><span>数据按当前环境权限过滤</span></div>
            </div>

            <div v-show="activeResultTab === 'queue'" class="queue-panel">
              <div class="queue-panel-head">
                <div class="queue-tab-buttons"><button type="button" :class="{ active: activeQueueTab === 'active' }" @click="activeQueueTab = 'active'">执行中 <span>{{ wb.active.value.length }}</span></button><button type="button" :class="{ active: activeQueueTab === 'recent' }" @click="activeQueueTab = 'recent'; wb.loadRecent()">最近完成 <span>{{ wb.recent.value.length }}</span></button></div>
                <div class="queue-filters"><button type="button" :class="{ active: queueFilter === 'all' }" @click="queueFilter = 'all'">所有</button><button type="button" :class="{ active: queueFilter === 'mine' }" @click="queueFilter = 'mine'">我的</button></div>
              </div>
              <div class="queue-table-head"><span>查询</span><span>资源组</span><span>提交者</span><span>状态</span><span>耗时 / 提交时间</span><span></span></div>
              <div v-for="entry in (activeQueueTab === 'active' ? activeQueries : recentQueries)" :key="entry.id" class="queue-row" :class="{ selected: selectedQueueEntry?.id === entry.id }">
                <div class="queue-query"><span class="queue-status-marker" :class="`is-${entry.status}`"></span><button type="button" @click="inspectQueueEntry(entry)"><strong>{{ compactQueueSql(entry.sqlPreview) }}</strong><span>{{ entry.id }} · {{ entry.priority === 'interactive' ? '交互优先' : '普通队列' }}</span></button></div>
                <div><Tag class="resource-tag">{{ entry.groupName }}</Tag></div>
                <div class="queue-submitter">{{ entry.submitter }}</div>
                <div><Tag :color="queueStatusColor(entry.status)">{{ queueStatusLabel(entry.status) }}<template v-if="entry.status === 'queued' && entry.position"> · {{ entry.position }}</template></Tag></div>
                <div class="queue-time">{{ entry.status === 'queued' || entry.status === 'running' ? fetchDuration(entry.startedAt ?? entry.submittedAt) : formatQueueDuration(entry.durationMs) }}<small>{{ formatQueueTimestamp(entry.submittedAt) }}</small></div>
                <div class="queue-row-actions"><Button v-if="isQueueJobPending(entry.status)" size="small" type="text" danger :loading="wb.cancelling.value === entry.id" @click="cancelEntry(entry)">取消</Button><Button v-else-if="entry.status === 'success'" size="small" type="link" @click="selectQueueEntry(entry)">查看结果</Button><Button size="small" type="text" @click="inspectQueueEntry(entry)">详情</Button></div>
              </div>
              <div v-if="wb.error.value && (activeQueueTab === 'active' ? activeQueries : recentQueries).length" class="queue-warning">{{ wb.error.value }}</div>
              <div v-if="!(activeQueueTab === 'active' ? activeQueries : recentQueries).length" class="queue-empty"><span class="empty-illustration"><CloudServerOutlined /></span><strong>{{ queueFilter === 'mine' ? '当前没有你的查询' : '这个队列目前是空的' }}</strong><p>{{ wb.error.value || (queueFilter === 'mine' ? '切换到“所有”可以查看同租户的其他查询。' : '运行一条查询后，排队和执行状态会显示在这里。') }}</p></div>
            </div>
          </Card>

          <div class="lower-row">
            <Card :bordered="false" :body-style="{ padding: '15px 17px' }" class="saved-panel" title="已保存查询">
              <template #extra><Button size="small" type="link" :disabled="!sql" @click="openSaveModal">保存当前 SQL</Button></template>
              <div class="saved-list">
                <button v-for="saved in savedQueries.slice(0, 4)" :key="saved.id" type="button" @click="useSaved(saved)"><span class="saved-icon"><CodeOutlined /></span><span class="saved-copy"><strong>{{ saved.label }}</strong><small>{{ compactQueueSql(saved.sql, 56) }}</small></span></button>
                <div v-if="!savedQueries.length" class="saved-empty">暂无保存的查询</div>
              </div>
            </Card>
            <Card :bordered="false" :body-style="{ padding: '15px 17px' }" class="history-panel" title="最近查询">
              <template #extra><Button size="small" type="link" @click="queueDrawerOpen = true">查看队列</Button></template>
              <div class="history-list">
                <button v-for="entry in queryHistory.slice(0, 4)" :key="entry.id" type="button" @click="useHistory(entry)"><span class="history-time">{{ entry.time }}</span><span class="history-sql"><strong>{{ compactQueueSql(entry.sql, 63) }}</strong><small>{{ entry.duration }}</small></span><span class="history-ok">成功</span></button>
                <div v-if="!queryHistory.length" class="saved-empty">暂无查询历史</div>
              </div>
            </Card>
          </div>
        </main>
      </div>
    </div>

    <a-drawer v-model:open="queueDrawerOpen" title="查询队列监控" placement="right" width="min(96vw, 760px)" class="sql-queue-drawer">
      <div class="drawer-summary">
        <div><span>运行中</span><strong>{{ queueSummary?.stats.running ?? '-' }}</strong></div><div><span>等待中</span><strong>{{ queueSummary?.stats.waiting ?? '-' }}</strong></div><div><span>P95 等待</span><strong>{{ queueSummary?.stats.p95WaitSeconds ?? '-' }}<small> 秒</small></strong></div><div><span>今日成功</span><strong>{{ queueSummary?.stats.successToday ?? '-' }}</strong></div>
      </div>
      <div class="drawer-resources">
        <span class="section-caption">资源组</span>
        <div v-for="group in queueSummary?.groups ?? []" :key="group.id" class="drawer-resource" :class="{ selected: queueGroup === group.id }"><button type="button" @click="selectGroup(group.id)"><strong>{{ group.name }}</strong><span>{{ group.description }}</span><small>{{ group.cpuCores }} vCPU · {{ group.memoryGb }} GB · 并发 {{ group.concurrency }}</small></button><Tag :color="group.available ? 'green' : 'default'">{{ group.available ? `${group.running}/${group.concurrency} 使用中` : '不可用' }}</Tag></div>
      </div>
      <div class="drawer-tasks">
        <div class="drawer-section-head"><span class="section-caption">执行中与排队</span><Button size="small" :loading="wb.activeLoading.value" @click="refreshQueue()">刷新</Button></div>
        <button v-for="entry in activeQueries" :key="entry.id" type="button" class="drawer-task" @click="selectQueueEntry(entry)"><span class="queue-status-marker" :class="`is-${entry.status}`"></span><span class="drawer-task-copy"><strong>{{ compactQueueSql(entry.sqlPreview) }}</strong><small>{{ entry.groupName }} · {{ entry.submitter }} · {{ formatQueueTimestamp(entry.submittedAt) }}</small></span><Tag :color="queueStatusColor(entry.status)">{{ queueStatusLabel(entry.status) }}</Tag></button>
        <div v-if="selectedQueueEntry" class="drawer-selected"><span class="section-caption">当前队列项</span><strong>{{ selectedQueueEntry.sqlPreview }}</strong><div><span>{{ selectedQueueEntry.id }}</span><span>{{ queueStatusLabel(selectedQueueEntry.status) }}</span></div></div>
      </div>
      <div class="drawer-actions"><Button @click="openQueuePage">打开独立队列视图</Button><Button type="primary" :disabled="!sql" @click="queueDrawerOpen = false; runQuery()">运行当前 SQL</Button></div>
    </a-drawer>

    <Modal v-model:open="savedModalOpen" title="保存查询" ok-text="保存" cancel-text="取消" @ok="saveCurrentQuery">
      <a-form-item label="查询名称"><Input v-model:value="savedName" placeholder="例如：KA 日峰贡献" @press-enter="saveCurrentQuery" /></a-form-item>
      <div class="saved-modal-preview">{{ compactQueueSql(sql, 160) }}</div>
    </Modal>
  </Page>
</template>




<style scoped>
.sql-workbench {
  --sql-border: hsl(var(--border));
  --sql-card: hsl(var(--card));
  --sql-ink: hsl(var(--foreground));
  --sql-muted: hsl(var(--muted-foreground));
  --sql-faint: hsl(var(--muted));
  color: var(--sql-ink);
}

.sql-mode-tag {
  border: 1px solid hsl(var(--border));
  border-radius: 999px;
  padding: 3px 9px;
  background: hsl(var(--card));
}

.status-dot {
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  margin-right: 5px;
  background: #0f9f70;
  box-shadow: 0 0 0 3px rgb(15 159 112 / 11%);
}

.resource-strip {
  display: grid;
  grid-template-columns: minmax(270px, 1.7fr) repeat(3, minmax(112px, 0.6fr)) minmax(145px, 0.7fr);
  min-height: 68px;
  margin-bottom: 14px;
  overflow: hidden;
  border: 1px solid var(--sql-border);
  border-radius: 11px;
  background: var(--sql-card);
  box-shadow: 0 2px 5px rgb(15 23 42 / 3%);
}

.resource-identity,
.resource-metric,
.open-queue {
  border: 0;
  border-right: 1px solid var(--sql-border);
  background: transparent;
  color: var(--sql-ink);
}

.resource-identity {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 12px 17px;
  text-align: left;
  cursor: pointer;
}

.resource-identity:hover,
.open-queue:hover {
  background: hsl(var(--muted) / 45%);
}

.resource-icon {
  display: grid;
  flex: 0 0 auto;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: 8px;
  background: #e7f7f0;
  color: #08795a;
  font-size: 17px;
}

.resource-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}

.resource-copy strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 14px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.resource-kicker,
.panel-kicker {
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
  font-weight: 650;
  letter-spacing: 0.09em;
}

.resource-health.degraded .status-dot {
  background: #d97706;
  box-shadow: 0 0 0 4px rgba(217, 119, 6, 0.12);
}

.resource-health {
  margin-left: auto;
  color: #15855e;
  font-size: 11px;
  white-space: nowrap;
}

.resource-metric {
  display: flex;
  justify-content: center;
  flex-direction: column;
  gap: 3px;
  padding: 9px 17px;
}

.resource-metric span {
  color: var(--sql-muted);
  font-size: 11px;
}

.resource-metric strong {
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 20px;
  font-weight: 550;
  line-height: 1.07;
}

.resource-metric small {
  color: var(--sql-muted);
  font: inherit;
  font-size: 11px;
}

.open-queue {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border-right: 0;
  color: #08795a;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}

.open-queue span {
  font-size: 15px;
}

.workbench-layout {
  display: flex;
  align-items: stretch;
  min-height: 620px;
}

.catalog-pane {
  flex: 0 0 auto;
  min-width: 0;
  transition: width 180ms ease;
}

.catalog-card,
.editor-panel,
.result-panel,
.saved-panel,
.history-panel {
  border: 1px solid var(--sql-border) !important;
  border-radius: 11px !important;
  background: var(--sql-card);
  box-shadow: 0 2px 5px rgb(15 23 42 / 3%);
}

.catalog-visible {
  height: 100%;
  min-height: 620px;
  overflow: hidden;
}

.catalog-card :deep(.ant-card-body) {
  min-width: 0;
}

.catalog-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 33px;
  margin-bottom: 12px;
}

.catalog-head > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.catalog-head strong {
  font-size: 14px;
  font-weight: 650;
}

.catalog-search {
  height: 32px;
  margin-bottom: 12px;
}

.tree-caption {
  display: flex;
  justify-content: space-between;
  margin: 0 2px 8px;
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
  letter-spacing: 0.07em;
}

.catalog-tree {
  min-width: 0;
  max-width: 100%;
  margin: 0 -6px;
  overflow: hidden;
}

.catalog-tree :deep(.ant-tree-list-holder),
.catalog-tree :deep(.ant-tree-list),
.catalog-tree :deep(.ant-tree-list-holder-inner),
.catalog-tree :deep(.ant-tree-treenode) {
  width: 100%;
  min-width: 0;
  max-width: 100%;
}

.catalog-tree :deep(.ant-tree-treenode) {
  padding-bottom: 2px;
}

.catalog-tree :deep(.ant-tree-node-content-wrapper) {
  min-width: 0;
  flex: 1;
}

.catalog-tree :deep(.ant-tree-title) {
  display: block;
  overflow: hidden;
}

.tree-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-width: 0;
  gap: 6px;
  font-size: 12px;
}

.tree-use {
  display: none;
  flex: 0 0 auto;
  color: #08795a;
  font-size: 10px;
}

.tree-title:hover .tree-use {
  display: inline-block;
}

.tree-table-icon,
.tree-db-icon {
  color: var(--sql-muted);
  font-size: 12px;
}

.tree-empty,
.catalog-error {
  margin-top: 20px;
  padding: 16px 9px;
  color: var(--sql-muted);
  text-align: center;
  font-size: 12px;
}

.catalog-error {
  border-radius: 7px;
  background: hsl(var(--destructive) / 8%);
  color: hsl(var(--destructive));
}

.catalog-footer {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  margin-top: 13px;
  padding: 9px 3px 0;
  border: 0;
  border-top: 1px solid var(--sql-border);
  background: transparent;
  color: var(--sql-muted);
  text-align: left;
  font-size: 11px;
  cursor: pointer;
}

.catalog-footer:hover {
  color: var(--sql-ink);
}

.collapsed-card {
  min-height: 150px;
}

.resize-handle {
  display: flex;
  flex: 0 0 12px;
  align-items: center;
  justify-content: center;
  cursor: col-resize;
}

.resize-handle span {
  width: 2px;
  height: 29px;
  border-radius: 3px;
  background: var(--sql-border);
}

.resize-handle:hover span,
.resize-handle span.active {
  background: #0f9f70;
}

.workbench-main {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 12px;
}

.editor-panel {
  flex: 0 0 auto;
  overflow: hidden;
}

.editor-toolbar {
  display: flex;
  min-height: 47px;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 5px 11px 5px 16px;
  border-bottom: 1px solid var(--sql-border);
}

.editor-heading,
.editor-actions {
  display: flex;
  align-items: center;
  gap: 7px;
}

.editor-heading strong {
  font-size: 14px;
  font-weight: 650;
}

.editor-icon {
  color: #08795a;
  font-size: 16px;
}

.editor-type-tag {
  margin: 0;
  border: 0;
  border-radius: 4px;
  background: hsl(var(--muted) / 65%);
  color: var(--sql-muted);
  font-size: 10px;
}

.catalog-choice {
  width: 118px;
}

.editor-submit {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 50px;
  padding: 7px 10px 7px 16px;
  gap: 14px;
  border-top: 1px solid var(--sql-border);
  background: hsl(var(--muted) / 15%);
}

.editor-shortcut {
  display: flex;
  gap: 10px;
  color: var(--sql-muted);
  font-size: 10px;
}

kbd {
  display: inline-block;
  margin: 0 2px 0 0;
  padding: 1px 4px;
  border: 1px solid var(--sql-border);
  border-radius: 3px;
  font-family: inherit;
  font-size: 9px;
}

.queue-controls {
  display: flex;
  min-width: 0;
}

.queue-group-select {
  width: 213px;
}

.priority-select {
  width: 107px;
}

.queue-group-option {
  display: flex;
  justify-content: space-between;
  gap: 8px;
}

.queue-group-option small {
  color: var(--sql-muted);
  font-size: 10px;
}

.result-panel {
  min-width: 0;
  overflow: hidden;
}

.result-toolbar {
  display: flex;
  min-height: 48px;
  align-items: stretch;
  justify-content: space-between;
  gap: 12px;
  border-bottom: 1px solid var(--sql-border);
}

.result-tabs {
  display: flex;
  align-items: stretch;
  gap: 22px;
  padding-left: 16px;
}

.result-tabs button,
.queue-tab-buttons button,
.queue-warning {
  margin: 12px 20px;
  padding: 9px 12px;
  border: 1px solid #fde68a;
  border-radius: 8px;
  color: #92400e;
  background: #fffbeb;
  font-size: 12px;
}

.queue-filters button,
.result-tab-switch button {
  position: relative;
  border: 0;
  background: transparent;
  color: var(--sql-muted);
  font-size: 12px;
  cursor: pointer;
}

.result-tabs button {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 2px;
}

.result-tabs button.active {
  color: var(--sql-ink);
  font-weight: 650;
}

.result-tabs button.active::after {
  position: absolute;
  right: 0;
  bottom: -1px;
  left: 0;
  height: 2px;
  border-radius: 2px 2px 0 0;
  background: #0f9f70;
  content: "";
}

.result-count {
  display: inline-flex;
  min-width: 17px;
  height: 17px;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  background: var(--sql-faint);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
}

.result-count.accent {
  background: #e7f7f0;
  color: #08795a;
}

.result-tools {
  display: flex;
  align-items: center;
  padding: 0 8px;
  gap: 4px;
}

.query-id {
  max-width: 190px;
  margin: 0 4px 0 0;
  overflow: hidden;
  border: 0;
  border-radius: 4px;
  background: hsl(var(--muted) / 58%);
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.query-id .status-dot {
  width: 5px;
  height: 5px;
  margin-right: 4px;
}

.result-content {
  min-height: 300px;
}

.result-summary-row,
.chart-title,
.result-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 15px;
}

.result-summary-row {
  min-height: 48px;
  padding: 9px 16px;
  border-bottom: 1px solid var(--sql-border);
}

.summary-message {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
  color: var(--sql-muted);
  font-size: 12px;
}

.summary-indicator {
  display: grid;
  flex: 0 0 auto;
  place-items: center;
  width: 17px;
  height: 17px;
  border-radius: 50%;
  background: #e5f8ef;
  color: #08795a;
  font-size: 10px;
}

.result-tab-switch {
  display: flex;
  flex: 0 0 auto;
  padding: 2px;
  border-radius: 6px;
  background: hsl(var(--muted) / 60%);
}

.result-tab-switch button {
  min-width: 54px;
  padding: 4px 10px;
  border-radius: 4px;
  font-size: 10px;
}

.result-tab-switch button.active {
  background: var(--sql-card);
  color: var(--sql-ink);
  box-shadow: 0 1px 2px rgb(15 23 42 / 8%);
}

.chart-box {
  padding: 14px 18px 7px;
}

.chart-title {
  align-items: flex-start;
  margin-bottom: 4px;
}

.chart-title > div:first-child {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.chart-label {
  color: var(--sql-ink);
  font-size: 12px;
  font-weight: 600;
}

.chart-title small,
.chart-metrics,
.chart-note {
  color: var(--sql-muted);
  font-size: 10px;
}

.chart-metrics {
  display: flex;
  gap: 15px;
}

.chart-metrics strong {
  color: var(--sql-ink);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-weight: 600;
}

.chart-note {
  padding: 7px 0 1px;
  border-top: 1px dashed var(--sql-border);
}

.result-footer {
  min-height: 37px;
  padding: 8px 16px;
  border-top: 1px solid var(--sql-border);
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 10px;
}

.result-empty,
.queue-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  min-height: 260px;
  padding: 25px;
  color: var(--sql-muted);
  text-align: center;
}

.result-empty .empty-illustration,
.queue-empty .empty-illustration {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  margin-bottom: 10px;
  border-radius: 10px;
  background: hsl(var(--muted) / 48%);
  color: #08795a;
  font-size: 19px;
}

.result-empty strong,
.queue-empty strong {
  color: var(--sql-ink);
  font-size: 13px;
  font-weight: 600;
}

.result-empty p,
.queue-empty p {
  margin: 5px 0 0;
  color: var(--sql-muted);
  font-size: 11px;
}

.execution-state {
  display: flex;
  align-items: center;
  min-height: 250px;
  padding: 30px;
  gap: 12px;
  color: var(--sql-ink);
}

.execution-state > div {
  flex: 1;
}

.execution-state strong {
  font-size: 14px;
}

.execution-state p {
  margin: 4px 0 0;
  color: var(--sql-muted);
  font-size: 12px;
}

.execution-spinner {
  display: grid;
  width: 31px;
  height: 31px;
  place-items: center;
  border-radius: 50%;
  background: #e7f7f0;
  color: #08795a;
}

.execution-spinner svg {
  animation: query-spin 1.4s linear infinite;
}

@keyframes query-spin {
  to {
    transform: rotate(360deg);
  }
}

.result-table {
  padding: 0 16px;
}

.table-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 11px 16px;
  border-top: 1px solid var(--sql-border);
  color: var(--sql-muted);
  font-size: 11px;
}

.queue-panel {
  min-height: 314px;
}

.queue-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 16px 3px;
}

.queue-tab-buttons {
  display: flex;
  gap: 17px;
}

.queue-tab-buttons button {
  padding: 6px 0;
  font-size: 12px;
}

.queue-tab-buttons button span {
  margin-left: 3px;
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 10px;
}

.queue-tab-buttons button.active,
.queue-filters button.active {
  color: var(--sql-ink);
  font-weight: 650;
}

.queue-filters {
  display: flex;
  padding: 2px;
  border-radius: 5px;
  background: hsl(var(--muted) / 58%);
}

.queue-filters button {
  min-width: 38px;
  padding: 3px 7px;
  border-radius: 4px;
  font-size: 10px;
}

.queue-filters button.active {
  background: var(--sql-card);
  font-weight: 500;
}

.queue-table-head,
.queue-row {
  display: grid;
  grid-template-columns: minmax(260px, 2.5fr) 106px 90px 106px 108px 108px;
  align-items: center;
  gap: 8px;
  padding: 0 16px;
}

.queue-table-head {
  height: 31px;
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
  letter-spacing: 0.03em;
}

.queue-row {
  min-height: 57px;
  border-top: 1px solid hsl(var(--border) / 65%);
}

.queue-row.selected {
  background: hsl(var(--muted) / 24%);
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
  width: 5px;
  height: 5px;
  margin-top: 7px;
  border-radius: 50%;
  background: #0f9f70;
}

.queue-status-marker.is-queued {
  background: #1677ff;
}

.queue-status-marker.is-running {
  background: #d97706;
}

.queue-status-marker.is-failed {
  background: #dc2626;
}

.queue-status-marker.is-cancelled {
  background: #94a3b8;
}

.queue-query button {
  display: block;
  min-width: 0;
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
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 10px;
  font-weight: 500;
}

.queue-query span,
.queue-time small {
  display: block;
  overflow: hidden;
  margin-top: 2px;
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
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
  background: hsl(var(--muted) / 38%);
  color: var(--sql-muted);
  font-size: 10px;
}

.queue-time {
  color: var(--sql-ink);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 10px;
}

.queue-row-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0;
}

.queue-row-actions :deep(.ant-btn) {
  padding-inline: 4px;
  font-size: 11px;
}

.lower-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.saved-panel :deep(.ant-card-head),
.history-panel :deep(.ant-card-head) {
  min-height: 41px;
  padding: 0 17px;
  border-color: var(--sql-border);
}

.saved-panel :deep(.ant-card-head-title),
.history-panel :deep(.ant-card-head-title) {
  padding: 10px 0;
  font-size: 12px;
}

.saved-list,
.history-list {
  display: grid;
  gap: 2px;
}

.saved-list button,
.history-list button {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 9px;
  padding: 5px 4px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--sql-ink);
  text-align: left;
  cursor: pointer;
}

.saved-list button:hover,
.history-list button:hover {
  background: hsl(var(--muted) / 40%);
}

.saved-icon {
  display: grid;
  flex: 0 0 auto;
  width: 25px;
  height: 25px;
  place-items: center;
  border-radius: 5px;
  background: hsl(var(--muted) / 58%);
  color: var(--sql-muted);
  font-size: 11px;
}

.saved-copy,
.history-sql {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 1px;
}

.saved-copy strong,
.history-sql strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  font-weight: 550;
}

.saved-copy small,
.history-sql small {
  overflow: hidden;
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.saved-empty {
  min-height: 35px;
  padding: 8px 4px;
  color: var(--sql-muted);
  font-size: 11px;
}

.history-time {
  width: 41px;
  flex: 0 0 auto;
  color: var(--sql-muted);
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
}

.history-ok {
  flex: 0 0 auto;
  color: #15855e;
  font-size: 10px;
}

.drawer-summary {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  overflow: hidden;
  margin-bottom: 21px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.drawer-summary div {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 12px 13px;
  border-right: 1px solid hsl(var(--border));
}

.drawer-summary div:last-child {
  border-right: 0;
}

.drawer-summary span {
  color: hsl(var(--muted-foreground));
  font-size: 10px;
}

.drawer-summary strong {
  color: hsl(var(--foreground));
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 19px;
  font-weight: 550;
}

.drawer-summary small {
  color: hsl(var(--muted-foreground));
  font-size: 10px;
}

.section-caption {
  display: block;
  margin-bottom: 8px;
  color: hsl(var(--muted-foreground));
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 9px;
  letter-spacing: 0.08em;
}

.drawer-resource {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 9px 11px;
  border: 1px solid transparent;
  border-bottom: 1px solid hsl(var(--border) / 60%);
}

.drawer-resource.selected {
  border-color: hsl(var(--border));
  border-left: 2px solid #0f9f70;
  border-radius: 6px;
  background: hsl(var(--muted) / 32%);
}

.drawer-resource > button {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: flex-start;
  flex-direction: column;
  gap: 2px;
  border: 0;
  background: transparent;
  color: hsl(var(--foreground));
  text-align: left;
  cursor: pointer;
}

.drawer-resource strong {
  font-size: 12px;
}

.drawer-resource span,
.drawer-resource small {
  color: hsl(var(--muted-foreground));
  font-size: 10px;
}

.drawer-task {
  display: flex;
  width: 100%;
  align-items: flex-start;
  gap: 9px;
  padding: 10px 2px;
  border: 0;
  border-bottom: 1px solid hsl(var(--border) / 60%);
  background: transparent;
  color: hsl(var(--foreground));
  text-align: left;
  cursor: pointer;
}

.drawer-tasks {
  margin-top: 21px;
}

.drawer-section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.drawer-task-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 3px;
}

.drawer-task-copy strong {
  overflow: hidden;
  color: hsl(var(--foreground));
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 10px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.drawer-task-copy small {
  color: hsl(var(--muted-foreground));
  font-size: 10px;
}

.drawer-selected {
  display: flex;
  flex-direction: column;
  gap: 7px;
  margin-top: 17px;
  padding: 12px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--muted) / 22%);
}

.drawer-selected .section-caption {
  margin: 0;
}

.drawer-selected > strong {
  color: hsl(var(--foreground));
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 10px;
  font-weight: 500;
}

.drawer-selected > div {
  display: flex;
  gap: 10px;
  color: hsl(var(--muted-foreground));
  font-size: 10px;
}

.drawer-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 20px;
}

.saved-modal-preview {
  padding: 10px;
  border-radius: 5px;
  background: hsl(var(--muted) / 55%);
  color: hsl(var(--muted-foreground));
  font-family: "SFMono-Regular", Consolas, monospace;
  font-size: 10px;
  word-break: break-all;
}

@media (max-width: 1279px) {
  .resource-strip {
    grid-template-columns: minmax(200px, 1.4fr) repeat(3, 0.6fr);
  }

  .resource-p95 {
    display: none;
  }

  .open-queue {
    grid-column: 1 / -1;
    padding: 8px;
    border-top: 1px solid var(--sql-border);
  }

  .resource-health,
  .desktop-catalog,
  .resize-handle {
    display: none;
  }

  .queue-table-head,
  .queue-row {
    grid-template-columns: minmax(230px, 2fr) 110px 100px 100px;
  }

  .queue-table-head span:nth-child(3),
  .queue-row > div:nth-child(3),
  .queue-table-head span:nth-child(5),
  .queue-row > div:nth-child(5) {
    display: none;
  }
}

@media (max-width: 850px) {
  .resource-strip {
    grid-template-columns: 1fr 1fr 1fr;
  }

  .resource-identity {
    grid-column: 1 / -1;
    border-bottom: 1px solid var(--sql-border);
    border-right: 0;
  }

  .resource-p95 {
    display: flex;
    border-right: 0;
  }

  .open-queue {
    display: none;
  }

  .editor-toolbar {
    flex-wrap: wrap;
    padding: 9px 12px;
  }

  .editor-actions {
    width: 100%;
    flex-wrap: wrap;
    padding-left: 0;
  }

  .editor-submit {
    flex-wrap: wrap;
    padding: 8px 10px;
  }

  .editor-shortcut {
    display: none;
  }

  .queue-controls {
    width: 100%;
  }

  .queue-group-select {
    flex: 1;
    width: auto;
  }

  .lower-row {
    grid-template-columns: 1fr;
  }

  .result-toolbar {
    flex-wrap: wrap;
    padding-bottom: 5px;
  }

  .result-tools {
    padding-left: 16px;
  }

  .queue-table-head {
    display: none;
  }

  .queue-row {
    display: flex;
    flex-wrap: wrap;
    padding: 10px 13px;
    gap: 5px 8px;
  }

  .queue-query {
    width: 100%;
    flex-basis: 100%;
  }

  .queue-row > div:nth-child(3),
  .queue-row > div:nth-child(5) {
    display: none;
  }

  .chart-title {
    flex-direction: column;
    gap: 7px;
  }

  .drawer-summary {
    grid-template-columns: 1fr 1fr;
  }

  .drawer-summary div:nth-child(2) {
    border-right: 0;
  }

  .drawer-summary div:nth-child(3),
  .drawer-summary div:nth-child(4) {
    border-top: 1px solid hsl(var(--border));
  }
}

@media (prefers-reduced-motion: reduce) {
  .catalog-pane {
    transition: none;
  }

  .execution-spinner svg {
    animation: none;
  }
}
</style>
