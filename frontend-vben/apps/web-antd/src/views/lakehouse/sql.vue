<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Empty, Input, Select, Space, Table, Tag, Tree, message } from 'ant-design-vue';
import { ClearOutlined, DatabaseOutlined, FormatPainterOutlined, MenuFoldOutlined, MenuUnfoldOutlined, PlayCircleOutlined, ReloadOutlined } from '@ant-design/icons-vue';

import TrinoSqlEditor from '#/components/TrinoSqlEditor.vue';
import { api } from '#/lakehouse-api';
import { isLakehouseMockEnabled } from '#/mock-api';

type ResultRow = Record<string, string> & { __rowKey?: string };

interface TreeNode {
  key: string;
  title: string;
  children?: TreeNode[];
  isLeaf?: boolean;
  nodeType?: 'catalog' | 'database' | 'table';
}

const sql = ref('');
const sqlEditor = ref<{
  getExecutionText: () => string;
  hasSelection: () => boolean;
}>();
const hasSqlSelection = ref(false);
const status = ref<'idle' | 'running' | 'success'>('idle');
const statusText = ref('准备就绪');
const elapsed = ref('');
const catalogCollapsed = ref(false);
const catalogWidth = ref(320);
const catalogResizing = ref(false);
const selectedKeys = ref<string[]>([]);
const expandedKeys = ref<string[]>([]);
const catalogInitialized = ref(false);
const catalogLoading = ref(false);
const catalogError = ref('');
const catalogKeyword = ref('');
const trinoCatalogs = ref<string[]>([]);
const catalogTables = ref<Array<{ catalog: string; database: string; table: string }>>([]);
const tableColumns = ref<Record<string, Array<{ name: string; type?: string }>>>({});
const selectedCatalog = ref('');
const resultRows = ref<ResultRow[]>([]);
const resultPage = ref(1);
const resultPageSize = ref(50);
const queryHistory = ref(isLakehouseMockEnabled() ? [
  { duration: '42 ms', id: 'query-20261118-001', sql: 'SELECT order_id, amount FROM lakehouse.ods.orders;', status: '成功', time: '11/18 18:12' },
  { duration: '118 ms', id: 'query-20261118-002', sql: 'SELECT dt, count(*) FROM lakehouse.dws.growth_day GROUP BY dt;', status: '成功', time: '11/18 17:46' },
] : []);
let runTimer: ReturnType<typeof setTimeout> | undefined;
let resizeStartX = 0;
let resizeStartWidth = 320;

function catalogKey(catalog: string) {
  return `catalog:${catalog}`;
}

function databaseKey(catalog: string, database: string) {
  return `database:${catalog}\x1f${database}`;
}

function tableKey(catalog: string, database: string, table: string) {
  return `table:${catalog}\x1f${database}\x1f${table}`;
}

function stopCatalogResize() {
  if (!catalogResizing.value) return;
  catalogResizing.value = false;
  window.removeEventListener('pointermove', handleCatalogResize);
  window.removeEventListener('pointerup', stopCatalogResize);
  document.body.style.cursor = '';
  document.body.style.userSelect = '';
}

function handleCatalogResize(event: PointerEvent) {
  catalogWidth.value = Math.min(560, Math.max(220, resizeStartWidth + event.clientX - resizeStartX));
}

function startCatalogResize(event: PointerEvent) {
  if (catalogCollapsed.value) return;
  catalogResizing.value = true;
  resizeStartX = event.clientX;
  resizeStartWidth = catalogWidth.value;
  document.body.style.cursor = 'col-resize';
  document.body.style.userSelect = 'none';
  window.addEventListener('pointermove', handleCatalogResize);
  window.addEventListener('pointerup', stopCatalogResize, { once: true });
}

const tableByKey = computed(() => {
  const result = new Map<string, { catalog: string; database: string; table: string }>();
  for (const item of catalogTables.value) {
    result.set(tableKey(item.catalog, item.database, item.table), item);
  }
  return result;
});

const filteredCatalogTables = computed(() => {
  const keyword = catalogKeyword.value.trim().toLowerCase();
  if (!keyword) return catalogTables.value;
  return catalogTables.value.filter((item) =>
    [item.catalog, item.database, item.table].some((value) => value.toLowerCase().includes(keyword)),
  );
});

