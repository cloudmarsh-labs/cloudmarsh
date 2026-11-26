<script lang="ts" setup>
import type { SyncJob, UsableSource, UsableSourceTable } from '#/lakehouse-api';

import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import LegacyCdcYamlForm from './components/AntCdcYamlCreateForm.vue';
import { api } from '#/lakehouse-api';
import { patchCdcYamlPreview } from '../../../legacy/utils/cdcYamlPreview';
import { readCdcYamlFormFromArtifacts } from './utils/cdcYamlFormParser';
import { readArtifactResources } from './utils/jobArtifactPreview';
import {
  NEW_JOB_RESOURCE_DEFAULTS,
  resourceFormValuesForEdit,
  resourceValuesForCreate,
} from './utils/jobResourceDefaults';

const props = defineProps<{
  job?: SyncJob | null;
  mode: 'create' | 'edit';
  saving?: boolean;
  showBack?: boolean;
  initialSourceId?: string;
}>();

const emit = defineEmits<{
  (event: 'back'): void;
  (event: 'cancel'): void;
  (event: 'change'): void;
  (event: 'saved', job: SyncJob): void;
}>();

const sources = ref<UsableSource[]>([]);
const sourceTables = ref<UsableSourceTable[]>([]);
const sourceTablesLoading = ref(false);
const tableDetails = ref<Record<string, any>>({});
const tableRuleLoadingIds = ref<string[]>([]);
const saving = ref(false);
const initialCreateSourceId = props.mode === 'create'
  ? props.initialSourceId?.trim() ?? ''
  : '';
let resolveReady!: () => void;
const ready = new Promise<void>((resolve) => {
  resolveReady = resolve;
});
// Keep an artifact edit authoritative until Vue has flushed the form update.
// This mirrors the guard in the legacy detail form and prevents the deep form
// watcher from immediately regenerating the previous pipeline.yaml.
const syncingFromArtifact = ref(false);

const form = reactive({
  name: '',
  sourceId: '',
  targetSourceId: '__lakehouse__',
  captureScope: 'table' as 'database' | 'table',
  sourceDatabase: '',
  sourceTableId: '',
  sourceTableIds: [] as string[],
  targetCatalog: 'lakehouse',
  targetDatabase: '',
  targetTable: '',
  routeMode: 'same-name' as 'custom' | 'database-prefix' | 'same-name',
  schemaEvolution: 'lenient' as
    | 'evolve'
    | 'exception'
    | 'ignore'
    | 'lenient'
    | 'try_evolve',
  icebergFormatVersion: '2',
  startupMode: 'initial' as
    | 'earliest-offset'
    | 'initial'
    | 'latest-offset'
    | 'specific-offset'
    | 'timestamp',
  startupTimestampMillis: '',
  startupOffsetFile: '',
  startupOffsetPos: '',
  serverId: '',
  serverTimeZone: 'Asia/Shanghai',
  upgradeMode: 'savepoint' as 'last-state' | 'savepoint' | 'stateless',
  checkpointInterval: '60s' as '30s' | '5min' | '60s',
  parallelism: 1,
  taskManagerReplicas: 1,
  resources: { ...NEW_JOB_RESOURCE_DEFAULTS },
  tableTransforms: [] as any[],
});

