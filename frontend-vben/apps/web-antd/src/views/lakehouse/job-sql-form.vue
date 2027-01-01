<script lang="ts" setup>
import type {
  ArtifactPreview,
  JobCreationPurpose,
  KafkaField,
  KafkaJobConfig,
  SyncJob,
  UsableSource,
  UsableSourceTable,
} from '#/lakehouse-api';

import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';

import { Button, Collapse, CollapsePanel, message } from 'ant-design-vue';

import LegacyJobForm from './components/AntJobConfigForm.vue';
import SqlJoinFields from './components/SqlJoinFields.vue';
import { api } from '#/lakehouse-api';
import {
  generateMultiSql,
  parseMultiSql,
  type SqlColumn,
  type SqlJoin,
  type SqlPlan,
  type SqlTable,
} from './utils/sqlMultiSource';
import {
  patchSqlArtifactFromForm,
  readArtifactResources,
  readArtifactSchedule,
} from './utils/jobArtifactPreview';
import {
  patchJobSqlFields,
  readJobSqlFields,
} from './utils/jobEditMapping';
import { isPostgresSourceType } from './utils/jobCreation';
import {
  buildKafkaSubmission,
  kafkaFieldsToJsonSchema,
  kafkaJsonSchemaToFields,
  kafkaMessageSchemaModeFor,
  kafkaSchemaFieldsFromSample,
  type KafkaMessageSchemaMode,
  type KafkaSchemaOrigin,
} from './utils/kafkaMessageSchema';
import {
  NEW_JOB_RESOURCE_DEFAULTS,
  resourceFormValuesForEdit,
  resourceValuesForCreate,
} from './utils/jobResourceDefaults';
import { parseJobSaveError } from './utils/jobSaveError';
import {
  buildJobSqlDraftPayload,
  describeSqlDraftChange,
  needsSqlDraftConfirmation,
  schemaFromQualifiedTable,
  targetTableForSourceSelection,
} from './utils/sqlDraftPayload';

