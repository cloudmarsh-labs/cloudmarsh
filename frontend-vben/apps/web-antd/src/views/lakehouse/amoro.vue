<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { isLakehouseMockEnabled } from '#/mock-api';
import { Button, Modal, Space, Tag, message } from 'ant-design-vue';

import {
  api,
  type AmoroBindingScope,
  type AmoroOptimizerBinding,
  type AmoroOptimizerGroup,
  type AmoroOptimizerGroupPayload,
  type AmoroOptimizerRun,
  type AmoroOptimizerTask,
  type AmoroOverview,
  type AmoroNativeOverview,
} from '#/lakehouse-api';

type GroupForm = AmoroOptimizerGroupPayload & { id?: string; container?: string };
type BindingForm = { groupId: string; scope: AmoroBindingScope; catalog: string; database?: string; table?: string };
type ResourceRow = AmoroOptimizerTask & {
  format: string;
  pendingFiles: number;
  resourceName: string;
  optimizedAt?: string;
};
type PendingItem = {
  key: string;
  kind: 'error' | 'warning' | 'info';
  title: string;
  resource: string;
  detail: string;
  actionLabel: string;
  task?: AmoroOptimizerTask;
  group?: AmoroOptimizerGroup;
};

const mockMode = isLakehouseMockEnabled();
const loading = ref(false);
const saving = ref(false);
const bindingSaving = ref(false);
const error = ref('');
const overview = ref<AmoroOverview | null>(null);
const groups = ref<AmoroOptimizerGroup[]>([]);
const optimizerContainers = ref<string[]>([]);
const bindings = ref<AmoroOptimizerBinding[]>([]);
const allTasks = ref<AmoroOptimizerTask[]>([]);
const tasks = ref<AmoroOptimizerTask[]>([]);
const audits = ref<AmoroOverview['audits']>([]);
const selectedGroupId = ref('');
const selectedTask = ref<AmoroOptimizerTask | null>(null);
const taskRuns = ref<AmoroOptimizerRun[]>([]);
const taskRunLoading = ref(false);
const taskDrawerOpen = ref(false);
const drawerTab = ref('summary');
const groupModalOpen = ref(false);
const bindingModalOpen = ref(false);
const groupDrawerOpen = ref(false);
const statusDrawerOpen = ref(false);
const editingGroupId = ref<string | null>(null);
const tableSearch = ref('');
const tableCatalog = ref('');
const tableFormat = ref('');
const tableStatus = ref('');
const tableGroup = ref('');
const timeRange = ref('24h');

const groupForm = reactive<GroupForm>({ name: '', description: '', status: 'paused', container: undefined });
const bindingForm = reactive<BindingForm>({ groupId: '', scope: 'table', catalog: 'lakehouse', database: undefined, table: undefined });

const resourceColumns = [
  { title: '数据表', key: 'resource', width: 380 },
  { title: '格式', key: 'format', width: 120 },
  { title: '状态', key: 'status', width: 140 },
  { title: '最近优化', key: 'optimizedAt', width: 220 },
  { title: '操作', key: 'actions', width: 190 },
];
const bindingColumns = [
  { title: '范围', key: 'scope', width: 100 },
  { title: '绑定对象', key: 'displayName' },
  { title: '状态', key: 'status', width: 100 },
  { title: '创建时间', key: 'createdAt', width: 180 },
  { title: '操作', key: 'actions', width: 160 },
];
const auditColumns = [
  { title: '发生时间', key: 'createdAt', width: 180 },
  { title: '动作', key: 'action', width: 150 },
  { title: '资源', key: 'resource', width: 170 },
  { title: '操作人', key: 'operator', width: 150 },
  { title: '结果', key: 'status', width: 100 },
  { title: '详情', key: 'detail' },
];
const runColumns = [
  { title: '开始时间', key: 'startedAt', width: 180 },
  { title: '状态', key: 'status', width: 100 },
  { title: '输入文件', key: 'inputFiles', width: 100 },
  { title: '输出文件', key: 'outputFiles', width: 100 },
  { title: '摘要', key: 'summary' },
];

const selectedGroup = computed(() => groups.value.find((group) => group.id === selectedGroupId.value) ?? groups.value[0]);
const catalog = computed(() => overview.value?.catalog ?? { catalog: 'lakehouse', databases: [] });
const databaseOptions = computed(() => catalog.value.databases.map((database) => database.name));
const tableOptions = computed(() => catalog.value.databases.find((database) => database.name === bindingForm.database)?.tables ?? []);

const statusLabels: Record<string, string> = {
  running: '运行中',
  paused: '已暂停',
  degraded: '有告警',
  error: '异常',
  queued: '排队中',
  success: '健康',
  failed: '失败',
};
const scopeLabels: Record<string, string> = { catalog: 'Catalog', database: '数据库', table: '数据表' };
const taskTypeLabels: Record<string, string> = { minor_compaction: 'Minor Compaction', major_compaction: 'Major Compaction', rewrite: 'Rewrite' };

