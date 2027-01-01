import type { Ref } from 'vue';

import type { TrinoQueryResult } from '#/lakehouse-api';
import type {
  QueryPriority,
  QueryQueueEntry,
  QueryResourceSummary,
} from './queryQueue';
import type { SqlQueryHistoryItem } from './sqlPlayground';

import { computed, ref } from 'vue';
import { message } from 'ant-design-vue';

import {
  isQueueJobPending,
  queueStatusLabel,
} from './queryQueue';

import { api } from '#/lakehouse-api';

export interface CatalogItem {
  catalog: string;
  database: string;
  table: string;
}

export interface CatalogRow {
  __rowKey: string;
  children?: CatalogRow[];
  expandable?: boolean;
  isLeaf?: boolean;
  key: string;
  name: string;
  nodeType: 'catalog' | 'database' | 'table';
  path?: string;
  type: string;
}

export interface WorkbenchColumn {
  dataIndex: string;
  key: string;
  title: string;
  width?: number;
}

export type WorkbenchStatus =
  | 'failed'
  | 'idle'
  | 'queued'
  | 'running'
  | 'success';

interface ResultAnalysis {
  average?: number;
  categories?: string[];
  days?: number;
  filters?: string;
  metric?: string;
  peak?: number;
  rows?: number;
  total?: number;
  unit?: string;
}

export interface WorkbenchResult {
  analysis?: ResultAnalysis;
  columns: WorkbenchColumn[];
  elapsedMs?: number;
  queryId: string;
  rows: Array<Record<string, any>>;
  summary?: string;
  truncated: boolean;
  warnings: string[];
}

export interface QueryWorkbenchInput {
  catalog: Ref<string>;
  elapsed: Ref<string>;
  history: Ref<SqlQueryHistoryItem[]>;
  onDemoFinished?: () => void;
  page: Ref<number>;
  pageSize: Ref<number>;
  priority: Ref<QueryPriority>;
  queueGroup: Ref<string>;
  result: Ref<Array<Record<string, any>>>;
  resultColumns: Ref<WorkbenchColumn[]>;
  resultSummary: Ref<WorkbenchResult | undefined>;
  summary: Ref<QueryResourceSummary | null>;
}

export interface QueryWorkbench {
  active: Ref<QueryQueueEntry[]>;
  activeLoading: Ref<boolean>;
  cancel: (entry: QueryQueueEntry) => Promise<void>;
  cancelling: Ref<string>;
  error: Ref<string>;
  loadRecent: () => Promise<void>;
  open: (entry: QueryQueueEntry) => Promise<void>;
  recent: Ref<QueryQueueEntry[]>;
  refresh: () => Promise<void>;
  submit: (sql: string) => Promise<QueryQueueEntry | undefined>;
  submitting: Ref<boolean>;
  userQuery: () => QueryQueueEntry | undefined;
  clearDemoTimer: (id: string) => void;
}

export function catalogKey(catalog: string) {
  return `catalog:${catalog}`;
}

export function databaseKey(catalog: string, database: string) {
  return `database:${catalog}\x1f${database}`;
}

export function tableKey(catalog: string, database: string, table: string) {
  return `table:${catalog}\x1f${database}\x1f${table}`;
}

function csvCell(value: unknown) {
  return `"${String(value ?? '').replace(/"/g, '""')}"`;
}