const treeData = computed<TreeNode[]>(() => {
  const catalogs = new Map<string, Map<string, string[]>>();
  for (const item of filteredCatalogTables.value) {
    const databases = catalogs.get(item.catalog) ?? new Map<string, string[]>();
    const tables = databases.get(item.database) ?? [];
    if (!tables.includes(item.table)) tables.push(item.table);
    databases.set(item.database, tables);
    catalogs.set(item.catalog, databases);
  }
  return [...catalogs.entries()].sort(([left], [right]) => left.localeCompare(right)).map(([catalog, databases]) => ({
    key: catalogKey(catalog),
    title: catalog,
    nodeType: 'catalog',
    children: [...databases.entries()].sort(([left], [right]) => left.localeCompare(right)).map(([database, tables]) => ({
      key: databaseKey(catalog, database),
      title: database,
      nodeType: 'database',
      children: [...tables].sort().map((table) => ({
        key: tableKey(catalog, database, table),
        title: table,
        nodeType: 'table',
        isLeaf: true,
      })),
    })),
  })) as TreeNode[];
});

const catalogOptions = computed(() => {
  if (trinoCatalogs.value.length) return trinoCatalogs.value;
  return [...new Set(catalogTables.value.map((item) => item.catalog))].sort();
});

const trinoSchema = computed(() => catalogTables.value.map((item) => ({
  ...item,
  columns: tableColumns.value[tableKey(item.catalog, item.database, item.table)],
})));

const resultColumns = ref([
  { title: '订单号', dataIndex: 'order_id', key: 'order_id', width: 180 },
  { title: '业务日期', dataIndex: 'order_date', key: 'order_date', width: 140 },
  { title: '金额', dataIndex: 'amount', key: 'amount', width: 120 },
  { title: '状态', dataIndex: 'status', key: 'status', width: 100 },
]);

const resultPagination = computed(() => ({
  current: resultPage.value,
  pageSize: resultPageSize.value,
  total: resultRows.value.length,
  showSizeChanger: true,
  pageSizeOptions: ['20', '50', '100', '200'],
  showTotal: (total: number) => `共 ${total} 行`,
}));

function handleResultTableChange(pagination: { current?: number; pageSize?: number }) {
  const nextPageSize = Number(pagination.pageSize) || resultPageSize.value;
  const pageSizeChanged = nextPageSize !== resultPageSize.value;
  resultPageSize.value = nextPageSize;
  resultPage.value = pageSizeChanged ? 1 : Number(pagination.current) || 1;
}

const mockResult: ResultRow[] = Array.from({ length: 128 }, (_, index) => {
  const rowNumber = index + 1;
  const status = rowNumber % 9 === 0 ? '退款中' : rowNumber % 4 === 0 ? '已发货' : '已支付';
  return {
    __rowKey: String(rowNumber),
    order_id: `ORD-20261118-${String(rowNumber).padStart(4, '0')}`,
    order_date: '2026-11-18',
    amount: `¥${(320 + (rowNumber * 241) % 2800).toLocaleString('zh-CN')}.00`,
    status,
  };
});

function insertTable(key: string, notify = true) {
  const item = tableByKey.value.get(key);
  if (!item) return;
  selectedCatalog.value = item.catalog;
  sql.value = `SELECT *\nFROM ${[item.catalog, item.database, item.table].join('.')}`;
  if (notify) message.success(`已载入 ${item.catalog}.${item.database}.${item.table}`);
}

async function loadTableColumns(item: { catalog: string; database: string; table: string }) {
  const key = tableKey(item.catalog, item.database, item.table);
  if (tableColumns.value[key]) return;
  try {
    const structure = await api.getLakehouseTableStructure(item.catalog, item.database, item.table);
    tableColumns.value = {
      ...tableColumns.value,
      [key]: (structure?.fields ?? []).map((field) => ({ name: field.name, type: field.dataType })),
    };
  } catch {
    // Table names remain available even when a structure request is unavailable.
  }
}

function handleTreeSelect(keys: Array<string | number>) {
  const normalizedKeys = keys.map(String);
  selectedKeys.value = normalizedKeys;
  const key = normalizedKeys[0];
  if (key) {
    insertTable(key);
    const item = tableByKey.value.get(key);
    if (item) void loadTableColumns(item);
  }
}