const selectedSource = computed(
  () => sources.value.find((source) => source.id === form.sourceId) ?? null,
);
const selectedTarget = computed(
  () => sources.value.find((source) => source.id === form.targetSourceId) ?? null,
);
const sourceType = computed(() => normalizeEndpointType(selectedSource.value?.type));
const targetType = computed(() =>
  form.targetSourceId === '__lakehouse__'
    ? 'lakehouse'
    : normalizeEndpointType(selectedTarget.value?.type),
);
const sourceOptions = computed(() =>
  sources.value
    .filter((source) => source.type === 'mysql' || source.type === 'mongodb')
    .map((source) => ({
      label: `${source.name}（${source.type}）`,
      value: source.id,
    })),
);
const targetOptions = computed(() => [
  { label: '平台湖仓 lakehouse · Iceberg', value: '__lakehouse__' },
  ...sources.value
    .filter((source) => source.type === 'mongodb')
    .map((source) => ({
      label: `${source.name}（${source.type}）`,
      value: source.id,
    })),
]);
const sourceDatabaseOptions = computed(() => {
  const databases = selectedSource.value?.databases?.length
    ? selectedSource.value.databases
    : selectedSource.value?.databaseName
      ? [selectedSource.value.databaseName]
      : [];
  return databases.map((database) => ({ label: database, value: database }));
});
const targetDatabaseOptions = computed(() => {
  if (targetType.value === 'lakehouse') return [];
  const databases = selectedTarget.value?.databases?.length
    ? selectedTarget.value.databases
    : selectedTarget.value?.databaseName
      ? [selectedTarget.value.databaseName]
      : [];
  return databases.map((database) => ({ label: database, value: database }));
});
const tableOptions = computed(() => {
  const options = sourceTables.value
    .filter(
      (table) =>
        !form.sourceDatabase || table.databaseName === form.sourceDatabase,
    )
    .map((table) => ({
      label: `${table.databaseName}.${table.tableName}`,
      value: table.id,
    }));
  // Keep configured CDC tables renderable while metadata is loading. This is
  // important for an existing YAML task whose source table was discovered by
  // an older catalog snapshot.
  for (const tableId of form.sourceTableIds) {
    if (options.some((option) => option.value === tableId)) continue;
    options.push({
      label: `${form.sourceDatabase || '-'}.${tableId.split('.').slice(-1)[0] || tableId}`,
      value: tableId,
    });
  }
  return options;
});
const selectedTables = computed(() =>
  sourceTables.value.filter((table) => form.sourceTableIds.includes(table.id)),
);

function normalizeEndpointType(type?: string) {
  if (type === 'mysql' || type === 'mongodb' || type === 'lakehouse') {
    return type;
  }
  return 'unknown' as const;
}

async function loadSources() {
  try {
    sources.value = await api.getUsableSources();
  } catch {
    sources.value = [];
  }
}

async function loadSourceTables() {
  if (!form.sourceId) {
    sourceTables.value = [];
    return;
  }
  sourceTablesLoading.value = true;
  try {
    sourceTables.value = await api.getUsableSourceTables(form.sourceId);
  } catch {
    sourceTables.value = [];
  } finally {
    sourceTablesLoading.value = false;
  }
}

async function loadTableDetails(ids = form.sourceTableIds) {
  if (!form.sourceId) return;
  const missing = ids.filter((id) => !tableDetails.value[id]);
  if (!missing.length) return;
  tableRuleLoadingIds.value = [
    ...new Set([...tableRuleLoadingIds.value, ...missing]),
  ];
  await Promise.all(
    missing.map(async (id) => {
      try {
        tableDetails.value[id] = await api.getUsableSourceTable(form.sourceId, id);
      } catch {
        // The rules editor can still render the selected table summary.
      }
    }),
  );
  tableRuleLoadingIds.value = tableRuleLoadingIds.value.filter(
    (id) => !missing.includes(id),
  );
}

async function handleSourceChange() {
  form.sourceDatabase = '';
  form.sourceTableId = '';
  form.sourceTableIds = [];
  form.targetSourceId = '__lakehouse__';
  form.targetCatalog = 'lakehouse';
  form.targetDatabase = '';
  form.targetTable = '';
  form.routeMode = 'same-name';
  normalizeStartupForSource();
  tableDetails.value = {};
  await loadSourceTables();
  syncSourceSelection();
  applySelectionDefaults();
}

async function handleSourceDatabaseChange() {
  form.sourceTableIds = [];
  form.sourceTableId = '';
  tableDetails.value = {};
  syncSourceSelection();
  applySelectionDefaults();
}