export function createCatalogWorkbench(items: Ref<CatalogItem[]>) {
  const searchRef = ref('');
  const rows = computed<CatalogRow[]>(() => {
    const catalogs = new Map<string, Map<string, CatalogItem[]>>();
    for (const item of items.value) {
      const databases = catalogs.get(item.catalog) ?? new Map<string, CatalogItem[]>();
      const tables = databases.get(item.database) ?? [];
      if (!tables.some((table) => table.table === item.table)) tables.push(item);
      databases.set(item.database, tables);
      catalogs.set(item.catalog, databases);
    }
    return [...catalogs.entries()]
      .sort(([left], [right]) => left.localeCompare(right))
      .map(([catalog, databases]) => ({
        __rowKey: catalogKey(catalog),
        children: [...databases.entries()]
          .sort(([left], [right]) => left.localeCompare(right))
          .map(([database, tables]) => ({
            __rowKey: databaseKey(catalog, database),
            children: tables
              .sort((left, right) => left.table.localeCompare(right.table))
              .map((table) => ({
                __rowKey: tableKey(catalog, database, table.table),
                isLeaf: true,
                key: tableKey(catalog, database, table.table),
                name: table.table,
                nodeType: 'table' as const,
                path: `${catalog}.${database}.${table.table}`,
                type: 'TABLE',
              })),
            expandable: true,
            isLeaf: false,
            key: databaseKey(catalog, database),
            name: database,
            nodeType: 'database' as const,
            type: 'SCHEMA',
          })),
        expandable: true,
        isLeaf: false,
        key: catalogKey(catalog),
        name: catalog,
        nodeType: 'catalog' as const,
        type: 'CATALOG',
      }));
  });
  const filteredRows = computed<CatalogRow[]>(() => {
    const keyword = searchRef.value.trim().toLowerCase();
    if (!keyword) return rows.value;
    return rows.value.flatMap((catalog) => {
      const databases = (catalog.children ?? []).flatMap((database) => {
        const tables = (database.children ?? []).filter(
          (table) =>
            table.name.toLowerCase().includes(keyword) ||
            catalog.name.toLowerCase().includes(keyword) ||
            database.name.toLowerCase().includes(keyword),
        );
        return tables.length ? [{ ...database, children: tables }] : [];
      });
      return databases.length ? [{ ...catalog, children: databases }] : [];
    });
  });
  return { filteredRows, rows, searchRef };
}

export function exportRowsAsCsv(
  resultRows: Record<string, any>[],
  resultColumns: Array<{ dataIndex: string; title: string }>,
  queryId: string,
) {
  if (!resultRows.length) {
    message.warning('当前没有可导出的结果');
    return;
  }
  const lines = [
    resultColumns.map((column) => csvCell(column.title)).join(','),
    ...resultRows.map((row) =>
      resultColumns.map((column) => csvCell(row[column.dataIndex])).join(','),
    ),
  ];
  const blob = new Blob(['\uFEFF', lines.join('\r\n')], {
    type: 'text/csv;charset=utf-8',
  });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = `query-${queryId || Date.now()}.csv`;
  anchor.click();
  URL.revokeObjectURL(url);
  message.success('查询结果已导出');
}

function numberValue(value: unknown) {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : 0;
}

function inferColumns(rows: unknown[][]) {
  if (!rows.length) return [];
  return Array.from({ length: Math.max(...rows.map((row) => row.length)) }, (_, index) => ({
    name: `column_${index + 1}`,
    type: typeof rows[0]?.[index] === 'number' ? 'DOUBLE' : 'VARCHAR',
  }));
}

function inferredPresentation(rows: Array<Record<string, any>>): ResultAnalysis {
  const numericColumns = new Set<string>();
  for (const row of rows) {
    for (const [key, value] of Object.entries(row)) {
      if (key.startsWith('__')) continue;
      if (value !== '' && Number.isFinite(Number(value))) numericColumns.add(key);
    }
  }
  const metricColumn = [...numericColumns].sort((_left, right) =>
    /max|value|metric|amount|contribution|sent|total|peak|gb|_g$/i.test(right) ? 1 : -1,
  )[0];
  const values = metricColumn
    ? rows.map((row) => numberValue(row[metricColumn]))
    : [];
  const dateColumn = rows.length
    ? Object.keys(rows[0] ?? {}).find((key) =>
        /date|day|time|timestmp|month/i.test(key),
      )
    : undefined;
  const categoryColumn = rows.length
    ? Object.keys(rows[0] ?? {}).find((key) =>
        /^(first_name|business|category|name|channel)$/i.test(key),
      )
    : undefined;
  if (dateColumn && categoryColumn) {
    const categories = [...new Set(rows.map((row) => String(row[categoryColumn])))];
    return {
      categories,
      filters: '查询结果 · 按时间与分类',
      metric: metricColumn ? `${metricColumn} · G` : '查询指标',
      rows: rows.length,
    };
  }
  return {
    average: values.length
      ? values.reduce((sum, value) => sum + value, 0) / values.length
      : undefined,
    filters: '查询结果',
    metric: metricColumn ?? '指标值',
    peak: values.length ? Math.max(...values) : undefined,
    rows: rows.length,
  };
}

