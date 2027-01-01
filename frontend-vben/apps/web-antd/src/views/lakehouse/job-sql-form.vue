<script lang="ts" setup>
import type { ArtifactPreview, KafkaField, KafkaJobConfig, SyncJob, UsableSource, UsableSourceTable } from '#/lakehouse-api';

import { computed, onMounted, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import LegacyJobForm from './components/AntJobConfigForm.vue';
import { api } from '#/lakehouse-api';
import {
  patchSqlArtifactFromForm,
  readArtifactResources,
  readArtifactSchedule,
  parseSqlArtifactEndpoints,
  parseSqlArtifactIncrementalConditions,
} from './utils/jobArtifactPreview';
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
  creationPurpose?: 'batch' | 'cdc' | 'kafka' | 'sql';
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
const sourceTableDetail = ref<any>(null);
const catalogTables = ref<Array<{ catalog: string; database: string; table: string }>>([]);
const catalogLoading = ref(false);
const catalogError = ref('');
const saving = ref(false);
const initialCreateSourceId = props.mode === 'create'
  ? props.initialSourceId?.trim() ?? ''
  : '';
let resolveReady!: () => void;
const ready = new Promise<void>((resolve) => {
  resolveReady = resolve;
});

const form = reactive({
  name: '',
  sourceId: '',
  sourceTableId: '',
  sourceCatalog: 'lakehouse',
  sourceDatabase: '',
  sourceTable: '',
  targetSourceId: '__lakehouse__',
  targetCatalog: 'lakehouse',
  targetDatabase: '',
  targetTable: '',
  syncMode: 'overwrite' as 'cdc' | 'incremental' | 'overwrite',
  sqlMode: 'template' as 'custom' | 'template',
  schedule: { enabled: false, cron: '0 0 * * *' },
  resources: {
    ...NEW_JOB_RESOURCE_DEFAULTS,
    taskManagerReplicas: 1,
    parallelism: 1,
  },
  componentMetricsEnabled: false,
  incremental: {
    conditions: [] as Array<{ field: string; logic?: 'AND' | 'OR' }>,
    enabled: false,
  },
  clickHouseSink: {
    columnsSql: '',
  },
  cdc: {
    enabled: false,
    serverId: '',
    serverTimeZone: 'Asia/Shanghai',
    startupMode: 'timestamp',
    startupOffsetFile: '',
    startupOffsetPos: '',
    startupTimestampMillis: '',
    upgradeMode: 'savepoint',
  },
  kafka: {
    consumerGroup: '',
    startupMode: 'earliest-offset' as KafkaJobConfig['startupMode'],
    jsonSchema: '',
    fields: [] as KafkaField[],
  },
  sqlOverride: '',
});

const selectedSource = computed(
  () => sources.value.find((source) => source.id === form.sourceId) ?? null,
);
const sourceIsLakehouse = computed(
  () => isLakehouseId(form.sourceId) || selectedSource.value?.type === 'lakehouse',
);
const targetIsLakehouse = computed(
  () => form.targetSourceId === '__lakehouse__',
);
const sourceType = computed(() =>
  isLakehouseId(form.sourceId)
    ? 'lakehouse'
    : normalizeType(selectedSource.value?.type ?? props.job?.sourceCatalog),
);
const isKafkaSource = computed(() => sourceType.value === 'kafka');
const isBatchCreation = computed(
  () => props.mode === 'create' && props.creationPurpose === 'batch',
);
const taskKindLabel = computed(() => {
  if (props.mode !== 'create') return 'SQL 加工';
  if (props.creationPurpose === 'batch') return '批同步';
  if (props.creationPurpose === 'kafka' || props.creationPurpose === 'cdc') {
    return '实时同步';
  }
  return 'SQL 加工';
});
const targetSourceType = computed(
  () => sources.value.find((source) => source.id === form.targetSourceId)?.type ?? '',
);
const targetIsClickHouse = computed(() => targetSourceType.value === 'clickhouse');
const sourceOptions = computed(() => [
  { label: '平台湖仓 lakehouse', value: '__lakehouse__' },
  ...sources.value.map((source) => ({
    label: `${source.name}（${source.type}）`,
    value: source.id,
  })),
]);
const targetOptions = computed(() => [
  { label: '平台湖仓 lakehouse · Iceberg', value: '__lakehouse__' },
  ...sources.value.map((source) => ({
    label: `${source.name}（${source.type}）`,
    value: source.id,
    disabled: source.type !== 'clickhouse',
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
const tableOptions = computed(() => {
  const options = sourceTables.value
    .filter((table) => !form.sourceDatabase || table.databaseName === form.sourceDatabase)
    .map((table) => ({
      label: `${table.databaseName}.${table.tableName}`,
      value: table.id,
    }));
  // Keep an existing task's selected source table visible while the catalog
  // request is still loading (or when an older source no longer returns it).
  if (form.sourceTableId && !options.some((option) => option.value === form.sourceTableId)) {
    options.unshift({
      label: `${form.sourceDatabase || '-'}.${form.sourceTable || form.sourceTableId}`,
      value: form.sourceTableId,
    });
  }
  return options;
});
const sourceLakehouseOptions = computed(() => {
  const catalogs = [...new Set(catalogTables.value.map((item) => item.catalog))];
  const databases = [
    ...new Set(
      catalogTables.value
        .filter((item) => item.catalog === form.sourceCatalog)
        .map((item) => item.database),
    ),
  ];
  const tables = [
    ...new Set(
      catalogTables.value
        .filter(
          (item) =>
            item.catalog === form.sourceCatalog &&
            item.database === form.sourceDatabase,
        )
        .map((item) => item.table),
    ),
  ];
  return {
    catalogs: catalogs.map((value) => ({ value })),
    databases: databases.map((value) => ({ value })),
    tables: tables.map((value) => ({ value })),
  };
});
const incrementalFieldOptions = computed(() => {
  const detailFields = sourceTableDetail.value?.columns ?? sourceTableDetail.value?.fields ?? [];
  const fallbackFields = [
    sourceTables.value.find((table) => table.id === form.sourceTableId)?.updateColumn,
    sourceTables.value.find((table) => table.id === form.sourceTableId)?.primaryKey,
  ]
    .filter(Boolean)
    .map((name) => ({ name, dataType: '' }));
  const fields = detailFields.length ? detailFields : fallbackFields;
  const options = fields.map((field: any) => ({
    label: `${field.name} · ${field.dataType ?? field.type ?? ''}`,
    value: field.name,
  }));
  return options;
});
const cdcStartupModeOptions = computed(() =>
  sourceType.value === 'mongodb'
    ? [
        { label: '从时间点开始', value: 'timestamp' },
        { label: '从最新位点开始', value: 'latest-offset' },
        { label: '全量快照后继续 CDC', value: 'initial' },
      ]
    : [
        { label: '从时间点开始', value: 'timestamp' },
        { label: '从最新位点开始', value: 'latest-offset' },
        { label: '从指定 binlog offset 开始', value: 'specific-offset' },
        { label: '全量快照后继续 CDC', value: 'initial' },
        { label: '从最早可用 binlog 开始', value: 'earliest-offset' },
      ],
);
const syncModeOptions = computed(() => {
  const cdc = { label: 'CDC 实时', value: 'cdc' };
  if (isBatchCreation.value) {
    return [
      { label: '全量覆盖', value: 'overwrite' },
      { label: '增量同步', value: 'incremental' },
    ];
  }
  if (sourceType.value === 'kafka') {
    const current = form.syncMode === 'incremental'
      ? { label: '增量同步', value: 'incremental' as const }
      : form.syncMode === 'overwrite'
        ? { label: '全量覆盖', value: 'overwrite' as const }
        : null;
    return current ? [cdc, current] : [cdc];
  }
  if (sourceType.value === 'mongodb' && targetIsLakehouse.value) {
    return [cdc];
  }
  const options = [
    { label: '全量覆盖', value: 'overwrite' },
    { label: '增量同步', value: 'incremental' },
  ];
  if (
    ((sourceType.value === 'mysql' || sourceType.value === 'mongodb') &&
      targetIsLakehouse.value) ||
    form.syncMode === 'cdc'
  ) {
    options.push(cdc);
  }
  return options;
});
const showIncrementalConfig = computed(
  () =>
    form.syncMode === 'incremental' &&
    !sourceIsLakehouse.value &&
    !isKafkaSource.value &&
    targetIsLakehouse.value,
);
const customSqlPlaceholder = computed(() =>
  targetSourceType.value === 'clickhouse' && !targetIsLakehouse.value
    ? `INSERT INTO default_catalog.default_database.ck_<目标表>_sink
SELECT ...
FROM lakehouse.db.table;`
    : '输入自定义 Flink SQL',
);
const sqlModeOptions = [
  { label: '模板生成', value: 'template' },
  { label: '自定义 SQL', value: 'custom' },
];
const incrementalLogicOptions = [
  { label: 'AND', value: 'AND' },
  { label: 'OR', value: 'OR' },
];

function normalizeType(type?: string) {
  if (type === 'mysql' || type === 'postgresql' || type === 'mongodb' || type === 'kafka' || type === 'lakehouse') return type;
  return 'unknown' as const;
}

// The legacy console treats an empty source id as the platform lakehouse.
// Keep that sentinel stable while an existing task is loading or when an old
// record did not persist sourceId explicitly.
function isLakehouseId(value?: string | null) {
  return !value || value === '__lakehouse__';
}

async function loadSources() {
  try {
    sources.value = await api.getUsableSources();
  } catch {
    sources.value = [];
  }
}

async function loadCatalogTables() {
  catalogLoading.value = true;
  catalogError.value = '';
  try {
    catalogTables.value = await api.getLakehouseCatalogTables();
  } catch (cause) {
    catalogError.value = cause instanceof Error ? cause.message : '湖仓元数据加载失败';
    catalogTables.value = [];
  } finally {
    catalogLoading.value = false;
  }
}

async function loadSourceTables() {
  if (!form.sourceId || sourceIsLakehouse.value) {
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
  if (props.mode === 'create' && !form.sourceTableId) {
    const first = sourceTables.value.find(
      (table) => !form.sourceDatabase || table.databaseName === form.sourceDatabase,
    );
    if (first) {
      form.sourceTableId = first.id;
      form.sourceDatabase = first.databaseName;
      form.targetDatabase = first.databaseName;
      form.targetTable = first.tableName;
    }
  }
}

async function loadSourceTableDetail() {
  if (!form.sourceId || !form.sourceTableId) {
    sourceTableDetail.value = null;
    return;
  }
  try {
    sourceTableDetail.value = await api.getUsableSourceTable(
      form.sourceId,
      form.sourceTableId,
    );
    if (sourceTableDetail.value) {
      form.sourceDatabase = sourceTableDetail.value.databaseName ?? form.sourceDatabase;
      form.sourceTable = sourceTableDetail.value.tableName ?? form.sourceTable;
    }
  } catch {
    sourceTableDetail.value = null;
  }
}

async function handleSourceChange() {
  form.sourceTableId = '';
  form.sourceTable = '';
  form.sourceDatabase = '';
  sourceTableDetail.value = null;
  if (isKafkaSource.value) form.syncMode = 'cdc';
  handleClearIncremental();
  alignEndpointModes();
  if (!sourceIsLakehouse.value) {
    // External sources always land in the platform lakehouse in the legacy
    // form. Changing source therefore resets only the target table identity.
    form.targetSourceId = '__lakehouse__';
    form.targetCatalog = 'lakehouse';
    form.targetTable = '';
    form.sourceCatalog = selectedSource.value?.type ?? '';
  } else {
    form.sourceCatalog = 'lakehouse';
    form.sourceDatabase = '';
    form.sourceTable = '';
    if (targetIsLakehouse.value) {
      form.targetCatalog = 'lakehouse';
      form.targetTable = '';
    }
    await loadCatalogTables();
  }
  await loadSourceTables();
  alignEndpointModes();
}

async function handleSourceDatabaseChange() {
  form.sourceTableId = '';
  form.sourceTable = '';
  sourceTableDetail.value = null;
  const first = sourceTables.value.find(
    (table) => !form.sourceDatabase || table.databaseName === form.sourceDatabase,
  );
  if (first) {
    form.sourceDatabase = first.databaseName;
    form.sourceTableId = first.id;
    form.sourceTable = first.tableName;
    if (!form.targetTable) form.targetTable = first.tableName;
  }
  handleClearIncremental();
}

function handleSourceTableChange(value: string | number) {
  const selected = sourceTables.value.find((table) => table.id === String(value));
  if (!selected) return;
  const previousTable = form.sourceTable;
  form.sourceTableId = selected.id;
  form.sourceDatabase = selected.databaseName;
  form.sourceTable = selected.tableName;
  if (!form.targetTable || form.targetTable === previousTable) {
    form.targetTable = selected.tableName;
  }
  void loadSourceTableDetail();
}

function handleTargetChange() {
  handleClearIncremental();
  alignEndpointModes();
  if (!targetIsLakehouse.value) {
    // ClickHouse is a sink-only endpoint for SQL sync. The legacy form turns
    // the source into the lakehouse and clears the external source selector.
    form.sourceId = '__lakehouse__';
    form.sourceCatalog = 'lakehouse';
    form.sourceTableId = '';
    form.sourceDatabase = '';
    form.sourceTable = '';
    sourceTables.value = [];
    form.targetCatalog = '';
  } else {
    form.targetCatalog = 'lakehouse';
    form.targetTable = '';
  }
  alignEndpointModes();
}

function alignEndpointModes() {
  const sourceKind = form.sourceId === '__lakehouse__' ? 'lakehouse' : sourceType.value;
  const supportsCdc = !isBatchCreation.value && (sourceKind === 'mysql' || sourceKind === 'mongodb' || sourceKind === 'kafka') && targetIsLakehouse.value;
  if (!isBatchCreation.value && sourceKind === 'mongodb' && targetIsLakehouse.value) {
    form.syncMode = 'cdc';
  } else if (form.syncMode === 'cdc' && !supportsCdc) {
    form.syncMode = 'overwrite';
  }
  if (form.syncMode === 'cdc') {
    form.schedule.enabled = false;
    form.schedule.cron = '';
    form.cdc.enabled = true;
  } else {
    form.cdc = {
      enabled: false,
      serverId: '',
      serverTimeZone: 'Asia/Shanghai',
      startupMode: 'timestamp',
      startupOffsetFile: '',
      startupOffsetPos: '',
      startupTimestampMillis: '',
      upgradeMode: 'savepoint',
    };
  }
  if (form.syncMode !== 'incremental') {
    form.incremental.enabled = false;
    form.incremental.conditions = [];
  }
}

function handleToggleIncremental() {
  form.incremental.enabled = !form.incremental.enabled;
  if (form.incremental.enabled && form.incremental.conditions.length === 0) {
    form.incremental.conditions.push({ field: defaultIncrementalField(), logic: undefined });
  }
  if (!form.incremental.enabled) {
    form.incremental.conditions = [];
  }
}

function handleAddIncremental() {
  form.incremental.enabled = true;
  form.incremental.conditions.push({ field: defaultIncrementalField(), logic: 'AND' });
}

function handleRemoveIncremental(index: number) {
  form.incremental.conditions.splice(index, 1);
  if (form.incremental.conditions.length === 0) {
    form.incremental.enabled = false;
    return;
  }
  form.incremental.conditions[0]!.logic = undefined;
}

function handleClearIncremental() {
  form.incremental.conditions = [];
  form.incremental.enabled = false;
}

function applyJob(job: SyncJob) {
  Object.assign(form, {
    name: job.name,
    sourceId: isLakehouseId(job.sourceId) ? '__lakehouse__' : job.sourceId,
    sourceTableId: job.sourceTableId ?? '',
    sourceCatalog: job.sourceCatalog ?? 'lakehouse',
    sourceDatabase: job.sourceDatabase ?? '',
    sourceTable: job.sourceTable ?? '',
    targetSourceId: isLakehouseId(job.targetSourceId) ? '__lakehouse__' : job.targetSourceId,
    targetCatalog: job.targetCatalog ?? 'lakehouse',
    targetDatabase: job.targetDatabase ?? '',
    targetTable: job.targetTable ?? '',
    syncMode: job.syncMode,
    sqlMode: job.sqlMode === 'custom' ? 'custom' : 'template',
    schedule: {
      enabled: Boolean(job.schedule?.enabled),
      cron: job.schedule?.cron ?? '0 0 * * *',
    },
    resources: {
      ...resourceFormValuesForEdit(job.resources),
    },
    componentMetricsEnabled: Boolean(job.componentMetricsEnabled),
    incremental: {
      conditions: (job.incremental?.conditions ?? []).map((condition) => ({
        field: condition.field,
        logic: condition.logic,
      })),
      enabled: Boolean(job.incremental?.enabled),
    },
    clickHouseSink: {
      columnsSql: job.clickHouseSink?.columnsSql ?? '',
    },
    cdc: {
      enabled: Boolean(job.cdc?.enabled),
      serverId: String(job.cdc?.serverId ?? ''),
      serverTimeZone: String(job.cdc?.serverTimeZone ?? 'Asia/Shanghai'),
      startupMode: String(job.cdc?.startupMode ?? 'timestamp'),
      startupOffsetFile: String(job.cdc?.startupOffsetFile ?? ''),
      startupOffsetPos: String(job.cdc?.startupOffsetPos ?? ''),
      startupTimestampMillis: String(job.cdc?.startupTimestampMillis ?? ''),
      upgradeMode: String(job.cdc?.upgradeMode ?? 'savepoint'),
    },
    kafka: normalizeKafkaForm(job.kafka ?? (job.cdc as { kafka?: KafkaJobConfig } | undefined)?.kafka),
    sqlOverride: job.sqlOverride ?? '',
  });
}

async function initialize() {
  try {
    await Promise.all([loadSources(), loadCatalogTables()]);
    if (props.mode === 'edit' && props.job) {
      applyJob(props.job);
    } else {
      const isLakehouseInitial = initialCreateSourceId === '__lakehouse__';
      const initialSource = initialCreateSourceId && !isLakehouseInitial
        ? sources.value.find((item) => item.id === initialCreateSourceId)
        : undefined;
      if (initialCreateSourceId && !isLakehouseInitial && !initialSource) {
        message.error('所选数据源已不可用，请返回重新选择');
        return;
      }
      const source = initialCreateSourceId
        ? initialSource
        : sources.value[0];
      form.sourceId = source?.id ?? '';
      if (isLakehouseInitial) {
        form.sourceId = '__lakehouse__';
        form.sourceCatalog = 'lakehouse';
        form.sourceDatabase = '';
      } else {
        form.sourceCatalog = source?.type ?? form.sourceCatalog;
        form.sourceDatabase = source?.databaseName ?? '';
      }
    }
    if (isKafkaSource.value) {
      form.kafka.consumerGroup = form.kafka.consumerGroup || '';
      form.syncMode = 'cdc';
    }
    alignEndpointModes();
    await loadSourceTables();
    await loadSourceTableDetail();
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
      await loadSourceTableDetail();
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
  if (sourceIsLakehouse.value) {
    if (!form.sourceCatalog || !form.sourceDatabase || !form.sourceTable) {
      message.warning('请补全湖仓源表');
      return;
    }
  } else if (!form.sourceTableId) {
    message.warning('请选择源表');
    return;
  }
  if (!form.targetDatabase.trim() || !form.targetTable.trim()) {
    message.warning('请补全目标库和目标表');
    return;
  }
  if (form.schedule.enabled && !form.schedule.cron.trim()) {
    message.warning('请输入 Cron 表达式');
    return;
  }
  if (
    form.syncMode === 'cdc' &&
    !isKafkaSource.value &&
    form.cdc.startupMode === 'timestamp' &&
    !form.cdc.startupTimestampMillis
  ) {
    message.warning('请选择 CDC 开始消费时间');
    return;
  }
  if (showIncrementalConfig.value && form.incremental.enabled) {
    await loadSourceTableDetail();
    if (!incrementalFieldOptions.value.length) {
      message.warning('源表字段未加载，无法配置增量条件');
      return;
    }
    alignIncrementalConditions();
  }
  let kafka: KafkaJobConfig | undefined;
  try {
    kafka = normalizeKafkaForSubmit();
  } catch {
    return;
  }
  saving.value = true;
  try {
    const incremental = normalizeIncrementalForSubmit();
    const payload: Record<string, unknown> = {
      name: form.name.trim(),
      sourceCatalog: form.sourceCatalog,
      sourceDatabase: form.sourceDatabase,
      sourceTable: form.sourceTable,
      targetSourceId: form.targetSourceId,
      targetCatalog: targetIsLakehouse.value
        ? form.targetCatalog.trim() || 'lakehouse'
        : '',
      targetDatabase: form.targetDatabase.trim(),
      targetTable: form.targetTable.trim(),
      syncMode: form.syncMode,
      sqlMode: form.sqlMode,
      sqlOverride: form.sqlMode === 'custom' ? form.sqlOverride : '',
      schedule: {
        enabled: form.syncMode !== 'cdc' && form.schedule.enabled,
        cron: form.syncMode !== 'cdc' && form.schedule.enabled ? form.schedule.cron.trim() : '',
      },
      resources:
        props.mode === 'create'
          ? resourceValuesForCreate(form.resources)
          : { ...form.resources },
      componentMetricsEnabled: form.componentMetricsEnabled,
      clickHouseSink: {
        columnsSql: form.clickHouseSink.columnsSql.trim(),
      },
      incremental: {
        conditions: incremental.conditions,
        enabled: incremental.enabled,
      },
      cdc: isKafkaSource.value
        ? { enabled: false, kafka }
        : normalizeCDCForSubmit(),
      kafka,
      // Existing SQL tasks keep their custom CDC YAML alongside the task
      // configuration. The legacy form always sent this field during a
      // normal SQL edit, so preserve it when the Vben form saves other fields.
      cdcYaml: props.job?.cdcYaml,
    };
    // The old detail form only allowed changing the source on a draft. Keep
    // published task source identity immutable while still rendering it.
    if (props.mode === 'create' || props.job?.status === 'draft') {
      payload.sourceId = form.sourceId;
      payload.sourceTableId = form.sourceTableId;
    }
    const saved =
      props.mode === 'edit' && props.job
        ? await api.updateJob(props.job.id, payload as any)
        : await api.createJob({ ...payload, jobType: 'sql_sync' } as any);
    message.success(props.mode === 'edit' ? '任务配置已保存' : '同步任务已创建');
    emit('saved', saved);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '任务配置保存失败');
  } finally {
    saving.value = false;
  }
}

function normalizeKafkaForm(config?: KafkaJobConfig) {
  return {
    consumerGroup: String(config?.consumerGroup ?? '').trim(),
    startupMode:
      config?.startupMode === 'latest-offset' || config?.startupMode === 'group-offsets'
        ? config.startupMode
        : 'earliest-offset' as const,
    jsonSchema: String(config?.jsonSchema ?? '').trim(),
    fields: Array.isArray(config?.fields)
      ? config.fields.map((field) => ({
          name: String(field.name ?? ''),
          dataType: String(field.dataType ?? 'STRING'),
          nullable: Boolean(field.nullable),
          isPrimaryKey: Boolean(field.isPrimaryKey),
          comment: String(field.comment ?? ''),
        }))
      : [],
  };
}

function normalizeKafkaForSubmit(): KafkaJobConfig | undefined {
  if (!isKafkaSource.value) return undefined;
  const kafka = normalizeKafkaForm(form.kafka);
  const fields = kafka.jsonSchema
    ? []
    : kafka.fields
        .map((field) => ({
          ...field,
          name: field.name.trim(),
          dataType: field.dataType.trim(),
          comment: field.comment?.trim() || undefined,
        }))
        .filter((field) => field.name || field.dataType || field.comment);
  if (!kafka.consumerGroup) {
    message.warning('请输入 Kafka Consumer Group');
    throw new Error('Kafka Consumer Group 不能为空');
  }
  if (!kafka.jsonSchema && !fields.length) {
    message.warning('请填写 Kafka JSON Schema 或至少一条消息字段');
    throw new Error('Kafka JSON Schema 或消息字段不能为空');
  }
  if (kafka.jsonSchema) {
    try {
      const parsed = JSON.parse(kafka.jsonSchema) as { type?: string; properties?: unknown };
      if (String(parsed.type ?? '').toLowerCase() !== 'object' || !parsed.properties || typeof parsed.properties !== 'object' || !Object.keys(parsed.properties).length) {
        message.warning('Kafka JSON Schema 顶层必须是 object，并包含 properties');
        throw new Error('Kafka JSON Schema 顶层格式无效');
      }
    } catch (cause) {
      if (cause instanceof SyntaxError) message.warning('Kafka JSON Schema 不是合法 JSON');
      throw cause instanceof Error ? cause : new Error('Kafka JSON Schema 格式无效');
    }
  }
  if (fields.some((field) => !field.name || !field.dataType)) {
    message.warning('Kafka 消息字段需要填写名称和类型');
    throw new Error('Kafka 消息字段名称和类型不能为空');
  }
  return { ...kafka, fields };
}

function normalizeCDCForSubmit() {
  const defaults = {
    enabled: false,
    startupMode: 'timestamp' as const,
    startupTimestampMillis: '',
    startupOffsetFile: '',
    startupOffsetPos: '',
    serverId: '',
    serverTimeZone: 'Asia/Shanghai',
    upgradeMode: 'savepoint' as const,
  };
  if (form.syncMode !== 'cdc') return defaults;

  const startupMode = cdcStartupModeOptions.value.some(
    (option) => option.value === form.cdc.startupMode,
  )
    ? form.cdc.startupMode
    : defaults.startupMode;
  const next = {
    ...defaults,
    ...form.cdc,
    enabled: true,
    startupMode,
    serverTimeZone: String(form.cdc.serverTimeZone ?? '').trim() || 'Asia/Shanghai',
    serverId: String(form.cdc.serverId ?? '').trim(),
    startupTimestampMillis: String(form.cdc.startupTimestampMillis ?? '').trim(),
    startupOffsetFile: String(form.cdc.startupOffsetFile ?? '').trim(),
    startupOffsetPos: String(form.cdc.startupOffsetPos ?? '').trim(),
    upgradeMode:
      form.cdc.upgradeMode === 'last-state' || form.cdc.upgradeMode === 'stateless'
        ? form.cdc.upgradeMode
        : 'savepoint' as const,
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

watch(
  () => form.sourceTableId,
  () => {
    const selected = sourceTables.value.find((table) => table.id === form.sourceTableId);
    if (selected) {
      const previousTable = form.sourceTable;
      form.sourceDatabase = selected.databaseName;
      form.sourceTable = selected.tableName;
      // Preserve the legacy defaulting rule: changing the source table updates
      // the target table only while it still follows the previous source name.
      if (!form.targetTable || form.targetTable === previousTable) {
        form.targetTable = selected.tableName;
      }
    }
    void loadSourceTableDetail();
  },
);

watch(
  sourceTables,
  () => {
    const selected = sourceTables.value.find((table) => table.id === form.sourceTableId);
    if (!selected) return;
    form.sourceDatabase = selected.databaseName;
    form.sourceTable = selected.tableName;
  },
  { deep: true },
);

watch(
  () => [form.sourceId, form.targetSourceId, form.syncMode],
  () => alignEndpointModes(),
);

watch(isKafkaSource, (isKafka) => {
  if (isKafka && props.mode === 'create') form.syncMode = 'cdc';
});

watch(incrementalFieldOptions, () => alignIncrementalConditions(), { deep: true });

function defaultIncrementalField() {
  return String(incrementalFieldOptions.value[0]?.value ?? '');
}

function alignIncrementalConditions() {
  if (!form.incremental.enabled) {
    if (form.incremental.conditions.length) {
      form.incremental.conditions = [];
    }
    return;
  }
  const fallback = defaultIncrementalField();
  if (!fallback) return;
  const allowed = new Set(incrementalFieldOptions.value.map((option: { value: unknown }) => String(option.value)));
  const next: Array<{ field: string; logic?: 'AND' | 'OR' }> = form.incremental.conditions.map((condition, index) => ({
    field: allowed.has(condition.field) ? condition.field : fallback,
    logic: index === 0 ? undefined : condition.logic === 'OR' ? 'OR' as const : 'AND' as const,
  }));
  if (!next.length) {
    next.push({ field: fallback, logic: undefined });
  }
  const changed = next.length !== form.incremental.conditions.length || next.some((condition, index) => {
    const current = form.incremental.conditions[index];
    return condition.field !== current?.field || condition.logic !== current?.logic;
  });
  if (changed) {
    form.incremental.conditions = next;
  }
}

function normalizeIncrementalForSubmit() {
  if (
    form.syncMode !== 'incremental' ||
    !showIncrementalConfig.value ||
    !form.incremental.enabled
  ) {
    return { enabled: false, conditions: [] as Array<{ field: string; logic?: 'AND' | 'OR' }> };
  }
  const allowed = new Set(incrementalFieldOptions.value.map((option: { value: unknown }) => String(option.value)));
  const conditions = form.incremental.conditions
    .filter((condition) => condition.field.trim() && allowed.has(condition.field))
    .map((condition, index) => ({
      field: condition.field.trim(),
      logic: index === 0 ? undefined : condition.logic === 'OR' ? 'OR' as const : 'AND' as const,
    }));
  return conditions.length
    ? { enabled: true, conditions }
    : { enabled: false, conditions: [] as Array<{ field: string; logic?: 'AND' | 'OR' }> };
}

onMounted(initialize);

// Mirror the legacy detail form's deep watch so SQL/YAML artifacts update as
// soon as a Vben field changes.
watch(
  form,
  () => emit('change'),
  { deep: true },
);

function applyArtifact(
  artifact: {
  sql?: string;
  flinkDeploymentYaml?: string;
  cronJobYaml?: string;
  },
  options: { markCustom?: boolean } = {},
) {
  if (!artifact) return;
  const resources = readArtifactResources(artifact as ArtifactPreview);
  const schedule = readArtifactSchedule(artifact as ArtifactPreview);
  const endpoints = parseSqlArtifactEndpoints(artifact.sql ?? '');
  const sourcePath = endpoints.source;
  const targetPath = endpoints.target;
  if (options.markCustom) form.sqlMode = 'custom';
  if (form.sqlMode === 'custom') form.sqlOverride = artifact.sql ?? '';
  Object.assign(form.resources, {
    ...Object.fromEntries(Object.entries(resources).filter(([, value]) => value !== undefined)),
  });
  if (schedule.cron !== undefined) {
    form.schedule = { enabled: Boolean(schedule.enabled), cron: schedule.cron || '0 0 * * *' };
  }
  if (sourcePath?.length) {
    if (sourcePath.length >= 3) {
      form.sourceCatalog = sourcePath[0] ?? form.sourceCatalog;
      form.sourceDatabase = sourcePath[1] ?? form.sourceDatabase;
      form.sourceTable = sourcePath.slice(2).join('.') || form.sourceTable;
    } else if (sourcePath.length === 2) {
      form.sourceDatabase = sourcePath[0] ?? form.sourceDatabase;
      form.sourceTable = sourcePath[1] ?? form.sourceTable;
    }
  }
  if (targetPath?.length) {
    if (targetPath.length >= 3) {
      form.targetCatalog = targetPath[0] ?? form.targetCatalog;
      form.targetDatabase = targetPath[1] ?? form.targetDatabase;
      form.targetTable = targetPath.slice(2).join('.') || form.targetTable;
    } else if (targetPath.length === 2) {
      form.targetDatabase = targetPath[0] ?? form.targetDatabase;
      form.targetTable = targetPath[1] ?? form.targetTable;
    }
  }
  const conditions = parseSqlArtifactIncrementalConditions(artifact.sql ?? '');
  if (conditions.length) {
    form.syncMode = 'incremental';
    form.incremental.enabled = true;
    form.incremental.conditions = conditions.map((condition, index) => ({
      field: condition.field,
      logic: index === 0 ? undefined : condition.logic === 'OR' ? 'OR' : 'AND',
    }));
  }
}

function syncArtifactFromForm(artifact: ArtifactPreview) {
  return patchSqlArtifactFromForm(artifact, form);
}

defineExpose({ applyArtifact, form, ready, saving, submit, syncArtifactFromForm });
</script>

<template>
  <!-- SQL mode/custom SQL is a create-time choice. Existing task SQL is edited in the task-artifact panel below. -->
  <LegacyJobForm
    :allow-sql-mode="props.mode === 'create'"
    :cdc-source-type="isKafkaSource ? 'kafka' : sourceType === 'mysql' || sourceType === 'mongodb' ? sourceType : 'unknown'"
    :cdc-startup-mode-options="cdcStartupModeOptions"
    :form="(form as any)"
    :incremental-field-options="incrementalFieldOptions"
    :incremental-logic-options="incrementalLogicOptions"
    :is-draft="props.mode === 'create' || props.job?.status === 'draft'"
    :lakehouse-catalog-error="catalogError"
    :lakehouse-catalog-loading="catalogLoading"
    :mode="props.mode === 'create' ? 'create' : 'detail'"
    :readonly-source-label="selectedSource?.name || form.sourceId || props.job?.sourceId || ''"
    :saving="saving || Boolean(props.saving)"
    :show-incremental-config="showIncrementalConfig"
    :show-task-kind-back="showBack ?? false"
    :task-back-label="props.initialSourceId ? '返回数据源选择' : '重新选择任务类型'"
    :task-kind-label="taskKindLabel"
    :source-database-options="sourceDatabaseOptions"
    :source-is-lakehouse="sourceIsLakehouse"
    :source-lakehouse-options="sourceLakehouseOptions"
    :source-locked="Boolean(initialCreateSourceId)"
    :source-options="sourceOptions"
    :sql-mode-options="sqlModeOptions"
    :sync-mode-options="syncModeOptions"
    :table-options="tableOptions"
    :target-is-lakehouse="targetIsLakehouse"
    :show-clickhouse-sink="targetIsClickHouse"
    :show-kafka-config="isKafkaSource"
    :show-runtime-resources="true"
    :target-options="targetOptions"
    :custom-sql-placeholder="customSqlPlaceholder"
    @add-incremental="handleAddIncremental"
    @back="emit('back')"
    @cancel="emit('cancel')"
    @clear-incremental="handleClearIncremental"
    @remove-incremental="handleRemoveIncremental"
    @source-change="handleSourceChange"
    @source-database-change="handleSourceDatabaseChange"
    @source-table-change="handleSourceTableChange"
    @submit="submit"
    @target-change="handleTargetChange"
    @toggle-incremental="handleToggleIncremental"
  />
</template>