function handleTargetChange() {
  form.targetCatalog = targetType.value === 'lakehouse' ? 'lakehouse' : '';
  form.targetDatabase = defaultTargetDatabase();
  const table = anchorTable();
  form.targetTable = form.captureScope === 'table' && form.sourceTableIds.length === 1
    ? table?.tableName ?? ''
    : '';
  if (targetType.value !== 'lakehouse') form.routeMode = 'same-name';
}

function handleScopeChange() {
  if (form.captureScope === 'database') {
    form.sourceTableIds = [];
    form.sourceTableId = '';
    form.targetTable = '';
    form.routeMode = 'same-name';
    form.tableTransforms = [];
    return;
  }
  syncSourceSelection();
  applySelectionDefaults();
}

function handleTableRuleLoad(tableId: string) {
  void loadTableDetails([tableId]);
}

function applyJob(job: SyncJob) {
  const cdcYaml = (job.cdcYaml ?? {}) as Record<string, unknown>;
  const cdc = (job.cdc ?? {}) as Record<string, unknown>;
  const captureScope = cdcYaml.captureScope === 'database' || job.sourceTable === '*'
    ? 'database'
    : 'table';
  const configuredSourceTableIds = Array.isArray(cdcYaml.sourceTableIds)
    ? cdcYaml.sourceTableIds.map(String).filter(Boolean)
    : [];
  const sourceTableIds = captureScope === 'database'
    ? []
    : configuredSourceTableIds.length
      ? configuredSourceTableIds
      : [job.sourceTableId].filter(Boolean);
  Object.assign(form, {
    name: job.name,
    sourceId: job.sourceId ?? '',
    targetSourceId: job.targetSourceId ?? '__lakehouse__',
    captureScope,
    sourceDatabase: job.sourceDatabase ?? '',
    sourceTableId: sourceTableIds[0] ?? job.sourceTableId ?? '',
    sourceTableIds,
    targetCatalog: String(job.targetCatalog ?? cdcYaml.targetCatalog ?? 'lakehouse'),
    targetDatabase: String(job.targetDatabase ?? cdcYaml.targetDatabase ?? ''),
    targetTable: String(job.targetTable ?? cdcYaml.targetTable ?? '') === '*'
      ? ''
      : String(job.targetTable ?? cdcYaml.targetTable ?? ''),
    routeMode: (cdcYaml.routeMode as typeof form.routeMode) ?? 'same-name',
    schemaEvolution:
      (cdcYaml.schemaEvolution as typeof form.schemaEvolution) ?? 'lenient',
    icebergFormatVersion: String(cdcYaml.icebergFormatVersion ?? '2'),
    startupMode:
      (cdc.startupMode ?? cdcYaml.startupMode ?? 'initial') as typeof form.startupMode,
    startupTimestampMillis: String(cdc.startupTimestampMillis ?? cdcYaml.startupTimestampMillis ?? ''),
    startupOffsetFile: String(cdc.startupOffsetFile ?? cdcYaml.startupOffsetFile ?? ''),
    startupOffsetPos: String(cdc.startupOffsetPos ?? cdcYaml.startupOffsetPos ?? ''),
    serverId: String(cdc.serverId ?? cdcYaml.serverId ?? ''),
    serverTimeZone: String(cdc.serverTimeZone ?? cdcYaml.serverTimeZone ?? 'Asia/Shanghai'),
    upgradeMode: (cdc.upgradeMode ?? cdcYaml.upgradeMode ?? 'savepoint') as typeof form.upgradeMode,
    checkpointInterval:
      (cdcYaml.checkpointInterval as typeof form.checkpointInterval) ?? '60s',
    parallelism: job.resources?.parallelism ?? 1,
    taskManagerReplicas: job.resources?.taskManagerReplicas ?? 1,
    resources: resourceFormValuesForEdit(job.resources),
    tableTransforms: Array.isArray(cdcYaml.tableTransforms)
      ? cdcYaml.tableTransforms
      : [],
  });
  normalizeStartupForSource();
}