async function loadCatalog() {
  const previousExpandedKeys = [...expandedKeys.value];
  const previousSelectedKeys = [...selectedKeys.value];
  const previousSelectedCatalog = selectedCatalog.value;
  const wasInitialized = catalogInitialized.value;
  catalogLoading.value = true;
  catalogError.value = '';
  try {
    const [tablesResult, catalogsResult] = await Promise.all([
      api.getLakehouseCatalogTables(),
      api.getTrinoCatalogs().catch(() => []),
    ]);
    const tables = tablesResult;
    trinoCatalogs.value = [...new Set((catalogsResult ?? []).map((item) => String(item).trim()).filter(Boolean))].sort();
    catalogTables.value = (tables ?? [])
      .map((item) => ({
        catalog: String(item.catalog ?? '').trim(),
        database: String(item.database ?? '').trim(),
        table: String(item.table ?? '').trim(),
      }))
      .filter((item) => item.catalog && item.database && item.table);
    const availableKeys = new Set<string>();
    for (const item of catalogTables.value) {
      availableKeys.add(catalogKey(item.catalog));
      availableKeys.add(databaseKey(item.catalog, item.database));
      availableKeys.add(tableKey(item.catalog, item.database, item.table));
    }
    const tableCatalogs = [...new Set(catalogTables.value.map((item) => item.catalog))];
    const nextCatalog = catalogOptions.value.includes(previousSelectedCatalog)
      ? previousSelectedCatalog
      : tableCatalogs.find((catalog) => catalogOptions.value.includes(catalog))
        ?? catalogOptions.value[0]
        ?? '';
    selectedCatalog.value = nextCatalog;
    const first = catalogTables.value[0];
    if (first) {
      if (!wasInitialized) {
        const firstKey = tableKey(first.catalog, first.database, first.table);
        selectedKeys.value = [firstKey];
        expandedKeys.value = [catalogKey(first.catalog), databaseKey(first.catalog, first.database)];
        insertTable(firstKey, false);
        void loadTableColumns(first);
      } else {
        // Refresh keeps the user's current tree context instead of jumping back
        // to the first catalog/database. Drop only keys that disappeared.
        expandedKeys.value = previousExpandedKeys.filter((key) => availableKeys.has(key));
        selectedKeys.value = previousSelectedKeys.filter((key) => availableKeys.has(key));
        const selectedItem = selectedKeys.value
          .map((key) => tableByKey.value.get(key))
          .find((item) => item);
        if (selectedItem) void loadTableColumns(selectedItem);
      }
    } else {
      sql.value = '';
      selectedKeys.value = [];
      expandedKeys.value = [];
    }
    catalogInitialized.value = true;
  } catch (cause) {
    catalogTables.value = [];
    catalogError.value = cause instanceof Error ? cause.message : '数据目录加载失败';
  } finally {
    catalogLoading.value = false;
  }
}

function formatSql() {
  sql.value = sql.value
    .replace(/\s+FROM\s+/i, '\nFROM ')
    .replace(/\s+WHERE\s+/i, '\nWHERE ')
    .replace(/\s+GROUP\s+BY\s+/i, '\nGROUP BY ')
    .replace(/\s+LIMIT\s+/i, '\nLIMIT ')
    .replace(/,\s*/g, ',\n  ')
    .trim();
}

function clearSql() {
  sql.value = '';
  resultRows.value = [];
  resultPage.value = 1;
  status.value = 'idle';
  statusText.value = '准备就绪';
  elapsed.value = '';
}

function normalizeSqlForTrino(value: string) {
  return value.trim().replace(/;+\s*$/, '').trim();
}

