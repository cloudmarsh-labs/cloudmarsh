<script lang="ts" setup>
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { Page } from '@vben/common-ui';

import JobAccelerationForm from './job-acceleration-form.vue';
import JobDorisForm from './job-doris-form.vue';
import JobCdcYamlForm from './job-cdc-yaml-form.vue';
import JobSqlForm from './job-sql-form.vue';
import { patchFlinkDeploymentComponentMetrics } from './utils/flinkComponentMetrics';
import JobConfigPanel from './job-config-panel.vue';
import {
  NEW_JOB_RESOURCE_DEFAULTS,
  resourceValuesForCreate,
} from './utils/jobResourceDefaults';

import { authState } from '#/auth';

import { Button, Card, Checkbox, Modal, Space, Tag, message } from 'ant-design-vue';

import {
  api,
  type CreateJobPayload,
  type LakehouseSource,
  type JobRunStatus,
  type SyncJob,
  type SyncMode,
  type UsableSourceTable,
  type LakehouseCatalogTable,
  type LakehouseTableStructure,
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
const sourceTables = ref<UsableSourceTable[]>([]);
const sourceTablesLoading = ref(false);
const metricsTogglingJobId = ref('');
const hasLoadedJobs = ref(false);
const createOpen = ref(false);
const createLoading = ref(false);
const createError = ref('');
const actionLoading = reactive<Record<string, boolean>>({});
const batchMode = ref(false);
const selectedJobIds = ref<string[]>([]);
const cloneOpen = ref(false);
const cloneSource = ref<SyncJob | null>(null);
const cloneName = ref('');
const cloneOptions = reactive({ copySqlOverride: true, copyFlinkDeploymentOverride: true, copyCronJobOverride: true });
const createKind = ref<'picker' | 'sql_sync' | 'cdc_yaml' | 'acceleration' | 'doris_sync'>('picker');
const catalogTables = ref<LakehouseCatalogTable[]>([]);
const catalogLoading = ref(false);
const tableStructure = ref<LakehouseTableStructure | null>(null);
const createForm = reactive({
  name: '',
  sourceId: '',
  sourceDatabase: '',
  sourceTableId: '',
  targetSourceId: '__lakehouse__',
  targetCatalog: 'lakehouse',
  targetDatabase: '',
  targetTable: '',
  syncMode: 'overwrite' as SyncMode,
  scheduleEnabled: false,
  cron: '0 0 * * *',
  ...NEW_JOB_RESOURCE_DEFAULTS,
  taskManagerReplicas: 1,
  parallelism: 1,
  componentMetricsEnabled: false,
  incrementalEnabled: false,
  incrementalConditions: [] as Array<{ field: string; logic: 'AND' | 'OR' }>,
  sqlMode: 'template' as 'custom' | 'template',
  sqlOverride: '',
  captureScope: 'table' as 'database' | 'table',
  routeMode: 'same-name',
  sourceTableIds: [] as string[],
  tableTransforms: [] as any[],
  cdcStartupMode: 'initial',
  cdcStartupTimestamp: '',
  cdcStartupOffsetFile: '',
  cdcStartupOffsetPos: '',
  cdcServerId: '',
  cdcServerTimeZone: 'Asia/Shanghai',
  cdcSchemaEvolution: 'lenient',
  cdcIcebergVersion: '2',
});
const accelerationForm = reactive({
  name: '',
  sourceCatalog: 'lakehouse',
  sourceDatabase: '',
  sourceTable: '',
  targetSourceId: '',
  transferMode: 'full' as 'full' | 'incremental',
  cursorFields: [] as string[],
  parallelism: 1,
  taskManagerReplicas: 1,
});
const createCdcSourceIsMongo = computed(
  () => sources.value.find((source) => source.id === createForm.sourceId)?.type === 'mongodb',
);
function selectedSource() {
  return sources.value.find((source) => source.id === createForm.sourceId);
}

function selectedTable() {
  return sourceTables.value.find((table) => table.id === createForm.sourceTableId);
}

async function loadCreateSources() {
  try {
    sources.value = (await api.getUsableSources()) as typeof sources.value;
    const allowedIds = createKind.value === 'cdc_yaml' ? cdcSourceOptions.value.map((option) => option.value) : sources.value.map((source) => source.id);
    if (!allowedIds.includes(createForm.sourceId)) createForm.sourceId = allowedIds[0] ?? '';
  } catch (cause) {
    createError.value = cause instanceof Error ? cause.message : '数据源加载失败';
  }
}

async function loadCatalogTables() {
  catalogLoading.value = true;
  try {
    catalogTables.value = await api.getLakehouseCatalogTables();
    if (!accelerationForm.targetSourceId) accelerationForm.targetSourceId = accelerationTargetOptions.value[0]?.value ?? '';
    const first = catalogTables.value[0];
    if (first && !accelerationForm.sourceDatabase) {
      accelerationForm.sourceCatalog = first.catalog;
      accelerationForm.sourceDatabase = first.database;
      accelerationForm.sourceTable = first.table;
    }
    await loadAccelerationStructure();
  } catch (cause) {
    createError.value = cause instanceof Error ? cause.message : '湖仓表目录加载失败';
  } finally {
    catalogLoading.value = false;
  }
}

async function loadAccelerationStructure() {
  if (!accelerationForm.sourceDatabase || !accelerationForm.sourceTable) {
    tableStructure.value = null;
    return;
  }
  try {
    tableStructure.value = await api.getLakehouseTableStructure(accelerationForm.sourceCatalog, accelerationForm.sourceDatabase, accelerationForm.sourceTable);
    if (accelerationForm.transferMode === 'incremental' && accelerationForm.cursorFields.length === 0) {
      accelerationForm.cursorFields = tableStructure.value.fields.filter((field) => !field.nullable).map((field) => field.name).slice(0, 1);
    }
  } catch (cause) {
    tableStructure.value = null;
    createError.value = cause instanceof Error ? cause.message : '湖仓表结构加载失败';
  }
}

async function loadCreateTables() {
  sourceTables.value = [];
  createForm.sourceTableId = '';
  if (!createForm.sourceId) return;
  sourceTablesLoading.value = true;
  try {
    sourceTables.value = await api.getUsableSourceTables(createForm.sourceId);
    const first = sourceTables.value[0];
    if (first) {
      createForm.sourceTableId = first.id;
      createForm.targetDatabase = first.databaseName;
      createForm.targetTable = first.tableName;
      if (createKind.value === 'cdc_yaml' && !createForm.sourceTableIds.length) {
        createForm.sourceTableIds = [first.id];
      }
      createForm.sourceDatabase = first.databaseName;
    }
  } catch (cause) {
    createError.value = cause instanceof Error ? cause.message : '源表加载失败';
  } finally {
    sourceTablesLoading.value = false;
  }
}

function openCreate() {
  createError.value = '';
  createForm.name = '';
  createForm.targetSourceId = '__lakehouse__';
  createForm.targetCatalog = 'lakehouse';
  createForm.targetDatabase = '';
  createForm.targetTable = '';
  createForm.syncMode = 'overwrite';
  createForm.scheduleEnabled = false;
  createForm.cron = '0 0 * * *';
  Object.assign(createForm, resourceValuesForCreate());
  createForm.taskManagerReplicas = 1;
  createForm.parallelism = 1;
  createForm.componentMetricsEnabled = false;
  createForm.incrementalEnabled = false;
  createForm.incrementalConditions = [];
  createForm.sqlMode = 'template';
  createForm.sqlOverride = '';
  createForm.captureScope = 'table';
  createForm.sourceTableIds = [];
  createForm.tableTransforms = [];
  createForm.cdcStartupMode = 'initial';
  createForm.cdcStartupTimestamp = '';
  createForm.cdcStartupOffsetFile = '';
  createForm.cdcStartupOffsetPos = '';
  createForm.cdcServerId = '';
  createForm.cdcServerTimeZone = 'Asia/Shanghai';
  createForm.cdcSchemaEvolution = 'lenient';
  createForm.cdcIcebergVersion = '2';
  createKind.value = 'picker';
  Object.assign(accelerationForm, { name: '', sourceCatalog: 'lakehouse', sourceDatabase: '', sourceTable: '', targetSourceId: '', transferMode: 'full', cursorFields: [], parallelism: 1, taskManagerReplicas: 1 });
  catalogTables.value = [];
  tableStructure.value = null;
  createOpen.value = true;
  if (!sources.value.length) void loadCreateSources();
  else void loadCreateTables();
}

function selectCreateKind(kind: Exclude<typeof createKind.value, 'picker'>) {
  createKind.value = kind;
  createError.value = '';
  if (kind === 'doris_sync') return;
  if (kind === 'acceleration') {
    void loadCatalogTables();
    return;
  }
  if (kind === 'cdc_yaml') {
    const first = cdcSourceOptions.value[0];
    createForm.sourceId = first?.value ?? '';
    createForm.syncMode = 'cdc';
    createForm.scheduleEnabled = false;
  }
  void loadCreateTables();
}

function resetCreateKind() {
  if (!createLoading.value) createKind.value = 'picker';
}

function closeCreate() {
  if (!createLoading.value) createOpen.value = false;
}

async function handleCreateSqlSaved() {
  createOpen.value = false;
  await loadJobs(1);
}

async function handleCreateAccelerationSaved() {
  createOpen.value = false;
  await loadJobs(1);
}

async function handleCreateDorisSaved() {
  createOpen.value = false;
  await loadJobs(1);
}

async function handleCreateCdcSaved() {
  createOpen.value = false;
  await loadJobs(1);
}
async function submitCreate() {
  if (createKind.value === 'picker') return;
  if (createKind.value === 'acceleration') {
    if (!accelerationForm.targetSourceId || !accelerationForm.sourceDatabase || !accelerationForm.sourceTable) {
      createError.value = '请补全湖仓表、ClickHouse 目标和任务名';
      return;
    }
    createLoading.value = true;
    createError.value = '';
    try {
      await api.createJob({
        jobType: 'acceleration',
        name: accelerationForm.name.trim() || `${accelerationForm.sourceTable}-加速`,
        sourceId: '__lakehouse__',
        sourceTableId: '',
        sourceCatalog: accelerationForm.sourceCatalog,
        sourceDatabase: accelerationForm.sourceDatabase,
        sourceTable: accelerationForm.sourceTable,
        targetSourceId: accelerationForm.targetSourceId,
        targetCatalog: '',
        targetDatabase: accelerationForm.sourceDatabase,
        targetTable: accelerationForm.sourceTable,
        syncMode: accelerationForm.transferMode === 'incremental' ? 'incremental' : 'overwrite',
        sqlMode: 'template',
        schedule: { enabled: false, cron: '' },
        resources: resourceValuesForCreate({
          taskManagerReplicas: Math.max(1, Number(accelerationForm.taskManagerReplicas) || 1),
          parallelism: Math.max(1, Number(accelerationForm.parallelism) || 1),
        }),
        incremental: accelerationForm.transferMode === 'incremental' ? { enabled: true, conditions: accelerationForm.cursorFields.map((field) => ({ field })) } : { enabled: false, conditions: [] },
      });
      message.success('数据加速任务已创建');
      createOpen.value = false;
      await loadJobs(1);
    } catch (cause) {
      createError.value = cause instanceof Error ? cause.message : '创建数据加速任务失败';
    } finally {
      createLoading.value = false;
    }
    return;
  }
  const table = selectedTable();
  const source = selectedSource();
  const cdcDatabaseScope =
    createKind.value === 'cdc_yaml' && createForm.captureScope === 'database';
  if (!source || !createForm.name.trim() || (createKind.value === 'cdc_yaml' ? !createForm.sourceDatabase : !table)) {
    createError.value = createKind.value === 'cdc_yaml' ? '请补全任务名、同步源和源库' : '请补全任务名、同步源和源表';
    return;
  }
  if (createKind.value === 'cdc_yaml' && !cdcDatabaseScope && !createForm.sourceTableIds.length) {
    createError.value = '请选择至少一张源表';
    return;
  }
  const cdcNeedsTargetTable =
    createKind.value === 'cdc_yaml' &&
    createForm.captureScope === 'table' &&
    createForm.sourceTableIds.length === 1;
  if (!createForm.targetDatabase.trim() || (createKind.value !== 'cdc_yaml' && !createForm.targetTable.trim()) || (cdcNeedsTargetTable && !createForm.targetTable.trim())) {
    createError.value = '请补全目标库和目标表';
    return;
  }
  if (createForm.syncMode !== 'cdc' && createForm.scheduleEnabled && !createForm.cron.trim()) {
    createError.value = '启用调度后请输入 Cron 表达式';
    return;
  }
  if (
    (createKind.value === 'cdc_yaml' || createForm.syncMode === 'cdc') &&
    createForm.cdcStartupMode === 'timestamp' &&
    !createForm.cdcStartupTimestamp
  ) {
    createError.value = 'CDC 按时间点启动时必须选择开始消费时间';
    return;
  }
  if (
    !createCdcSourceIsMongo.value &&
    createForm.cdcStartupMode === 'specific-offset' &&
    (!createForm.cdcStartupOffsetFile.trim() || !createForm.cdcStartupOffsetPos.trim())
  ) {
    createError.value = 'CDC 指定 binlog 位点时必须填写 binlog 文件和 pos';
    return;
  }
  createLoading.value = true;
  createError.value = '';
  const payload: CreateJobPayload = {
    jobType: createKind.value === 'cdc_yaml' ? 'cdc_yaml' : 'sql_sync',
    name: createForm.name.trim(),
    sourceId: source.id,
    sourceTableId: cdcDatabaseScope ? '' : (table?.id ?? createForm.sourceTableIds[0] ?? ''),
    sourceCatalog: source.type,
    sourceDatabase: createForm.sourceDatabase || table?.databaseName || '',
    sourceTable: cdcDatabaseScope ? '*' : (table?.tableName ?? ''),
    targetSourceId: createForm.targetSourceId,
    targetCatalog: createForm.targetSourceId === '__lakehouse__' ? (createForm.targetCatalog.trim() || 'lakehouse') : '',
    targetDatabase: createForm.targetDatabase.trim(),
    targetTable:
      createKind.value === 'cdc_yaml'
        ? cdcNeedsTargetTable
          ? createForm.targetTable.trim()
          : '*'
        : createForm.targetTable.trim(),
    syncMode: createKind.value === 'cdc_yaml' ? 'cdc' : createForm.syncMode,
    sqlMode: createForm.sqlMode,
    sqlOverride: createForm.sqlMode === 'custom' ? createForm.sqlOverride : '',
    schedule: {
      enabled: createForm.syncMode !== 'cdc' && createForm.scheduleEnabled,
      cron: createForm.syncMode !== 'cdc' && createForm.scheduleEnabled ? createForm.cron.trim() : '',
    },
    resources: {
      ...resourceValuesForCreate({
        jobManagerCpu: createForm.jobManagerCpu.trim(),
        jobManagerMemory: createForm.jobManagerMemory.trim(),
        taskManagerCpu: createForm.taskManagerCpu.trim(),
        taskManagerMemory: createForm.taskManagerMemory.trim(),
      }),
      taskManagerReplicas: Math.max(1, Number(createForm.taskManagerReplicas) || 1),
      parallelism: Math.max(1, Number(createForm.parallelism) || 1),
    },
    componentMetricsEnabled: createForm.componentMetricsEnabled,
    incremental: {
      conditions: createForm.incrementalConditions
        .filter((item) => item.field.trim())
        .map((item) => ({ field: item.field.trim(), logic: item.logic })),
      enabled: createForm.incrementalEnabled && createForm.syncMode !== 'overwrite',
    },
    cdc: {
      enabled: createKind.value === 'cdc_yaml' || createForm.syncMode === 'cdc',
      serverId: createForm.cdcServerId.trim(),
      serverTimeZone: createForm.cdcServerTimeZone.trim() || 'Asia/Shanghai',
      startupMode: createForm.cdcStartupMode,
      startupOffsetFile: createForm.cdcStartupOffsetFile.trim(),
      startupOffsetPos: createForm.cdcStartupOffsetPos.trim(),
      startupTimestampMillis: createForm.cdcStartupTimestamp,
      upgradeMode: 'savepoint',
    },
    cdcYaml: createKind.value === 'cdc_yaml' ? { captureScope: createForm.captureScope, sourceTableIds: createForm.captureScope === 'database' ? [] : createForm.sourceTableIds, targetCatalog: createForm.targetCatalog || 'lakehouse', targetDatabase: createForm.targetDatabase, targetTable: cdcNeedsTargetTable ? createForm.targetTable.trim() : '', routeMode: cdcNeedsTargetTable ? createForm.routeMode : 'same-name', startupMode: createForm.cdcStartupMode, schemaEvolution: createForm.cdcSchemaEvolution, icebergFormatVersion: createForm.cdcIcebergVersion, tableTransforms: createForm.tableTransforms } : undefined,
  };
  try {
    await api.createJob(payload);
    message.success('任务已创建');
    createOpen.value = false;
    await loadJobs(1);
  } catch (cause) {
    createError.value = cause instanceof Error ? cause.message : '创建任务失败';
  } finally {
    createLoading.value = false;
  }
}

watch(() => createForm.sourceId, () => {
  if (createOpen.value) void loadCreateTables();
});

watch(() => createForm.syncMode, (mode) => {
  if (mode === 'cdc') createForm.scheduleEnabled = false;
});

watch(() => createForm.sqlMode, (mode) => {
  if (mode !== 'custom' || createForm.sqlOverride.trim()) return;
  const table = selectedTable();
  const source = selectedSource();
  if (!table || !source) return;
  createForm.sqlOverride = `INSERT INTO ${createForm.targetCatalog || 'lakehouse'}.${createForm.targetDatabase || table.databaseName}.${createForm.targetTable || table.tableName}\nSELECT *\nFROM ${source.type || 'source'}.${table.databaseName}.${table.tableName};\n`;
});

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
const cdcSourceOptions = computed(() =>
  sources.value
    .filter((source) => source.type === 'mysql' || source.type === 'mongodb')
    .map((source) => ({ label: `${source.name}（${source.type}）`, value: source.id })),
);
const accelerationTargetOptions = computed(() =>
  sources.value
    .filter((source) => source.type === 'clickhouse')
    .map((source) => ({ label: `${source.name}（ClickHouse）`, value: source.id })),
);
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
  if (job.jobType === 'doris_sync') return 'Doris 同步';
  if (job.jobType === 'acceleration') return '数据加速';
  if (job.jobType === 'cdc_yaml') return 'CDC YAML';
  return { cdc: 'CDC 实时', incremental: '增量', overwrite: '全量' }[job.syncMode] ?? job.syncMode;
}

