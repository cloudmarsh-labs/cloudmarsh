<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { Page } from '@vben/common-ui';

import JobAccelerationForm from './job-acceleration-form.vue';
import JobCdcYamlForm from './job-cdc-yaml-form.vue';
import JobSqlForm from './job-sql-form.vue';
import {
  isCdcSourceType,
  isKafkaSourceType,
  isPostgresSourceType,
  sourceAllowedForEntry,
  type JobCreationPurpose,
} from './utils/jobCreation';
import { patchFlinkDeploymentComponentMetrics } from './utils/flinkComponentMetrics';
import JobConfigPanel from './job-config-panel.vue';

import { authState } from '#/auth';

import { Button, Card, Checkbox, Modal, Space, Tag, message } from 'ant-design-vue';

import {
  api,
  type LakehouseSource,
  type JobRunStatus,
  type SyncJob,
  type SyncMode,
} from '#/lakehouse-api';

const router = useRouter();
const configOpen = ref(false);
const configJobId = ref('');
const loading = ref(false);
const error = ref('');
const jobs = ref<SyncJob[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const search = ref('');
const syncMode = ref<SyncMode | undefined>();
const lastRunStatus = ref<JobRunStatus | undefined>();
const sources = ref<LakehouseSource[]>([]);
const metricsTogglingJobId = ref('');
const hasLoadedJobs = ref(false);
const createOpen = ref(false);
const createError = ref('');
const createSourcesLoading = ref(false);
const actionLoading = reactive<Record<string, boolean>>({});
const batchMode = ref(false);
const selectedJobIds = ref<string[]>([]);
const cloneOpen = ref(false);
const cloneSource = ref<SyncJob | null>(null);
const cloneName = ref('');
const cloneOptions = reactive({ copySqlOverride: true, copyFlinkDeploymentOverride: true, copyCronJobOverride: true });
type CreateEntry = 'acceleration' | 'sql' | 'sync';
type SyncKind = 'batch' | 'stream';
type CreateStep = 'entry' | 'source' | 'sync-kind';
const createStep = ref<CreateStep>('entry');
const createEntry = ref<CreateEntry>('sync');
const syncKind = ref<SyncKind>('batch');
const createKind = ref<'picker' | 'sql_sync' | 'cdc_yaml' | 'acceleration'>('picker');
const createPurpose = ref<JobCreationPurpose | undefined>();
const createSourceId = ref<string>();

async function loadCreateSources() {
  if (createSourcesLoading.value) return;
  createSourcesLoading.value = true;
  createError.value = '';
  try {
    sources.value = await api.getUsableSources();
    if (
      createSourceId.value &&
      !sourceStepOptions.value.some((option) => option.value === createSourceId.value)
    ) {
      createSourceId.value = undefined;
    }
  } catch (cause) {
    createError.value = cause instanceof Error ? cause.message : '数据源加载失败';
  } finally {
    createSourcesLoading.value = false;
  }
}

function openCreate() {
  createOpen.value = true;
  resetCreateFlow();
  if (!sources.value.length) void loadCreateSources();
}

function resetCreateFlow() {
  createStep.value = 'entry';
  createEntry.value = 'sync';
  syncKind.value = 'batch';
  createSourceId.value = undefined;
  createPurpose.value = undefined;
  createError.value = '';
  createKind.value = 'picker';
}

function chooseEntry(entry: CreateEntry) {
  createEntry.value = entry;
  createSourceId.value = undefined;
  createPurpose.value = undefined;
  createError.value = '';
  createKind.value = 'picker';
  if (entry === 'acceleration') {
    createKind.value = 'acceleration';
    return;
  }
  if (entry === 'sql') {
    createStep.value = 'source';
    return;
  }
  createStep.value = 'sync-kind';
}

function chooseSyncKind(kind: SyncKind) {
  syncKind.value = kind;
  createSourceId.value = undefined;
  createPurpose.value = undefined;
  createError.value = '';
  createKind.value = 'picker';
  createStep.value = 'source';
}

function stepBack() {
  createError.value = '';
  createSourceId.value = undefined;
  createPurpose.value = undefined;
  createKind.value = 'picker';
  if (createStep.value === 'source' && createEntry.value !== 'sql') {
    createStep.value = 'sync-kind';
    return;
  }
  resetCreateFlow();
}

function confirmCreateSource() {
  createError.value = '';
  if (!createSourceId.value) {
    createError.value = '请选择同步源';
    return;
  }
  if (createEntry.value === 'sql') {
    createPurpose.value = 'sql';
    createKind.value = 'sql_sync';
    return;
  }
  if (syncKind.value === 'batch') {
    createPurpose.value = 'batch';
    createKind.value = 'sql_sync';
    return;
  }
  const source = sources.value.find((item) => item.id === createSourceId.value);
  if (!source) {
    createSourceId.value = undefined;
    createError.value = '所选数据源已不可用，请重新选择';
    return;
  }
  if (isKafkaSourceType(source.type)) {
    createPurpose.value = 'kafka';
    createKind.value = 'sql_sync';
    return;
  }
  if (isCdcSourceType(source.type)) {
    createPurpose.value = 'cdc';
    createKind.value = 'cdc_yaml';
    return;
  }
  createError.value = '当前数据源暂不支持流式同步';
}

function backFromCreateForm() {
  if (createKind.value === 'acceleration') {
    resetCreateFlow();
    return;
  }
  createError.value = '';
  createPurpose.value = undefined;
  createKind.value = 'picker';
  createStep.value = 'source';
}

function closeCreate() {
  createOpen.value = false;
  resetCreateFlow();
}

async function handleCreateSaved() {
  closeCreate();
  await loadJobs(1);
}

onMounted(() => {
  void loadJobs();
  void loadCreateSources();
});

const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)));
const hasFilters = computed(
  () => Boolean(search.value.trim() || syncMode.value || lastRunStatus.value),
);
const emptyDescription = computed(() => {
  const tenant = authState.currentTenantName || '当前空间';
  return hasFilters.value
    ? `空间“${tenant}”没有符合筛选条件的同步任务`
    : `空间“${tenant}”还没有同步任务`;
});
const sourceTypeLabels: Record<string, string> = {
  mysql: 'MySQL',
  postgresql: 'PostgreSQL',
  mongodb: 'MongoDB',
  kafka: 'Kafka',
  clickhouse: 'ClickHouse',
  excel: 'Excel',
};