const props = defineProps<{
  batchReadonly?: boolean;
  creationPurpose?: JobCreationPurpose;
  hideSaveAsSql?: boolean;
  initialSourceId?: string;
  job?: SyncJob | null;
  mode: 'create' | 'edit';
  saving?: boolean;
  showBack?: boolean;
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
const sqlJoins = ref<SqlJoin[]>([]);
const sqlColumns = ref<SqlColumn[]>([]);
let multiSqlManual = false;
let multiDetachedPlan: SqlPlan | null = null;
let lastTrackedSql = '';
const sqlJoinFieldsRef = ref<{
  validate?: () => Promise<void>;
} | null>(null);
const legacyFormRef = ref<{
  revealField?: (field: string | number | Array<string | number>) => void | Promise<void>;
} | null>(null);
const kafkaCardRef = ref<HTMLElement | null>(null);
const draftToolsActiveKeys = ref<Array<string | number>>([]);
const batchPreviewActiveKeys = ref<Array<string | number>>([]);
const kafkaAdvancedActiveKeys = ref<Array<string | number>>([]);
const kafkaSchemaMode = ref<KafkaMessageSchemaMode>('fields');
const kafkaSchemaOrigin = ref<KafkaSchemaOrigin>('json');
type KafkaTopicSampleStatus =
  | 'empty'
  | 'error'
  | 'idle'
  | 'loading'
  | 'manual'
  | 'success';
const kafkaSampleStatus = ref<KafkaTopicSampleStatus>('idle');
let kafkaSchemaRequestSeq = 0;
let kafkaSchemaTopicKey = '';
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
  sourceSchema: '',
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
let artifactSnapshot: Partial<ArtifactPreview> | null = null;
let syncedFormSnapshot: Record<string, any> | null = null;

function cloneFormSnapshot() {
  return JSON.parse(JSON.stringify(form)) as Record<string, any>;
}

function sourceTableMatches(
  table: UsableSourceTable,
  target: { sourceDatabase: string; sourceSchema: string; sourceTable: string },
) {
  const wantedTable = target.sourceTable.trim().toLowerCase();
  if (!wantedTable) return false;
  const database = String(table.databaseName ?? '')
    .trim()
    .toLowerCase();
  const wantedDatabase = target.sourceDatabase.trim().toLowerCase();
  if (wantedDatabase && database && database !== wantedDatabase) return false;
  const tableName = String(table.tableName ?? '')
    .trim()
    .toLowerCase();
  if (!tableName) return false;
  if (tableName === wantedTable) return true;
  const wantedSchema = target.sourceSchema.trim().toLowerCase();
  if (wantedSchema && tableName === `${wantedSchema}.${wantedTable}`) return true;
  // PostgreSQL catalogs may return a schema-qualified table name while the SQL
  // path only carries the table segment.
  return (tableName.split('.').pop() ?? tableName) === (wantedTable.split('.').pop() ?? wantedTable);
}

function syncSourceTableIdFromSql() {
  const matched = sourceTables.value.find((table) => sourceTableMatches(table, form));
  if (matched) {
    form.sourceTableId = matched.id;
  } else if (form.sourceTableId) {
    const current = sourceTables.value.find((table) => table.id === form.sourceTableId);
    if (current && !sourceTableMatches(current, form)) {
      form.sourceTableId = '';
    } else if (!current && sourceTables.value.length) {
      form.sourceTableId = '';
    }
  }
}

function applyMappedSqlFields(sql: string, previousSql: string) {
  const next = readJobSqlFields(sql, form);
  const previous = readJobSqlFields(previousSql, form);
  let sourceChanged = false;

  for (const key of [
    'targetCatalog',
    'targetDatabase',
    'targetTable',
    'sourceCatalog',
    'sourceDatabase',
    'sourceTable',
  ] as const) {
    const nextValue = next[key];
    if (nextValue === undefined || nextValue === null) continue;
    const oldValue = previous[key] ?? '';
    if (String(nextValue) === String(oldValue)) continue;
    (form as any)[key] = nextValue;
    if (key.startsWith('source')) sourceChanged = true;
  }

  if (next.kafka && typeof next.kafka === 'object') {
    const previousKafka = previous.kafka ?? {};
    for (const [key, value] of Object.entries(next.kafka)) {
      if (value === undefined || value === null) continue;
      if ((previousKafka as Record<string, any>)[key] === value) continue;
      (form.kafka as Record<string, any>)[key] = value;
    }
  }

  if (next.cdc && typeof next.cdc === 'object') {
    const previousCdc = previous.cdc ?? {};
    for (const [key, value] of Object.entries(next.cdc)) {
      if (value === undefined || value === null) continue;
      if ((previousCdc as Record<string, any>)[key] === value) continue;
      (form.cdc as Record<string, any>)[key] = value;
    }
  }

  if (next.incremental && typeof next.incremental === 'object') {
    const previousIncremental = previous.incremental ?? {};
    const nextConditions = JSON.stringify(next.incremental.conditions ?? []);
    const previousConditions = JSON.stringify(previousIncremental.conditions ?? []);
    const nextEnabled = Boolean(next.incremental.enabled);
    const previousEnabled = Boolean(previousIncremental.enabled);
    if (nextConditions !== previousConditions || nextEnabled !== previousEnabled) {
      if (Array.isArray(next.incremental.conditions)) {
        form.incremental.conditions = next.incremental.conditions.map(
          (condition: { field: string; logic?: 'AND' | 'OR' }) => ({
            field: condition.field,
            logic: condition.logic,
          }),
        );
      }
      form.incremental.enabled = nextEnabled;
    }
  }

  if (sourceChanged) {
    syncSourceTableIdFromSql();
    void loadSourceTableDetail();
  } else {
    const matched = sourceTables.value.find((table) => sourceTableMatches(table, form));
    if (matched && (!form.sourceTableId || !sourceTables.value.some((table) => table.id === form.sourceTableId))) {
      form.sourceTableId = matched.id;
    }
  }
}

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
const isKafkaSource = computed(
  () =>
    props.creationPurpose === 'kafka' ||
    props.job?.creationPurpose === 'kafka' ||
    sourceType.value === 'kafka',
);
const isSqlProcessLakehouse = computed(
  () =>
    (props.creationPurpose === 'sql' || props.job?.creationPurpose === 'sql') &&
    sourceIsLakehouse.value &&
    !isKafkaSource.value,
);
const multiMainTable = computed<SqlTable>(() => ({
  catalog: String(form.sourceCatalog ?? '').trim(),
  database: String(form.sourceDatabase ?? '').trim(),
  table: String(form.sourceTable ?? '').trim(),
}));
const multiTargetTable = computed<SqlTable>(() => ({
  catalog: String(form.targetCatalog ?? '').trim() || 'lakehouse',
  database: String(form.targetDatabase ?? '').trim(),
  table: String(form.targetTable ?? '').trim(),
}));
const isPostgresSource = computed(() => isPostgresSourceType(sourceType.value));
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
    .filter(
      (table) =>
        isKafkaSource.value ||
        !form.sourceDatabase ||
        table.databaseName === form.sourceDatabase,
    )
    .filter(
      (table) =>
        !isPostgresSource.value ||
        !form.sourceSchema ||
        schemaFromQualifiedTable(table.tableName) === form.sourceSchema,
    )
    .map((table) => ({
      label: isKafkaSource.value
        ? table.tableName || table.id
        : `${table.databaseName}.${table.tableName}`,
      value: table.id,
    }));
  // Keep an existing task's selected source table visible while the catalog
  // request is still loading (or when an older source no longer returns it).
  if (form.sourceTableId && !options.some((option) => option.value === form.sourceTableId)) {
    options.unshift({
      label: isKafkaSource.value
        ? form.sourceTable || form.sourceTableId
        : `${form.sourceDatabase || '-'}.${form.sourceTable || form.sourceTableId}`,
      value: form.sourceTableId,
    });
  }
  return options;
});
const sourceSchemaOptions = computed(() => {
  if (!isPostgresSource.value) return [];
  const schemas = new Set<string>();
  for (const table of sourceTables.value) {
    if (form.sourceDatabase && table.databaseName !== form.sourceDatabase) continue;
    const schema = schemaFromQualifiedTable(table.tableName);
    if (schema) schemas.add(schema);
  }
  // Older catalogs may not qualify table names yet. PostgreSQL still needs an
  // explicit schema choice before a table can be selected.
  if (!schemas.size) schemas.add('public');
  return [...schemas].map((value) => ({ label: value, value }));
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
  const cdc = { label: 'CDC 任务', value: 'cdc' };
  if (isKafkaSource.value) {
    return [cdc];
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

const CREATION_PURPOSE_TASK_LABELS: Record<JobCreationPurpose, string> = {
  batch: '批同步',
  cdc: 'CDC 任务',
  kafka: 'Kafka 流式',
  sql: 'SQL 加工',
};
const taskKindLabel = computed(() => {
  const purpose = props.creationPurpose ?? props.job?.creationPurpose;
  return (purpose && CREATION_PURPOSE_TASK_LABELS[purpose]) || 'SQL 加工';
});
const showSourceBackLabel = computed(() =>
  props.mode === 'create' &&
  (props.creationPurpose === 'kafka' || props.creationPurpose === 'cdc')
    ? '重新选择同步源'
    : '重新选择任务类型',
);
const kafkaAdvancedSummary = computed(() => {
  const group = form.kafka.consumerGroup.trim() || '自动生成消费组';
  const schema =
    kafkaSchemaMode.value === 'schema'
      ? form.kafka.jsonSchema.trim()
        ? 'JSON Schema'
        : '未配置 JSON Schema'
      : form.kafka.fields.length
        ? `${form.kafka.fields.length} 个字段`
        : '未配置字段';
  return `${group} · ${schema}`;
});

const draftToolsSummary = computed(() =>
  draftFields.value.length
    ? `已选 ${draftFields.value.length} 个字段`
    : '默认 SELECT * · 字段可选',
);

function revealFormField(field: string | number | Array<string | number>) {
  void legacyFormRef.value?.revealField?.(field);
}

function cancelKafkaSchemaRequest() {
  kafkaSchemaRequestSeq += 1;
}

function clearKafkaSchemaState() {
  cancelKafkaSchemaRequest();
  form.kafka.fields = [];
  form.kafka.jsonSchema = '';
  kafkaSchemaMode.value = 'fields';
  kafkaSchemaOrigin.value = 'json';
  kafkaSampleStatus.value = 'idle';
  kafkaAdvancedActiveKeys.value = [];
  kafkaSchemaTopicKey = '';
}

function openKafkaAdvanced() {
  if (!kafkaAdvancedActiveKeys.value.includes('kafka-advanced')) {
    kafkaAdvancedActiveKeys.value = [
      ...kafkaAdvancedActiveKeys.value,
      'kafka-advanced',
    ];
  }
}

function markKafkaSchemaManualEdit() {
  cancelKafkaSchemaRequest();
  if (kafkaSampleStatus.value !== 'idle') {
    kafkaSampleStatus.value = 'manual';
  }
}

function enterKafkaManualConfig() {
  kafkaSchemaMode.value = 'fields';
  kafkaSchemaOrigin.value = 'json';
  kafkaSampleStatus.value = 'manual';
  openKafkaAdvanced();
}

function handleKafkaSchemaModeChange(event?: unknown) {
  const target = (event as { target?: { value?: unknown } } | null)?.target;
  const nextMode =
    target?.value === 'schema' || target?.value === 'fields'
      ? target.value
      : kafkaSchemaMode.value;
  if (nextMode === kafkaSchemaMode.value) return;
  if (nextMode === 'schema') {
    const hasFieldRows = form.kafka.fields.some(
      (field) =>
        Boolean(String(field.name ?? '').trim()) ||
        Boolean(String(field.dataType ?? '').trim()),
    );
    if (kafkaSchemaOrigin.value === 'fields' || hasFieldRows) {
      const converted = kafkaFieldsToJsonSchema(form.kafka.fields, {
        existingSchema: form.kafka.jsonSchema,
        schemaOrigin: kafkaSchemaOrigin.value,
      });
      if (!converted.ok) {
        message.warning(converted.message);
        return;
      }
      form.kafka.jsonSchema = converted.jsonSchema;
      kafkaSchemaOrigin.value = 'fields';
    }
    markKafkaSchemaManualEdit();
    kafkaSchemaMode.value = 'schema';
    return;
  }
  if (form.kafka.jsonSchema.trim()) {
    const parsed = kafkaJsonSchemaToFields(form.kafka.jsonSchema, {
      allowEmptyProperties:
        kafkaSchemaOrigin.value === 'fields' &&
        form.kafka.fields.length === 0,
    });
    if (!parsed.ok) {
      message.warning(parsed.message);
      return;
    }
    form.kafka.fields = parsed.fields;
    kafkaSchemaOrigin.value = 'fields';
  }
  kafkaSchemaMode.value = 'fields';
  markKafkaSchemaManualEdit();
}

function addKafkaField() {
  markKafkaSchemaManualEdit();
  form.kafka.fields.push({
    name: '',
    dataType: 'STRING',
    nullable: true,
    isPrimaryKey: false,
  });
}

function removeKafkaField(index: number) {
  markKafkaSchemaManualEdit();
  form.kafka.fields.splice(index, 1);
}

async function sampleKafkaTopicSchema() {
  if (!isKafkaSource.value || !form.sourceId || !form.sourceTableId) return;
  const sourceId = form.sourceId;
  const tableId = form.sourceTableId;
  const seq = ++kafkaSchemaRequestSeq;
  kafkaSampleStatus.value = 'loading';
  try {
    const result = await api.getKafkaSchema(sourceId, tableId);
    if (seq !== kafkaSchemaRequestSeq) return;
    if (
      !isKafkaSource.value ||
      form.sourceId !== sourceId ||
      form.sourceTableId !== tableId
    ) {
      return;
    }
    const fields = kafkaSchemaFieldsFromSample(result);
    if (!fields.length) {
      form.kafka.fields = [];
      form.kafka.jsonSchema = '';
      kafkaSchemaMode.value = 'fields';
      kafkaSchemaOrigin.value = 'json';
      kafkaSampleStatus.value = 'empty';
      return;
    }
    form.kafka.fields = fields;
    form.kafka.jsonSchema = '';
    kafkaSchemaMode.value = 'fields';
    kafkaSchemaOrigin.value = 'json';
    kafkaSampleStatus.value = 'success';
  } catch {
    if (seq !== kafkaSchemaRequestSeq) return;
    if (
      !isKafkaSource.value ||
      form.sourceId !== sourceId ||
      form.sourceTableId !== tableId
    ) {
      return;
    }
    form.kafka.fields = [];
    form.kafka.jsonSchema = '';
    kafkaSchemaMode.value = 'fields';
    kafkaSchemaOrigin.value = 'json';
    kafkaSampleStatus.value = 'error';
  }
}

async function revealKafkaSection(part: 'identity' | 'schema') {
  if (props.creationPurpose === 'sql') {
    void legacyFormRef.value?.revealField?.('sourceId');
  }
  await nextTick();
  await nextTick();
  const root = kafkaCardRef.value;
  if (!root) return;
  root.scrollIntoView({ behavior: 'smooth', block: 'center' });
  const fieldRoot = part === 'schema'
    ? root.querySelector('[data-kafka-schema]')
    : root.querySelector('[data-kafka-identity]');
  const focusable = fieldRoot?.matches('input, textarea, .ant-select-selector')
    ? fieldRoot
    : fieldRoot?.querySelector(
        'input:not([disabled]), textarea:not([disabled]), .ant-select-selector',
      );
  if (focusable instanceof HTMLElement) {
    focusable.focus({ preventScroll: true });
  }
}

function normalizeType(type?: string) {
  if (
    type === 'mysql' ||
    type === 'mongodb' ||
    type === 'postgres' ||
    type === 'postgresql' ||
    type === 'pgsql' ||
    type === 'kafka' ||
    type === 'lakehouse'
  ) {
    return type === 'postgres' || type === 'pgsql' ? 'postgresql' : type;
  }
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
    if (isKafkaSource.value) {
      const selected = form.sourceTableId
        ? sourceTables.value.find((table) => table.id === form.sourceTableId)
        : undefined;
      if (selected) {
        form.sourceDatabase = selected.databaseName || form.sourceDatabase || '';
        form.sourceTable = selected.tableName || form.sourceTable || selected.id;
      } else if (!form.sourceDatabase && sourceTables.value.length) {
        const databases = [
          ...new Set(
            sourceTables.value
              .map((table) => table.databaseName)
              .filter(Boolean),
          ),
        ];
        if (databases.length === 1) form.sourceDatabase = databases[0]!;
      }
    }
  } catch {
    sourceTables.value = [];
  } finally {
    sourceTablesLoading.value = false;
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
      if (isKafkaSource.value) {
        // Kafka 的完整 Topic（例如 orders.events）是业务标识，详情中的短名不能覆盖它。
        form.sourceTable =
          form.sourceTable ||
          sourceTableDetail.value.tableName ||
          form.sourceTableId;
        form.sourceSchema = '';
      } else {
        form.sourceTable = sourceTableDetail.value.tableName ?? form.sourceTable;
        form.sourceSchema =
          schemaFromQualifiedTable(sourceTableDetail.value.tableName) ||
          form.sourceSchema;
      }
    }
  } catch {
    sourceTableDetail.value = null;
  }
}

async function handleSourceChange() {
  clearKafkaSchemaState();
  resetMultiSqlConfig();
  form.kafka.consumerGroup = '';
  form.sourceTableId = '';
  form.sourceTable = '';
  form.sourceDatabase = '';
  form.sourceSchema = '';
  draftFields.value = [];
  sourceTableDetail.value = null;
  handleClearIncremental();
  alignEndpointModes();
  if (!sourceIsLakehouse.value) {
    // Keep the user's explicit target choice. Only the default empty target
    // falls back to the platform lakehouse.
    if (!form.targetSourceId) {
      form.targetSourceId = '__lakehouse__';
      form.targetCatalog = 'lakehouse';
    }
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
  form.sourceSchema = '';
  draftFields.value = [];
  sourceTableDetail.value = null;
  handleClearIncremental();
}

function handleSourceSchemaChange() {
  form.sourceTableId = '';
  form.sourceTable = '';
  draftFields.value = [];
  sourceTableDetail.value = null;
  handleClearIncremental();
}

function handleSourceTableChange(value: string | number) {
  const selected = sourceTables.value.find((table) => table.id === String(value));
  if (!selected) return;
  const previousTable = form.sourceTable;
  form.sourceTableId = selected.id;
  draftFields.value = [];
  if (isKafkaSource.value) {
    // Kafka Topic 名本身就是业务标识（例如 orders.events），不能按点号拆成
    // 库/表；完整 Topic 保留在 sourceTable，所属库自动从主题元数据带出。
    form.sourceDatabase = selected.databaseName || form.sourceDatabase || '';
    form.sourceTable = selected.tableName || selected.id;
    form.sourceSchema = '';
    const nextTopicKey = `${form.sourceId}\u0000${selected.id}`;
    if (kafkaSchemaTopicKey !== nextTopicKey) {
      clearKafkaSchemaState();
      kafkaSchemaTopicKey = nextTopicKey;
      void sampleKafkaTopicSchema();
    }
  } else {
    form.sourceDatabase = selected.databaseName;
    form.sourceTable = selected.tableName;
    form.sourceSchema =
      schemaFromQualifiedTable(selected.tableName) || form.sourceSchema;
  }
  if (!form.targetTable || form.targetTable === previousTable) {
    form.targetTable = targetTableForSourceSelection(
      sourceType.value,
      selected.tableName,
    );
  }
  void loadSourceTableDetail();
}

function handleTargetChange() {
  handleClearIncremental();
  alignEndpointModes();
  if (!targetIsLakehouse.value) {
    resetMultiSqlConfig();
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
  const supportsCdc =
    (sourceKind === 'mysql' ||
      sourceKind === 'mongodb' ||
      sourceKind === 'kafka') &&
    targetIsLakehouse.value;
  if (
    (sourceKind === 'mongodb' || sourceKind === 'kafka') &&
    targetIsLakehouse.value
  ) {
    form.syncMode = 'cdc';
  } else if (form.syncMode === 'cdc' && !supportsCdc) {
    form.syncMode = 'overwrite';
  }
  // 模式切换只同步 enabled 标记，不清空已填的调度、CDC 或增量条件；提交时由
  // normalize*ForSubmit 按当前模式裁剪，切回原模式即可恢复用户输入。
  form.cdc.enabled = form.syncMode === 'cdc';
}

function handleToggleIncremental() {
  form.incremental.enabled = !form.incremental.enabled;
  if (form.incremental.enabled) {
    if (form.incremental.conditions.length === 0) {
      form.incremental.conditions.push({ field: defaultIncrementalField(), logic: undefined });
    }
    alignIncrementalConditions();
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

function runtimeErrorMessage(cause: unknown, fallback: string) {
  if (typeof cause === 'string' && cause.trim()) return cause.trim();
  if (
    cause &&
    typeof cause === 'object' &&
    'message' in cause &&
    typeof (cause as { message?: unknown }).message === 'string' &&
    String((cause as { message: string }).message).trim()
  ) {
    return String((cause as { message: string }).message).trim();
  }
  return fallback;
}

function safeParseMultiSql(sql: string): SqlPlan | null {
  try {
    return parseMultiSql(String(sql ?? ''));
  } catch {
    return null;
  }
}

function cloneSqlJoins(value: SqlJoin[]) {
  return value.map((join) => ({
    table: {
      catalog: String(join.table?.catalog ?? '').trim(),
      database: String(join.table?.database ?? '').trim(),
      table: String(join.table?.table ?? '').trim(),
    },
    type: join.type === 'INNER' ? ('INNER' as const) : ('LEFT' as const),
    left: Number(join.left),
    leftKey: String(join.leftKey ?? '').trim(),
    rightKey: String(join.rightKey ?? '').trim(),
  }));
}

function cloneSqlColumns(value: SqlColumn[]) {
  return value.map((column) => ({
    source: Number(column.source),
    field: String(column.field ?? '').trim(),
    alias: String(column.alias ?? '').trim(),
  }));
}

function restoreMultiPlanToForm(plan: SqlPlan) {
  clearMultiSqlManualBinding();
  form.sourceId = '__lakehouse__';
  form.sourceTableId = '';
  form.sourceCatalog = plan.main.catalog;
  form.sourceDatabase = plan.main.database;
  form.sourceSchema = '';
  form.sourceTable = plan.main.table;
  form.targetSourceId = '__lakehouse__';
  form.targetCatalog = plan.target.catalog;
  form.targetDatabase = plan.target.database;
  form.targetTable = plan.target.table;
  form.syncMode = plan.overwrite ? 'overwrite' : 'incremental';
  form.cdc.enabled = false;
  sqlJoins.value = cloneSqlJoins(plan.joins);
  sqlColumns.value = cloneSqlColumns(plan.columns);
}

function restoreMultiPlanFromSql(sql: string) {
  const plan = safeParseMultiSql(sql);
  if (!plan) return null;
  restoreMultiPlanToForm(plan);
  return plan;
}

function currentSqlPlan(): SqlPlan {
  return {
    main: { ...multiMainTable.value },
    joins: cloneSqlJoins(sqlJoins.value),
    columns: cloneSqlColumns(sqlColumns.value),
    target: { ...multiTargetTable.value },
    overwrite: form.syncMode !== 'incremental',
  };
}

function clearMultiSqlManualBinding() {
  multiSqlManual = false;
  multiDetachedPlan = null;
}

function markMultiSqlManualDetached() {
  multiSqlManual = true;
  multiDetachedPlan = currentSqlPlan();
}

function resetMultiSqlConfig() {
  sqlJoins.value = [];
  sqlColumns.value = [];
  clearMultiSqlManualBinding();
}

function handleManualSqlOverride(sql: string) {
  if (!isSqlProcessLakehouse.value) return;
  const nextSql = String(sql ?? '');
  lastTrackedSql = nextSql;
  const parsed = safeParseMultiSql(nextSql);
  if (parsed) {
    restoreMultiPlanToForm(parsed);
    return;
  }
  if (sqlJoins.value.length > 0 && nextSql.trim()) {
    // 用户明确手写的复杂 SQL 优先：保留当前关联配置与 SQL 正文，解除旧绑定；
    // 若之后再修改关联表配置，仍会要求重新生成并应用候选 SQL。
    markMultiSqlManualDetached();
  } else {
    clearMultiSqlManualBinding();
  }
}

function handleSqlOverrideBlur() {
  if (!isSqlProcessLakehouse.value) return;
  const nextSql = String(form.sqlOverride ?? '');
  if (nextSql === lastTrackedSql) return;
  handleManualSqlOverride(nextSql);
}

function canonicalSqlPlan(plan: SqlPlan) {
  return JSON.stringify({
    main: [
      String(plan.main.catalog ?? '').trim(),
      String(plan.main.database ?? '').trim(),
      String(plan.main.table ?? '').trim(),
    ],
    joins: (plan.joins ?? []).map((join) => [
      String(join.table?.catalog ?? '').trim(),
      String(join.table?.database ?? '').trim(),
      String(join.table?.table ?? '').trim(),
      join.type === 'INNER' ? 'INNER' : 'LEFT',
      Number(join.left),
      String(join.leftKey ?? '').trim(),
      String(join.rightKey ?? '').trim(),
    ]),
    columns: (plan.columns ?? []).map((column) => [
      Number(column.source),
      String(column.field ?? '').trim(),
      String(column.alias ?? '').trim(),
    ]),
    target: [
      String(plan.target.catalog ?? '').trim(),
      String(plan.target.database ?? '').trim(),
      String(plan.target.table ?? '').trim(),
    ],
    overwrite: Boolean(plan.overwrite),
  });
}

function sameSqlPlan(left: SqlPlan, right: SqlPlan) {
  return canonicalSqlPlan(left) === canonicalSqlPlan(right);
}

function tableLabel(table: SqlTable) {
  return `${table.catalog}.${table.database}.${table.table}`;
}

function validateMultiPlanShape(plan: SqlPlan) {
  const main = plan.main;
  if (!main.catalog || !main.database || !main.table) {
    throw new Error('请补全主表 Catalog、库和表');
  }
  const target = plan.target;
  if (!target.catalog || !target.database || !target.table) {
    throw new Error('请补全目标表 Catalog、库和表');
  }
  if (plan.joins.length === 0) {
    throw new Error('请至少配置一个关联表');
  }
  if (plan.columns.length === 0) {
    throw new Error('请至少配置一个输出列');
  }
  if (main.catalog !== target.catalog) {
    throw new Error(
      `主表与目标表必须位于同一 Catalog（${main.catalog} / ${target.catalog}），仅支持同 Catalog 湖仓 SQL 加工`,
    );
  }
  for (let index = 0; index < plan.joins.length; index += 1) {
    const join = plan.joins[index]!;
    const label = `第 ${index + 1} 个关联表`;
    if (!join.table.catalog || !join.table.database || !join.table.table) {
      throw new Error(`${label}信息不完整，请选择关联表`);
    }
    if (join.table.catalog !== main.catalog) {
      throw new Error(
        `${label}必须与主表位于同一 Catalog（${main.catalog}），仅支持同 Catalog 湖仓 SQL 加工`,
      );
    }
    if (join.type !== 'LEFT' && join.type !== 'INNER') {
      throw new Error(`${label}的连接类型无效`);
    }
    if (
      !Number.isInteger(join.left) ||
      join.left < 0 ||
      join.left > index
    ) {
      throw new Error(`${label}左侧只能引用主表或其之前的关联表`);
    }
    if (!join.leftKey || !join.rightKey) {
      throw new Error(`${label}缺少关联字段`);
    }
  }
  const outputNames = new Set<string>();
  for (let index = 0; index < plan.columns.length; index += 1) {
    const column = plan.columns[index]!;
    const label = `第 ${index + 1} 个输出列`;
    if (
      !Number.isInteger(column.source) ||
      column.source < 0 ||
      column.source > plan.joins.length
    ) {
      throw new Error(`${label}引用的表索引无效`);
    }
    if (!column.field) {
      throw new Error(`${label}字段不能为空`);
    }
    const outputName = column.alias || column.field;
    if (outputNames.has(outputName)) {
      throw new Error(`输出列名称重复："${outputName}"`);
    }
    outputNames.add(outputName);
  }
  if (!catalogTables.value.length) {
    throw new Error('湖仓数据目录尚未加载，无法校验目标表，请稍后重试');
  }
  const targetExists = catalogTables.value.some(
    (table) =>
      String(table.catalog ?? '').trim() === target.catalog &&
      String(table.database ?? '').trim() === target.database &&
      String(table.table ?? '').trim() === target.table,
  );
  if (!targetExists) {
    throw new Error(
      `目标表 ${tableLabel(target)} 不是当前 Catalog 下已存在的湖仓表，仅支持选择同 Catalog 已有目标表`,
    );
  }
}

async function validateMultiTargetAndColumns(plan: SqlPlan) {
  const target = plan.target;
  let structure: Awaited<ReturnType<typeof api.getLakehouseTableStructure>>;
  try {
    structure = await api.getLakehouseTableStructure(
      target.catalog,
      target.database,
      target.table,
    );
  } catch (cause) {
    throw new Error(
      `获取目标表 ${tableLabel(target)} 结构失败：${runtimeErrorMessage(cause, '请确认目标表存在')}`,
    );
  }
  const fields = Array.isArray(structure?.fields)
    ? structure.fields.map((field) => String(field?.name ?? '').trim())
    : [];
  if (plan.columns.length !== fields.length) {
    throw new Error(
      `输出列数量（${plan.columns.length}）与目标表 ${target.database}.${target.table} 的列数量（${fields.length}）不一致，请调整输出列`,
    );
  }
  for (let index = 0; index < plan.columns.length; index += 1) {
    const column = plan.columns[index]!;
    const outputName = column.alias || column.field;
    const targetField = fields[index] ?? '';
    if (outputName !== targetField) {
      throw new Error(
        `输出列顺序与目标表 ${target.database}.${target.table} 不一致：第 ${index + 1} 列输出为「${outputName}」，目标表字段为「${targetField}」`,
      );
    }
  }
}

async function validateAndBuildMultiPlan() {
  const validator = sqlJoinFieldsRef.value?.validate;
  if (typeof validator === 'function') {
    try {
      await validator.call(sqlJoinFieldsRef.value);
    } catch (cause) {
      throw new Error(
        runtimeErrorMessage(cause, '关联配置校验失败，请检查关联表和输出列'),
      );
    }
  }
  const plan = currentSqlPlan();
  validateMultiPlanShape(plan);
  await validateMultiTargetAndColumns(plan);
  return plan;
}

async function generateMultiSqlCandidate(): Promise<string> {
  const plan = await validateAndBuildMultiPlan();
  try {
    return generateMultiSql(plan);
  } catch (cause) {
    throw new Error(runtimeErrorMessage(cause, '生成多表 SQL 失败'));
  }
}

function hasMultiSourceConfig() {
  return isSqlProcessLakehouse.value && sqlJoins.value.length > 0;
}

async function ensureAppliedMultiSqlBeforeSubmit() {
  if (!isSqlProcessLakehouse.value) return true;
  if (props.mode === 'create') {
    const current = String(form.sqlOverride ?? '');
    if (current !== lastTrackedSql) {
      handleManualSqlOverride(current);
    }
  }
  const currentSql = String(form.sqlOverride ?? '');
  const parsed = safeParseMultiSql(currentSql);
  const hasJoins = sqlJoins.value.length > 0;
  if (!hasJoins && !parsed) return true;
  if (!hasJoins) {
    message.warning('关联配置已变更，请先生成候选 SQL 并确认应用后再保存');
    return false;
  }
  if (!parsed) {
    if (
      multiSqlManual &&
      multiDetachedPlan !== null &&
      sameSqlPlan(currentSqlPlan(), multiDetachedPlan)
    ) {
      return true;
    }
    if (multiSqlManual) {
      message.warning('关联配置已变更，请先生成候选 SQL 并确认应用后再保存');
      return false;
    }
    message.warning(
      '关联配置尚未生成并应用候选 SQL，请先生成候选 SQL 并确认应用后再保存，不能提交旧单表 SQL',
    );
    return false;
  }
  if (!sameSqlPlan(parsed, currentSqlPlan())) {
    message.warning('关联配置已变更，请先生成候选 SQL 并确认应用后再保存');
    return false;
  }
  return true;
}

function applyJob(job: SyncJob) {
  const kafka = normalizeKafkaForm(
    job.kafka ?? (job.cdc as { kafka?: KafkaJobConfig } | undefined)?.kafka,
  );
  cancelKafkaSchemaRequest();
  kafkaSampleStatus.value = 'idle';
  kafkaAdvancedActiveKeys.value = [];
  kafkaSchemaMode.value = kafkaMessageSchemaModeFor(kafka);
  kafkaSchemaOrigin.value = 'json';
  Object.assign(form, {
    name: job.name,
    sourceId: isLakehouseId(job.sourceId) ? '__lakehouse__' : job.sourceId,
    sourceTableId: job.sourceTableId ?? '',
    sourceCatalog: job.sourceCatalog ?? 'lakehouse',
    sourceDatabase: job.sourceDatabase ?? '',
    sourceSchema: schemaFromQualifiedTable(job.sourceTable),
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
    kafka,
    sqlOverride: job.sqlOverride ?? '',
  });
  kafkaSchemaTopicKey =
    form.sourceId && form.sourceTableId
      ? `${form.sourceId}\u0000${form.sourceTableId}`
      : '';
  sqlJoins.value = [];
  sqlColumns.value = [];
  clearMultiSqlManualBinding();
  if ((props.creationPurpose ?? job.creationPurpose) === 'sql') {
    const plan = safeParseMultiSql(form.sqlOverride);
    if (plan) {
      restoreMultiPlanToForm(plan);
    }
  }
  lastTrackedSql = form.sqlOverride;
}

async function initialize() {
  try {
    await Promise.all([loadSources(), loadCatalogTables()]);
    if (props.mode === 'edit' && props.job) {
      applyJob(props.job);
    } else {
      form.sourceId =
        props.initialSourceId ??
        (props.creationPurpose === 'sql' ? '__lakehouse__' : '');
      form.sourceCatalog =
        props.creationPurpose === 'sql' ? 'lakehouse' : form.sourceCatalog;
      form.sourceDatabase = '';
      form.sourceTable = '';
      form.sourceTableId = '';
      if (props.creationPurpose === 'sql') {
        form.sqlMode = 'custom';
      }
      if (props.creationPurpose === 'kafka') {
        form.syncMode = 'cdc';
      }
      cancelKafkaSchemaRequest();
      kafkaSampleStatus.value = 'idle';
      kafkaAdvancedActiveKeys.value = [];
      kafkaSchemaTopicKey = '';
      kafkaSchemaMode.value = 'fields';
      kafkaSchemaOrigin.value = 'json';
    }
    alignEndpointModes();
    await loadSourceTables();
    await loadSourceTableDetail();
    lastTrackedSql = form.sqlOverride;
    syncedFormSnapshot = cloneFormSnapshot();
  } finally {
    syncedFormSnapshot = cloneFormSnapshot();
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
    syncedFormSnapshot = cloneFormSnapshot();
  },
);

interface SqlFormSubmitOptions {
  artifactOverrides?: Partial<
    Pick<ArtifactPreview, 'sql' | 'flinkDeploymentYaml' | 'cronJobYaml'>
  >;
  sql?: string;
  expectedUpdatedAt?: string;
}

function handleLegacySubmit() {
  if (props.mode === 'edit') return;
  void submit();
}

async function submit(options: SqlFormSubmitOptions = {}) {
  if (!form.name.trim()) {
    message.warning('请输入任务名');
    revealFormField('name');
    return;
  }
  if (!(await ensureAppliedMultiSqlBeforeSubmit())) return;
  const sqlPurpose = props.creationPurpose === 'sql';
  if (!form.sourceId && !sqlPurpose) {
    message.warning('请选择同步源');
    revealFormField('sourceId');
    return;
  }
  if (sourceIsLakehouse.value && !sqlPurpose) {
    if (!form.sourceCatalog || !form.sourceDatabase || !form.sourceTable) {
      message.warning('请补全湖仓源表');
      revealFormField(
        !form.sourceCatalog
          ? 'sourceCatalog'
          : !form.sourceDatabase
            ? 'sourceDatabase'
            : 'sourceTable',
      );
      return;
    }
  } else if (
    !sqlPurpose &&
    !sourceIsLakehouse.value &&
    !isKafkaSource.value &&
    !form.sourceTableId
  ) {
    message.warning('请选择源表');
    revealFormField('sourceTableId');
    return;
  } else if (!sqlPurpose && isKafkaSource.value && !form.sourceTableId) {
    message.warning('请选择 Kafka Topic');
    revealFormField('sourceTableId');
    void revealKafkaSection('identity');
    return;
  }
  if (
    !sqlPurpose &&
    (!form.targetDatabase.trim() || !form.targetTable.trim())
  ) {
    message.warning('请补全目标库和目标表');
    revealFormField(!form.targetDatabase.trim() ? 'targetDatabase' : 'targetTable');
    return;
  }
  if (form.schedule.enabled && !form.schedule.cron.trim()) {
    message.warning('请输入 Cron 表达式');
    revealFormField(['schedule', 'cron']);
    return;
  }
  if (
    form.syncMode === 'cdc' &&
    !isKafkaSource.value &&
    form.cdc.startupMode === 'timestamp' &&
    !form.cdc.startupTimestampMillis
  ) {
    message.warning('请选择 CDC 开始消费时间');
    revealFormField(['cdc', 'startupTimestampMillis']);
    return;
  }
  let kafka: KafkaJobConfig | undefined;
  if (isKafkaSource.value) {
    try {
      kafka = normalizeKafkaForSubmit();
    } catch {
      return;
    }
  }
  if (showIncrementalConfig.value && form.incremental.enabled) {
    await loadSourceTableDetail();
    if (!incrementalFieldOptions.value.length) {
      message.warning('源表字段未加载，无法配置增量条件');
      revealFormField('incremental');
      return;
    }
    alignIncrementalConditions();
  }
  saving.value = true;
  try {
    const incremental = normalizeIncrementalForSubmit();
    const sqlText = options.sql ?? form.sqlOverride;
    const customSql = sqlPurpose || form.sqlMode === 'custom';
    const payload: Record<string, unknown> = {
      name: form.name.trim(),
      sourceId: form.sourceId,
      sourceTableId: form.sourceTableId,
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
      creationPurpose: props.creationPurpose,
      sqlMode: customSql ? 'custom' : form.sqlMode,
      sqlOverride: customSql ? sqlText : '',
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
    if (props.mode === 'edit' && props.job) {
      payload.artifactOverrides = options.artifactOverrides ?? {};
      delete payload.sqlMode;
      delete payload.sqlOverride;
    }
    const saved =
      props.mode === 'edit' && props.job
        ? await api.updateJob(
            props.job.id,
            payload as any,
            options.expectedUpdatedAt ?? props.job.updatedAt,
          )
        : await api.createJob({ ...payload, jobType: 'sql_sync' } as any);
    message.success(props.mode === 'edit' ? '任务配置已保存' : '同步任务已创建');
    emit('saved', saved);
  } catch (cause) {
    const info = parseJobSaveError(cause);
    if (info.conflict) {
      message.warning(`${info.message} 当前草稿已保留，请刷新后重试。`);
    } else {
      message.error(info.message || '任务配置保存失败');
    }
  } finally {
    saving.value = false;
  }
}

function normalizeKafkaForm(config?: KafkaJobConfig) {
  return {
    consumerGroup: String(config?.consumerGroup ?? '').trim(),
    startupMode:
      config?.startupMode === 'latest-offset' ||
      config?.startupMode === 'group-offsets'
        ? config.startupMode
        : ('earliest-offset' as const),
    jsonSchema: String(config?.jsonSchema ?? ''),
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

function normalizeKafkaForSubmit(): KafkaJobConfig {
  const result = buildKafkaSubmission(
    normalizeKafkaForm(form.kafka),
    kafkaSchemaMode.value,
    { schemaOrigin: kafkaSchemaOrigin.value },
  );
  if (!result.ok) {
    if (result.section === 'schema') openKafkaAdvanced();
    message.warning(result.message);
    void revealKafkaSection(result.section);
    throw new Error(result.message);
  }
  return result.kafka;
}

const draftFields = ref<string[]>([]);
const showSqlDraftTools = computed(
  () => props.mode === 'create' && props.creationPurpose === 'sql',
);
const showMultiSqlDraftTools = computed(
  () =>
    showSqlDraftTools.value &&
    isSqlProcessLakehouse.value &&
    sqlJoins.value.length > 0,
);
const draftFieldOptions = computed(() => incrementalFieldOptions.value);

function buildDraftSelection() {
  return buildJobSqlDraftPayload({
    sourceId: form.sourceId,
    sourceTableId: form.sourceTableId,
    sourceCatalog: form.sourceCatalog,
    sourceDatabase: form.sourceDatabase,
    sourceTable: form.sourceTable,
    targetSourceId: form.targetSourceId,
    targetCatalog: form.targetCatalog,
    targetDatabase: form.targetDatabase,
    targetTable: form.targetTable,
    syncMode: form.syncMode,
    incremental: form.incremental,
    fields: draftFields.value,
  });
}

/**
 * Batch sync owns a generated SQL preview only. The preview comes from the
 * backend draft endpoint (never a local fake SELECT), and users cannot edit
 * the SQL of the sync task.
 */
const batchPreviewSql = ref('');
const batchPreviewLoading = ref(false);
const batchPreviewError = ref('');
let batchPreviewSeq = 0;
let batchPreviewTimer: ReturnType<typeof setTimeout> | undefined;

function canRefreshBatchPreview() {
  return Boolean(
    form.sourceTable.trim() &&
      form.targetDatabase.trim() &&
      form.targetTable.trim(),
  );
}

async function refreshBatchPreview() {
  if (!props.batchReadonly || props.mode !== 'create') return;
  const seq = ++batchPreviewSeq;
  if (!canRefreshBatchPreview()) {
    batchPreviewSql.value = '';
    batchPreviewError.value = '';
    batchPreviewLoading.value = false;
    return;
  }
  batchPreviewLoading.value = true;
  batchPreviewError.value = '';
  try {
    const result = await api.generateJobSqlDraft(buildDraftSelection());
    if (seq !== batchPreviewSeq) return;
    batchPreviewSql.value = result.sql ?? '';
  } catch (cause) {
    if (seq !== batchPreviewSeq) return;
    batchPreviewSql.value = '';
    batchPreviewError.value =
      cause instanceof Error ? cause.message : 'SQL 预览生成失败';
  } finally {
    if (seq === batchPreviewSeq) batchPreviewLoading.value = false;
  }
}

function scheduleBatchPreview() {
  if (!props.batchReadonly || props.mode !== 'create') return;
  // Invalidate any in-flight response as soon as the form changes, not only
  // when the debounced request starts. A late response for old values must
  // never overwrite the newer selection.
  batchPreviewSeq += 1;
  if (!canRefreshBatchPreview()) {
    batchPreviewSql.value = '';
    batchPreviewError.value = '';
    batchPreviewLoading.value = false;
    return;
  }
  if (batchPreviewTimer) clearTimeout(batchPreviewTimer);
  batchPreviewTimer = setTimeout(() => {
    void refreshBatchPreview();
  }, 250);
}

watch(
  () => [
    form.sourceId,
    form.sourceTableId,
    form.sourceCatalog,
    form.sourceDatabase,
    form.sourceTable,
    form.targetSourceId,
    form.targetCatalog,
    form.targetDatabase,
    form.targetTable,
    form.syncMode,
    JSON.stringify(form.incremental),
    draftFields.value.join('\u0000'),
  ],
  scheduleBatchPreview,
);

onBeforeUnmount(() => {
  if (batchPreviewTimer) clearTimeout(batchPreviewTimer);
});

const batchPreviewLineCount = computed(() => {
  const sql = batchPreviewSql.value.trim();
  return sql ? sql.split(/\r?\n/).length : 0;
});
const batchPreviewSummary = computed(() => {
  if (batchPreviewLoading.value) return '正在生成 SQL 预览';
  if (batchPreviewError.value) return '预览生成失败';
  if (batchPreviewSql.value) return `已生成 ${batchPreviewLineCount.value} 行，只读`;
  if (canRefreshBatchPreview()) return '等待生成预览';
  return '补全源表和目标后生成';
});
const batchPreviewStatus = computed(() => {
  if (batchPreviewLoading.value) return { color: 'processing', text: '生成中' };
  if (batchPreviewError.value) return { color: 'error', text: '失败' };
  if (batchPreviewSql.value) return { color: 'success', text: '已就绪' };
  if (canRefreshBatchPreview()) return { color: 'default', text: '待生成' };
  return { color: 'warning', text: '待补全' };
});

const sqlDraftGenerating = ref(false);
const sqlDraftError = ref('');
const sqlDraftCandidate = ref('');
const sqlDraftCandidateOpen = ref(false);
let sqlDraftSeq = 0;
const sqlDraftDiffLines = computed(() =>
  describeSqlDraftChange(form.sqlOverride, sqlDraftCandidate.value).slice(0, 200),
);

async function generateSqlDraft() {
  const baseline = form.sqlOverride;
  const seq = ++sqlDraftSeq;
  const useMultiSource = hasMultiSourceConfig();
  sqlDraftGenerating.value = true;
  sqlDraftError.value = '';
  try {
    let next = '';
    if (useMultiSource) {
      next = await generateMultiSqlCandidate();
    } else {
      const result = await api.generateJobSqlDraft(buildDraftSelection());
      next = String(result.sql ?? '');
    }
    if (seq !== sqlDraftSeq) return;
    if (!next.trim()) {
      sqlDraftError.value = '后端未返回 SQL 初稿';
      return;
    }
    if (next === form.sqlOverride) {
      message.info('生成结果与当前正文一致');
      return;
    }
    if (needsSqlDraftConfirmation(form.sqlOverride, baseline)) {
      sqlDraftCandidate.value = next;
      sqlDraftCandidateOpen.value = true;
      return;
    }
    form.sqlOverride = next;
    form.sqlMode = 'custom';
    lastTrackedSql = next;
    restoreMultiPlanFromSql(next);
    message.success('SQL 初稿已生成');
  } catch (cause) {
    if (seq !== sqlDraftSeq) return;
    sqlDraftError.value =
      cause instanceof Error ? cause.message : 'SQL 初稿生成失败';
    if (useMultiSource) message.warning(sqlDraftError.value);
  } finally {
    if (seq === sqlDraftSeq) sqlDraftGenerating.value = false;
  }
}

function applySqlDraftCandidate() {
  form.sqlOverride = sqlDraftCandidate.value;
  form.sqlMode = 'custom';
  lastTrackedSql = form.sqlOverride;
  restoreMultiPlanFromSql(form.sqlOverride);
  sqlDraftCandidate.value = '';
  sqlDraftCandidateOpen.value = false;
  message.success('候选 SQL 已应用到编辑器');
}

function cancelSqlDraftCandidate() {
  sqlDraftCandidate.value = '';
  sqlDraftCandidateOpen.value = false;
}
const saveAsSqlLoading = ref(false);
const hasUnsavedChanges = computed(
  () =>
    props.mode === 'create' &&
    Boolean(form.name.trim() || form.sqlOverride.trim() || form.sourceTableId),
);

async function saveAsSqlJob() {
  if (!form.name.trim()) {
    message.warning('请先补全任务名');
    revealFormField('name');
    return;
  }
  if (!form.sourceId || !(form.sourceTableId || form.sourceTable.trim())) {
    message.warning('请先补全同步源和源表');
    revealFormField(!form.sourceId ? 'sourceId' : 'sourceTableId');
    return;
  }
  if (!form.targetDatabase.trim() || !form.targetTable.trim()) {
    message.warning('请先补全目标库和目标表');
    revealFormField(!form.targetDatabase.trim() ? 'targetDatabase' : 'targetTable');
    return;
  }
  if (!batchPreviewSql.value) {
    message.warning('SQL 预览尚未生成，请稍后重试');
    return;
  }
  saveAsSqlLoading.value = true;
  try {
    const created = await api.createJob({
      creationPurpose: 'sql',
      jobType: 'sql_sync',
      name: `${form.name.trim()} - SQL 加工`,
      sourceId: form.sourceId,
      sourceTableId: form.sourceTableId,
      sourceCatalog: form.sourceCatalog,
      sourceDatabase: form.sourceDatabase,
      sourceTable: form.sourceTable,
      targetSourceId: form.targetSourceId,
      targetCatalog: form.targetCatalog.trim() || 'lakehouse',
      targetDatabase: form.targetDatabase.trim(),
      targetTable: form.targetTable.trim(),
      syncMode: form.syncMode,
      sqlMode: 'custom',
      sqlOverride: batchPreviewSql.value,
      schedule: {
        enabled: form.schedule.enabled,
        cron: form.schedule.cron,
      },
      resources: resourceValuesForCreate(form.resources),
      incremental: normalizeIncrementalForSubmit(),
      cdc: { enabled: false },
    } as any);
    message.success('已另存为新的 SQL 加工任务，原批同步配置未改变');
    emit('saved', created);
  } catch (cause) {
    const info = parseJobSaveError(cause);
    message.error(info.message || '另存为 SQL 加工失败');
  } finally {
    saveAsSqlLoading.value = false;
  }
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
      form.sourceDatabase = selected.databaseName || form.sourceDatabase || '';
      if (isKafkaSource.value) {
        form.sourceTable = selected.tableName || selected.id;
        form.sourceSchema = '';
      } else {
        form.sourceDatabase = selected.databaseName;
        form.sourceTable = selected.tableName;
        form.sourceSchema =
          schemaFromQualifiedTable(selected.tableName) || form.sourceSchema;
      }
      // Preserve the legacy defaulting rule: changing the source table updates
      // the target table only while it still follows the previous source name.
      if (!form.targetTable || form.targetTable === previousTable) {
        form.targetTable = targetTableForSourceSelection(
          sourceType.value,
          selected.tableName,
        );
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
    form.sourceDatabase = selected.databaseName || form.sourceDatabase || '';
    if (isKafkaSource.value) {
      form.sourceTable = selected.tableName || selected.id;
      form.sourceSchema = '';
    } else {
      form.sourceDatabase = selected.databaseName;
      form.sourceTable = selected.tableName;
      form.sourceSchema =
        schemaFromQualifiedTable(selected.tableName) || form.sourceSchema;
    }
  },
  { deep: true },
);

watch(
  () => [form.sourceId, form.targetSourceId, form.syncMode],
  () => alignEndpointModes(),
);

watch(isKafkaSource, (kafka) => {
  if (kafka && props.mode === 'create') form.syncMode = 'cdc';
});

watch(incrementalFieldOptions, () => alignIncrementalConditions(), { deep: true });

function defaultIncrementalField() {
  return String(incrementalFieldOptions.value[0]?.value ?? '');
}

function alignIncrementalConditions() {
  if (!form.incremental.enabled) {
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

watch(
  [sqlJoins, sqlColumns],
  () => emit('change'),
  { deep: true },
);

watch(sourceIsLakehouse, (isLakehouse) => {
  if (!isLakehouse) resetMultiSqlConfig();
});

function applyArtifact(
  artifact: {
    sql?: string;
    flinkDeploymentYaml?: string;
    cronJobYaml?: string;
  },
  options: { markCustom?: boolean; previous?: ArtifactPreview } = {},
) {
  if (!artifact) return;
  const previous = options.previous ?? artifactSnapshot;
  const sql = artifact.sql ?? '';
  const sqlChanged = previous
    ? sql !== String(previous.sql ?? '')
    : Boolean(options.markCustom);
  const deploymentChanged =
    !previous || artifact.flinkDeploymentYaml !== previous.flinkDeploymentYaml;
  const cronChanged =
    !previous || artifact.cronJobYaml !== previous.cronJobYaml;
  const draftSql = form.sqlOverride;
  const draftWasCustom = form.sqlMode === 'custom';
  const adoptSql = sqlChanged && (options.markCustom || previous);
  if (adoptSql) {
    const nextPlan = safeParseMultiSql(sql);
    if (nextPlan) {
      restoreMultiPlanToForm(nextPlan);
    } else if (
      options.markCustom &&
      isSqlProcessLakehouse.value &&
      sqlJoins.value.length > 0 &&
      sql.trim()
    ) {
      // 手写复杂 SQL 不回写、不清空关联表表单，解除旧绑定后允许直接保存。
      markMultiSqlManualDetached();
    } else {
      applyMappedSqlFields(sql, String(previous?.sql ?? ''));
    }
  }
  if (sqlChanged && options.markCustom) {
    form.sqlMode = 'custom';
    form.sqlOverride = sql;
  } else if (draftWasCustom) {
    // A hand-written custom SQL draft always wins over a preview response.
    form.sqlMode = 'custom';
    form.sqlOverride = draftSql;
  }
  if (adoptSql) lastTrackedSql = form.sqlOverride;
  if (deploymentChanged) {
    const resources = readArtifactResources(artifact as ArtifactPreview);
    Object.assign(form.resources, {
      ...Object.fromEntries(
        Object.entries(resources).filter(([, value]) => value !== undefined),
      ),
    });
  }
  if (cronChanged) {
    const schedule = readArtifactSchedule(artifact as ArtifactPreview);
    if (schedule.cron !== undefined) {
      form.schedule = {
        enabled: Boolean(schedule.enabled),
        cron: schedule.cron || '0 0 * * *',
      };
    }
  }
  artifactSnapshot = { ...(artifact as ArtifactPreview) };
  syncedFormSnapshot = cloneFormSnapshot();
}

function syncArtifactFromForm(artifact: ArtifactPreview) {
  const previousForm = syncedFormSnapshot ?? cloneFormSnapshot();
  const result: Partial<ArtifactPreview> = {};
  const artifactSql = artifact.sql ?? '';
  const multiSql =
    safeParseMultiSql(artifactSql) !== null ||
    (isSqlProcessLakehouse.value && sqlJoins.value.length > 0);
  const patchedSql = multiSql
    ? artifactSql
    : patchJobSqlFields(artifactSql, form, previousForm);
  if (patchedSql !== (artifact.sql ?? '')) result.sql = patchedSql;
  const resourcesChanged =
    JSON.stringify(form.resources) !== JSON.stringify(previousForm.resources) ||
    Boolean(form.componentMetricsEnabled) !==
      Boolean(previousForm.componentMetricsEnabled);
  const scheduleChanged =
    JSON.stringify(form.schedule) !== JSON.stringify(previousForm.schedule);
  if (resourcesChanged || scheduleChanged) {
    const patched = patchSqlArtifactFromForm(artifact, form);
    if (
      resourcesChanged &&
      patched.flinkDeploymentYaml !== undefined
    ) {
      result.flinkDeploymentYaml = patched.flinkDeploymentYaml;
    }
    if (scheduleChanged && patched.cronJobYaml !== undefined) {
      result.cronJobYaml = patched.cronJobYaml;
    }
  }
  syncedFormSnapshot = cloneFormSnapshot();
  artifactSnapshot = { ...(artifact as ArtifactPreview), ...result };
  return result;
}

defineExpose({
  applyArtifact,
  form,
  generateMultiSqlCandidate,
  hasUnsavedChanges,
  hasMultiSourceConfig,
  ready,
  saving,
  submit,
  syncArtifactFromForm,
});
</script>

<template>
  <LegacyJobForm
    ref="legacyFormRef"
    :allow-sql-mode="!isKafkaSource && props.creationPurpose !== 'sql' && props.creationPurpose !== 'kafka' && (props.mode === 'edit' || (!props.batchReadonly && props.creationPurpose !== 'batch'))"
    :back-label="showSourceBackLabel"
    :custom-sql-always-visible="props.mode === 'create' && props.creationPurpose === 'sql'"
    :kafka-source="isKafkaSource"
    :optional-endpoints="props.creationPurpose === 'sql'"
    :show-source-schema="isPostgresSource"
    :source-schema-options="sourceSchemaOptions"
    :cdc-source-type="sourceType === 'mysql' || sourceType === 'mongodb' ? sourceType : 'unknown'"
    :cdc-startup-mode-options="cdcStartupModeOptions"
    :form="(form as any)"
    :incremental-field-options="incrementalFieldOptions"
    :incremental-logic-options="incrementalLogicOptions"
    :is-draft="true"
    :lakehouse-catalog-error="catalogError"
    :lakehouse-catalog-loading="catalogLoading"
    :mode="props.mode === 'create' ? 'create' : 'detail'"
    :readonly-source-label="selectedSource?.name || form.sourceId || props.job?.sourceId || ''"
    :saving="saving || Boolean(props.saving)"
    :show-incremental-config="showIncrementalConfig"
    :show-task-kind-back="showBack ?? false"
    :task-kind-label="taskKindLabel"
    :source-database-options="sourceDatabaseOptions"
    :source-is-lakehouse="sourceIsLakehouse && !isKafkaSource"
    :source-lakehouse-options="sourceLakehouseOptions"
    :source-options="sourceOptions"
    :sql-mode-options="sqlModeOptions"
    :sync-mode-options="syncModeOptions"
    :table-options="tableOptions"
    :target-is-lakehouse="targetIsLakehouse"
    :show-clickhouse-sink="targetIsClickHouse"
    :show-runtime-resources="true"
    :target-options="targetOptions"
    :custom-sql-placeholder="customSqlPlaceholder"
    @add-incremental="handleAddIncremental"
    @back="emit('back')"
    @cancel="emit('cancel')"
    @clear-incremental="handleClearIncremental"
    @remove-incremental="handleRemoveIncremental"
    @sql-override-blur="handleSqlOverrideBlur"
    @source-change="handleSourceChange"
    @source-database-change="handleSourceDatabaseChange"
    @source-schema-change="handleSourceSchemaChange"
    @source-table-change="handleSourceTableChange"
    @submit="handleLegacySubmit"
    @target-change="handleTargetChange"
    @toggle-incremental="handleToggleIncremental"
  >
    <template #after-source>
      <div v-if="isKafkaSource" ref="kafkaCardRef" class="task-kafka-config">
        <h4 class="task-kafka-title">Kafka 消费配置</h4>
        <div class="task-field-grid">
          <div class="task-field" data-kafka-identity>
            <label class="task-field-label" for="task-kafka-startup-mode">消费位置</label>
            <a-select
              id="task-kafka-startup-mode"
              v-model:value="form.kafka.startupMode"
              class="w-full"
            >
              <a-select-option value="earliest-offset">从最早位点开始</a-select-option>
              <a-select-option value="latest-offset">从最新位点开始</a-select-option>
              <a-select-option value="group-offsets">从 Consumer Group 位点开始</a-select-option>
            </a-select>
          </div>
        </div>

        <div class="task-kafka-sample">
          <template v-if="kafkaSampleStatus === 'loading'">
            <a-tag color="processing">正在识别消息结构</a-tag>
          </template>
          <template v-else-if="kafkaSampleStatus === 'success'">
            <a-tag color="success">
              已识别 {{ form.kafka.fields.length }} 个字段
            </a-tag>
            <Button size="small" type="link" @click="openKafkaAdvanced">
              编辑字段
            </Button>
          </template>
          <template v-else-if="kafkaSampleStatus === 'empty' || kafkaSampleStatus === 'error'">
            <span class="task-kafka-sample-status">
              {{ kafkaSampleStatus === 'error' ? '消息结构识别失败' : '未识别到消息字段' }}
            </span>
            <Button size="small" @click="enterKafkaManualConfig">
              手动配置
            </Button>
          </template>
          <template v-else-if="kafkaSampleStatus === 'manual' && (form.kafka.fields.length || form.kafka.jsonSchema.trim())">
            <a-tag>
              {{ kafkaSchemaMode === 'schema' ? 'JSON Schema' : `${form.kafka.fields.length} 个字段` }}
            </a-tag>
          </template>
        </div>

        <Collapse v-model:activeKey="kafkaAdvancedActiveKeys" class="task-inline-collapse">
          <CollapsePanel key="kafka-advanced" :force-render="true">
            <template #header>
              <div class="task-collapse-head">
                <span class="task-collapse-title">高级配置</span>
                <span class="task-collapse-summary">{{ kafkaAdvancedSummary }}</span>
              </div>
            </template>
            <div class="task-kafka-advanced">
              <div class="task-field" data-kafka-identity>
                <label class="task-field-label" for="task-kafka-consumer-group">
                  Consumer Group（选填）
                </label>
                <a-input
                  id="task-kafka-consumer-group"
                  v-model:value="form.kafka.consumerGroup"
                  placeholder="按任务ID自动生成"
                />
              </div>

              <div class="task-field task-kafka-schema-field" data-kafka-schema>
                <div class="task-kafka-schema-head">
                  <div class="task-field-label">消息结构</div>
                  <a-radio-group
                    :value="kafkaSchemaMode"
                    button-style="solid"
                    size="small"
                    @change="handleKafkaSchemaModeChange"
                  >
                    <a-radio-button value="fields">手动添加字段</a-radio-button>
                    <a-radio-button value="schema">JSON Schema</a-radio-button>
                  </a-radio-group>
                </div>
                <template v-if="kafkaSchemaMode === 'fields'">
                  <div class="task-kafka-fields-head">
                    <div class="task-field-label">消息字段</div>
                    <Button size="small" @click="addKafkaField">
                      添加字段
                    </Button>
                  </div>
                  <div v-if="form.kafka.fields.length" class="task-kafka-fields">
                    <div
                      v-for="(field, index) in form.kafka.fields"
                      :key="index"
                      class="task-kafka-field-row"
                    >
                      <a-input
                        v-model:value="field.name"
                        class="task-kafka-field-name"
                        placeholder="字段名"
                        @input="markKafkaSchemaManualEdit"
                      />
                      <a-input
                        v-model:value="field.dataType"
                        class="task-kafka-field-type"
                        placeholder="STRING"
                        @input="markKafkaSchemaManualEdit"
                      />
                      <a-checkbox
                        v-model:checked="field.nullable"
                        @change="markKafkaSchemaManualEdit"
                      >
                        可空
                      </a-checkbox>
                      <a-checkbox
                        v-model:checked="field.isPrimaryKey"
                        @change="markKafkaSchemaManualEdit"
                      >
                        主键
                      </a-checkbox>
                      <Button
                        danger
                        size="small"
                        type="text"
                        @click="removeKafkaField(index)"
                      >
                        移除
                      </Button>
                    </div>
                  </div>
                </template>
                <template v-else>
                  <a-textarea
                    id="task-kafka-json-schema"
                    v-model:value="form.kafka.jsonSchema"
                    aria-label="Kafka JSON Schema"
                    :auto-size="{ minRows: 4, maxRows: 10 }"
                    placeholder="请输入 JSON Schema"
                    @input="markKafkaSchemaManualEdit"
                  />
                </template>
              </div>
            </div>
          </CollapsePanel>
        </Collapse>
      </div>
    </template>

    <template #sql-tools>
      <div v-if="showSqlDraftTools" class="task-sql-tools">
        <div v-if="showMultiSqlDraftTools" class="task-sql-tools-body">
          <div class="task-sql-tools-row">
            <Button
              :loading="sqlDraftGenerating"
              type="primary"
              @click="generateSqlDraft"
            >
              生成初稿
            </Button>
          </div>
          <a-alert
            v-if="sqlDraftError"
            :message="sqlDraftError"
            show-icon
            type="error"
          />
        </div>
        <Collapse v-else v-model:activeKey="draftToolsActiveKeys" class="task-inline-collapse">
          <CollapsePanel key="draft-tools" :force-render="true">
            <template #header>
              <div class="task-collapse-head">
                <span class="task-collapse-title">从模板起草（可选）</span>
                <span class="task-collapse-summary">{{ draftToolsSummary }}</span>
              </div>
            </template>
            <div class="task-sql-tools-body">
              <p class="task-hint">
                选择源表、目标与字段后生成初稿；已有手写正文时会先展示对比，确认后才替换。
              </p>
              <div class="task-sql-tools-row">
                <div class="task-field task-field--grow">
                  <label class="task-field-label" for="task-sql-draft-fields">字段（可选）</label>
                  <a-select
                    id="task-sql-draft-fields"
                    v-model:value="draftFields"
                    allow-clear
                    mode="multiple"
                    :options="draftFieldOptions"
                    placeholder="默认 SELECT *，可勾选需要的字段"
                    show-search
                  />
                </div>
                <Button
                  :loading="sqlDraftGenerating"
                  type="primary"
                  @click="generateSqlDraft"
                >
                  生成初稿
                </Button>
              </div>
              <a-alert
                v-if="sqlDraftError"
                :message="sqlDraftError"
                show-icon
                type="error"
              />
            </div>
          </CollapsePanel>
        </Collapse>
      </div>
    </template>

    <template #sql-joins>
      <SqlJoinFields
        v-if="isSqlProcessLakehouse"
        ref="sqlJoinFieldsRef"
        v-model:joins="sqlJoins"
        v-model:columns="sqlColumns"
        :main="multiMainTable"
        :tables="catalogTables"
      />
    </template>

    <template #after-sections>
      <div v-if="props.batchReadonly && props.mode === 'create'" class="task-batch-preview">
        <Collapse v-model:activeKey="batchPreviewActiveKeys" class="task-inline-collapse">
          <CollapsePanel key="batch-preview" :force-render="true">
            <template #header>
              <div class="task-collapse-head">
                <span class="task-collapse-title">SQL 预览（只读）</span>
                <span class="task-collapse-summary">{{ batchPreviewSummary }}</span>
                <a-tag :color="batchPreviewStatus.color">{{ batchPreviewStatus.text }}</a-tag>
              </div>
            </template>
            <div class="task-batch-preview-body">
              <p class="task-hint">
                批同步的 SQL 由表单生成，不能直接改写原任务。需要复杂逻辑时，可点击{{ props.hideSaveAsSql ? '面板顶部' : '底部' }}「另存为 SQL 加工」创建新任务。
              </p>
              <a-spin :spinning="batchPreviewLoading">
                <pre class="task-sql-preview">{{ batchPreviewSql || (batchPreviewLoading ? '正在生成 SQL 预览...' : '选择源表和目标后显示 SQL 预览') }}</pre>
              </a-spin>
              <a-alert
                v-if="batchPreviewError"
                :message="batchPreviewError"
                show-icon
                type="error"
              />
            </div>
          </CollapsePanel>
        </Collapse>
      </div>
    </template>

    <template #footer-extra>
      <Button
        v-if="props.batchReadonly && props.mode === 'create' && !props.hideSaveAsSql"
        :disabled="!batchPreviewSql || batchPreviewLoading"
        :loading="saveAsSqlLoading"
        :title="!batchPreviewSql ? '生成 SQL 预览后可另存为新任务' : undefined"
        @click="saveAsSqlJob"
      >
        另存为 SQL 加工
      </Button>
    </template>
  </LegacyJobForm>

  <a-modal
    :open="sqlDraftCandidateOpen"
    cancel-text="保留当前正文"
    ok-text="应用候选初稿"
    title="确认应用 SQL 初稿"
    width="980px"
    @cancel="cancelSqlDraftCandidate"
    @ok="applySqlDraftCandidate"
  >
    <a-alert
      class="mb-3"
      message="当前编辑器已有正文，或生成期间内容发生了变化。请对比后再决定是否替换，取消不会丢改动。"
      show-icon
      type="warning"
    />
    <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <div>
        <div class="mb-1 text-xs text-muted-foreground">当前正文</div>
        <pre class="max-h-[320px] overflow-auto whitespace-pre-wrap rounded-lg border border-border bg-muted/40 p-3 text-xs">{{ form.sqlOverride || '（空白）' }}</pre>
      </div>
      <div>
        <div class="mb-1 text-xs text-muted-foreground">候选初稿</div>
        <pre class="max-h-[320px] overflow-auto whitespace-pre-wrap rounded-lg border border-border bg-muted/40 p-3 text-xs">{{ sqlDraftCandidate }}</pre>
      </div>
    </div>
    <div class="mt-4 max-h-[220px] overflow-auto rounded-lg border border-border p-3 font-mono text-xs">
      <div
        v-for="(line, index) in sqlDraftDiffLines"
        :key="index"
        class="whitespace-pre-wrap"
        :class="line.kind === 'added' ? 'text-green-600' : line.kind === 'removed' ? 'text-red-500' : 'text-muted-foreground'"
      >{{ line.kind === 'added' ? '+ ' : line.kind === 'removed' ? '- ' : '  ' }}{{ line.text }}</div>
    </div>
  </a-modal>
</template>

<style scoped>
.task-kafka-config {
  margin-bottom: 16px;
  padding: 12px 14px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--muted) / 0.25);
}

.task-kafka-title {
  margin: 0 0 8px;
  color: hsl(var(--foreground));
  font-size: 14px;
  font-weight: 600;
}

.task-kafka-schema-field {
  margin-top: 10px;
}

.task-kafka-sample {
  display: flex;
  min-height: 28px;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
}

.task-kafka-sample-status {
  color: hsl(var(--muted-foreground));
  font-size: 13px;
}

.task-kafka-advanced {
  display: grid;
  gap: 10px;
}

.task-kafka-schema-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}

.task-hint {
  margin: 0 0 8px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  line-height: 1.5;
}

.task-field-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px 16px;
}

.task-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.task-field--grow {
  flex: 1 1 220px;
}

.task-field-label {
  color: hsl(var(--foreground));
  font-size: 13px;
  font-weight: 500;
}

.task-required {
  color: hsl(var(--destructive));
}

.task-inline-collapse {
  margin-top: 10px;
}

.task-inline-collapse :deep(.ant-collapse-header) {
  padding: 8px 10px !important;
  align-items: center !important;
}

.task-inline-collapse :deep(.ant-collapse-content-box) {
  padding: 10px !important;
}

.task-collapse-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  min-width: 0;
}

.task-collapse-title {
  color: hsl(var(--foreground));
  font-size: 13px;
  font-weight: 600;
}

.task-collapse-summary {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  overflow-wrap: anywhere;
}

.task-kafka-schema {
  display: grid;
  gap: 10px;
}

.task-kafka-fields-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.task-kafka-fields {
  display: grid;
  gap: 8px;
}

.task-kafka-field-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.task-kafka-field-name,
.task-kafka-field-type {
  width: 180px;
  max-width: 100%;
}

.task-kafka-field-type {
  width: 140px;
}

.task-sql-tools {
  margin-top: 10px;
}

.task-sql-tools-body {
  display: grid;
  gap: 8px;
}

.task-sql-tools-row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 10px;
}

.task-batch-preview {
  margin-bottom: 16px;
}

.task-batch-preview-body {
  display: grid;
  gap: 8px;
}

.task-sql-preview {
  margin: 0;
  max-height: 240px;
  overflow: auto;
  padding: 10px 12px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--muted) / 0.4);
  color: hsl(var(--foreground));
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

@media (max-width: 720px) {
  .task-field-grid {
    grid-template-columns: 1fr;
  }

  .task-field--grow {
    flex-basis: 100%;
  }

  .task-kafka-field-name,
  .task-kafka-field-type {
    width: 100%;
  }
}
</style>