function modeColor(job: SyncJob) {
  if (job.jobType === 'acceleration') return 'gold';
  if (job.jobType === 'doris_sync') return 'purple';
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
      :confirm-loading="createLoading"
      :open="createOpen"
      :footer="createKind === 'picker' ? undefined : null"
      :title="createKind === 'picker' ? '新建任务' : createKind === 'cdc_yaml' ? '新建 CDC YAML 任务' : createKind === 'acceleration' ? '新建数据加速任务' : createKind === 'doris_sync' ? '新建 Doris 同步任务' : '新建同步任务'"
      :body-style="{ maxHeight: '68vh', overflowY: 'auto' }"
      centered
      :width="720"
      @cancel="closeCreate"
      @ok="submitCreate"
    >
      <a-alert v-if="createError" :message="createError" class="mb-4" show-icon type="error" />
      <div v-if="createKind === 'picker'" class="grid grid-cols-1 gap-4 md:grid-cols-4">
        <a-card hoverable class="cursor-pointer" @click="selectCreateKind('sql_sync')"><template #title>SQL 加工任务</template><div class="text-sm text-muted-foreground">批入湖、跑批和常规建模任务</div></a-card>
        <a-card hoverable class="cursor-pointer" @click="selectCreateKind('cdc_yaml')"><template #title>CDC YAML 任务</template><div class="text-sm text-muted-foreground">MySQL / MongoDB 实时同步到湖仓</div></a-card>
        <a-card hoverable class="cursor-pointer" @click="selectCreateKind('acceleration')"><template #title>数据加速任务</template><div class="text-sm text-muted-foreground">湖仓表同步到 ClickHouse</div></a-card>
        <a-card hoverable class="cursor-pointer" @click="selectCreateKind('doris_sync')"><template #title>Doris 同步任务</template><div class="text-sm text-muted-foreground">湖仓表按配置周期写入 Doris</div></a-card>
      </div>


      <JobDorisForm
        v-if="createKind === 'doris_sync'"
        mode="create"
        show-back
        @back="resetCreateKind"
        @cancel="closeCreate"
        @saved="handleCreateDorisSaved"
      />
      <JobAccelerationForm
        v-else-if="createKind === 'acceleration'"
        mode="create"
        show-back
        @back="resetCreateKind"
        @cancel="closeCreate"
        @saved="handleCreateAccelerationSaved"
      />

      <JobCdcYamlForm
        v-else-if="createKind === 'cdc_yaml'"
        mode="create"
        show-back
        @back="resetCreateKind"
        @cancel="closeCreate"
        @saved="handleCreateCdcSaved"
      />

      <JobSqlForm
        v-else-if="createKind === 'sql_sync'"
        mode="create"
        show-back
        @back="resetCreateKind"
        @cancel="closeCreate"
        @saved="handleCreateSqlSaved"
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