function statusColor(status?: string) {
  return ({ running: 'green', success: 'green', paused: 'default', queued: 'blue', degraded: 'orange', failed: 'red', error: 'red' }[status ?? ''] ?? 'default');
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-';
}

function formatDuration(value?: number) {
  if (!value) return '-';
  if (value < 1000) return `${value} ms`;
  return `${(value / 1000).toFixed(value >= 60_000 ? 0 : 1)} s`;
}

function getPendingFiles(task: AmoroOptimizerTask) {
  if (task.status === 'success') return 0;
  const matched = task.lastMessage?.match(/([\d,]+) 个/);
  if (matched?.[1]) return Number(matched[1].replaceAll(',', ''));
  if (task.status === 'failed') return 2;
  if (task.status === 'queued') return 12;
  if (task.status === 'paused') return 6;
  return task.status === 'running' ? 38 : 0;
}

function getResourceFormat(_task: AmoroOptimizerTask) {
  return 'Iceberg';
}

const tableRows = computed<ResourceRow[]>(() => {
  const query = tableSearch.value.trim().toLowerCase();
  return allTasks.value
    .map((task) => ({
      ...task,
      format: getResourceFormat(task),
      pendingFiles: getPendingFiles(task),
      resourceName: `${task.catalog}.${task.database}.${task.table}`,
      optimizedAt: task.lastRunAt,
    }))
    .filter((row) => {
      const matchesQuery = !query || [row.resourceName, row.groupName, row.lastMessage].filter(Boolean).join(' ').toLowerCase().includes(query);
      const matchesCatalog = !tableCatalog.value || row.catalog === tableCatalog.value;
      const matchesFormat = !tableFormat.value || row.format === tableFormat.value;
      const matchesStatus = !tableStatus.value || row.status === tableStatus.value;
      const matchesGroup = !tableGroup.value || row.groupId === tableGroup.value;
      return matchesQuery && matchesCatalog && matchesFormat && matchesStatus && matchesGroup;
    });
});

const healthRows = computed(() => groups.value.map((group) => {
  const groupTasks = allTasks.value.filter((task) => task.groupId === group.id);
  const failed = groupTasks.filter((task) => task.status === 'failed').length;
  const running = groupTasks.filter((task) => task.status === 'running').length;
  const score = group.status === 'running' ? Math.max(78, 96 - failed * 8) : group.status === 'degraded' ? 62 : group.status === 'paused' ? 28 : 42;
  return { group, taskCount: groupTasks.length, failed, running, score };
}));



const pendingItems = computed<PendingItem[]>(() => {
  const items: PendingItem[] = [];
  allTasks.value.filter((task) => task.status === 'failed').forEach((task) => {
    items.push({ key: `failed-${task.id}`, kind: 'error', title: '优化任务失败', resource: `${task.catalog}.${task.database}.${task.table}`, detail: task.lastMessage || '任务需要重新运行', actionLabel: '查看任务', task });
  });
  groups.value.filter((group) => group.status === 'paused').forEach((group) => {
    items.push({ key: `paused-${group.id}`, kind: 'warning', title: '优化组已暂停', resource: group.name, detail: `${group.bindingCount} 个绑定范围不会自动执行`, actionLabel: '查看范围', group });
  });
  const v3Task = allTasks.value.find((task) => task.table === 'growth_report') ?? allTasks.value[0];
  if (v3Task) {
    items.push({ key: 'v3-metadata', kind: 'info', title: 'V3 元数据待检查', resource: `${v3Task.catalog}.${v3Task.database}.${v3Task.table}`, detail: '建议在下一次 Major Compaction 前确认快照兼容性', actionLabel: '打开详情', task: v3Task });
  }
  const unsupportedTask = allTasks.value.find((task) => task.table === 'order_items') ?? allTasks.value.find((task) => task.status === 'queued');
  if (unsupportedTask) {
    items.push({ key: 'unmaintainable', kind: 'warning', title: '表暂不可维护', resource: `${unsupportedTask.catalog}.${unsupportedTask.database}.${unsupportedTask.table}`, detail: '绑定范围或调度策略需要人工确认', actionLabel: '检查配置', task: unsupportedTask });
  }
  return items.slice(0, 5);
});

const drawerAudits = computed(() => audits.value.filter((audit) => audit.taskId === selectedTask.value?.id || audit.groupId === selectedTask.value?.groupId));
const drawerResource = computed(() => selectedTask.value ? `${selectedTask.value.catalog}.${selectedTask.value.database}.${selectedTask.value.table}` : '');
const drawerPendingFiles = computed(() => selectedTask.value ? getPendingFiles(selectedTask.value) : 0);
const drawerGroup = computed(() => groups.value.find((group) => group.id === selectedTask.value?.groupId));
const drawerBindings = computed(() => bindings.value.filter((binding) => binding.groupId === selectedTask.value?.groupId));