function resultFromTrino(result: TrinoQueryResult): WorkbenchResult {
  const stats = result.stats ?? {};
  const rawAnalysis = stats.analysis;
  const analysis =
    rawAnalysis && typeof rawAnalysis === 'object'
      ? (rawAnalysis as ResultAnalysis)
      : undefined;
  const columns = result.columns?.length
    ? result.columns
    : inferColumns(result.rows ?? []);
  const rows = (result.rows ?? []).map((row, rowIndex) => {
    const values = row as unknown[];
    return columns.reduce<Record<string, any>>(
      (record, column, index) => {
        record[column.name] = values[index] ?? '';
        return record;
      },
      { __rowKey: `${result.queryId || 'query'}-${rowIndex}` },
    );
  });
  return {
    analysis: analysis?.categories?.length || analysis?.metric ? analysis : inferredPresentation(rows),
    columns: columns.map((column) => ({
      dataIndex: column.name,
      key: column.name,
      title: column.name,
      width: 160,
    })),
    elapsedMs: result.elapsedMs,
    queryId: result.queryId,
    rows,
    summary:
      typeof stats.summary === 'string'
        ? stats.summary
        : `查询完成，共 ${rows.length} 行${result.truncated ? '（结果已截断）' : ''}。`,
    truncated: result.truncated,
    warnings: result.warnings ?? [],
  };
}

function errorMessage(cause: unknown) {
  const error = cause as {
    response?: { data?: { error?: string; message?: string } };
  };
  return (
    error?.response?.data?.error ||
    error?.response?.data?.message ||
    (cause instanceof Error ? cause.message : '查询请求失败')
  );
}