function createSourceTypeLabel(type?: string) {
  const normalized = String(type ?? '').toLowerCase();
  if (isKafkaSourceType(normalized)) return 'Kafka';
  if (isPostgresSourceType(normalized)) return 'PostgreSQL';
  return sourceTypeLabels[normalized] ?? type ?? '';
}

const sourceStepOptions = computed(() => {
  if (createEntry.value === 'sql' && createStep.value === 'source') {
    return [
      { label: '平台湖仓 lakehouse', value: '__lakehouse__' },
      ...sources.value.map((source) => ({
        label: `${source.name}（${createSourceTypeLabel(source.type)}）`,
        value: source.id,
      })),
    ];
  }
  const stream = createEntry.value === 'sync' && syncKind.value === 'stream';
  const entry = stream ? 'cdc' : 'batch';
  return sources.value
    .filter((source) =>
      stream
        ? sourceAllowedForEntry('kafka', source.type) ||
          sourceAllowedForEntry('cdc', source.type)
        : sourceAllowedForEntry(entry, source.type),
    )
    .map((source) => ({
      label: `${source.name}（${createSourceTypeLabel(source.type)}）`,
      value: source.id,
    }));
});

const createTitle = computed(() => {
  if (createKind.value === 'acceleration') return '新建数据加速任务';
  if (createPurpose.value === 'batch') return '新建批同步任务';
  if (createPurpose.value === 'sql') return '新建 SQL 加工任务';
  if (createPurpose.value === 'kafka' || createPurpose.value === 'cdc') {
    return '新建流式同步任务';
  }
  if (createStep.value === 'sync-kind') return '数据同步 · 选择同步方式';
  if (createStep.value === 'source') {
    if (createEntry.value === 'sql') return 'SQL 加工 · 选择同步源';
    if (createEntry.value === 'sync' && syncKind.value === 'batch') {
      return '批同步 · 选择同步源';
    }
    return '流式同步 · 选择同步源';
  }
  return '新建任务';
});

