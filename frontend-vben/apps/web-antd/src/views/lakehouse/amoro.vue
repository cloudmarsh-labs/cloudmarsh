<script lang="ts" setup>
import { computed, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';

import { Page } from '@vben/common-ui';
import { authState, isSuperAdmin } from '#/auth';
import { Button, Modal, Space, Tag, message } from 'ant-design-vue';

import {
  api,
  type AmoroNativeOptimizerGroup,
  type AmoroNativeOverview,
  type AmoroNativeTable,
  type AmoroOptimizer,
  type AmoroOptimizerCreatePayload,
} from '#/lakehouse-api';

import AmoroGroupDrawer from './AmoroGroupDrawer.vue';
import AmoroGroupModal from './AmoroGroupModal.vue';
import AmoroOptimizerCreateModal from './AmoroOptimizerCreateModal.vue';
import AmoroTableDrawer from './AmoroTableDrawer.vue';

type WorkspaceTab = 'groups' | 'optimizers' | 'tables';

const loading = ref(false);
const error = ref('');
const overview = ref<AmoroNativeOverview | null>(null);
const activeTab = ref<WorkspaceTab>('tables');

const containers = ref<string[]>([]);
const containersLoading = ref(false);
const containersError = ref('');

const tableSearch = ref('');
const tableDatabase = ref<string | undefined>();
const tableGroup = ref<string | undefined>();
const tableStatus = ref<string | undefined>();
const tablePage = ref(1);
const tablePageSize = ref(20);

const selectedTable = ref<AmoroNativeTable | null>(null);
const tableDrawerOpen = ref(false);

const selectedGroup = ref<AmoroNativeOptimizerGroup | null>(null);
const groupDrawerOpen = ref(false);
const groupModalOpen = ref(false);
const editingGroup = ref<AmoroNativeOptimizerGroup | null>(null);

const selectedOptimizerGroup = ref<string | undefined>();
const optimizers = ref<AmoroOptimizer[]>([]);
const optimizerLoading = ref(false);
const optimizerError = ref('');
const optimizerPage = ref(1);
const optimizerPageSize = ref(20);
const optimizerTotal = ref(0);
const optimizerModalOpen = ref(false);
const optimizerPendingGroup = ref<string | undefined>();
const releasingOptimizerIds = ref<Set<string>>(new Set());

let overviewRequestId = 0;
let optimizerRequestId = 0;
let containersRequestId = 0;
let optimizerLoadedGroup: string | undefined;
let optimizerPollTimer: ReturnType<typeof setTimeout> | undefined;
let optimizerPollToken = 0;
let optimizerPollBaseline: number | null = null;

const OPTIMIZER_POLL_INTERVAL_MS = 3000;
const OPTIMIZER_POLL_MAX_ATTEMPTS = 10;

const canManage = computed(() => isSuperAdmin());
const optimizerStarting = computed(
  () => Boolean(optimizerPendingGroup.value) && optimizerPendingGroup.value === selectedOptimizerGroup.value,
);
const catalog = computed(() => overview.value?.catalog ?? { name: '' });
const tables = computed(() => overview.value?.tables ?? []);
const groups = computed(() => overview.value?.groups ?? []);
const warnings = computed(() => overview.value?.warnings ?? []);

const databaseOptions = computed(() =>
  [...new Set(tables.value.map((item) => item.database).filter(Boolean))].sort(),
);

const groupOptions = computed(() => {
  const names = groups.value.map((item) => item.name);
  const used = tables.value
    .map((item) => item.optimizerGroup)
    .filter((item): item is string => Boolean(item));
  return [...new Set([...names, ...used])].sort();
});

const statusOptions = computed(() =>
  [...new Set(tables.value.map((item) => normalizeStatus(item.status)))].sort(),
);

const filteredTables = computed(() => {
  const keyword = tableSearch.value.trim().toLowerCase();
  return tables.value.filter((item) => {
    if (tableDatabase.value && item.database !== tableDatabase.value) return false;
    if (tableGroup.value && item.optimizerGroup !== tableGroup.value) return false;
    if (tableStatus.value && normalizeStatus(item.status) !== tableStatus.value) return false;
    if (!keyword) return true;
    return [item.catalog, item.database, item.table, item.optimizerGroup]
      .filter(Boolean)
      .some((value) => String(value).toLowerCase().includes(keyword));
  });
});

const hasTableFilters = computed(() =>
  Boolean(tableSearch.value || tableDatabase.value || tableGroup.value || tableStatus.value),
);

const tablePagination = computed(() => ({
  current: tablePage.value,
  pageSize: tablePageSize.value,
  total: filteredTables.value.length,
  showSizeChanger: true,
  pageSizeOptions: ['10', '20', '50'],
  showTotal: (total: number) => `共 ${total} 张表`,
  size: 'small' as const,
}));

const optimizerPagination = computed(() => ({
  current: optimizerPage.value,
  pageSize: optimizerPageSize.value,
  total: optimizerTotal.value,
  showSizeChanger: true,
  pageSizeOptions: ['10', '20', '50'],
  showTotal: optimizerStarting.value
    ? undefined
    : (total: number) => `共 ${total} 个执行器`,
  size: 'small' as const,
}));

const groupPagination = {
  pageSize: 10,
  hideOnSinglePage: true,
  showSizeChanger: false,
};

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
  paused: '已暂停',
  inactive: '无执行器',
  unknown: '未知',
};

