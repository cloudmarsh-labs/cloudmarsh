<script lang="ts" setup>
import { computed, ref, watch } from 'vue';

import { Button, Tag } from 'ant-design-vue';

import {
  api,
  type AmoroNativeTable,
  type AmoroOptimizingProcess,
  type AmoroOptimizingTask,
} from '#/lakehouse-api';

const props = defineProps<{
  open: boolean;
  table: AmoroNativeTable | null;
}>();

const emit = defineEmits<{
  (event: 'update:open', value: boolean): void;
}>();

const processLoading = ref(false);
const processError = ref('');
const processes = ref<AmoroOptimizingProcess[]>([]);
const processPage = ref(1);
const processPageSize = ref(20);
const processTotal = ref(0);

const selectedProcess = ref<AmoroOptimizingProcess | null>(null);
const taskLoading = ref(false);
const taskError = ref('');
const tasks = ref<AmoroOptimizingTask[]>([]);
const taskPage = ref(1);
const taskPageSize = ref(20);
const taskTotal = ref(0);

let processRequestId = 0;
let taskRequestId = 0;

const tableKey = computed(() =>
  props.table
    ? `${props.table.catalog}\u0000${props.table.database}\u0000${props.table.table}`
    : '',
);
const resourceName = computed(() =>
  props.table
    ? `${props.table.catalog}.${props.table.database}.${props.table.table}`
    : '',
);

const statusLabels: Record<string, string> = {
  pending: '等待中',
  idle: '空闲',
  planning: '规划中',
  major: 'Major 合并',
  minor: 'Minor 合并',
  full: 'Full 合并',
  committing: '提交中',
  running: '运行中',
  success: '成功',
  failed: '失败',
  error: '异常',
  unknown: '未知',
};

const processColumns = [
  { title: '进程 ID', key: 'processId', width: 190, ellipsis: true },
  { title: '类型', key: 'optimizingType', width: 110 },
  { title: '状态', key: 'status', width: 110 },
  { title: '开始时间', key: 'startTime', width: 175 },
  { title: '结束时间', key: 'endTime', width: 175 },
  { title: '耗时', key: 'durationMs', width: 100 },
  { title: '输入文件', key: 'inputFileCount', width: 100, align: 'right' as const },
  { title: '输出文件', key: 'outputFileCount', width: 100, align: 'right' as const },
  { title: '输入大小', key: 'inputSize', width: 115, align: 'right' as const },
  { title: '输出大小', key: 'outputSize', width: 115, align: 'right' as const },
  { title: '失败原因', key: 'failReason', width: 220, ellipsis: true },
  { title: '操作', key: 'actions', width: 100, fixed: 'right' as const },
];

const taskColumns = [
  { title: '任务 ID', key: 'taskId', width: 190, ellipsis: true },
  { title: '类型', key: 'optimizingType', width: 110 },
  { title: '状态', key: 'status', width: 110 },
  { title: '开始时间', key: 'startTime', width: 175 },
  { title: '结束时间', key: 'endTime', width: 175 },
  { title: '耗时', key: 'durationMs', width: 100 },
  { title: '输入文件', key: 'inputFileCount', width: 100, align: 'right' as const },
  { title: '输出文件', key: 'outputFileCount', width: 100, align: 'right' as const },
  { title: '输入大小', key: 'inputSize', width: 115, align: 'right' as const },
  { title: '输出大小', key: 'outputSize', width: 115, align: 'right' as const },
  { title: '失败原因', key: 'failReason', width: 220, ellipsis: true },
];

const processPagination = computed(() => ({
  current: processPage.value,
  pageSize: processPageSize.value,
  total: processTotal.value,
  showSizeChanger: true,
  pageSizeOptions: ['10', '20', '50'],
  showTotal: (total: number) => `共 ${total} 条`,
  size: 'small' as const,
}));

const taskPagination = computed(() => ({
  current: taskPage.value,
  pageSize: taskPageSize.value,
  total: taskTotal.value,
  showSizeChanger: true,
  pageSizeOptions: ['10', '20', '50'],
  showTotal: (total: number) => `共 ${total} 条`,
  size: 'small' as const,
}));