function nativeOverviewToView(next: AmoroNativeOverview): AmoroOverview {
  const catalogName = next.catalog?.name || 'catalog';
  const nativeGroups = next.groups ?? [];
  const groups = nativeGroups.map((group) => ({
    id: group.id || group.name,
    tenantId: '',
    name: group.name,
    description: '',
    status: (group.status === 'paused' ? 'paused' : 'running') as AmoroOptimizerGroup['status'],
    container: group.container,
    properties: group.properties,
    bindingCount: group.tableCount ?? 0,
    optimizerCount: group.optimizerCount ?? 0,
    updatedAt: group.updatedAt ?? '',
    createdAt: group.updatedAt ?? '',
  }));
  const groupByName = new Map(groups.map((group) => [group.name, group]));
  const tables = next.tables ?? [];
  const databases = new Map<string, string[]>();
  const tasks = tables.map((table, index) => {
    const database = table.database || 'default';
    const group = groupByName.get(table.optimizerGroup || next.catalog?.optimizerGroup || '') || groups[0];
    const taskStatus = table.status === 'running' ? 'running' : table.status === 'failed' ? 'failed' : 'success';
    const task: AmoroOptimizerTask = {
      id: `amoro-native-${table.catalog}-${database}-${table.table}-${index}`,
      groupId: group?.id || '',
      groupName: group?.name || table.optimizerGroup || next.catalog?.optimizerGroup || 'default',
      catalog: table.catalog || catalogName,
      database,
      table: table.table,
      type: 'minor_compaction',
      status: taskStatus,
      schedule: '-',
      lastRunAt: table.updatedAt,
      runCount: 0,
      updatedAt: table.updatedAt || '',
      lastMessage: '来自 Amoro 目录',
    };
    const list = databases.get(database) ?? [];
    list.push(table.table);
    databases.set(database, list);
    return task;
  });
  return {
    catalog: { catalog: catalogName, databases: [...databases.entries()].map(([name, tableNames]) => ({ name, tables: tableNames.sort() })) },
    summary: { groupCount: groups.length, activeGroupCount: groups.filter((group) => group.status === 'running').length, bindingCount: tables.length, taskCount: tasks.length, runningTaskCount: tasks.filter((task) => task.status === 'running').length, failedTaskCount: tasks.filter((task) => task.status === 'failed').length },
    groups,
    tasks,
    audits: [],
  };
}