function sourceTablesInDatabase(database = form.sourceDatabase) {
  return sourceTables.value.filter((table) => !database || table.databaseName === database);
}

function anchorTable() {
  const id = form.sourceTableIds[0] ?? form.sourceTableId;
  return sourceTables.value.find((table) => table.id === id) ?? null;
}

function defaultTargetDatabase(sourceDatabase = form.sourceDatabase) {
  if (targetType.value !== 'lakehouse') {
    return selectedTarget.value?.databaseName ?? selectedTarget.value?.databases?.[0] ?? '';
  }
  const prefix = sourceType.value === 'mongodb' ? 'mongodb_sync' : 'mysql_sync';
  return sourceDatabase ? `${prefix}_${sourceDatabase}` : 'default_database';
}

function normalizeStartupForSource() {
  if (sourceType.value !== 'mongodb') return;
  form.serverId = '';
  form.startupOffsetFile = '';
  form.startupOffsetPos = '';
  if (!['initial', 'latest-offset', 'timestamp'].includes(form.startupMode)) {
    form.startupMode = 'initial';
  }
}

function syncSourceSelection() {
  const configuredTableIds = Array.from(
    new Set(
      (form.sourceTableIds.length ? form.sourceTableIds : [form.sourceTableId])
        .map(String)
        .filter(Boolean),
    ),
  );
  const preserveExistingSelection =
    props.mode === 'edit' &&
    Boolean(props.job) &&
    Boolean(form.sourceDatabase || configuredTableIds.length);

  if (!sourceTables.value.length) {
    // Metadata discovery is asynchronous and an older source table may no
    // longer be returned by the catalog. Keep the persisted values renderable
    // while it is unavailable instead of replacing them with an empty or
    // unrelated first table. New tasks still get the legacy empty defaults.
    if (preserveExistingSelection) return;
    form.sourceDatabase = '';
    form.sourceTableId = '';
    form.sourceTableIds = [];
    return;
  }
  const current = anchorTable();
  const database = form.sourceDatabase &&
    (sourceTablesInDatabase(form.sourceDatabase).length || preserveExistingSelection)
    ? form.sourceDatabase
    : current?.databaseName ?? sourceTables.value[0]?.databaseName ?? '';
  form.sourceDatabase = database;
  if (form.captureScope === 'database') {
    form.sourceTableId = '';
    form.sourceTableIds = [];
    return;
  }
  const allowed = new Set(sourceTablesInDatabase(database).map((table) => table.id));
  const selected = Array.from(
    new Set([
      ...configuredTableIds.filter((id) => allowed.has(id)),
      // Preserve IDs from a saved YAML task when the current metadata
      // snapshot does not contain them. The tableOptions computed property
      // renders these as fallback options until discovery catches up.
      ...(preserveExistingSelection
        ? configuredTableIds.filter((id) => !allowed.has(id))
        : []),
    ]),
  );
  const first = sourceTablesInDatabase(database)[0];
  const next = selected.length ? selected : first?.id ? [first.id] : [];
  form.sourceTableIds = next;
  form.sourceTableId = next[0] ?? '';
}

function applySelectionDefaults() {
  const table = anchorTable();
  if (!form.name) {
    const sourceObject = form.captureScope === 'database' ? form.sourceDatabase : table?.tableName ?? '';
    if (sourceObject) form.name = `${sourceObject}-cdc-yaml`;
  }
  const targetDatabase = defaultTargetDatabase();
  if (!form.targetDatabase || form.targetDatabase === 'default_database') {
    form.targetDatabase = targetDatabase;
  }
  if (form.captureScope === 'table' && form.sourceTableIds.length === 1) {
    if (!form.targetTable && table) form.targetTable = table.tableName;
    return;
  }
  form.targetTable = '';
  form.routeMode = 'same-name';
  form.tableTransforms = [];
}