const sourceStepPlaceholder = computed(() => {
  if (createEntry.value === 'sql') return '请选择同步源';
  if (createEntry.value === 'sync' && syncKind.value === 'batch') {
    return '请选择 MySQL / PostgreSQL 数据源';
  }
  return '请选择 Kafka / MySQL / MongoDB 数据源';
});
const columns = [
  { title: '任务名', key: 'name', width: 280 },
  { title: '目标表', key: 'target', width: 240 },
  { title: '目标源', key: 'targetSource', width: 104 },
  { title: '模式', key: 'syncMode', width: 104 },
  { title: '调度', key: 'schedule', width: 132 },
  { title: '状态', key: 'status', width: 92 },
  { title: '组件监控', key: 'componentMetrics', width: 100 },
  { title: '最近运行', key: 'lastRun', width: 104 },
  { title: '更新时间', key: 'updatedAt', width: 136 },
  { title: '操作', key: 'actions', width: 292, fixed: 'right' as const },
];
const rowSelection = computed(() =>
  batchMode.value
    ? {
        selectedRowKeys: selectedJobIds.value,
        onChange: (keys: (string | number)[]) => {
          selectedJobIds.value = keys.map(String);
        },
      }
    : undefined,
);

function jobRow(record: SyncJob) {
  return {
    class: batchMode.value ? '' : 'cursor-pointer',
    onClick: () => {
      if (batchMode.value) {
        selectedJobIds.value = selectedJobIds.value.includes(record.id)
          ? selectedJobIds.value.filter((id) => id !== record.id)
          : [...selectedJobIds.value, record.id];
        return;
      }
      void router.push(`/lakehouse/jobs/${record.id}`);
    },
  };
}

function targetPath(job: SyncJob) {
  return [job.targetCatalog, job.targetDatabase, job.targetTable].filter(Boolean).join('.') || '-';
}

function targetLabel(job: SyncJob) {
  if (job.targetSourceId === '__lakehouse__' || !job.targetSourceId) return '湖仓';
  return sources.value.find((source) => source.id === job.targetSourceId)?.name ?? job.targetSourceId;
}

function targetColor(job: SyncJob) {
  return job.targetSourceId === '__lakehouse__' || !job.targetSourceId ? 'blue' : 'gold';
}

function modeLabel(job: SyncJob) {
  if (job.jobType === 'acceleration') return '数据加速';
  if (job.jobType === 'cdc_yaml') return 'CDC YAML';
  return { cdc: 'CDC 实时', incremental: '增量', overwrite: '全量' }[job.syncMode] ?? job.syncMode;
}

function modeColor(job: SyncJob) {
  if (job.jobType === 'acceleration') return 'gold';
  return { cdc: 'purple', incremental: 'green', overwrite: 'blue' }[job.syncMode] ?? 'default';
}

function scheduleLabel(job: SyncJob) {
  return job.schedule?.enabled ? job.schedule.cron : '单次执行';
}

function statusLabel(status: string) {
  return { draft: '草稿', paused: '已暂停', published: '已发布' }[status] ?? status;
}

function statusColor(status: string) {
  return { draft: 'default', paused: 'orange', published: 'green' }[status] ?? 'default';
}

function runLabel(status?: JobRunStatus) {
  return status
    ? { deploying: '发布中', running: '运行中', success: '成功', failed: '失败', canceled: '已取消', offline: '已下线' }[status] ?? status
    : '暂无记录';
}

function runColor(status?: JobRunStatus) {
  const colors: Record<string, string> = { deploying: 'blue', running: 'processing', success: 'green', failed: 'red', canceled: 'default', offline: 'default' };
  return colors[status ?? ''] ?? 'default';
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-';
}

function applyFilters() {
  void loadJobs(1);
}

function clearFilters() {
  search.value = '';
  syncMode.value = undefined;
  lastRunStatus.value = undefined;
  void loadJobs(1);
}

function handlePageChange(nextPage: number, nextPageSize: number) {
  pageSize.value = nextPageSize;
  void loadJobs(nextPage);
}

function toggleBatchMode() {
  batchMode.value = !batchMode.value;
  selectedJobIds.value = [];
}

function actionKey(id: string, action: string) {
  return `${action}:${id}`;
}