export function createQueryWorkbench(
  input: QueryWorkbenchInput,
  onStatus: (status: WorkbenchStatus, label: string) => void,
) {
  const active = ref<QueryQueueEntry[]>([]);
  const recent = ref<QueryQueueEntry[]>([]);
  const activeLoading = ref(false);
  const recentLoading = ref(false);
  const submitting = ref(false);
  const cancelling = ref('');
  const error = ref('');
  let refreshTimer: ReturnType<typeof setTimeout> | undefined;
  let requestVersion = 0;
  let stopped = false;
  let userQuery: QueryQueueEntry | undefined;

  function setResult(result: WorkbenchResult, entry: QueryQueueEntry) {
    const rawRows = result.rows;
    input.result.value = rawRows.map((row, rowIndex) => ({
      ...row,
      __rowKey: `${entry.id}-${rowIndex}`,
    }));
    input.resultColumns.value = result.columns;
    input.resultSummary.value = result;
    input.page.value = 1;
    input.elapsed.value = `${result.elapsedMs ?? 0} ms · ${result.rows.length} 行${result.truncated ? ' · 已截断' : ''}`;
    input.history.value = [
      {
        duration: `${result.elapsedMs ?? 0} ms`,
        id: result.queryId,
        queueEntryId: entry.id,
        sql: entry.sqlPreview,
        status: 'success' as const,
        time: '刚刚',
      },
      ...input.history.value,
    ].slice(0, 5);
  }

  function clearResult() {
    input.result.value = [];
    input.resultSummary.value = undefined;
    input.elapsed.value = '';
    input.page.value = 1;
  }

  async function poll() {
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = undefined;
    const current = ++requestVersion;
    activeLoading.value = true;
    try {
      const overview = await api.getQueryQueue(input.queueGroup.value, 100);
      if (current !== requestVersion || stopped) return;
      active.value = overview.active;
      recent.value = overview.recent;
      input.summary.value = overview.resources;
      error.value = '';
      if (
        !input.summary.value.groups.some(
          (group) => group.id === input.queueGroup.value,
        )
      ) {
        input.queueGroup.value =
          input.summary.value.groups.find((group) => group.available)?.id ?? '';
      }
      const own = userQuery
        ? [...overview.active, ...overview.recent].find(
            (entry) => entry.id === userQuery?.id,
          )
        : undefined;
      if (own) {
        userQuery = own;
        if (isQueueJobPending(own.status)) {
          onStatus(
            own.status === 'queued' ? 'queued' : 'running',
            own.status === 'queued'
              ? `排队中 · 第 ${own.position ?? 1} 位`
              : '正在执行',
          );
        }
        if (own.status === 'success') {
          await loadResult(own, current);
          if (
            current !== requestVersion ||
            userQuery?.id !== own.id ||
            stopped
          ) {
            return;
          }
          if (userQuery?.id === own.id) userQuery = undefined;
          input.onDemoFinished?.();
        } else if (own.status === 'failed' || own.status === 'cancelled') {
          onStatus(own.status === 'cancelled' ? 'idle' : 'failed', queueStatusLabel(own.status));
          message.error(own.errorSummary || queueStatusLabel(own.status));
          userQuery = undefined;
        }
      }
    } catch (cause) {
      if (current === requestVersion) {
        error.value = errorMessage(cause);
      }
    } finally {
      if (current === requestVersion) activeLoading.value = false;
      if (!stopped) refreshTimer = setTimeout(poll, 2500);
    }
  }

  async function loadResult(entry: QueryQueueEntry, expectedRequestVersion?: number) {
    const result = await api.getQueryQueueResult(entry.id);
    if (
      expectedRequestVersion !== undefined &&
      (expectedRequestVersion !== requestVersion ||
        userQuery?.id !== entry.id ||
        stopped)
    ) {
      return;
    }
    const shaped = resultFromTrino(result);
    shaped.rows = shaped.rows.map((row) => ({
      ...row,
      __rowKey: `${entry.id}-${row.__rowKey}`,
    }));
    setResult(shaped, entry);
    onStatus('success', '执行成功');
    selectedSql.value = entry.sqlPreview;
    selectedEntry.value = entry;
  }

  async function submit(queryText: string) {
    if (submitting.value) return;
    if (!input.queueGroup.value) {
      message.warning('请选择查询资源分组');
      return;
    }
    submitting.value = true;
    error.value = '';
    requestVersion += 1;
    userQuery = undefined;
    clearResult();
    onStatus('queued', '正在提交查询');
    try {
      const entry = await api.submitQueryQueue({
        catalog: input.catalog.value || undefined,
        groupId: input.queueGroup.value,
        priority: input.priority.value,
        sql: queryText,
      });
      userQuery = entry;
      onStatus(
        'queued',
        entry.position ? `排队中 · 第 ${entry.position} 位` : '已进入查询队列',
      );
      message.success('查询已提交到队列');
      await poll();
      return entry;
    } catch (cause) {
      error.value = errorMessage(cause);
      onStatus('failed', '提交失败');
      message.error(error.value);
    } finally {
      submitting.value = false;
    }
  }

  async function cancel(entry: QueryQueueEntry) {
    cancelling.value = entry.id;
    try {
      await api.cancelQueryQueueEntry(entry.id);
      if (userQuery?.id === entry.id) {
        userQuery = undefined;
        onStatus('idle', '已取消查询');
      }
      message.success('查询已取消');
      await poll();
    } catch (cause) {
      message.error(errorMessage(cause));
    } finally {
      cancelling.value = '';
    }
  }

  async function open(entry: QueryQueueEntry) {
    if (entry.status !== 'success') {
      onStatus(entry.status === 'cancelled' ? 'idle' : entry.status, queueStatusLabel(entry.status));
      return;
    }
    activeLoading.value = true;
    try {
      await loadResult(entry);
      selectedSql.value = entry.sqlPreview;
      selectedEntry.value = entry;
    } catch (cause) {
      message.error(errorMessage(cause));
    } finally {
      activeLoading.value = false;
    }
  }

  async function loadRecent() {
    recentLoading.value = true;
    try {
      const overview = await api.getQueryQueue(input.queueGroup.value, 20);
      recent.value = overview.recent;
      input.summary.value = overview.resources;
    } catch (cause) {
      message.error(errorMessage(cause));
    } finally {
      recentLoading.value = false;
    }
  }

  const selectedSql = ref('');
  const selectedEntry = ref<QueryQueueEntry>();
  function start() {
    stopped = false;
    void poll();
  }
  function stop() {
    stopped = true;
    if (refreshTimer) clearTimeout(refreshTimer);
  }
  return {
    active,
    activeLoading,
    cancel,
    cancelling,
    clearResult,
    error,
    loadRecent,
    open,
    poll,
    recent,
    recentLoading,
    refresh: poll,
    selectedEntry,
    selectedSql,
    setResult,
    start,
    stop,
    submit,
    submitting,
    userQuery: () => userQuery,
    clearDemoTimer: () => {},
  };
}