function normalizeField(value: unknown) {
  const field = String(value ?? '').trim();
  return /^[A-Za-z_][A-Za-z0-9_]*$/.test(field) ? field : '';
}

function normalizeRules() {
  const selected = new Set(form.sourceTableIds);
  return form.tableTransforms
    .filter((rule) => selected.has(String(rule?.sourceTableId ?? '')))
    .map((rule) => {
      const next: Record<string, unknown> = { sourceTableId: String(rule.sourceTableId) };
      if (rule.primaryKeys !== undefined) {
        next.primaryKeys = Array.from(new Set((rule.primaryKeys ?? []).map(normalizeField).filter(Boolean)));
      }
      if (rule.partitionKeys !== undefined) {
        next.partitionKeys = Array.from(new Set((rule.partitionKeys ?? []).map(normalizeField).filter(Boolean)));
      }
      const expressions = (rule.partitionExpressions ?? [])
        .map((item: any) => ({ field: normalizeField(item.field), expression: String(item.expression ?? '').trim() }))
        .filter((item: any) => item.field && item.expression);
      if (expressions.length) next.partitionExpressions = expressions;
      const filter = String(rule.filter ?? '').trim();
      if (filter) next.filter = filter;
      return next;
    })
    .filter((rule) =>
      rule.primaryKeys !== undefined ||
      rule.partitionKeys !== undefined ||
      rule.partitionExpressions !== undefined ||
      rule.filter !== undefined,
    );
}

function validateTableRules() {
  const tableNames = new Map(sourceTables.value.map((table) => [table.id, table.tableName]));
  for (const rule of form.tableTransforms) {
    const tableName = tableNames.get(rule.sourceTableId) ?? rule.sourceTableId;
    if (rule.primaryKeys !== undefined && !rule.primaryKeys.some((value: string) => normalizeField(value))) {
      return `源表 ${tableName} 已选择自定义唯一键，请至少选择一个字段。`;
    }
    if (rule.partitionKeys !== undefined && !rule.partitionKeys.some((value: string) => normalizeField(value))) {
      return `源表 ${tableName} 已启用分区，请至少选择一个分区字段。`;
    }
    if ((rule.partitionExpressions ?? []).some((item: any) => !normalizeField(item.field) || !String(item.expression ?? '').trim())) {
      return `源表 ${tableName} 的分区表达式需要同时填写输出字段和表达式。`;
    }
  }
  return '';
}

async function initialize() {
  try {
    await loadSources();
    if (props.mode === 'edit' && props.job) {
      applyJob(props.job);
    } else {
      const source = initialCreateSourceId
        ? sources.value.find(
            (item) =>
              item.id === initialCreateSourceId &&
              (item.type === 'mysql' || item.type === 'mongodb'),
          )
        : sources.value[0];
      if (initialCreateSourceId && !source) {
        message.error('所选数据源已不可用，请返回重新选择');
        return;
      }
      form.sourceId = source?.id ?? '';
      form.sourceDatabase = source?.databaseName ?? '';
    }
    await loadSourceTables();
    syncSourceSelection();
    applySelectionDefaults();
    await loadTableDetails();
  } finally {
    resolveReady();
  }
}

watch(
  () => props.job,
  async (job) => {
    if (!job || props.mode !== 'edit') return;
    applyJob(job);
    if (sources.value.length) {
      await loadSourceTables();
      syncSourceSelection();
      applySelectionDefaults();
      await loadTableDetails();
    }
  },
);