const groupStatusLabels: Record<string, string> = {
  running: '运行中',
  idle: '空闲',
  inactive: '无执行器',
  paused: '已暂停',
  error: '异常',
  degraded: '有告警',
  unknown: '未知',
};

const tableColumns = [
  { title: '数据表', key: 'table', width: 300, ellipsis: true },
  { title: '优化组', key: 'optimizerGroup', width: 180 },
  { title: '优化状态', key: 'status', width: 125 },
  { title: '待合并文件', key: 'pendingFileCount', width: 120, align: 'right' as const },
  { title: '待合并大小', key: 'pendingFileSize', width: 130, align: 'right' as const },
  { title: '状态时间', key: 'updatedAt', width: 180 },
  { title: '操作', key: 'actions', width: 110, fixed: 'right' as const },
];

const optimizerBaseColumns = [
  { title: '优化组', key: 'group', width: 180 },
  { title: '容器', key: 'container', width: 120 },
  { title: '并行度', key: 'parallelism', width: 90, align: 'right' as const },
  { title: '内存', key: 'memoryMb', width: 110, align: 'right' as const },
  { title: '启动时间', key: 'startTime', width: 180 },
  { title: '最近心跳', key: 'touchTime', width: 180 },
  { title: '资源 ID', key: 'resourceId', width: 210 },
];
const optimizerColumns = computed(() =>
  canManage.value
    ? [
        ...optimizerBaseColumns,
        { title: '操作', key: 'actions', width: 100, fixed: 'right' as const },
      ]
    : optimizerBaseColumns,
);

const groupColumns = [
  { title: '优化组', key: 'name', width: 200 },
  { title: '状态', key: 'status', width: 120 },
  { title: '容器', key: 'container', width: 130 },
  { title: '执行器', key: 'optimizerCount', width: 100, align: 'right' as const },
  { title: '数据表', key: 'tableCount', width: 100, align: 'right' as const },
  { title: '操作', key: 'actions', width: 250, fixed: 'right' as const },
];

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
  if (normalized === 'success' || normalized === 'running') return 'green';
  if (normalized === 'failed' || normalized === 'error') return 'red';
  if (normalized === 'pending' || normalized === 'planning' || normalized === 'paused') return 'orange';
  if (normalized === 'committing' || normalized === 'major' || normalized === 'minor' || normalized === 'full' || normalized === 'idle') return 'blue';
  return 'default';
}

function groupStatusLabel(status?: string) {
  const normalized = normalizeStatus(status);
  return groupStatusLabels[normalized] || status || '未知';
}