function runQuery() {
  const querySql = normalizeSqlForTrino(sqlEditor.value?.getExecutionText() ?? sql.value);
  if (!querySql) {
    message.warning('请输入 SQL');
    return;
  }
  if (runTimer) clearTimeout(runTimer);
  status.value = 'running';
  statusText.value = '正在执行';
  elapsed.value = '';
  resultRows.value = [];
  resultPage.value = 1;
  if (isLakehouseMockEnabled()) {
    runTimer = setTimeout(() => {
      resultRows.value = mockResult;
      status.value = 'success';
      statusText.value = '执行成功';
      elapsed.value = '42 ms · 4 行';
      queryHistory.value = [
        { duration: '42 ms', id: `query-${Date.now()}`, sql: querySql.replace(/\s+/g, ' ').trim(), status: '成功', time: '刚刚' },
        ...queryHistory.value,
      ].slice(0, 5);
    }, 420);
    return;
  }
  void api.queryTrino({ sql: querySql, catalog: selectedCatalog.value || undefined })
    .then((result) => {
      const columns = result.columns ?? [];
      const rows = result.rows ?? [];
      resultColumns.value = columns.map((column) => ({
        title: column.name,
        dataIndex: column.name,
        key: column.name,
        width: 160,
      }));
      resultRows.value = rows.map((row, rowIndex) => {
        const values = row as unknown[];
        return columns.reduce<ResultRow>((record, column, index) => {
          record[column.name] = String(values[index] ?? '');
          return record;
        }, { __rowKey: `${result.queryId || 'query'}-${rowIndex}` });
      });
      status.value = 'success';
      statusText.value = '执行成功';
      elapsed.value = `${result.elapsedMs} ms · ${rows.length} 行${result.truncated ? ' · 已截断' : ''}`;
      queryHistory.value = [
        { duration: `${result.elapsedMs} ms`, id: result.queryId || `query-${Date.now()}`, sql: querySql.replace(/\s+/g, ' ').trim(), status: '成功', time: '刚刚' },
        ...queryHistory.value,
      ].slice(0, 5);
    })
    .catch((cause) => {
      status.value = 'idle';
      statusText.value = '执行失败';
      message.error(cause instanceof Error ? cause.message : 'SQL 执行失败');
    });
}

onBeforeUnmount(() => {
  if (runTimer) clearTimeout(runTimer);
  stopCatalogResize();
});

onMounted(() => {
  void loadCatalog();
});
</script>