async function submit() {
  if (!form.name.trim()) {
    message.warning('请输入任务名');
    return;
  }
  if (!form.sourceId) {
    message.warning('请选择同步源');
    return;
  }
  if (!form.sourceDatabase) {
    message.warning('请选择源库');
    return;
  }
  if (form.captureScope === 'table' && !form.sourceTableIds.length) {
    message.warning('请选择至少一张源表');
    return;
  }
  if (!form.targetDatabase.trim()) {
    message.warning('请选择目标库');
    return;
  }
  if (form.captureScope === 'table' && form.sourceTableIds.length === 1 && !form.targetTable.trim()) {
    message.warning('请填写目标表');
    return;
  }
  if (form.startupMode === 'timestamp' && !form.startupTimestampMillis) {
    message.warning('按时间点启动时必须选择开始消费时间');
    return;
  }
  if (
    sourceType.value !== 'mongodb' &&
    form.startupMode === 'specific-offset' &&
    (!form.startupOffsetFile.trim() || !form.startupOffsetPos.trim())
  ) {
    message.warning('指定 binlog 位点时必须填写文件和 pos');
    return;
  }
  const tableRuleError = targetType.value === 'lakehouse' && form.captureScope !== 'database'
    ? validateTableRules()
    : '';
  if (tableRuleError) {
    message.warning(tableRuleError);
    return;
  }
  const table = sourceTables.value.find(
    (item) => item.id === form.sourceTableIds[0],
  );
  const startupTimestampMillis = form.startupMode === 'timestamp'
    ? form.startupTimestampMillis.trim()
    : '';
  const startupOffsetFile = form.startupMode === 'specific-offset'
    ? form.startupOffsetFile.trim()
    : '';
  const startupOffsetPos = form.startupMode === 'specific-offset'
    ? form.startupOffsetPos.trim()
    : '';
  const payload = {
    cdc: normalizeCDCForSubmit({
      enabled: true,
      startupMode: form.startupMode,
      startupTimestampMillis,
      startupOffsetFile,
      startupOffsetPos,
      serverId: form.serverId.trim(),
      serverTimeZone: form.serverTimeZone.trim() || 'Asia/Shanghai',
      upgradeMode: form.upgradeMode,
    }),
    cdcYaml: {
      captureScope: form.captureScope,
      sourceTableIds:
        form.captureScope === 'database' ? [] : form.sourceTableIds,
      targetCatalog: targetType.value === 'lakehouse'
        ? form.targetCatalog.trim() || 'lakehouse'
        : '',
      targetDatabase: form.targetDatabase.trim(),
      targetTable: form.targetTable.trim(),
      routeMode: form.routeMode,
      startupMode: form.startupMode,
      startupTimestampMillis,
      startupOffsetFile,
      startupOffsetPos,
      serverId: form.serverId.trim(),
      serverTimeZone: form.serverTimeZone.trim() || 'Asia/Shanghai',
      upgradeMode: form.upgradeMode,
      checkpointInterval: form.checkpointInterval,
      schemaEvolution: form.schemaEvolution,
      icebergFormatVersion: form.icebergFormatVersion,
      tableTransforms: targetType.value === 'lakehouse' && form.captureScope !== 'database'
        ? normalizeRules()
        : [],
    },
    componentMetricsEnabled: false,
    incremental: { conditions: [], enabled: false },
    name: form.name.trim(),
    schedule: { cron: '', enabled: false },
    // CDC YAML endpoint type is encoded in pipeline.yaml; the legacy payload
    // keeps sourceCatalog empty for these jobs.
    sourceCatalog: '',
    sourceDatabase: form.sourceDatabase,
    sourceId: form.sourceId,
    sourceTable: form.captureScope === 'database' ? '*' : (table?.tableName ?? ''),
    sourceTableId: form.sourceTableIds[0] ?? '',
    syncMode: 'cdc' as const,
    targetCatalog: targetType.value === 'lakehouse'
      ? form.targetCatalog.trim() || 'lakehouse'
      : '',
    targetDatabase: form.targetDatabase.trim(),
    targetSourceId: form.targetSourceId,
    targetTable: form.captureScope === 'table' && form.sourceTableIds.length === 1
      ? form.targetTable.trim()
      : '*',
    resources: {
      // The CDC form exposes only parallelism and TaskManager replicas. Keep
      // all other resource values from the existing task when editing, while
      // new CDC tasks receive the shared 0.1 / 1024m defaults.
      ...(props.mode === 'create'
        ? resourceValuesForCreate(form.resources)
        : { ...form.resources }),
      parallelism: Number(form.parallelism) || 1,
      taskManagerReplicas: Number(form.taskManagerReplicas) || 1,
    },
  };
  // A published/paused task keeps its source identity immutable in the old
  // detail form. Draft tasks may still change source and source table.
  if (props.mode === 'edit' && props.job?.status !== 'draft') {
    delete (payload as { sourceId?: string }).sourceId;
    delete (payload as { sourceTableId?: string }).sourceTableId;
  }
  saving.value = true;
  try {
    const saved =
      props.mode === 'edit' && props.job
        ? await api.updateJob(props.job.id, payload as any)
        : await api.createJob({ ...payload, jobType: 'cdc_yaml' } as any);
    message.success(props.mode === 'edit' ? 'CDC YAML 配置已保存' : 'CDC YAML 任务已创建');
    emit('saved', saved);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : 'CDC YAML 保存失败');
  } finally {
    saving.value = false;
  }
}