export function createDemoQueryWorkbench(
  input: QueryWorkbenchInput,
  onStatus: (status: WorkbenchStatus, label: string) => void,
  execute: (sql: string, queueId: string) => TrinoQueryResult,
  createEntry: (sql: string, groupId: string, priority: QueryPriority) => QueryQueueEntry,
  overview: () => { active: QueryQueueEntry[]; recent: QueryQueueEntry[]; resources: QueryResourceSummary },
  cancelDemo: (id: string) => void,
) {
  const active = ref<QueryQueueEntry[]>([]);
  const recent = ref<QueryQueueEntry[]>([]);
  const activeLoading = ref(false);
  const submitting = ref(false);
  const cancelling = ref('');
  const error = ref('');
  const selectedEntry = ref<QueryQueueEntry>();
  const selectedSql = ref('');
  let userQuery: QueryQueueEntry | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;
  let step = 0;

  function clearDemoTimer(id: string) {
    if (userQuery?.id !== id) return;
    userQuery = undefined;
    if (timer) clearTimeout(timer);
    timer = undefined;
  }

  function refreshState() {
    const snapshot = overview();
    active.value = snapshot.active;
    recent.value = snapshot.recent;
    input.summary.value = snapshot.resources;
  }

  function start() {
    stopped = false;
    refreshState();
  }

  function stop() {
    stopped = true;
    if (timer) clearTimeout(timer);
  }

  async function refresh() {
    refreshState();
  }

  function setDemoResult(entry: QueryQueueEntry) {
    const result = resultFromTrino(execute(entry.sqlPreview, entry.id));
    input.result.value = result.rows.map((row, rowIndex) => ({
      ...row,
      __rowKey: `${entry.id}-${rowIndex}`,
    }));
    input.resultColumns.value = result.columns;
    input.resultSummary.value = result;
    input.page.value = 1;
    input.elapsed.value = `${result.elapsedMs ?? 0} ms · ${result.rows.length} 行`;
    input.history.value = [
      {
        duration: `${result.elapsedMs ?? 0} ms`,
        id: entry.id,
        queueEntryId: entry.id,
        sql: entry.sqlPreview,
        status: 'success' as const,
        time: '刚刚',
      },
      ...input.history.value,
    ].slice(0, 5);
    clearDemoTimer(entry.id);
    selectedEntry.value = entry;
  }

  function advance() {
    if (stopped) return;
    step += 1;
    if (userQuery) {
      const current = userQuery;
      if (step >= 3) {
        clearDemoTimer(current.id);
        setDemoResult(current);
        current.status = 'success';
        current.finishedAt = new Date().toISOString();
        current.durationMs = 1680;
        current.queryId = current.id;
        current.rowCount = input.result.value.length;
        onStatus('success', '执行成功');
        userQuery = undefined;
        refreshState();
      } else {
        current.status = 'running';
        current.startedAt = new Date().toISOString();
        onStatus('running', '正在执行');
        active.value = active.value.map((item) =>
          item.id === current.id ? { ...current } : item,
        );
        timer = setTimeout(advance, 1000);
      }
    }
  }

  async function submit(queryText: string) {
    submitting.value = true;
    input.result.value = [];
    input.resultSummary.value = undefined;
    input.elapsed.value = '';
    input.page.value = 1;
    userQuery = createEntry(queryText, input.queueGroup.value, input.priority.value);
    refreshState();
    userQuery = active.value.find((item) => item.id === userQuery?.id) ?? userQuery;
    onStatus('queued', userQuery.position ? `排队中 · 第 ${userQuery.position} 位` : '已进入查询队列');
    message.success('查询已提交到本地演示队列');
    step = 0;
    if (timer) clearTimeout(timer);
    timer = setTimeout(advance, 0);
    submitting.value = false;
    return userQuery;
  }

  async function cancel(entry: QueryQueueEntry) {
    cancelling.value = entry.id;
    try {
      clearDemoTimer(entry.id);
      if (timer) clearTimeout(timer);
      timer = undefined;
      cancelDemo(entry.id);
      if (userQuery?.id === entry.id) {
        userQuery = undefined;
        onStatus('idle', '已取消查询');
      }
      refreshState();
      message.success('已取消查询');
    } finally {
      cancelling.value = '';
    }
  }

  async function open(entry: QueryQueueEntry) {
    if (entry.status !== 'success') {
      onStatus(entry.status === 'cancelled' ? 'idle' : entry.status, queueStatusLabel(entry.status));
      return;
    }
    setDemoResult(entry);
    selectedSql.value = entry.sqlPreview;
    onStatus('success', '执行成功');
  }

  return {
    active,
    activeLoading,
    cancel,
    cancelling,
    clearResult: () => {
      input.result.value = [];
      input.resultSummary.value = undefined;
    },
    error,
    loadRecent: async () => refreshState(),
    open,
    recent,
    recentLoading: ref(false),
    refresh,
    selectedEntry,
    selectedSql,
    start,
    stop,
    submit,
    submitting,
    userQuery: () => userQuery,
  };
}