async function loadJobs(targetPage = page.value) {
  loading.value = true;
  error.value = '';
  try {
    const response = await api.getJobsPage(targetPage, pageSize.value, {
      query: search.value,
      syncMode: syncMode.value,
      lastRunStatus: lastRunStatus.value,
      includeBackfillClones: true,
    });
    jobs.value = response.items;
    total.value = response.total;
    page.value = targetPage;
    hasLoadedJobs.value = true;
  } catch (cause) {
    hasLoadedJobs.value = false;
    error.value = cause instanceof Error ? cause.message : '任务列表加载失败';
  } finally {
    loading.value = false;
  }
}

async function runJobAction(job: SyncJob, action: 'release') {
  actionLoading[actionKey(job.id, action)] = true;
  try {
    await api.releaseJob(job.id);
    message.success('任务已发布');
    await loadJobs();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '操作失败');
  } finally {
    actionLoading[actionKey(job.id, action)] = false;
  }
}

async function runOfflineAction(job: SyncJob) {
  const key = actionKey(job.id, 'offline');
  actionLoading[key] = true;
  try {
    await api.deleteJobRuntime(job.id);
    message.success('任务已下线，运行资源已清理');
    await loadJobs();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '任务下线失败');
  } finally {
    actionLoading[key] = false;
  }
}

function confirmPublish(job: SyncJob) {
  const isNewVersion = job.status === 'published';
  Modal.confirm({
    title: isNewVersion ? '发布新版本' : '发布同步任务',
    content: isNewVersion
      ? `确认将任务“${job.name}”发布为新版本吗？平台会异步更新 Kubernetes 资源，历史版本会保留。`
      : `确认发布任务“${job.name}”吗？平台会异步提交 Kubernetes 资源。`,
    okText: '确认发布',
    cancelText: '取消',
    onOk: () => runJobAction(job, 'release'),
  });
}

function confirmOffline(job: SyncJob) {
  Modal.confirm({
    title: '下线任务',
    content: `确认下线任务“${job.name}”并清理 Kubernetes 运行资源吗？任务配置、历史版本和运行记录会保留。`,
    okText: '确认下线',
    okType: 'danger',
    cancelText: '取消',
    onOk: () => runOfflineAction(job),
  });
}

function runBatch() {
  if (!selectedJobIds.value.length) return;
  const ids = [...selectedJobIds.value];
  Modal.confirm({
    title: '批量发布同步任务',
    content: '确认发布选中的 ' + ids.length + ' 个同步任务吗？平台会异步提交 Kubernetes 资源。',
    okText: '确认发布',
    cancelText: '取消',
    onOk: performBatch,
  });
}

function runBatchOffline() {
  if (!selectedJobIds.value.length) return;
  const ids = [...selectedJobIds.value];
  Modal.confirm({
    title: '批量下线同步任务',
    content: `确认下线选中的 ${ids.length} 个同步任务并清理运行资源吗？任务配置会保留。`,
    okText: '确认下线',
    okType: 'danger',
    cancelText: '取消',
    onOk: () => performBatchOffline(ids),
  });
}

async function performBatch() {
  if (!selectedJobIds.value.length) return;
  const ids = [...selectedJobIds.value];
  try {
    await Promise.all(
      ids.map((id) => api.releaseJob(id)),
    );
    message.success(`已发布 ${ids.length} 个任务`);
    selectedJobIds.value = [];
    await loadJobs();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '批量操作失败');
  }
}

async function performBatchOffline(ids: string[]) {
  try {
    const results = await Promise.allSettled(ids.map((id) => api.deleteJobRuntime(id)));
    const successCount = results.filter((result) => result.status === 'fulfilled').length;
    const failedCount = results.length - successCount;
    message[failedCount ? 'warning' : 'success'](
      failedCount ? `批量下线完成：成功 ${successCount} 个，失败 ${failedCount} 个` : `已下线 ${successCount} 个任务`,
    );
    selectedJobIds.value = [];
    await loadJobs();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '批量下线失败');
  }
}