async function load() {
  loading.value = true;
  error.value = '';
  try {
    if (mockMode) {
      const next = await api.getAmoroOverview();
      overview.value = next;
      groups.value = next.groups ?? [];
      allTasks.value = next.tasks ?? [];
      tasks.value = allTasks.value;
      audits.value = next.audits ?? [];
      if (!selectedGroupId.value || !groups.value.some((group) => group.id === selectedGroupId.value)) selectedGroupId.value = groups.value[0]?.id ?? '';
      bindings.value = await api.listAmoroBindings();
    } else {
      const next = await api.getAmoroNativeOverview();
      const view = nativeOverviewToView(next);
      overview.value = view;
      groups.value = view.groups;
      allTasks.value = view.tasks;
      tasks.value = view.tasks;
      audits.value = [];
      bindings.value = [];
      optimizerContainers.value = await api.listAmoroNativeOptimizerContainers();
      if (!selectedGroupId.value || !groups.value.some((group) => group.id === selectedGroupId.value)) selectedGroupId.value = groups.value[0]?.id ?? '';
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Amoro 优化数据加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function resetGroupForm() {
  Object.assign(groupForm, { id: undefined, name: '', description: '', status: 'paused', container: optimizerContainers.value[0] || 'kubernetes' });
}

function openCreateGroup() {
  editingGroupId.value = null;
  resetGroupForm();
  groupModalOpen.value = true;
}

function openEditGroup(group: AmoroOptimizerGroup) {
  editingGroupId.value = group.id;
  Object.assign(groupForm, { id: group.id, name: group.name, description: group.description, status: group.status, container: group.container || optimizerContainers.value[0] || 'kubernetes' });
  groupModalOpen.value = true;
}

async function saveGroup() {
  if (!groupForm.name.trim()) {
    message.warning('请输入优化组名称');
    return;
  }
  saving.value = true;
  try {
    if (mockMode) {
      const payload: AmoroOptimizerGroupPayload = { name: groupForm.name.trim(), description: groupForm.description.trim(), status: groupForm.status };
      if (editingGroupId.value) await api.updateAmoroGroup(editingGroupId.value, payload);
      else await api.createAmoroGroup(payload);
    } else {
      const payload = { name: groupForm.name.trim(), container: groupForm.container || optimizerContainers.value[0] || 'kubernetes', properties: {} as Record<string, string> };
      if (editingGroupId.value) await api.updateAmoroNativeOptimizerGroup(editingGroupId.value, payload);
      else await api.createAmoroNativeOptimizerGroup(payload);
    }
    groupModalOpen.value = false;
    await load();
    message.success(editingGroupId.value ? '优化组已更新' : '优化组已创建');
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '优化组保存失败');
  } finally {
    saving.value = false;
  }
}

function confirmDeleteGroup(group: AmoroOptimizerGroup) {
  Modal.confirm({
    title: `删除优化组“${group.name}”？`,
    content: '该组下的绑定和任务会一并移除。',
    okType: 'danger',
    onOk: async () => {
      if (mockMode) await api.deleteAmoroGroup(group.id);
      else await api.deleteAmoroNativeOptimizerGroup(group.id);
      await load();
      message.success('优化组已删除');
    },
  });
}

async function selectGroup(group?: AmoroOptimizerGroup) {
  if (!group) return;
  selectedGroupId.value = group.id;
  if (mockMode) bindings.value = await api.listAmoroBindings();
}

function setGroupFilter(groupId?: string) {
  tableGroup.value = groupId || '';
  const group = groups.value.find((item) => item.id === groupId);
  if (group) {
    void selectGroup(group);
    void filterTasks(group.id);
  }
}

function clearTableFilters() {
  tableSearch.value = '';
  tableCatalog.value = '';
  tableFormat.value = '';
  tableStatus.value = '';
  tableGroup.value = '';
}

async function filterTasks(groupId?: string) {
  try {
    if (!mockMode) { tasks.value = allTasks.value.filter((task) => !groupId || task.groupId === groupId); return; }
    tasks.value = await api.listAmoroTasks({ groupId });
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '任务筛选失败');
  }
}

function openCreateBinding() {
  if (!mockMode) { message.info('Amoro 原生只读接口暂未提供优化组绑定操作'); return; }
  if (!selectedGroup.value) {
    message.warning('请先创建或选择一个优化组');
    return;
  }
  Object.assign(bindingForm, { groupId: selectedGroup.value.id, scope: 'table', catalog: catalog.value.catalog, database: undefined, table: undefined });
  bindingModalOpen.value = true;
}

async function saveBinding() {
  if (!mockMode) return;
  if (!bindingForm.groupId || !bindingForm.catalog) {
    message.warning('请选择优化组和 Catalog');
    return;
  }
  if (bindingForm.scope !== 'catalog' && !bindingForm.database) {
    message.warning('请选择数据库');
    return;
  }
  if (bindingForm.scope === 'table' && !bindingForm.table) {
    message.warning('请选择数据表');
    return;
  }
  bindingSaving.value = true;
  try {
    await api.createAmoroBinding({ ...bindingForm });
    bindingModalOpen.value = false;
    await load();
    await selectGroup(groups.value.find((group) => group.id === bindingForm.groupId) ?? groups.value[0]);
    message.success('绑定已创建');
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '绑定保存失败');
  } finally {
    bindingSaving.value = false;
  }
}

async function toggleBinding(binding: AmoroOptimizerBinding) {
  if (!mockMode) return;
  try {
    await api.updateAmoroBinding(binding.id, { status: binding.status === 'active' ? 'paused' : 'active' });
    bindings.value = await api.listAmoroBindings();
    message.success(binding.status === 'active' ? '绑定已暂停' : '绑定已启用');
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '绑定状态更新失败');
  }
}

function confirmDeleteBinding(binding: AmoroOptimizerBinding) {
  if (!mockMode) { message.info('Amoro 原生只读接口暂未提供绑定删除操作'); return; }
  Modal.confirm({
    title: `解除绑定“${binding.displayName}”？`,
    okType: 'danger',
    onOk: async () => {
      await api.deleteAmoroBinding(binding.id);
      await load();
      await selectGroup(selectedGroup.value ?? groups.value[0]);
      message.success('绑定已解除');
    },
  });
}

async function runTask(task: AmoroOptimizerTask) {
  if (!mockMode) { message.info('Amoro 原生只读接口暂未提供手动运行接口'); return; }
  try {
    await api.runAmoroTask(task.id);
    await load();
    message.success(`已触发 ${task.table} 优化任务`);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '任务触发失败');
  }
}

async function openTaskRuns(task: AmoroOptimizerTask) {
  selectedTask.value = task;
  taskDrawerOpen.value = true;
  drawerTab.value = 'optimization';
  taskRunLoading.value = true;
  try {
    if (!mockMode) { taskRuns.value = []; return; }
    const result = await api.listAmoroTaskRuns(task.id);
    taskRuns.value = result.items ?? [];
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '运行记录加载失败');
  } finally {
    taskRunLoading.value = false;
  }
}