function errorText(cause: unknown, fallback: string) {
  const value = cause as {
    message?: string;
    response?: { data?: { error?: string; message?: string } };
  };
  return value?.response?.data?.message || value?.response?.data?.error || value?.message || fallback;
}

function normalizeStatus(status?: string) {
  return status?.trim().toLowerCase() || 'unknown';
}

function statusLabel(status?: string) {
  const normalized = normalizeStatus(status);
  return statusLabels[normalized] || status || '未知';
}

function statusColor(status?: string) {
  const normalized = normalizeStatus(status);
  if (normalized === 'success') return 'green';
  if (normalized === 'failed' || normalized === 'error') return 'red';
  if (normalized === 'running' || normalized === 'committing' || normalized === 'major' || normalized === 'minor' || normalized === 'full') return 'blue';
  if (normalized === 'pending' || normalized === 'planning') return 'orange';
  return 'default';
}

function formatDate(value?: string) {
  if (!value) return '-';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN', { hour12: false });
}

function formatCount(value?: number) {
  if (value === undefined || value === null || !Number.isFinite(value)) return '-';
  return value.toLocaleString('zh-CN');
}

function formatBytes(value?: number) {
  if (value === undefined || value === null || !Number.isFinite(value) || value < 0) return '-';
  if (value === 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let size = value;
  let index = 0;
  while (size >= 1024 && index < units.length - 1) {
    size /= 1024;
    index += 1;
  }
  const digits = index === 0 ? 0 : size >= 10 ? 1 : 2;
  return `${size.toFixed(digits)} ${units[index]}`;
}

function formatDuration(value?: number) {
  if (value === undefined || value === null || !Number.isFinite(value) || value < 0) return '-';
  if (value < 1000) return `${value} ms`;
  if (value < 60_000) return `${(value / 1000).toFixed(1)} s`;
  return `${(value / 60_000).toFixed(1)} min`;
}

function formatType(value?: string) {
  if (!value) return '-';
  const normalized = value.toLowerCase();
  if (normalized === 'minor') return 'Minor';
  if (normalized === 'major') return 'Major';
  if (normalized === 'full') return 'Full';
  return value;
}

function resetTaskState() {
  taskRequestId += 1;
  selectedProcess.value = null;
  tasks.value = [];
  taskPage.value = 1;
  taskTotal.value = 0;
  taskError.value = '';
  taskLoading.value = false;
}

function resetAll() {
  processRequestId += 1;
  processes.value = [];
  processPage.value = 1;
  processTotal.value = 0;
  processError.value = '';
  processLoading.value = false;
  resetTaskState();
}

async function loadProcesses(page = processPage.value) {
  if (!props.table) return;
  const table = props.table;
  const requestId = ++processRequestId;
  processLoading.value = true;
  processError.value = '';
  try {
    const result = await api.listAmoroOptimizingProcesses({
      catalog: table.catalog,
      database: table.database,
      table: table.table,
      page,
      pageSize: processPageSize.value,
    });
    if (requestId !== processRequestId) return;
    processes.value = result.items ?? [];
    processTotal.value = Number(result.total ?? 0);
    processPage.value = page;
  } catch (cause) {
    if (requestId !== processRequestId) return;
    processes.value = [];
    processTotal.value = 0;
    processError.value = errorText(cause, '合并历史加载失败');
  } finally {
    if (requestId === processRequestId) processLoading.value = false;
  }
}

async function loadTasks(process: AmoroOptimizingProcess, page = taskPage.value) {
  if (!props.table) return;
  const table = props.table;
  const requestId = ++taskRequestId;
  taskLoading.value = true;
  taskError.value = '';
  try {
    const result = await api.listAmoroOptimizingTasks({
      catalog: table.catalog,
      database: table.database,
      table: table.table,
      processId: process.processId,
      page,
      pageSize: taskPageSize.value,
    });
    if (requestId !== taskRequestId) return;
    tasks.value = result.items ?? [];
    taskTotal.value = Number(result.total ?? 0);
    taskPage.value = page;
    selectedProcess.value = process;
  } catch (cause) {
    if (requestId !== taskRequestId) return;
    tasks.value = [];
    taskTotal.value = 0;
    taskError.value = errorText(cause, '任务详情加载失败');
  } finally {
    if (requestId === taskRequestId) taskLoading.value = false;
  }
}

function selectProcess(process: AmoroOptimizingProcess) {
  selectedProcess.value = process;
  taskPage.value = 1;
  tasks.value = [];
  taskTotal.value = 0;
  taskError.value = '';
  void loadTasks(process, 1);
}

function handleProcessTableChange(pagination: { current?: number; pageSize?: number }) {
  const nextSize = pagination.pageSize ?? processPageSize.value;
  resetTaskState();
  if (nextSize !== processPageSize.value) {
    processPageSize.value = nextSize;
    processPage.value = 1;
    void loadProcesses(1);
    return;
  }
  const nextPage = pagination.current ?? 1;
  processPage.value = nextPage;
  void loadProcesses(nextPage);
}

function handleTaskTableChange(pagination: { current?: number; pageSize?: number }) {
  if (!selectedProcess.value) return;
  const nextSize = pagination.pageSize ?? taskPageSize.value;
  if (nextSize !== taskPageSize.value) {
    taskPageSize.value = nextSize;
    taskPage.value = 1;
    void loadTasks(selectedProcess.value, 1);
    return;
  }
  const nextPage = pagination.current ?? 1;
  taskPage.value = nextPage;
  void loadTasks(selectedProcess.value, nextPage);
}

function closeDrawer() {
  emit('update:open', false);
}

watch(
  [() => props.open, tableKey],
  ([open, key]) => {
    resetAll();
    if (!open || !key || !props.table) return;
    void loadProcesses(1);
  },
  { immediate: true },
);
</script>

<template>
  <a-drawer
    :open="open"
    :title="table ? `${resourceName} 合并历史` : '合并历史'"
    :width="980"
    destroy-on-close
    @close="closeDrawer"
  >
    <div v-if="table" class="amoro-table-drawer">
      <a-descriptions :column="3" bordered size="small">
        <a-descriptions-item label="优化状态">
          <Tag :color="statusColor(table.status)">{{ statusLabel(table.status) }}</Tag>
        </a-descriptions-item>
        <a-descriptions-item label="待合并文件">{{ formatCount(table.pendingFileCount) }}</a-descriptions-item>
        <a-descriptions-item label="待合并大小">{{ formatBytes(table.pendingFileSize) }}</a-descriptions-item>
        <a-descriptions-item label="优化组">{{ table.optimizerGroup || '-' }}</a-descriptions-item>
        <a-descriptions-item label="状态时间">{{ formatDate(table.updatedAt) }}</a-descriptions-item>
        <a-descriptions-item label="数据库">{{ table.database }}</a-descriptions-item>
      </a-descriptions>

      <div class="drawer-section-head">
        <h3>合并历史</h3>
        <Button size="small" :loading="processLoading" @click="loadProcesses(processPage)">刷新</Button>
      </div>
      <a-alert v-if="processError" class="drawer-alert" :message="processError" show-icon type="error">
        <template #action>
          <Button size="small" :loading="processLoading" @click="loadProcesses(processPage)">重试</Button>
        </template>
      </a-alert>
      <a-table
        class="drawer-table"
        :columns="processColumns"
        :data-source="processes"
        :loading="processLoading"
        :locale="{ emptyText: processLoading ? '加载中' : '暂无合并历史' }"
        :pagination="processPagination"
        :row-class-name="() => 'process-row'"
        :scroll="{ x: 1350 }"
        row-key="processId"
        size="small"
        @change="handleProcessTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'processId'">
            <code class="id-text" :title="record.processId">{{ record.processId }}</code>
          </template>
          <template v-else-if="column.key === 'optimizingType'">{{ formatType(record.optimizingType) }}</template>
          <template v-else-if="column.key === 'status'">
            <Tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</Tag>
          </template>
          <template v-else-if="column.key === 'startTime'">{{ formatDate(record.startTime) }}</template>
          <template v-else-if="column.key === 'endTime'">{{ formatDate(record.endTime) }}</template>
          <template v-else-if="column.key === 'durationMs'">{{ formatDuration(record.durationMs) }}</template>
          <template v-else-if="column.key === 'inputFileCount'">{{ formatCount(record.inputFileCount) }}</template>
          <template v-else-if="column.key === 'outputFileCount'">{{ formatCount(record.outputFileCount) }}</template>
          <template v-else-if="column.key === 'inputSize'">{{ formatBytes(record.inputSize) }}</template>
          <template v-else-if="column.key === 'outputSize'">{{ formatBytes(record.outputSize) }}</template>
          <template v-else-if="column.key === 'failReason'">
            <span :title="record.failReason">{{ record.failReason || '-' }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <Button size="small" type="link" @click="selectProcess(record)">任务详情</Button>
          </template>
        </template>
      </a-table>

      <div class="drawer-section-head">
        <h3>任务详情</h3>
        <span v-if="selectedProcess" class="section-meta">进程 <code class="id-text">{{ selectedProcess.processId }}</code></span>
      </div>
      <a-alert v-if="taskError" class="drawer-alert" :message="taskError" show-icon type="error">
        <template #action>
          <Button size="small" :loading="taskLoading" @click="selectedProcess && loadTasks(selectedProcess, taskPage)">重试</Button>
        </template>
      </a-alert>
      <div v-if="!selectedProcess" class="task-placeholder">选择一条合并历史查看任务详情</div>
      <a-table
        v-else
        class="drawer-table"
        :columns="taskColumns"
        :data-source="tasks"
        :loading="taskLoading"
        :locale="{ emptyText: taskLoading ? '加载中' : '暂无任务详情' }"
        :pagination="taskPagination"
        :scroll="{ x: 1220 }"
        row-key="taskId"
        size="small"
        @change="handleTaskTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'taskId'">
            <code class="id-text" :title="record.taskId">{{ record.taskId }}</code>
          </template>
          <template v-else-if="column.key === 'optimizingType'">{{ formatType(record.optimizingType) }}</template>
          <template v-else-if="column.key === 'status'">
            <Tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</Tag>
          </template>
          <template v-else-if="column.key === 'startTime'">{{ formatDate(record.startTime) }}</template>
          <template v-else-if="column.key === 'endTime'">{{ formatDate(record.endTime) }}</template>
          <template v-else-if="column.key === 'durationMs'">{{ formatDuration(record.durationMs) }}</template>
          <template v-else-if="column.key === 'inputFileCount'">{{ formatCount(record.inputFileCount) }}</template>
          <template v-else-if="column.key === 'outputFileCount'">{{ formatCount(record.outputFileCount) }}</template>
          <template v-else-if="column.key === 'inputSize'">{{ formatBytes(record.inputSize) }}</template>
          <template v-else-if="column.key === 'outputSize'">{{ formatBytes(record.outputSize) }}</template>
          <template v-else-if="column.key === 'failReason'">
            <span :title="record.failReason">{{ record.failReason || '-' }}</span>
          </template>
        </template>
      </a-table>
    </div>
  </a-drawer>
</template>

<style scoped>
.amoro-table-drawer {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}
.drawer-section-head {
  align-items: center;
  display: flex;
  gap: 12px;
  justify-content: space-between;
  margin-top: 8px;
}
.drawer-section-head h3 {
  font-size: 14px;
  font-weight: 600;
  margin: 0;
}
.section-meta {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}
.drawer-alert {
  margin-bottom: 4px;
}
.drawer-table :deep(.ant-table) {
  font-size: 12px;
}
.drawer-table :deep(.ant-table-thead > tr > th) {
  background: hsl(var(--muted) / 0.4);
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  font-weight: 600;
  padding: 8px 10px;
  white-space: nowrap;
}
.drawer-table :deep(.ant-table-tbody > tr > td) {
  padding: 8px 10px;
}
.drawer-table :deep(.ant-table-tbody > tr.process-row) {
  cursor: pointer;
}
.drawer-table :deep(.ant-table-tbody > tr.process-row:hover > td) {
  background: hsl(var(--primary) / 0.05);
}
.id-text {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
}
.task-placeholder {
  align-items: center;
  border: 1px dashed hsl(var(--border));
  color: hsl(var(--muted-foreground));
  display: flex;
  font-size: 13px;
  justify-content: center;
  min-height: 92px;
}
</style>