function toggleJobComponentMetrics(job: SyncJob) {
  if (job.syncMode !== 'cdc') {
    message.warning('组件监控仅适用于 CDC 任务');
    return;
  }
  const enabled = !job.componentMetricsEnabled;
  Modal.confirm({
    title: enabled ? '启用组件监控' : '关闭组件监控',
    content: enabled
      ? `将为任务“${job.name}”写入 Prometheus 指标配置（端口 9249），保存产物后会重新发布任务。是否继续？`
      : `将移除任务“${job.name}”的 Prometheus 指标配置，保存产物后会重新发布任务。是否继续？`,
    okText: enabled ? '确认启用' : '确认关闭',
    cancelText: '取消',
    async onOk() {
      metricsTogglingJobId.value = job.id;
      try {
        const preview = await api.previewJob(job.id);
        await api.updateJobArtifacts(job.id, {
          cronJobYaml: preview.cronJobYaml,
          flinkDeploymentYaml: patchFlinkDeploymentComponentMetrics(
            preview.flinkDeploymentYaml,
            enabled,
          ),
          sql: preview.sql,
          resources: preview.resources,
        });
        await api.releaseJob(job.id);
        message.success(
          enabled ? '组件监控已启用并重新发布' : '组件监控已关闭并重新发布',
        );
        await loadJobs();
      } catch (cause) {
        message.error(cause instanceof Error ? cause.message : '组件监控更新失败');
      } finally {
        metricsTogglingJobId.value = '';
      }
    },
  });
}

function handleMenuClick(event: { key: string }, job: SyncJob) {
  const key = String(event.key);
  if (key === 'monitor') void router.push({ path: `/lakehouse/jobs/${job.id}`, query: { tab: 'monitor' } });
  if (key === 'metrics') toggleJobComponentMetrics(job);
  if (key === 'offline') confirmOffline(job);
  if (key === 'clone') {
    cloneSource.value = job;
    cloneName.value = `${job.name}-副本`;
    cloneOpen.value = true;
  }
  if (key === 'delete') {
    Modal.confirm({
      content: '确认删除任务“' + job.name + '”吗？删除任务会先清理对应的 Kubernetes 运行资源（FlinkDeployment、CronJob、批 Jobs、ConfigMap），再删除任务配置、历史版本和运行记录，且无法恢复。',
      okButtonProps: { danger: true },
      cancelText: '取消',
      onOk: async () => {
        await api.deleteJob(job.id);
        message.success('任务已删除');
        await loadJobs();
      },
      title: '删除任务',
    });
  }
}

async function submitClone() {
  if (!cloneSource.value) return;
  const id = cloneSource.value.id;
  actionLoading[actionKey(id, 'clone')] = true;
  try {
    await api.cloneJob(id, {
      name: cloneName.value,
      ...cloneOptions,
    });
    message.success('任务已克隆');
    cloneOpen.value = false;
    await loadJobs();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '克隆失败');
  } finally {
    actionLoading[actionKey(id, 'clone')] = false;
  }
}

function openJobConfig(job: SyncJob) {
  configJobId.value = job.id;
  configOpen.value = true;
}

function closeJobConfig() {
  configOpen.value = false;
  configJobId.value = '';
}

function handleJobConfigSaved() {
  void loadJobs();
}

async function handleJobConfigSyncFailed(updated: SyncJob) {
  // The task record was already updated before schedule synchronization
  // failed. Refresh the row while keeping the configuration drawer open so
  // the user can see and correct the schedule, matching the legacy console.
  jobs.value = jobs.value.map((job) => (job.id === updated.id ? updated : job));
  await loadJobs();
}

</script>