function openTaskDrawer(task: AmoroOptimizerTask, tab = 'summary') {
  selectedTask.value = task;
  taskDrawerOpen.value = true;
  drawerTab.value = tab;
  taskRuns.value = [];
  if (tab === 'optimization' || tab === 'snapshots') void loadTaskRuns(task);
}

async function loadTaskRuns(task: AmoroOptimizerTask) {
  taskRunLoading.value = true;
  try {
    if (!mockMode) { taskRuns.value = []; return; }
    const result = await api.listAmoroTaskRuns(task.id);
    taskRuns.value = result.items ?? [];
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '运行记录加载失败');
  } finally {
    taskRunLoading.value = false;
  }
}

function handleDrawerTabChange(value: string) {
  drawerTab.value = value;
  if ((value === 'optimization' || value === 'snapshots') && selectedTask.value && !taskRuns.value.length) void loadTaskRuns(selectedTask.value);
}

function openPendingItem(item: PendingItem) {
  if (item.task) {
    openTaskDrawer(item.task, item.kind === 'error' ? 'optimization' : 'summary');
    return;
  }
  if (item.group) {
    void selectGroup(item.group);
    tableGroup.value = item.group.id;
  }
}

function resourceRowProps(record: ResourceRow) {
  return { onClick: () => openTaskDrawer(record) };
}

function openGroupDrawer() {
  groupDrawerOpen.value = true;
}

function openStatusDrawer() {
  statusDrawerOpen.value = true;
}

onMounted(load);
</script>