function groupStatusColor(status?: string) {
  const normalized = normalizeStatus(status);
  if (normalized === 'running') return 'green';
  if (normalized === 'idle') return 'blue';
  if (normalized === 'paused' || normalized === 'degraded') return 'orange';
  if (normalized === 'error') return 'red';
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

function formatMemory(value?: number) {
  if (value === undefined || value === null || !Number.isFinite(value)) return '-';
  return `${value.toLocaleString('zh-CN')} MB`;
}

function optimizerResourceId(record: AmoroOptimizer) {
  const value = record.resourceId;
  if (typeof value !== 'string' || !value || value.length > 255) return '';
  if (value === '.' || value === '..') return '';
  if (/[\s/\\%?#\u0000-\u001f\u007f]/.test(value)) return '';
  return value;
}

function isOptimizerReleasing(resourceId: string) {
  return Boolean(resourceId) && releasingOptimizerIds.value.has(resourceId);
}

function tableKey(item: AmoroNativeTable) {
  return `${item.catalog}.${item.database}.${item.table}`;
}

function tableRowProps(record: AmoroNativeTable) {
  return { onClick: () => openTableDrawer(record) };
}

function tableRowClassName() {
  return 'clickable-row';
}

function clearTableFilters() {
  tableSearch.value = '';
  tableDatabase.value = undefined;
  tableGroup.value = undefined;
  tableStatus.value = undefined;
  tablePage.value = 1;
}

function handleTableChange(pagination: { current?: number; pageSize?: number }) {
  const nextSize = pagination.pageSize ?? tablePageSize.value;
  if (nextSize !== tablePageSize.value) {
    tablePageSize.value = nextSize;
    tablePage.value = 1;
    return;
  }
  tablePage.value = pagination.current ?? 1;
}

function openTableDrawer(item: AmoroNativeTable) {
  selectedTable.value = item;
  tableDrawerOpen.value = true;
}

function openGroupDetail(group: AmoroNativeOptimizerGroup) {
  selectedGroup.value = group;
  groupDrawerOpen.value = true;
}

function syncSelectedOptimizerGroup() {
  const options = groupOptions.value;
  if (!selectedOptimizerGroup.value || !options.includes(selectedOptimizerGroup.value)) {
    const next = options[0];
    if (next !== selectedOptimizerGroup.value) {
      stopOptimizerPolling();
      selectedOptimizerGroup.value = next;
    }
  }
}

function clampTablePage() {
  const pageCount = Math.max(1, Math.ceil(filteredTables.value.length / tablePageSize.value));
  if (tablePage.value > pageCount) tablePage.value = pageCount;
}

watch([tableSearch, tableDatabase, tableGroup, tableStatus, tablePageSize], () => {
  tablePage.value = 1;
});

watch(filteredTables, () => {
  clampTablePage();
});

function stopOptimizerPolling() {
  optimizerPollToken += 1;
  if (optimizerPollTimer !== undefined) {
    clearTimeout(optimizerPollTimer);
    optimizerPollTimer = undefined;
  }
  optimizerPendingGroup.value = undefined;
  optimizerPollBaseline = null;
}

function updateGroupOptimizerCount(groupName: string, total: number) {
  if (!overview.value) return;
  const currentGroups = overview.value.groups ?? [];
  const index = currentGroups.findIndex((item) => item.name === groupName);
  if (index < 0) return;
  const current = currentGroups[index];
  if (!current || current.optimizerCount === total) return;
  const updated = { ...current, optimizerCount: total };
  const nextGroups = currentGroups.slice();
  nextGroups[index] = updated;
  overview.value = { ...overview.value, groups: nextGroups };
  if (selectedGroup.value?.name === groupName) selectedGroup.value = updated;
}

function checkOptimizerRegistration(group: string, total: number) {
  if (optimizerPendingGroup.value !== group) return false;
  if (optimizerPollBaseline === null) {
    optimizerPollBaseline = total;
    return false;
  }
  if (total <= optimizerPollBaseline) return false;
  stopOptimizerPolling();
  updateGroupOptimizerCount(group, total);
  return true;
}

function scheduleOptimizerPoll(group: string, token: number, attempt: number) {
  if (token !== optimizerPollToken || optimizerPendingGroup.value !== group) return;
  if (attempt > OPTIMIZER_POLL_MAX_ATTEMPTS) {
    stopOptimizerPolling();
    return;
  }
  optimizerPollTimer = setTimeout(() => {
    optimizerPollTimer = undefined;
    void pollOptimizerGroup(group, token, attempt);
  }, OPTIMIZER_POLL_INTERVAL_MS);
}

async function pollOptimizerGroup(group: string, token: number, attempt: number) {
  if (token !== optimizerPollToken || optimizerPendingGroup.value !== group) return;
  if (selectedOptimizerGroup.value !== group) {
    stopOptimizerPolling();
    return;
  }
  if (optimizerLoading.value || loading.value) {
    scheduleOptimizerPoll(group, token, attempt + 1);
    return;
  }
  const result = await loadOptimizers(group, optimizerPage.value, optimizerPageSize.value, { silent: true });
  if (token !== optimizerPollToken || optimizerPendingGroup.value !== group) return;
  if (result?.status === 'error') {
    stopOptimizerPolling();
    return;
  }
  scheduleOptimizerPoll(group, token, attempt + 1);
}

async function loadOptimizers(
  group = selectedOptimizerGroup.value,
  page = optimizerPage.value,
  pageSize = optimizerPageSize.value,
  options: { silent?: boolean } = {},
) {
  if (!group) {
    optimizerRequestId += 1;
    optimizers.value = [];
    optimizerTotal.value = 0;
    optimizerError.value = '';
    optimizerLoading.value = false;
    optimizerLoadedGroup = undefined;
    return { status: 'empty' as const };
  }
  const requestId = ++optimizerRequestId;
  optimizerLoadedGroup = undefined;
  if (!options.silent) optimizerLoading.value = true;
  optimizerError.value = '';
  try {
    const result = await api.listAmoroOptimizers({ group, page, pageSize });
    if (requestId !== optimizerRequestId) return { status: 'stale' as const };
    const total = Number(result.total ?? 0);
    optimizers.value = result.items ?? [];
    optimizerTotal.value = total;
    optimizerPage.value = page;
    optimizerPageSize.value = pageSize;
    optimizerLoadedGroup = group;
    const registered = checkOptimizerRegistration(group, total);
    return { status: 'success' as const, group, total, registered };
  } catch (cause) {
    if (requestId !== optimizerRequestId) return { status: 'stale' as const };
    optimizers.value = [];
    optimizerTotal.value = 0;
    optimizerError.value = errorText(cause, '优化器列表加载失败');
    optimizerLoadedGroup = undefined;
    if (optimizerPendingGroup.value === group) stopOptimizerPolling();
    return { status: 'error' as const, group };
  } finally {
    if (!options.silent && requestId === optimizerRequestId) optimizerLoading.value = false;
  }
}

async function loadContainers(force = false) {
  if (!canManage.value) return;
  if (!force && (containersLoading.value || containers.value.length)) return;
  const requestId = ++containersRequestId;
  containersLoading.value = true;
  containersError.value = '';
  try {
    const result = await api.listAmoroNativeOptimizerContainers();
    if (requestId !== containersRequestId) return;
    containers.value = Array.isArray(result) ? result.filter((item) => typeof item === 'string' && item.trim()) : [];
  } catch (cause) {
    if (requestId !== containersRequestId) return;
    containers.value = [];
    containersError.value = errorText(cause, '容器列表加载失败');
  } finally {
    if (requestId === containersRequestId) containersLoading.value = false;
  }
}

async function loadOverview(options: { resetOptimizerPage?: boolean } = {}) {
  const requestId = ++overviewRequestId;
  loading.value = true;
  error.value = '';
  try {
    const result = await api.getAmoroOverview();
    if (requestId !== overviewRequestId) return;
    overview.value = result;
    syncSelectedOptimizerGroup();

    if (selectedTable.value) {
      const current = tables.value.find(
        (item) =>
          item.catalog === selectedTable.value?.catalog &&
          item.database === selectedTable.value?.database &&
          item.table === selectedTable.value?.table,
      );
      if (current) selectedTable.value = current;
      else {
        selectedTable.value = null;
        tableDrawerOpen.value = false;
      }
    }

    if (selectedGroup.value) {
      const current = groups.value.find((item) => item.name === selectedGroup.value?.name);
      if (current) selectedGroup.value = current;
      else {
        selectedGroup.value = null;
        groupDrawerOpen.value = false;
      }
    }

    clampTablePage();
    await loadOptimizers(
      selectedOptimizerGroup.value,
      options.resetOptimizerPage ? 1 : optimizerPage.value,
      optimizerPageSize.value,
    );
  } catch (cause) {
    if (requestId !== overviewRequestId) return;
    error.value = errorText(cause, '治理优化数据加载失败');
    if (optimizerPendingGroup.value) stopOptimizerPolling();
  } finally {
    if (requestId === overviewRequestId) loading.value = false;
  }
}

async function refreshAll() {
  if (canManage.value) void loadContainers();
  await loadOverview({ resetOptimizerPage: true });
}

function resetWorkspace() {
  stopOptimizerPolling();
  optimizerLoadedGroup = undefined;
  overviewRequestId += 1;
  optimizerRequestId += 1;
  containersRequestId += 1;
  overview.value = null;
  error.value = '';
  loading.value = false;
  containers.value = [];
  containersError.value = '';
  containersLoading.value = false;
  tableSearch.value = '';
  tableDatabase.value = undefined;
  tableGroup.value = undefined;
  tableStatus.value = undefined;
  tablePage.value = 1;
  selectedTable.value = null;
  tableDrawerOpen.value = false;
  selectedGroup.value = null;
  groupDrawerOpen.value = false;
  groupModalOpen.value = false;
  editingGroup.value = null;
  selectedOptimizerGroup.value = undefined;
  optimizers.value = [];
  optimizerError.value = '';
  optimizerLoading.value = false;
  optimizerPage.value = 1;
  optimizerTotal.value = 0;
  optimizerModalOpen.value = false;
}

function handleOptimizerGroupChange(value: string) {
  if (value !== selectedOptimizerGroup.value) stopOptimizerPolling();
  selectedOptimizerGroup.value = value;
  optimizerPage.value = 1;
  void loadOptimizers(value, 1, optimizerPageSize.value);
}

function handleOptimizerTableChange(pagination: { current?: number; pageSize?: number }) {
  if (!selectedOptimizerGroup.value) return;
  const nextSize = pagination.pageSize ?? optimizerPageSize.value;
  if (nextSize !== optimizerPageSize.value) {
    optimizerPageSize.value = nextSize;
    optimizerPage.value = 1;
    void loadOptimizers(selectedOptimizerGroup.value, 1, nextSize);
    return;
  }
  const nextPage = pagination.current ?? 1;
  optimizerPage.value = nextPage;
  void loadOptimizers(selectedOptimizerGroup.value, nextPage, optimizerPageSize.value);
}

function openCreateGroup() {
  if (!canManage.value) return;
  editingGroup.value = null;
  groupModalOpen.value = true;
  if (!containers.value.length && !containersLoading.value) void loadContainers();
}

function openEditGroup(group: AmoroNativeOptimizerGroup) {
  if (!canManage.value) return;
  editingGroup.value = group;
  groupModalOpen.value = true;
  if (!containers.value.length && !containersLoading.value) void loadContainers();
}

async function handleGroupSaved() {
  await loadOverview({ resetOptimizerPage: true });
}

function confirmDeleteGroup(group: AmoroNativeOptimizerGroup) {
  if (!canManage.value) return;
  Modal.confirm({
    title: '删除优化组',
    content: `确认删除优化组“${group.name}”？`,
    okType: 'danger',
    okText: '删除',
    cancelText: '取消',
    async onOk() {
      if (!canManage.value) return;
      try {
        await api.deleteAmoroNativeOptimizerGroup(group.id || `amoro-group-${group.name}`);
        if (selectedGroup.value?.name === group.name) {
          selectedGroup.value = null;
          groupDrawerOpen.value = false;
        }
        message.success('优化组已删除');
        await loadOverview({ resetOptimizerPage: true });
      } catch (cause) {
        throw cause;
      }
    },
  });
}

function confirmReleaseOptimizer(record: AmoroOptimizer) {
  if (!canManage.value) return;
  const resourceId = optimizerResourceId(record);
  if (!resourceId || isOptimizerReleasing(resourceId)) return;
  const lastHint = isLastOptimizerInGroup(record.group)
    ? '这是该优化组最后一个执行器，释放后该优化组将暂停合并。'
    : '';
  Modal.confirm({
    title: '释放优化器',
    content: `确认释放优化组“${record.group}”的执行器（资源 ID：${resourceId}）？释放后仅移除该执行器，优化组会保留。${lastHint}`,
    okType: 'danger',
    okText: '释放',
    cancelText: '取消',
    async onOk() {
      if (!canManage.value || isOptimizerReleasing(resourceId)) return;
      const next = new Set(releasingOptimizerIds.value);
      next.add(resourceId);
      releasingOptimizerIds.value = next;
      try {
        await api.releaseAmoroOptimizer(resourceId);
        message.success('优化器已释放');
        await refreshAfterOptimizerRelease(record.group);
      } finally {
        const remaining = new Set(releasingOptimizerIds.value);
        remaining.delete(resourceId);
        releasingOptimizerIds.value = remaining;
      }
    },
  });
}

async function refreshAfterOptimizerRelease(group: string) {
  await loadOverview();
  if (
    selectedOptimizerGroup.value !== group ||
    optimizerLoadedGroup !== group ||
    optimizerError.value ||
    optimizerPage.value <= 1
  ) {
    return;
  }
  const pageCount = Math.max(1, Math.ceil(optimizerTotal.value / optimizerPageSize.value));
  if (optimizerPage.value > pageCount) {
    await loadOptimizers(group, pageCount, optimizerPageSize.value);
  }
}

function viewGroupOptimizers(group: AmoroNativeOptimizerGroup) {
  if (group.name !== selectedOptimizerGroup.value) stopOptimizerPolling();
  selectedOptimizerGroup.value = group.name;
  optimizerPage.value = 1;
  activeTab.value = 'optimizers';
  void loadOptimizers(group.name, 1, optimizerPageSize.value);
}

function openCreateOptimizer() {
  if (!canManage.value || optimizerStarting.value) return;
  if (!groups.value.length) {
    message.warning('请先创建优化组');
    return;
  }
  optimizerModalOpen.value = true;
}

function handleOptimizerGroupUpdated(group: AmoroNativeOptimizerGroup) {
  if (!overview.value) return;
  const currentGroups = overview.value.groups ?? [];
  const index = currentGroups.findIndex((item) => item.name === group.name);
  if (index === -1) return;
  const nextGroups = currentGroups.slice();
  nextGroups[index] = group;
  overview.value = { ...overview.value, groups: nextGroups };
  if (selectedGroup.value?.name === group.name) selectedGroup.value = group;
}

function knownOptimizerTotal(group: string) {
  if (optimizerLoadedGroup === group && !optimizerError.value) return optimizerTotal.value;
  const target = groups.value.find((item) => item.name === group);
  if (target && typeof target.optimizerCount === 'number' && Number.isFinite(target.optimizerCount)) {
    return target.optimizerCount;
  }
  return null;
}

function isLastOptimizerInGroup(group: string) {
  const total = knownOptimizerTotal(group);
  return total !== null && total <= 1;
}

async function handleOptimizerSubmitted(payload: AmoroOptimizerCreatePayload) {
  const targetGroup = payload.optimizerGroup;
  const baseline = knownOptimizerTotal(targetGroup);
  stopOptimizerPolling();
  const token = optimizerPollToken;
  selectedOptimizerGroup.value = targetGroup;
  optimizerPage.value = 1;
  activeTab.value = 'optimizers';
  optimizerPendingGroup.value = targetGroup;
  optimizerPollBaseline = baseline;
  await loadOverview({ resetOptimizerPage: true });
  if (token !== optimizerPollToken || optimizerPendingGroup.value !== targetGroup) return;
  if (error.value) {
    stopOptimizerPolling();
    return;
  }
  if (optimizerLoadedGroup === targetGroup && !optimizerError.value) {
    if (checkOptimizerRegistration(targetGroup, optimizerTotal.value)) return;
  }
  scheduleOptimizerPoll(targetGroup, token, 1);
}

onMounted(() => {
  void refreshAll();
});

onDeactivated(() => {
  stopOptimizerPolling();
});

onBeforeUnmount(() => {
  stopOptimizerPolling();
});

watch(
  () => authState.currentTenantId,
  () => {
    resetWorkspace();
    void refreshAll();
  },
);
</script>

<template>
  <Page title="治理优化">
    <template #extra>
      <Space wrap>
        <Button :loading="loading" @click="refreshAll">刷新</Button>
        <Button v-if="canManage" type="primary" @click="openCreateGroup">新建优化组</Button>
      </Space>
    </template>

    <div class="amoro-page">
      <a-alert v-if="error" :message="error" show-icon type="error">
        <template #action>
          <Button size="small" :loading="loading" @click="refreshAll">重试</Button>
        </template>
      </a-alert>
      <a-alert v-if="warnings.length" show-icon type="warning">
        <template #message>部分数据未能获取</template>
        <template #description>
          <ul class="warning-list">
            <li v-for="(item, index) in warnings" :key="`${index}-${item}`">{{ item }}</li>
          </ul>
        </template>
      </a-alert>

      <div class="workspace-summary">
        <div class="summary-item">
          <span>Catalog</span>
          <strong>{{ catalog.name || '-' }}</strong>
        </div>
        <div class="summary-item">
          <span>格式</span>
          <strong>{{ catalog.format || '-' }}</strong>
        </div>
        <div class="summary-item">
          <span>默认优化组</span>
          <strong>{{ catalog.optimizerGroup || '-' }}</strong>
        </div>
        <div class="summary-item">
          <span>数据表</span>
          <strong>{{ tables.length }}</strong>
        </div>
        <div class="summary-item">
          <span>优化组</span>
          <strong>{{ groups.length }}</strong>
        </div>
      </div>

      <a-tabs v-model:active-key="activeTab" class="workspace-tabs">
        <a-tab-pane key="tables" tab="数据表">
          <div class="tab-toolbar">
            <a-input-search
              v-model:value="tableSearch"
              allow-clear
              placeholder="搜索数据表或优化组"
              style="max-width: 280px; min-width: 210px"
            />
            <a-select v-model:value="tableDatabase" allow-clear placeholder="数据库" style="width: 150px">
              <a-select-option v-for="item in databaseOptions" :key="item" :value="item">{{ item }}</a-select-option>
            </a-select>
            <a-select v-model:value="tableGroup" allow-clear placeholder="优化组" style="width: 180px">
              <a-select-option v-for="item in groupOptions" :key="item" :value="item">{{ item }}</a-select-option>
            </a-select>
            <a-select v-model:value="tableStatus" allow-clear placeholder="优化状态" style="width: 140px">
              <a-select-option v-for="item in statusOptions" :key="item" :value="item">
                {{ statusLabel(item) }}
              </a-select-option>
            </a-select>
            <Button v-if="hasTableFilters" type="link" @click="clearTableFilters">清除筛选</Button>
            <span class="toolbar-spacer"></span>
            <span class="toolbar-meta">共 {{ filteredTables.length }} 张表</span>
          </div>
          <a-table
            class="amoro-table"
            :columns="tableColumns"
            :custom-row="tableRowProps"
            :data-source="filteredTables"
            :loading="loading"
            :locale="{ emptyText: loading ? '加载中' : error ? '数据加载失败' : '暂无数据表' }"
            :pagination="tablePagination"
            :row-class-name="tableRowClassName"
            :row-key="tableKey"
            :scroll="{ x: 1120 }"
            size="middle"
            @change="handleTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'table'">
                <code class="resource-name" :title="`${record.catalog}.${record.database}.${record.table}`">
                  {{ record.catalog }}.{{ record.database }}.{{ record.table }}
                </code>
              </template>
              <template v-else-if="column.key === 'optimizerGroup'">{{ record.optimizerGroup || '-' }}</template>
              <template v-else-if="column.key === 'status'">
                <Tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</Tag>
              </template>
              <template v-else-if="column.key === 'pendingFileCount'">
                {{ formatCount(record.pendingFileCount) }}
              </template>
              <template v-else-if="column.key === 'pendingFileSize'">
                {{ formatBytes(record.pendingFileSize) }}
              </template>
              <template v-else-if="column.key === 'updatedAt'">{{ formatDate(record.updatedAt) }}</template>
              <template v-else-if="column.key === 'actions'">
                <Button size="small" type="link" @click.stop="openTableDrawer(record as AmoroNativeTable)">
                  合并历史
                </Button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="optimizers" tab="优化器">
          <div class="tab-toolbar">
            <a-select
              :disabled="!groupOptions.length"
              :value="selectedOptimizerGroup"
              placeholder="选择优化组"
              style="width: 210px"
              @change="handleOptimizerGroupChange"
            >
              <a-select-option v-for="name in groupOptions" :key="name" :value="name">{{ name }}</a-select-option>
            </a-select>
            <Tag v-if="selectedOptimizerGroup && optimizerStarting">启动中</Tag>
            <Tag v-else-if="selectedOptimizerGroup">执行器 {{ optimizerTotal }}</Tag>
            <span
              v-if="selectedOptimizerGroup && !optimizerLoading && !optimizerStarting && optimizerTotal === 0"
              class="toolbar-meta"
            >
              暂无执行器
            </span>
            <span class="toolbar-spacer"></span>
            <Button
              v-if="canManage"
              :disabled="!groups.length || optimizerStarting"
              type="primary"
              @click="openCreateOptimizer"
            >
              创建优化器
            </Button>
          </div>
          <a-alert v-if="optimizerError" class="section-alert" :message="optimizerError" show-icon type="error">
            <template #action>
              <Button
                size="small"
                :loading="optimizerLoading"
                @click="loadOptimizers(selectedOptimizerGroup, optimizerPage, optimizerPageSize)"
              >
                重试
              </Button>
            </template>
          </a-alert>
          <a-table
            class="amoro-table"
            :columns="optimizerColumns"
            :data-source="optimizers"
            :loading="optimizerLoading"
            :locale="{
              emptyText: optimizerLoading
                ? '加载中'
                : optimizerError
                  ? '优化器加载失败'
                  : optimizerStarting
                    ? '启动中'
                    : selectedOptimizerGroup
                      ? '该优化组暂无执行器（0 个）'
                      : '请选择优化组',
            }"
            :pagination="optimizerPagination"
            :row-key="(record: AmoroOptimizer) => `${record.group}-${record.resourceId ?? record.startTime ?? record.parallelism ?? '-'}`"
            :scroll="{ x: 1220 }"
            size="middle"
            @change="handleOptimizerTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'group'">{{ record.group }}</template>
              <template v-else-if="column.key === 'container'">{{ record.container || '-' }}</template>
              <template v-else-if="column.key === 'parallelism'">{{ formatCount(record.parallelism) }}</template>
              <template v-else-if="column.key === 'memoryMb'">{{ formatMemory(record.memoryMb) }}</template>
              <template v-else-if="column.key === 'startTime'">{{ formatDate(record.startTime) }}</template>
              <template v-else-if="column.key === 'touchTime'">{{ formatDate(record.touchTime) }}</template>
              <template v-else-if="column.key === 'resourceId'">
                <code class="resource-name" :title="record.resourceId">{{ record.resourceId || '-' }}</code>
              </template>
              <template v-else-if="column.key === 'actions'">
                <Button
                  danger
                  size="small"
                  type="link"
                  :disabled="!optimizerResourceId(record as AmoroOptimizer) || isOptimizerReleasing(optimizerResourceId(record as AmoroOptimizer))"
                  :loading="isOptimizerReleasing(optimizerResourceId(record as AmoroOptimizer))"
                  @click="confirmReleaseOptimizer(record as AmoroOptimizer)"
                >
                  释放
                </Button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="groups" tab="优化组">
          <div class="tab-toolbar">
            <span class="toolbar-meta">共 {{ groups.length }} 个优化组</span>
          </div>
          <a-table
            class="amoro-table"
            :columns="groupColumns"
            :data-source="groups"
            :loading="loading"
            :locale="{ emptyText: loading ? '加载中' : error ? '数据加载失败' : '暂无优化组' }"
            :pagination="groupPagination"
            :row-key="(record: AmoroNativeOptimizerGroup) => record.id || record.name"
            :scroll="{ x: 900 }"
            size="middle"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'name'">
                <span class="font-medium">{{ record.name }}</span>
              </template>
              <template v-else-if="column.key === 'status'">
                <Tag :color="groupStatusColor(record.status)">{{ groupStatusLabel(record.status) }}</Tag>
              </template>
              <template v-else-if="column.key === 'container'">{{ record.container || '-' }}</template>
              <template v-else-if="column.key === 'optimizerCount'">
                {{ formatCount(record.optimizerCount) }}
              </template>
              <template v-else-if="column.key === 'tableCount'">{{ formatCount(record.tableCount) }}</template>
              <template v-else-if="column.key === 'actions'">
                <Space size="small">
                  <Button size="small" type="link" @click="openGroupDetail(record as AmoroNativeOptimizerGroup)">
                    详情
                  </Button>
                  <Button size="small" type="link" @click="viewGroupOptimizers(record as AmoroNativeOptimizerGroup)">
                    优化器
                  </Button>
                  <Button
                    v-if="canManage"
                    size="small"
                    type="link"
                    @click="openEditGroup(record as AmoroNativeOptimizerGroup)"
                  >
                    编辑
                  </Button>
                  <Button
                    v-if="canManage"
                    danger
                    size="small"
                    type="link"
                    @click="confirmDeleteGroup(record as AmoroNativeOptimizerGroup)"
                  >
                    删除
                  </Button>
                </Space>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </div>

    <AmoroTableDrawer v-model:open="tableDrawerOpen" :table="selectedTable" />
    <AmoroGroupDrawer v-model:open="groupDrawerOpen" :group="selectedGroup" :tables="tables" />
    <AmoroGroupModal
      v-model:open="groupModalOpen"
      :container-error="containersError"
      :container-loading="containersLoading"
      :containers="containers"
      :group="editingGroup"
      @retry-containers="loadContainers(true)"
      @saved="handleGroupSaved"
    />
    <AmoroOptimizerCreateModal
      v-model:open="optimizerModalOpen"
      :default-group="selectedOptimizerGroup"
      :groups="groups"
      @group-updated="handleOptimizerGroupUpdated"
      @submitted="handleOptimizerSubmitted"
    />
  </Page>
</template>

<style scoped>
.amoro-page {
  --amoro-border: hsl(var(--border));
  --amoro-muted: hsl(var(--muted-foreground));
  color: hsl(var(--foreground));
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}
.warning-list {
  margin: 0;
  padding-left: 18px;
}
.workspace-summary {
  align-items: center;
  display: flex;
  flex-wrap: wrap;
  gap: 8px 28px;
  padding: 2px 0;
}
.summary-item {
  align-items: baseline;
  display: flex;
  gap: 8px;
  min-width: 0;
}
.summary-item span {
  color: var(--amoro-muted);
  font-size: 12px;
  white-space: nowrap;
}
.summary-item strong {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.workspace-tabs :deep(.ant-tabs-nav) {
  margin-bottom: 12px;
}
.workspace-tabs :deep(.ant-tabs-tab) {
  padding: 8px 2px;
}
.tab-toolbar {
  align-items: center;
  border-bottom: 1px solid var(--amoro-border);
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 12px;
  padding-bottom: 12px;
}
.toolbar-spacer {
  flex: 1 1 auto;
}
.toolbar-meta {
  color: var(--amoro-muted);
  font-size: 13px;
  white-space: nowrap;
}
.section-alert {
  margin-bottom: 12px;
}
.amoro-table :deep(.ant-table) {
  font-size: 13px;
}
.amoro-table :deep(.ant-table-thead > tr > th) {
  background: hsl(var(--muted) / 0.4);
  color: var(--amoro-muted);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}
.amoro-table :deep(.ant-table-tbody > tr.clickable-row) {
  cursor: pointer;
}
.amoro-table :deep(.ant-table-tbody > tr.clickable-row:hover > td) {
  background: hsl(var(--primary) / 0.05);
}
.amoro-table :deep(.ant-tag) {
  margin: 0;
}
.resource-name {
  color: hsl(var(--foreground));
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
}
</style>