<template>
  <Page title="任务管理">
    <Card :bordered="false">
      <div class="mb-3 flex items-center justify-between">
        <div class="flex items-center gap-2">
          <span class="text-base font-medium">任务列表</span>
          <span class="text-sm text-muted-foreground">{{ total }} 个任务</span>
        </div>
      </div>
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <Space wrap>
          <a-input-search
            v-model:value="search"
            allow-clear
            placeholder="搜索任务名 / Job ID / 目标表"
            style="width: 280px"
            @search="applyFilters"
          />
          <a-select
            v-model:value="syncMode"
            allow-clear
            placeholder="同步模式"
            style="width: 140px"
            @change="applyFilters"
          >
            <a-select-option value="overwrite">全量覆盖</a-select-option>
            <a-select-option value="incremental">增量同步</a-select-option>
            <a-select-option value="cdc">CDC 实时</a-select-option>
          </a-select>
          <a-select
            v-model:value="lastRunStatus"
            allow-clear
            placeholder="最近运行状态"
            style="width: 160px"
            @change="applyFilters"
          >
            <a-select-option value="running">运行中</a-select-option>
            <a-select-option value="success">成功</a-select-option>
            <a-select-option value="failed">失败</a-select-option>
            <a-select-option value="deploying">发布中</a-select-option>
            <a-select-option value="canceled">已取消</a-select-option>
            <a-select-option value="offline">已下线</a-select-option>
          </a-select>
        </Space>
        <Space>
          <Button v-if="!batchMode" @click="toggleBatchMode">批量操作</Button>
          <Button v-else @click="toggleBatchMode">退出批量</Button>
          <Button :loading="loading" @click="loadJobs()">刷新</Button>
          <Button type="primary" @click="openCreate">新建任务</Button>
        </Space>
      </div>

      <a-alert v-if="batchMode" class="mb-4" show-icon type="info" :message="`批量模式 · 已选择 ${selectedJobIds.length} 个任务`">
          <template #action>
            <Space>
              <Button size="small" :disabled="!selectedJobIds.length" @click="runBatch">发布选中</Button>
              <Button danger size="small" :disabled="!selectedJobIds.length" @click="runBatchOffline">下线选中</Button>
            </Space>
          </template>
      </a-alert>

      <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />

      <a-table
        :columns="columns"
        :data-source="jobs"
        :loading="loading"
        :pagination="false"
        :custom-row="jobRow"
        :row-selection="rowSelection"
        :scroll="{ x: 1600 }"
        row-key="id"
      >
        <template #emptyText>
          <div class="flex flex-col items-center gap-2 py-8 text-sm text-muted-foreground">
            <span>{{ loading ? '正在加载同步任务…' : error ? '同步任务暂时无法加载' : emptyDescription }}</span>
            <Space v-if="!loading">
              <Button v-if="hasFilters && !error" size="small" @click="clearFilters">清除筛选</Button>
              <Button size="small" @click="loadJobs(1)">{{ error ? '重试' : '刷新' }}</Button>
            </Space>
          </div>
        </template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <div class="min-w-0" :title="`${record.name} · ${record.id}`">
              <div class="truncate font-medium">{{ record.name }}</div>
              <div class="truncate font-mono text-xs text-muted-foreground" :title="record.id">{{ record.id }}</div>
            </div>
          </template>
          <template v-else-if="column.key === 'target'">
            <span class="font-mono text-xs">{{ targetPath(record) }}</span>
          </template>
          <template v-else-if="column.key === 'targetSource'">
            <Tag
              :color="targetColor(record)"
              class="job-table-tag"
              :title="targetLabel(record)"
            >
              {{ targetLabel(record) }}
            </Tag>
          </template>
          <template v-else-if="column.key === 'syncMode'">
            <Tag
              :color="modeColor(record)"
              class="job-table-tag"
              :title="modeLabel(record)"
            >
              {{ modeLabel(record) }}
            </Tag>
          </template>
          <template v-else-if="column.key === 'schedule'">
            <span class="text-xs">{{ scheduleLabel(record) }}</span>
          </template>
          <template v-else-if="column.key === 'status'">
            <Tag
              :color="statusColor(record.status)"
              class="job-table-tag"
              :title="statusLabel(record.status)"
            >
              {{ statusLabel(record.status) }}
            </Tag>
          </template>
          <template v-else-if="column.key === 'componentMetrics'">
            <Tag
              class="job-table-tag"
              :color="record.componentMetricsEnabled ? 'green' : 'default'"
            >
              {{ record.componentMetricsEnabled ? '已启用' : '未启用' }}
            </Tag>
          </template>
          <template v-else-if="column.key === 'lastRun'">
            <Tag
              v-if="record.lastRun"
              class="job-table-tag"
              :color="runColor(record.lastRun.status)"
              :title="runLabel(record.lastRun.status)"
            >
              {{ runLabel(record.lastRun.status) }}
            </Tag>
            <span v-else class="text-xs text-muted-foreground">暂无记录</span>
          </template>
          <template v-else-if="column.key === 'updatedAt'">
            <span class="text-xs">{{ formatDate(record.updatedAt) }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <Space :size="0" @click.stop>
              <a-button
                :loading="actionLoading[actionKey(record.id, 'release')]"
                size="small"
                type="link"
                @click="confirmPublish(record)"
              >
                发布
              </a-button>
              <a-button size="small" type="link" @click="router.push(`/lakehouse/jobs/${record.id}`)">详情</a-button>
              <a-button size="small" type="link" @click.stop="openJobConfig(record)">配置</a-button>
              <a-button size="small" type="link" @click="router.push({ path: `/lakehouse/jobs/${record.id}`, query: { tab: 'logs' } })">日志</a-button>
              <a-dropdown>
                <a-button size="small" type="link">更多</a-button>
                <template #overlay>
                  <a-menu @click="handleMenuClick($event, record)">
                    <a-menu-item key="monitor" :disabled="record.status !== 'published'">同步状态</a-menu-item>
                    <a-menu-item
                      key="offline"
                      danger
                      :disabled="record.status !== 'published' || actionLoading[actionKey(record.id, 'offline')]"
                    >
                      {{ actionLoading[actionKey(record.id, 'offline')] ? '下线中...' : '下线任务' }}
                    </a-menu-item>
                    <a-menu-item v-if="record.syncMode === 'cdc'" key="metrics" :disabled="metricsTogglingJobId === record.id">
                      {{ metricsTogglingJobId === record.id ? '更新中...' : record.componentMetricsEnabled ? '关闭组件监控' : '启用组件监控' }}
                    </a-menu-item>
                    <a-menu-item key="clone">克隆任务</a-menu-item>
                    <a-menu-item danger key="delete">删除任务</a-menu-item>
                  </a-menu>
                </template>
              </a-dropdown>
            </Space>
          </template>
        </template>
      </a-table>

      <div class="mt-4 flex flex-wrap items-center justify-between gap-3">
        <span class="text-sm text-muted-foreground">
          <template v-if="hasLoadedJobs">
            第 {{ page }} / {{ pageCount }} 页 · 共 {{ total }} 个任务 · {{ authState.currentTenantName || '当前空间' }}
          </template>
          <template v-else>任务数量暂不可用 · {{ authState.currentTenantName || '当前空间' }}</template>
        </span>
        <a-pagination
          :current="page"
          :page-size="pageSize"
          :page-size-options="['20', '50', '100']"
          :show-size-changer="true"
          :total="total"
          size="small"
          @change="handlePageChange"
          @show-size-change="handlePageChange"
        />
      </div>
    </Card>

    <a-modal
      :open="createOpen"
      :footer="null"
      :title="createTitle"
      :body-style="{ maxHeight: '68vh', overflowY: 'auto' }"
      centered
      :width="780"
      destroy-on-close
      @cancel="closeCreate"
    >
      <a-alert v-if="createError" :message="createError" class="mb-4" show-icon type="error">
        <template v-if="createStep === 'source' && !sourceStepOptions.length" #action>
          <Button size="small" @click="loadCreateSources">重试</Button>
        </template>
      </a-alert>
      <template v-if="createKind === 'picker'">
        <div v-if="createStep === 'entry'" class="grid grid-cols-1 gap-4 md:grid-cols-3">
          <a-card hoverable class="cursor-pointer" @click="chooseEntry('sync')">
            <template #title>数据同步</template>
            <div class="text-sm text-muted-foreground">按规则把数据搬到湖仓：批同步或流式同步（CDC / Kafka）。</div>
          </a-card>
          <a-card hoverable class="cursor-pointer" @click="chooseEntry('sql')">
            <template #title>SQL 加工</template>
            <div class="text-sm text-muted-foreground">选择同步源，自己定义清洗、关联、聚合和建模逻辑。</div>
          </a-card>
          <a-card hoverable class="cursor-pointer" @click="chooseEntry('acceleration')">
            <template #title>数据加速</template>
            <div class="text-sm text-muted-foreground">把已有湖仓表同步到 ClickHouse 做查询加速。</div>
          </a-card>
        </div>

        <div v-else-if="createStep === 'sync-kind'" class="grid grid-cols-1 gap-4 md:grid-cols-2">
          <a-card hoverable class="cursor-pointer" @click="chooseSyncKind('batch')">
            <template #title>批同步</template>
            <div class="text-sm text-muted-foreground">一次性、定时或按字段增量搬表，支持 MySQL / PostgreSQL 等批源。</div>
          </a-card>
          <a-card hoverable class="cursor-pointer" @click="chooseSyncKind('stream')">
            <template #title>流式同步</template>
            <div class="text-sm text-muted-foreground">持续消费数据库变更（CDC）或 Kafka 消息。</div>
          </a-card>
        </div>

        <div v-else class="space-y-4">
          <a-alert v-if="createSourcesLoading" :message="sources.length ? '正在刷新数据源' : '正在加载数据源'" show-icon type="info" />
          <a-form v-else-if="sourceStepOptions.length" layout="vertical">
            <a-form-item label="同步源">
              <a-select v-model:value="createSourceId" :options="sourceStepOptions" option-filter-prop="label" :placeholder="sourceStepPlaceholder" show-search />
            </a-form-item>
          </a-form>
          <a-empty v-else :description="createEntry === 'sql' ? '暂无可用数据源' : syncKind === 'batch' ? '暂无 MySQL 或 PostgreSQL 批同步数据源' : '暂无 Kafka、MySQL 或 MongoDB 数据源'" />
        </div>

        <div class="mt-5 flex justify-end gap-2">
          <Button @click="closeCreate">取消</Button>
          <Button v-if="createStep !== 'entry'" @click="stepBack">上一步</Button>
          <Button v-if="createStep === 'source'" :disabled="!createSourceId" type="primary" @click="confirmCreateSource">下一步</Button>
        </div>
      </template>

      <JobAccelerationForm
        v-else-if="createKind === 'acceleration'"
        mode="create"
        show-back
        @back="backFromCreateForm"
        @cancel="closeCreate"
        @saved="handleCreateSaved"
      />
      <JobCdcYamlForm
        v-else-if="createKind === 'cdc_yaml'"
        :key="`cdc-${createSourceId ?? ''}`"
        :initial-source-id="createSourceId ?? ''"
        mode="create"
        show-back
        @back="backFromCreateForm"
        @cancel="closeCreate"
        @saved="handleCreateSaved"
      />
      <JobSqlForm
        v-else-if="createKind === 'sql_sync'"
        :key="`sql-${createPurpose ?? ''}-${createSourceId ?? ''}`"
        :creation-purpose="createPurpose"
        :initial-source-id="createSourceId ?? ''"
        mode="create"
        show-back
        @back="backFromCreateForm"
        @cancel="closeCreate"
        @saved="handleCreateSaved"
      />
    </a-modal>

    <a-drawer
      v-model:open="configOpen"
      :footer="null"
      :width="1080"
      destroy-on-close
      title="配置任务与发布"
      @close="closeJobConfig"
    >
      <JobConfigPanel
        v-if="configJobId"
        :job-id="configJobId"
        @close="closeJobConfig"
        @saved="handleJobConfigSaved"
        @sync-failed="handleJobConfigSyncFailed"
      />
    </a-drawer>

    <a-modal v-model:open="cloneOpen" title="克隆同步任务" :confirm-loading="Boolean(cloneSource && actionLoading[actionKey(cloneSource.id, 'clone')])" @ok="submitClone">
      <a-form layout="vertical">
        <a-form-item label="新任务名" required><a-input v-model:value="cloneName" /></a-form-item>
        <a-form-item label="继承内容"><Space direction="vertical"><Checkbox v-model:checked="cloneOptions.copySqlOverride">SQL 产物</Checkbox><Checkbox v-model:checked="cloneOptions.copyFlinkDeploymentOverride">FlinkDeployment 产物</Checkbox><Checkbox v-model:checked="cloneOptions.copyCronJobOverride">CronJob 产物</Checkbox></Space></a-form-item>
      </a-form>
    </a-modal>
  </Page>
</template>

<style scoped>
.job-table-tag {
  display: inline-block;
  max-width: 100%;
  margin-inline-end: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: middle;
  white-space: nowrap;
}
</style>