function normalizeCDCForSubmit(cdc: Record<string, unknown>) {
  const next = {
    enabled: true,
    startupMode: String(cdc.startupMode ?? form.startupMode),
    startupTimestampMillis: String(cdc.startupTimestampMillis ?? '').trim(),
    startupOffsetFile: String(cdc.startupOffsetFile ?? '').trim(),
    startupOffsetPos: String(cdc.startupOffsetPos ?? '').trim(),
    serverId: String(cdc.serverId ?? '').trim(),
    serverTimeZone: String(cdc.serverTimeZone ?? '').trim() || 'Asia/Shanghai',
    upgradeMode:
      cdc.upgradeMode === 'last-state' || cdc.upgradeMode === 'stateless'
        ? cdc.upgradeMode
        : 'savepoint',
  };
  if (next.startupMode !== 'timestamp') next.startupTimestampMillis = '';
  if (next.startupMode !== 'specific-offset') {
    next.startupOffsetFile = '';
    next.startupOffsetPos = '';
  }
  if (sourceType.value === 'mongodb') {
    next.serverId = '';
    next.startupOffsetFile = '';
    next.startupOffsetPos = '';
  }
  return next;
}

onMounted(initialize);

function applyArtifact(artifact: {
  flinkDeploymentYaml?: string;
  sql?: string;
}) {
  if (!artifact) return;
  syncingFromArtifact.value = true;
  try {
    const parsed = readCdcYamlFormFromArtifacts(
      {
        flinkDeploymentYaml: artifact.flinkDeploymentYaml ?? '',
        sql: artifact.sql ?? '',
      },
      {
        current: form as any,
        sourceTables: sourceTables.value as any,
        sourceType: sourceType.value,
        targetType: targetType.value,
      },
    );
    Object.assign(form, parsed);
    Object.assign(form.resources, {
      ...Object.fromEntries(
        Object.entries(readArtifactResources(artifact as any)).filter(([, value]) => value !== undefined),
      ),
    });
    void loadTableDetails();
  } finally {
    // Deep watchers flush after this call. Keep the guard through that flush,
    // then resume normal form-to-artifact updates for subsequent edits.
    void nextTick(() => {
      syncingFromArtifact.value = false;
    });
  }
}

function syncArtifactFromForm(artifact: { flinkDeploymentYaml?: string; sql?: string }) {
  if (syncingFromArtifact.value) return artifact;
  const next = patchCdcYamlPreview(
    {
      sql: artifact.sql ?? '',
      flinkDeploymentYaml: artifact.flinkDeploymentYaml ?? '',
    },
    {
      form: form as any,
      sourceType: sourceType.value as any,
      targetType: targetType.value as any,
      sourceTables: sourceTables.value as any,
    },
  );
  return next;
}