<template>
  <Page title="SQL 工作台">
    <template #extra>
      <Space>
        <Button :loading="status === 'running'" type="primary" @click="runQuery">
          <template #icon><PlayCircleOutlined /></template>
          {{ hasSqlSelection ? '运行选中 SQL' : '运行 SQL' }}
        </Button>
      </Space>
    </template>

    <div class="flex min-h-[680px] flex-col gap-y-4 xl:flex-row xl:gap-x-0">
      <div
        class="min-w-0 max-w-full overflow-hidden xl:w-[var(--catalog-width)] xl:shrink-0"
        :style="{ '--catalog-width': `${catalogCollapsed ? 48 : catalogWidth}px` }"
      >
      <Card v-if="!catalogCollapsed" :body-style="{ padding: '12px' }" :bordered="false" class="catalog-card h-full min-w-0 overflow-hidden" title="数据目录">
        <template #extra>
          <Space :size="2">
            <Button size="small" type="text" @click="catalogCollapsed = true"><MenuFoldOutlined /></Button>
            <Button :loading="catalogLoading" size="small" type="text" @click="loadCatalog"><ReloadOutlined /></Button>
          </Space>
        </template>
        <Input v-model:value="catalogKeyword" class="mb-3" placeholder="搜索库 / 表" allow-clear />
        <div v-if="catalogError" class="mb-3 rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">
          {{ catalogError }}
        </div>
        <div v-else-if="!catalogLoading && !treeData.length" class="py-8 text-center text-sm text-muted-foreground">
          暂无可用数据表
        </div>
        <Tree
          v-else
          v-model:expanded-keys="expandedKeys"
          v-model:selected-keys="selectedKeys"
          :loading="catalogLoading"
          :tree-data="treeData"
          block-node
          class="catalog-tree"
          show-line
          @select="handleTreeSelect"
        >
          <template #title="{ title, key }">
            <span class="flex w-full min-w-0 items-center gap-2 overflow-hidden" :title="String(title)">
              <DatabaseOutlined v-if="String(key).startsWith('catalog:') || String(key).startsWith('database:')" class="shrink-0 text-muted-foreground" />
              <span class="min-w-0 flex-1 truncate">{{ title }}</span>
            </span>
          </template>
        </Tree>
      </Card>
      <Card v-else :body-style="{ padding: '8px' }" :bordered="false" class="h-full">
        <Button class="w-full" size="small" title="展开数据目录" type="text" @click="catalogCollapsed = false">
          <MenuUnfoldOutlined />
        </Button>
      </Card>
      </div>

      <div
        v-if="!catalogCollapsed"
        class="group hidden w-2 shrink-0 cursor-col-resize items-center justify-center xl:flex"
        role="separator"
        aria-label="调整数据目录宽度"
        :aria-valuemax="560"
        :aria-valuemin="220"
        :aria-valuenow="catalogWidth"
        @pointerdown="startCatalogResize"
      >
        <span class="h-12 w-1 rounded-full bg-border transition-colors group-hover:bg-primary/60" :class="catalogResizing ? 'bg-primary' : ''" />
      </div>

      <div class="flex min-w-0 flex-1 flex-col gap-4">
        <Card :bordered="false" class="overflow-hidden" title="查询编辑器">
          <template #extra>
            <Space>
              <Select v-model:value="selectedCatalog" size="small" style="width: 180px">
                <Select.Option v-for="catalog in catalogOptions" :key="catalog" :value="catalog">{{ catalog }}</Select.Option>
              </Select>
            </Space>
          </template>
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2 text-sm text-muted-foreground">
              <span class="h-2 w-2 rounded-full bg-emerald-500" />
              Trino 连接正常
            </div>
            <Space :size="4">
              <Button size="small" type="text" @click="formatSql">
                <template #icon><FormatPainterOutlined /></template>
                格式化
              </Button>
              <Button size="small" type="text" @click="clearSql">
                <template #icon><ClearOutlined /></template>
                清空
              </Button>
            </Space>
          </div>
          <TrinoSqlEditor
            ref="sqlEditor"
            v-model="sql"
            :schema="trinoSchema"
            height="280px"
            @execute="runQuery"
            @selection-change="(selected) => { hasSqlSelection = selected; }"
          />
          <div class="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3 text-xs">
            <span :class="status === 'success' ? 'text-emerald-500' : status === 'running' ? 'text-blue-500' : 'text-muted-foreground'">
              {{ statusText }}
            </span>
            <span v-if="elapsed" class="text-muted-foreground">{{ elapsed }}</span>
          </div>
        </Card>

        <Card :bordered="false" class="min-h-[270px]" title="查询结果">
          <template #extra>
            <Tag v-if="resultRows.length" color="green">{{ resultRows.length }} 行</Tag>
          </template>
          <Table
            v-if="resultRows.length"
            :columns="resultColumns"
            :data-source="resultRows"
            :pagination="resultPagination"
            :scroll="{ x: 600 }"
            row-key="__rowKey"
            size="small"
            @change="handleResultTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'order_id'"><span class="font-mono text-xs">{{ record.order_id }}</span></template>
              <template v-else-if="column.key === 'status'"><Tag :color="record.status === '退款中' ? 'orange' : 'green'">{{ record.status }}</Tag></template>
            </template>
          </Table>
          <Empty v-else :image="Empty.PRESENTED_IMAGE_SIMPLE" description="运行 SQL 后显示结果" />
        </Card>

        <Card :bordered="false" title="最近查询">
          <div class="divide-y divide-border">
            <button
              v-for="item in queryHistory"
              :key="item.id"
              class="flex w-full items-center gap-3 py-3 text-left transition-colors hover:bg-muted/40"
              type="button"
              @click="sql = item.sql"
            >
              <span class="h-2 w-2 shrink-0 rounded-full bg-emerald-500" />
              <span class="min-w-0 flex-1 truncate font-mono text-xs">{{ item.sql }}</span>
              <span class="shrink-0 text-xs text-muted-foreground">{{ item.time }} · {{ item.duration }}</span>
            </button>
          </div>
        </Card>
      </div>
    </div>
  </Page>
</template>

<style scoped>
.catalog-card {
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
}

.catalog-card :deep(.ant-card-body) {
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
}

.catalog-tree {
  width: 100%;
  min-width: 0;
  max-width: 100%;
  overflow-x: hidden;
}

.catalog-tree :deep(.ant-tree-list-holder-inner),
.catalog-tree :deep(.ant-tree-treenode),
.catalog-tree :deep(.ant-tree-node-content-wrapper),
.catalog-tree :deep(.ant-tree-title) {
  min-width: 0;
  max-width: 100%;
}

.catalog-tree :deep(.ant-tree-treenode) {
  width: 100%;
  max-width: 100%;
}

.catalog-tree :deep(.ant-tree-list),
.catalog-tree :deep(.ant-tree-list-holder-inner) {
  min-width: 0;
  max-width: 100%;
  overflow-x: hidden !important;
}

.catalog-tree :deep(.ant-tree-node-content-wrapper) {
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.catalog-tree :deep(.ant-tree-list-holder) {
  max-width: 100%;
  overflow-x: hidden !important;
}

.catalog-tree :deep(.ant-tree-title) {
  display: block;
  overflow: hidden;
}
</style>