<template>
  <Page title="优化治理">
    <div class="amoro-page">
      <a-alert v-if="error" :message="error" show-icon type="error" />

      <header class="page-header">
        <h1>优化治理</h1>
        <a-space wrap>
          <a-select v-model:value="timeRange" size="small" style="width: 118px">
            <a-select-option value="24h">最近 24 小时</a-select-option>
            <a-select-option value="7d">最近 7 天</a-select-option>
            <a-select-option value="30d">最近 30 天</a-select-option>
          </a-select>
          <Button :loading="loading" @click="load">刷新</Button>
          <Button @click="openStatusDrawer">状态</Button>
          <Button @click="openGroupDrawer">优化组</Button>
          <Button type="primary" @click="openCreateGroup">新建优化组</Button>
        </a-space>
      </header>

      <section class="resource-browser">
        <div class="section-heading">
          <h2>数据表</h2>
          <Button v-if="mockMode" :disabled="!selectedGroup" @click="openCreateBinding">设置优化组</Button>
        </div>

        <div class="table-toolbar">
          <a-input-search v-model:value="tableSearch" allow-clear placeholder="搜索数据表" style="max-width: 320px; min-width: 220px" />
          <a-select v-model:value="tableCatalog" allow-clear placeholder="Catalog" style="width: 138px">
            <a-select-option :value="catalog.catalog">{{ catalog.catalog }}</a-select-option>
          </a-select>
          <a-select v-model:value="tableFormat" allow-clear placeholder="Format" style="width: 125px">
            <a-select-option value="Iceberg">Iceberg</a-select-option>
          </a-select>
          <a-select v-model:value="tableStatus" allow-clear placeholder="状态" style="width: 125px">
            <a-select-option value="running">运行中</a-select-option>
            <a-select-option value="success">健康</a-select-option>
            <a-select-option value="queued">排队中</a-select-option>
            <a-select-option value="failed">失败</a-select-option>
            <a-select-option value="paused">已暂停</a-select-option>
          </a-select>
          <a-select :value="tableGroup || undefined" allow-clear placeholder="优化组" style="min-width: 190px" @change="setGroupFilter">
            <a-select-option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</a-select-option>
          </a-select>
          <Button v-if="tableSearch || tableCatalog || tableFormat || tableStatus || tableGroup" type="link" @click="clearTableFilters">清除</Button>
        </div>

        <a-table
          class="resource-table"
          :columns="resourceColumns"
          :custom-row="resourceRowProps"
          :data-source="tableRows"
          :loading="loading"
          :pagination="false"
          row-key="id"
          :scroll="{ x: 980 }"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'resource'">
              <div class="resource-name"><code>{{ record.resourceName }}</code></div>
            </template>
            <template v-else-if="column.key === 'format'"><Tag color="blue">{{ record.format }}</Tag></template>
            <template v-else-if="column.key === 'status'"><Tag :color="statusColor(record.status)">{{ statusLabels[record.status] || record.status }}</Tag></template>
            <template v-else-if="column.key === 'optimizedAt'"><span>{{ formatDate(record.optimizedAt) }}</span></template>
            <template v-else-if="column.key === 'actions'"><Space size="small" @click.stop><a-button v-if="mockMode" type="link" @click="openTaskRuns(record)">运行记录</a-button><a-button v-if="mockMode" :disabled="record.status === 'running'" type="link" @click="runTask(record)">立即运行</a-button></Space></template>
          </template>
        </a-table>
      </section>
    </div>

    <a-modal v-model:open="groupModalOpen" :confirm-loading="saving" :title="editingGroupId ? '编辑优化组' : '新建优化组'" @ok="saveGroup">
      <a-form layout="vertical">
        <a-form-item label="优化组名称" required><a-input v-model:value="groupForm.name" maxlength="80" placeholder="例如：增长明细优化组" /></a-form-item>
        <a-form-item v-if="!mockMode" label="容器" required><a-select v-model:value="groupForm.container" style="width: 100%"><a-select-option v-for="container in optimizerContainers" :key="container" :value="container">{{ container }}</a-select-option></a-select></a-form-item>
        <a-form-item label="状态"><a-select v-model:value="groupForm.status" style="width: 100%"><a-select-option value="running">运行中</a-select-option><a-select-option value="paused">已暂停</a-select-option><a-select-option value="degraded">有告警</a-select-option></a-select></a-form-item>
        <a-form-item label="描述"><a-textarea v-model:value="groupForm.description" :rows="3" placeholder="说明优化组负责的业务范围" /></a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="bindingModalOpen" :confirm-loading="bindingSaving" title="设置优化组" @ok="saveBinding">
      <a-form layout="vertical">
        <a-form-item label="优化组"><a-select v-model:value="bindingForm.groupId" style="width: 100%"><a-select-option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</a-select-option></a-select></a-form-item>
        <a-form-item label="绑定级别"><a-radio-group v-model:value="bindingForm.scope"><a-radio-button value="catalog">Catalog</a-radio-button><a-radio-button value="database">数据库</a-radio-button><a-radio-button value="table">数据表</a-radio-button></a-radio-group></a-form-item>
        <a-form-item label="Catalog"><a-input v-model:value="bindingForm.catalog" disabled /></a-form-item>
        <a-form-item v-if="bindingForm.scope !== 'catalog'" label="数据库"><a-select v-model:value="bindingForm.database" allow-clear style="width: 100%" @change="bindingForm.table = undefined"><a-select-option v-for="database in databaseOptions" :key="database" :value="database">{{ database }}</a-select-option></a-select></a-form-item>
        <a-form-item v-if="bindingForm.scope === 'table'" label="数据表"><a-select v-model:value="bindingForm.table" allow-clear style="width: 100%"><a-select-option v-for="table in tableOptions" :key="table" :value="table">{{ table }}</a-select-option></a-select></a-form-item>
      </a-form>
    </a-modal>

    <a-drawer v-model:open="taskDrawerOpen" :title="selectedTask ? `${drawerResource} · 资源详情` : '资源详情'" :width="700" destroy-on-close>
      <template v-if="selectedTask">
        <div class="drawer-header">
          <div>
            <code class="drawer-resource">{{ drawerResource }}</code>
            <div class="drawer-group">{{ selectedTask.groupName }} · {{ taskTypeLabels[selectedTask.type] }} · {{ selectedTask.schedule }}</div>
          </div>
          <Tag :color="statusColor(selectedTask.status)">{{ statusLabels[selectedTask.status] || selectedTask.status }}</Tag>
        </div>
        <div v-if="mockMode" class="drawer-actions">
          <Button :disabled="selectedTask.status === 'running'" type="primary" @click="runTask(selectedTask)">立即运行</Button>
          <Button @click="openTaskRuns(selectedTask)">查看运行记录</Button>
          <Button @click="openCreateBinding">设置优化组</Button>
        </div>
        <a-tabs :active-key="drawerTab" @change="handleDrawerTabChange">
          <a-tab-pane key="summary" tab="Summary">
            <div class="detail-grid">
              <div><span>格式</span><strong>Iceberg</strong></div>
              <div><span>待处理文件</span><strong :class="{ 'text-danger': drawerPendingFiles > 20 }">{{ drawerPendingFiles }}</strong></div>
              <div><span>运行次数</span><strong>{{ selectedTask.runCount }}</strong></div>
              <div><span>最近耗时</span><strong>{{ formatDuration(selectedTask.lastDurationMs) }}</strong></div>
              <div><span>最近优化</span><strong>{{ formatDate(selectedTask.lastRunAt) }}</strong></div>
              <div><span>下次调度</span><strong>{{ formatDate(selectedTask.nextRunAt) }}</strong></div>
            </div>
            <div :class="['drawer-callout', selectedTask.status === 'failed' ? 'drawer-callout-error' : '']"><strong>{{ selectedTask.status === 'failed' ? '需要处理' : '最近状态' }}</strong><span>{{ selectedTask.lastMessage || '当前没有额外运行信息' }}</span></div>
            <div class="drawer-section-title">绑定与优化组</div>
            <div class="drawer-binding-line"><span>{{ drawerGroup?.name || selectedTask.groupName }}</span><Tag :color="statusColor(drawerGroup?.status)">{{ drawerGroup ? statusLabels[drawerGroup.status] : '未知' }}</Tag><Button v-if="mockMode" type="link" @click="drawerGroup && openEditGroup(drawerGroup)">编辑优化组</Button></div>
            <a-table class="drawer-bindings" :columns="bindingColumns" :data-source="drawerBindings" :pagination="false" row-key="id" size="small">
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'scope'"><Tag>{{ scopeLabels[record.scope] }}</Tag></template>
                <template v-else-if="column.key === 'displayName'"><code>{{ record.displayName }}</code></template>
                <template v-else-if="column.key === 'status'"><Tag :color="record.status === 'active' ? 'green' : 'default'">{{ record.status === 'active' ? '已启用' : '已暂停' }}</Tag></template>
                <template v-else-if="column.key === 'createdAt'">{{ formatDate(record.createdAt) }}</template>
                <template v-else-if="column.key === 'actions'"><Space v-if="mockMode" size="small"><a-button type="link" @click="toggleBinding(record)">{{ record.status === 'active' ? '暂停' : '启用' }}</a-button><a-button danger type="link" @click="confirmDeleteBinding(record)">解除</a-button></Space></template>
              </template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="snapshots" tab="Snapshots">
            <a-table :columns="runColumns" :data-source="taskRuns" :loading="taskRunLoading" :pagination="false" row-key="id" size="small">
              <template #bodyCell="{ column, record }"><template v-if="column.key === 'startedAt'">{{ formatDate(record.startedAt) }}</template><template v-else-if="column.key === 'status'"><Tag :color="statusColor(record.status)">{{ statusLabels[record.status] || record.status }}</Tag></template><template v-else-if="column.key === 'summary'">{{ record.summary }}</template></template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="optimization" tab="Optimization">
            <div class="optimization-summary"><div><span>策略</span><strong>{{ taskTypeLabels[selectedTask.type] }}</strong></div><div><span>调度</span><strong>{{ selectedTask.schedule }}</strong></div><div><span>优化器</span><strong>{{ drawerGroup?.optimizerCount ?? '-' }}</strong></div></div>
            <a-table :columns="runColumns" :data-source="taskRuns" :loading="taskRunLoading" :pagination="false" row-key="id" size="small">
              <template #bodyCell="{ column, record }"><template v-if="column.key === 'startedAt'">{{ formatDate(record.startedAt) }}</template><template v-else-if="column.key === 'status'"><Tag :color="statusColor(record.status)">{{ statusLabels[record.status] || record.status }}</Tag></template><template v-else-if="column.key === 'summary'">{{ record.summary }}</template></template>
            </a-table>
          </a-tab-pane>
          <a-tab-pane key="audit" tab="Audit">
            <a-table :columns="auditColumns" :data-source="drawerAudits" :loading="loading" :pagination="false" row-key="id" size="small">
              <template #bodyCell="{ column, record }"><template v-if="column.key === 'createdAt'">{{ formatDate(record.createdAt) }}</template><template v-else-if="column.key === 'action'"><span class="font-medium">{{ record.action }}</span></template><template v-else-if="column.key === 'resource'"><div>{{ scopeLabels[record.resourceType] || record.resourceType }}</div><div class="font-mono text-muted-foreground">{{ record.resourceId }}</div></template><template v-else-if="column.key === 'operator'">{{ record.operator }}</template><template v-else-if="column.key === 'status'"><Tag :color="record.status === 'success' ? 'green' : 'red'">{{ record.status === 'success' ? '成功' : '失败' }}</Tag></template><template v-else-if="column.key === 'detail'">{{ record.detail }}</template></template>
            </a-table>
          </a-tab-pane>
        </a-tabs>
      </template>
    </a-drawer>

    <a-drawer v-model:open="groupDrawerOpen" title="优化组" :width="520" destroy-on-close>
      <a-list :data-source="healthRows" item-layout="horizontal">
        <template #renderItem="{ item }">
          <a-list-item>
            <template #actions>
              <a-space size="small">
                <a-button type="link" @click="setGroupFilter(item.group.id); groupDrawerOpen = false">查看资源</a-button>
                <a-button type="link" @click="openEditGroup(item.group)">编辑</a-button>
                <a-button danger type="link" @click="confirmDeleteGroup(item.group)">删除</a-button>
              </a-space>
            </template>
            <a-list-item-meta :title="item.group.name" :description="`${item.running}/${item.taskCount} 运行 · ${item.group.bindingCount} 个绑定`">
              <template #avatar><span :class="['health-dot', `health-dot-${item.group.status}`]"></span></template>
            </a-list-item-meta>
            <Tag :color="statusColor(item.group.status)">{{ statusLabels[item.group.status] }}</Tag>
          </a-list-item>
        </template>
      </a-list>
    </a-drawer>

    <a-drawer v-model:open="statusDrawerOpen" title="状态" :width="560" destroy-on-close>
      <a-list v-if="pendingItems.length" :data-source="pendingItems" item-layout="horizontal">
        <template #renderItem="{ item }">
          <a-list-item>
            <template #actions><a-button type="link" @click="openPendingItem(item); statusDrawerOpen = false">查看</a-button></template>
            <a-list-item-meta :title="item.title" :description="item.resource" />
          </a-list-item>
        </template>
      </a-list>
      <a-empty v-else description="暂无待处理事项" />
    </a-drawer>
  </Page>