watch(
  () => [...form.sourceTableIds],
  (tableIds, previousTableIds) => {
    const previousTable = sourceTables.value.find(
      (table) => table.id === (previousTableIds[0] ?? form.sourceTableId),
    );
    const table = sourceTables.value.find((item) => item.id === tableIds[0]);
    form.sourceTableId = tableIds[0] ?? '';
    if (table) form.sourceDatabase = table.databaseName;
    form.tableTransforms = form.tableTransforms.filter((rule) => tableIds.includes(rule.sourceTableId));

    // Keep the legacy defaulting contract. A source-table switch may update
    // the generated task name and target database only while those values
    // still follow the previous source selection. Once the operator has
    // authored either value, the form must preserve it.
    if (
      table &&
      (!form.name ||
        (previousTable && form.name === `${previousTable.tableName}-cdc-yaml`))
    ) {
      form.name = `${table.tableName}-cdc-yaml`;
    }

    if (form.captureScope === 'database' || tableIds.length > 1) {
      form.targetTable = '';
      form.routeMode = 'same-name';
    } else if (
      tableIds.length === 1 &&
      table &&
      (!form.targetTable || previousTable?.tableName === form.targetTable)
    ) {
      form.targetTable = table.tableName;
    }

    const previousDefaultTargetDatabase = previousTable
      ? defaultTargetDatabase(previousTable.databaseName)
      : '';
    if (
      !form.targetDatabase ||
      form.targetDatabase === 'default_database' ||
      form.targetDatabase === previousDefaultTargetDatabase
    ) {
      form.targetDatabase = defaultTargetDatabase();
    }
  },
);

watch(
  () => form.captureScope,
  () => {
    if (form.captureScope === 'database') {
      form.sourceTableId = '';
      form.sourceTableIds = [];
      form.targetTable = '';
      form.routeMode = 'same-name';
      form.tableTransforms = [];
    } else {
      syncSourceSelection();
      applySelectionDefaults();
    }
  },
);

// Keep the generated pipeline.yaml preview in lockstep with every form edit.
// The legacy console watches the whole reactive form; emit the same semantic
// change from the Vben wrapper so the parent does not depend on a component
// ref's deep-watch behavior.
watch(
  form,
  () => {
    // An artifact edit is the source of truth for this flush. The legacy
    // form watcher must stay quiet while YAML is being parsed back into the
    // reactive model, otherwise the still-old form state immediately writes
    // over the edited pipeline.yaml in the parent panel.
    if (syncingFromArtifact.value) return;
    emit('change');
  },
  { deep: true },
);

defineExpose({ applyArtifact, form, ready, saving, submit, syncArtifactFromForm });
</script>

<template>
  <LegacyCdcYamlForm
    :form="(form as any)"
    :saving="saving || Boolean(props.saving)"
    :show-back="showBack ?? false"
    :back-label="props.initialSourceId ? '返回数据源选择' : '重新选择任务类型'"
    :source-database-options="sourceDatabaseOptions"
    :source-locked="Boolean(initialCreateSourceId)"
    :source-options="sourceOptions"
    :source-type="sourceType"
    :table-details="tableDetails"
    :table-loading="sourceTablesLoading"
    :table-options="tableOptions"
    :table-rule-loading-ids="tableRuleLoadingIds"
    :selected-tables="(selectedTables as any)"
    :target-database-options="targetDatabaseOptions"
    :target-options="targetOptions"
    :target-type="targetType"
    submit-label="保存"
    @back="emit('back')"
    @cancel="emit('cancel')"
    @load-table-rule="handleTableRuleLoad"
    @scope-change="handleScopeChange"
    @source-change="handleSourceChange"
    @source-database-change="handleSourceDatabaseChange"
    @submit="submit"
    @target-change="handleTargetChange"
  />
</template>