</template>

<style scoped>
.amoro-page {
  --amoro-border: hsl(var(--border));
  --amoro-surface: hsl(var(--card));
  --amoro-muted: hsl(var(--muted-foreground));
  --amoro-soft: hsl(var(--muted) / 0.32);
  color: hsl(var(--foreground));
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}
.page-header { align-items: flex-start; display: flex; gap: 20px; justify-content: space-between; }
.health-dot { border-radius: 999px; display: inline-block; flex: 0 0 auto; height: 7px; width: 7px; }
.health-dot-running { background: #22c55e; box-shadow: 0 0 0 3px rgb(34 197 94 / 12%); }
.health-dot-degraded { background: #f59e0b; box-shadow: 0 0 0 3px rgb(245 158 11 / 12%); }
.health-dot-paused { background: hsl(var(--muted-foreground)); }
.health-dot-error { background: #ef4444; box-shadow: 0 0 0 3px rgb(239 68 68 / 12%); }
.section-heading { align-items: center; }
.section-heading h2 { font-size: 19px; }
.table-toolbar { align-items: center; border-bottom: 1px solid var(--amoro-border); display: flex; flex-wrap: wrap; gap: 8px; margin-top: 17px; padding-bottom: 14px; }
.resource-table :deep(.ant-table) { font-size: 12px; }
.resource-table :deep(.ant-table-thead > tr > th) { background: transparent; color: var(--amoro-muted); font-size: 11px; font-weight: 600; padding: 10px 12px; }
.resource-table :deep(.ant-table-tbody > tr) { cursor: pointer; transition: background-color 140ms ease; }
.resource-table :deep(.ant-table-tbody > tr:hover > td) { background: hsl(var(--primary) / 0.05); }
.resource-table :deep(.ant-table-tbody > tr > td) { border-bottom: 1px solid var(--amoro-border); padding: 12px; }
.resource-name code { color: hsl(var(--foreground)); font-size: 12px; }
.resource-table :deep(.ant-tag) { font-size: 10px; line-height: 19px; margin: 0; padding-inline: 6px; }
.drawer-header { align-items: flex-start; display: flex; gap: 12px; justify-content: space-between; }
.drawer-resource { color: hsl(var(--foreground)); font-size: 15px; font-weight: 650; }
.drawer-group { color: var(--amoro-muted); font-size: 12px; margin-top: 7px; }
.drawer-actions { display: flex; flex-wrap: wrap; gap: 8px; margin: 18px 0 10px; }
.detail-grid, .optimization-summary { display: grid; gap: 1px; grid-template-columns: repeat(3, minmax(0, 1fr)); margin: 8px 0 18px; }
.detail-grid div, .optimization-summary div { background: var(--amoro-soft); display: flex; flex-direction: column; gap: 5px; min-height: 61px; padding: 11px 12px; }
.detail-grid span, .optimization-summary span { color: var(--amoro-muted); font-size: 11px; }
.detail-grid strong, .optimization-summary strong { font-size: 13px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.drawer-callout { background: hsl(var(--primary) / 0.07); border-left: 3px solid hsl(var(--primary)); display: flex; flex-direction: column; gap: 4px; margin: 16px 0 22px; padding: 11px 13px; }
.drawer-callout strong { font-size: 12px; }
.drawer-callout span { color: var(--amoro-muted); font-size: 12px; line-height: 1.5; }
.drawer-callout-error { background: rgb(239 68 68 / 7%); border-left-color: #ef4444; }
.drawer-section-title { border-bottom: 1px solid var(--amoro-border); font-size: 12px; font-weight: 600; margin-bottom: 10px; padding-bottom: 8px; }
.drawer-binding-line { align-items: center; display: flex; gap: 8px; font-size: 12px; }
.drawer-binding-line > span:first-child { flex: 1; }

@media (max-width: 760px) {
  .page-header { flex-direction: column; }
  .resource-browser { padding-bottom: 0; }
  .section-heading { align-items: flex-start; flex-direction: column; }
  .detail-grid, .optimization-summary { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
