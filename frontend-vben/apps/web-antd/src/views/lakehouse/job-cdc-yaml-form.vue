<script lang="ts" setup>
import type {
  ArtifactPreview,
  SyncJob,
  UsableSource,
  UsableSourceTable,
} from '#/lakehouse-api';

import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';
import YAML from 'yaml';

import LegacyCdcYamlForm from './components/AntCdcYamlCreateForm.vue';
import { api } from '#/lakehouse-api';
import { patchCdcYamlPreview } from '../../../legacy/utils/cdcYamlPreview';
import type { CdcRouteMode } from './utils/cdcTargetMapping';
import {
  isPostgresEndpoint,
  normalizeEndpointType,
  resolveCdcTargetMapping,
  unqualifiedTableName,
} from './utils/cdcTargetMapping';
import {
  primaryKeysForTable,
  validateCdcForm,
  type CdcValidationInput,
  type CdcValidationIssue,
} from './utils/cdcFormValidation';
import { readCdcYamlFormFromArtifacts } from './utils/cdcYamlFormParser';
import {
  autoEngineLabel,
  cdcEngineOptionsForSource,
  cdcExecutionEngineForJob,
  cdcExecutionSelectionForJob,
  cdcExecutionEngineSelectionForSourceChange,
  cdcJobTypeForEngine,
  isSqlCdcJob,
  isSqlExecutionEngineAllowed,
  isYamlExecutionEngineAllowed,
  normalizeSqlSourceTableIds,
  resolveCdcExecutionEngine,
  sqlCdcSupportsMultipleTables,
  type CdcExecutionEngine,
  type ResolvedCdcExecutionEngine,
} from './utils/cdcExecutionEngine';
import { readArtifactResources } from './utils/jobArtifactPreview';
import {
  patchJobSqlFields,
  readJobSqlFields,
} from './utils/jobEditMapping';
import { resolveCdcMysqlTaskOptions } from './utils/cdcMysqlConnectionPolicy';
import {
  NEW_JOB_RESOURCE_DEFAULTS,
  resourceFormValuesForEdit,
  resourceValuesForCreate,
  type JobResourceFormValues,
} from './utils/jobResourceDefaults';

// New cdc_yaml tasks get a larger TaskManager memory default. Keep this local
// to the CDC YAML create path so other task types, edits and copies are not
// affected by the global NEW_JOB_RESOURCE_DEFAULTS.
const NEW_CDC_YAML_RESOURCE_DEFAULTS: JobResourceFormValues = {
  ...NEW_JOB_RESOURCE_DEFAULTS,
  taskManagerMemory: '2048m',
};

function cdcYamlCreateResourceValues(
  resources?: Partial<JobResourceFormValues> | null,
): JobResourceFormValues {
  const next = {
    ...NEW_CDC_YAML_RESOURCE_DEFAULTS,
    ...(resources ?? {}),
  };
  return {
    ...next,
    jobManagerCpu:
      String(next.jobManagerCpu ?? '').trim() ||
      NEW_CDC_YAML_RESOURCE_DEFAULTS.jobManagerCpu,
    jobManagerMemory:
      String(next.jobManagerMemory ?? '').trim() ||
      NEW_CDC_YAML_RESOURCE_DEFAULTS.jobManagerMemory,
    taskManagerCpu:
      String(next.taskManagerCpu ?? '').trim() ||
      NEW_CDC_YAML_RESOURCE_DEFAULTS.taskManagerCpu,
    taskManagerMemory:
      String(next.taskManagerMemory ?? '').trim() ||
      NEW_CDC_YAML_RESOURCE_DEFAULTS.taskManagerMemory,
    taskManagerReplicas:
      Number(next.taskManagerReplicas) > 0 ? Number(next.taskManagerReplicas) : 1,
    parallelism: Number(next.parallelism) > 0 ? Number(next.parallelism) : 1,
  };
}
import {
  normalizePostgresCdcCapability,
  postgresCdcCapabilityFromError,
  postgresCdcFields,
} from './utils/postgresCdc';

interface PostgresCdcCapability {
  enabled: boolean;
  reason?: string;
}

const props = withDefaults(
  defineProps<{
    initialSourceId?: string;
    initialTargetSourceId?: string;
    job?: null | SyncJob;
    lakehouseAvailable?: boolean;
    mode: 'copy' | 'create' | 'edit';
    postgresCdcCapability?: null | PostgresCdcCapability;
    defaultTargetCatalog?: string;
    saving?: boolean;
    showBack?: boolean;
    yamlEffectiveTarget?: string;
    yamlManaged?: boolean;
  }>(),
  {
    // An omitted boolean prop is coerced to false by Vue. Only an explicit
    // false from the parent should mark the platform lakehouse unavailable.
    lakehouseAvailable: true,
  },
);

const emit = defineEmits<{
  (event: 'back'): void;
  (event: 'cancel'): void;
  (event: 'change'): void;
  (event: 'saved', job: SyncJob): void;
  (event: 'stale', job?: null | SyncJob): void;
  (event: 'switch-to-batch'): void;
}>();

const sources = ref<UsableSource[]>([]);
const sourceTables = ref<UsableSourceTable[]>([]);
const sourceTablesLoading = ref(false);
const tableDetails = ref<Record<string, any>>({});
const tableRuleLoadingIds = ref<string[]>([]);
const saving = ref(false);
const fieldErrors = ref<Record<string, string>>({});
const legacyYamlManaged = ref(false);
const postgresCapability = ref<null | PostgresCdcCapability>(
  props.postgresCdcCapability ?? null,
);
const lakehouseAvailable = computed(() => props.lakehouseAvailable !== false);
const defaultTargetCatalog = computed(() => {
  const configured = props.defaultTargetCatalog?.trim() || '';
  if (configured) return configured;
  // Never invent a platform catalog when the lakehouse configuration is
  // genuinely missing; leave the field empty and let the warning explain it.
  return lakehouseAvailable.value ? 'lakehouse' : '';
});
let resolveReady!: () => void;
const ready = new Promise<void>((resolve) => {
  resolveReady = resolve;
});
// Keep an artifact edit authoritative until Vue has flushed the form update.
// This mirrors the guard in the legacy detail form and prevents the deep form
// watcher from immediately regenerating the previous pipeline.yaml.
const syncingFromArtifact = ref(false);
let jobSeq = 0;
let sourceTablesSeq = 0;
let detailSeq = 0;

const form = reactive({
  name: '',
  executionEngine: 'auto' as CdcExecutionEngine,
  sourceId: '',
  targetSourceId: '',
  captureScope: 'table' as 'database' | 'table',
  sourceDatabase: '',
  sourceTableId: '',
  sourceTableIds: [] as string[],
  targetCatalog: '',
  targetDatabase: '',
  targetTable: '',
  routeMode: 'same-name' as CdcRouteMode,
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
  upgradeMode: 'last-state' as 'last-state' | 'savepoint' | 'stateless',
  checkpointInterval: '60s' as '30s' | '5min' | '60s',
  parallelism: 1,
  taskManagerReplicas: 1,
  slotName: '',
  publicationName: '',
  resources: { ...NEW_JOB_RESOURCE_DEFAULTS },
  tableTransforms: [] as any[],
});
let autoCreateTaskManagerMemory: string | undefined;
let artifactSnapshot: Partial<ArtifactPreview> | null = null;
let syncedFormSnapshot: Record<string, any> | null = null;

function cloneFormSnapshot() {
  return JSON.parse(JSON.stringify(form)) as Record<string, any>;
}

function currentMysqlTaskOptions() {
  return resolveCdcMysqlTaskOptions({
    formSourceId: form.sourceId,
    job: props.job as any,
    mode: props.mode,
    sourceType: sourceType.value,
  });
}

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
const isPostgres = computed(() => sourceType.value === 'postgresql');
const resolvedEngine = computed<ResolvedCdcExecutionEngine>(() => {
  if (props.mode === 'edit' && props.job) {
    const actual = cdcExecutionEngineForJob(props.job);
    if (actual) return actual;
  }
  return resolveCdcExecutionEngine(form.executionEngine, sourceType.value);
});
const isSqlEngine = computed(() => resolvedEngine.value === 'sql');
const usesYamlResources = computed(() => resolvedEngine.value === 'yaml');
const executionEngineOptions = computed(() =>
  cdcEngineOptionsForSource(sourceType.value).map((option) =>
    option.value === 'auto' && sourceType.value !== 'unknown'
      ? { ...option, label: autoEngineLabel(sourceType.value) }
      : option,
  ),
);
const executionEngineDisabled = computed(() => props.mode === 'edit');
const sourceMaxCount = computed(() => {
  if (isPostgres.value) return 1;
  if (!isSqlEngine.value) return undefined;
  return sqlCdcSupportsMultipleTables(sourceType.value) ? undefined : 1;
});

function applyCreateResourceDefaults(force = false) {
  if (props.mode !== 'create') return;
  const defaults = usesYamlResources.value
    ? NEW_CDC_YAML_RESOURCE_DEFAULTS
    : NEW_JOB_RESOURCE_DEFAULTS;
  if (force) {
    form.resources = { ...defaults };
  } else {
    if (
      autoCreateTaskManagerMemory === undefined ||
      form.resources.taskManagerMemory !== autoCreateTaskManagerMemory
    ) {
      // Keep manual resource edits when the user switches source type.
      autoCreateTaskManagerMemory = undefined;
      return;
    }
    // Only the TaskManager memory default differs between source types.
    form.resources.taskManagerMemory = defaults.taskManagerMemory;
  }
  autoCreateTaskManagerMemory = defaults.taskManagerMemory;
}

watch(usesYamlResources, () => {
  if (props.mode !== 'create') return;
  applyCreateResourceDefaults();
});
const yamlManaged = computed(() => props.yamlManaged === true || legacyYamlManaged.value);
const readOnlyMapping = computed(() => false);
const primaryKeyPolicy = computed(() => isPostgres.value ? 'source-only' as const : 'custom' as const);
const sourceBackLabel = computed(() =>
  props.mode === 'create' && !props.job ? '重新选择同步源' : '重新选择任务类型',
);
const sourceOptions = computed(() => {
  const options: Array<{
    description?: string;
    disabled?: boolean;
    label: string;
    value: string;
  }> = [];
  for (const source of sources.value) {
    const type = normalizeEndpointType(source.type);
    if (type === 'mysql' || type === 'mongodb') {
      options.push({
        label: `${source.name}（${endpointTypeLabel(type)}）`,
        value: source.id,
      });
      continue;
    }
    if (type !== 'postgresql') continue;
    const enabled = postgresCapability.value?.enabled === true;
    const current = form.sourceId === source.id;
    options.push({
      description: enabled ? '' : '当前环境未启用 PostgreSQL CDC',
      disabled: !enabled && !current,
      label: enabled
        ? `${source.name}（PostgreSQL）`
        : `${source.name}（PostgreSQL · ${current ? '当前任务' : 'CDC 未启用'}）`,
      value: source.id,
    });
  }
  if (form.sourceId && !options.some((option) => option.value === form.sourceId)) {
    options.unshift({
      label: `${selectedSource.value?.name ?? form.sourceId}（${endpointTypeLabel(sourceType.value)}）`,
      value: form.sourceId,
    });
  }
  return options;
});
const targetOptions = computed(() => {
  const options: Array<{ label: string; value: string }> = [];
  if (lakehouseAvailable.value) {
    options.push({ label: '平台湖仓 · Iceberg', value: '__lakehouse__' });
  }
  if (!isSqlEngine.value) {
    for (const source of sources.value) {
      if (source.type !== 'mongodb') continue;
      options.push({
        label: `${source.name}（MongoDB）`,
        value: source.id,
      });
    }
  }
  if (form.targetSourceId && !options.some((option) => option.value === form.targetSourceId)) {
    options.push({ label: form.targetSourceId, value: form.targetSourceId });
  }
  return options;
});
const sourceDatabaseOptions = computed(() => {
  const databases = selectedSource.value?.databases?.length
    ? selectedSource.value.databases
    : selectedSource.value?.databaseName
      ? [selectedSource.value.databaseName]
      : [];
  const options = databases.map((database) => ({ label: database, value: database }));
  if (form.sourceDatabase && !options.some((option) => option.value === form.sourceDatabase)) {
    options.unshift({ label: form.sourceDatabase, value: form.sourceDatabase });
  }
  return options;
});
const targetDatabaseOptions = computed(() => {
  if (targetType.value === 'lakehouse') return [];
  const databases = selectedTarget.value?.databases?.length
    ? selectedTarget.value.databases
    : selectedTarget.value?.databaseName
      ? [selectedTarget.value.databaseName]
      : [];
  const options = databases.map((database) => ({ label: database, value: database }));
  if (form.targetDatabase && !options.some((option) => option.value === form.targetDatabase)) {
    options.unshift({ label: form.targetDatabase, value: form.targetDatabase });
  }
  return options;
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
      label: `${form.sourceDatabase || databaseNameFromTableId(tableId) || '-'}.${savedSourceTableName() || tableNameFromTableId(tableId)}`,
      value: tableId,
    });
  }
  return options;
});
const selectedTables = computed<UsableSourceTable[]>(() => {
  const byId = new Map(sourceTables.value.map((table) => [table.id, table]));
  return form.sourceTableIds.map((tableId) => {
    const table = byId.get(tableId);
    if (table) return table;
    const savedTableName = form.sourceTableIds.length === 1 ? savedSourceTableName() : '';
    return {
      id: tableId,
      databaseName: databaseNameFromTableId(tableId) || form.sourceDatabase,
      tableName: savedTableName || tableNameFromTableId(tableId),
      primaryKey: '',
      updateColumn: '',
    };
  });
});
const mapping = computed(() => resolveCdcTargetMapping({
  captureScope: form.captureScope,
  managedTarget: props.yamlEffectiveTarget,
  routeMode: form.routeMode,
  sourceDatabase: form.sourceDatabase,
  sourceTables: selectedTables.value.map((table) => ({
    databaseName: table.databaseName,
    id: table.id,
    tableName: unqualifiedTableName(table.tableName),
  })),
  targetCatalog: form.targetCatalog,
  targetDatabase: form.targetDatabase,
  targetTable: form.targetTable,
  targetType: targetType.value,
}));
function endpointTypeLabel(type: string) {
  if (type === 'mysql') return 'MySQL';
  if (type === 'mongodb') return 'MongoDB';
  if (type === 'postgresql') return 'PostgreSQL';
  if (type === 'lakehouse') return 'Iceberg';
  return 'CDC';
}

function tableNameFromTableId(tableId: string) {
  const value = String(tableId ?? '');
  const separator = value.lastIndexOf('.');
  return separator >= 0 ? value.slice(separator + 1) : value;
}

function savedSourceTableName() {
  if (props.mode !== 'edit' && props.mode !== 'copy') return '';
  return unqualifiedTableName(props.job?.sourceTable);
}

function databaseNameFromTableId(tableId: string) {
  const value = String(tableId ?? '');
  const separator = value.indexOf('.');
  return separator > 0 ? value.slice(0, separator) : '';
}

async function loadPostgresCapability() {
  if (props.postgresCdcCapability !== undefined) {
    postgresCapability.value = normalizePostgresCdcCapability(props.postgresCdcCapability);
    return;
  }
  // The API/types owner may add this method in parallel. Resolve it at runtime
  // so this form can use the shared parent API without a local API fork.
  const getter = (api as unknown as {
    getPostgresCdcCapability?: () => Promise<unknown>;
  }).getPostgresCdcCapability;
  if (typeof getter !== 'function') return;
  try {
    postgresCapability.value = normalizePostgresCdcCapability(await getter.call(api));
  } catch {
    postgresCapability.value = postgresCdcCapabilityFromError(undefined);
  }
}

async function loadSources() {
  try {
    sources.value = await api.getUsableSources();
  } catch {
    sources.value = [];
  }
}

async function loadSourceTables() {
  const seq = ++sourceTablesSeq;
  const sourceId = form.sourceId;
  if (!sourceId) {
    sourceTables.value = [];
    sourceTablesLoading.value = false;
    return;
  }
  sourceTablesLoading.value = true;
  try {
    const tables = await api.getUsableSourceTables(sourceId);
    if (seq !== sourceTablesSeq || form.sourceId !== sourceId) return;
    sourceTables.value = tables;
  } catch {
    if (seq === sourceTablesSeq && form.sourceId === sourceId) {
      sourceTables.value = [];
    }
  } finally {
    if (seq === sourceTablesSeq) {
      sourceTablesLoading.value = false;
    }
  }
}

async function loadTableDetails(ids = form.sourceTableIds) {
  if (!form.sourceId) return;
  const sourceId = form.sourceId;
  const seq = ++detailSeq;
  const missing = ids.filter((id) => !tableDetails.value[id]);
  if (!missing.length) return;
  tableRuleLoadingIds.value = [
    ...new Set([...tableRuleLoadingIds.value, ...missing]),
  ];
  await Promise.all(
    missing.map(async (id) => {
      try {
        const detail = await api.getUsableSourceTable(sourceId, id);
        if (seq !== detailSeq || form.sourceId !== sourceId) return;
        tableDetails.value = { ...tableDetails.value, [id]: detail };
      } catch {
        // The rules editor can still render the selected table summary.
      }
    }),
  );
  if (seq === detailSeq) {
    tableRuleLoadingIds.value = tableRuleLoadingIds.value.filter(
      (id) => !missing.includes(id) || !tableDetails.value[id],
    );
  }
}

function applySqlEngineConstraints() {
  if (!isSqlEngine.value) return;
  form.captureScope = 'table';
  form.targetSourceId = lakehouseAvailable.value ? '__lakehouse__' : '';
  if (form.targetSourceId === '__lakehouse__' && !form.targetCatalog.trim()) {
    form.targetCatalog = defaultTargetCatalog.value;
  }
  if (form.sourceTableIds.length > 1) {
    form.routeMode = 'same-name';
    form.targetTable = '';
  }
}

function handleExecutionEngineChange() {
  if (props.mode === 'edit') {
    form.executionEngine = cdcExecutionSelectionForJob(props.job);
    return;
  }
  if (form.executionEngine === 'yaml' && !isYamlExecutionEngineAllowed(sourceType.value)) {
    form.executionEngine = 'auto';
  }
  if (form.executionEngine === 'sql' && !isSqlExecutionEngineAllowed(sourceType.value)) {
    form.executionEngine = 'auto';
  }
  if (
    isSqlEngine.value &&
    !sqlCdcSupportsMultipleTables(sourceType.value) &&
    form.sourceTableIds.length > 1
  ) {
    // SQL single-table engines must not silently drop selected tables. Clear
    // the incompatible selection so the operator explicitly selects one.
    form.sourceTableIds = [];
    form.sourceTableId = '';
    form.targetTable = '';
    form.tableTransforms = [];
  }
  applySqlEngineConstraints();
  clearFieldErrors();
}

async function handleSourceChange() {
  // Invalidate any table metadata response that was requested for the old
  // source before clearing the dependent fields.
  sourceTablesSeq += 1;
  detailSeq += 1;
  sourceTables.value = [];
  sourceTablesLoading.value = false;
  tableDetails.value = {};
  tableRuleLoadingIds.value = [];
  form.sourceDatabase = '';
  form.sourceTableId = '';
  form.sourceTableIds = [];
  form.targetTable = '';
  form.tableTransforms = [];
  clearFieldErrors();
  if (!form.sourceId) return;
  if (props.mode !== 'edit') {
    form.executionEngine = cdcExecutionEngineSelectionForSourceChange(
      form.executionEngine,
      sourceType.value,
    );
  }
  normalizeStartupForSource();
  if (isPostgres.value) {
    form.captureScope = 'table';
    form.startupMode = 'initial';
    form.upgradeMode = 'last-state';
    form.slotName = '';
    form.publicationName = '';
  }
  applySqlEngineConstraints();
  await loadSourceTables();
}

function handleSourceDatabaseChange() {
  detailSeq += 1;
  form.sourceTableId = '';
  form.sourceTableIds = [];
  form.targetTable = '';
  form.tableTransforms = [];
  tableDetails.value = {};
  tableRuleLoadingIds.value = [];
  if (form.captureScope === 'database') {
    form.targetTable = '';
    form.routeMode = 'same-name';
  }
  clearFieldErrors();
}

function handleTargetChange() {
  if (isSqlEngine.value) {
    form.targetSourceId = lakehouseAvailable.value ? '__lakehouse__' : '';
    if (!form.targetCatalog.trim()) form.targetCatalog = defaultTargetCatalog.value;
    clearFieldErrors();
    return;
  }
  if (targetType.value === 'lakehouse') {
    if (!form.targetCatalog.trim()) form.targetCatalog = defaultTargetCatalog.value;
  } else {
    form.targetCatalog = '';
    form.routeMode = 'same-name';
    form.targetTable = '';
  }
  clearFieldErrors();
}

function handleScopeChange() {
  if (form.captureScope === 'database') {
    form.sourceTableIds = [];
    form.sourceTableId = '';
    form.targetTable = '';
    form.routeMode = form.routeMode === 'custom' ? 'custom' : 'same-name';
    form.tableTransforms = [];
    clearFieldErrors();
    return;
  }
  form.targetTable = '';
  form.routeMode = form.routeMode === 'custom' ? 'custom' : 'same-name';
  clearFieldErrors();
}

function handleTableRuleLoad(tableId: string) {
  void loadTableDetails([tableId]);
}

function normalizeStartupForSource() {
  if (isPostgres.value) {
    form.serverId = '';
    form.startupOffsetFile = '';
    form.startupOffsetPos = '';
    form.startupTimestampMillis = '';
    form.startupMode = 'initial';
    form.upgradeMode = 'last-state';
    return;
  }
  if (sourceType.value === 'mongodb') {
    form.serverId = '';
    form.startupOffsetFile = '';
    form.startupOffsetPos = '';
    if (!['initial', 'latest-offset', 'timestamp'].includes(form.startupMode)) {
      form.startupMode = 'initial';
    }
    return;
  }
  if (!['earliest-offset', 'initial', 'latest-offset', 'specific-offset', 'timestamp'].includes(form.startupMode)) {
    form.startupMode = 'initial';
  }
}

function normalizeUpgradeMode(value: unknown, fallback: 'last-state' | 'savepoint' | 'stateless') {
  return value === 'last-state' || value === 'savepoint' || value === 'stateless'
    ? value
    : fallback;
}

function normalizeStartupMode(value: unknown, fallback: typeof form.startupMode) {
  const mode = String(value ?? '');
  return mode === 'initial' ||
    mode === 'earliest-offset' ||
    mode === 'latest-offset' ||
    mode === 'specific-offset' ||
    mode === 'timestamp'
    ? mode as typeof form.startupMode
    : fallback;
}

function inferJobRouteMode(
  saved: unknown,
  captureScope: 'database' | 'table',
  sourceTableName: string,
  targetTable: string,
  sourceDatabase: string,
): CdcRouteMode {
  if (
    saved === 'custom' ||
    saved === 'custom-table' ||
    saved === 'database-prefix' ||
    saved === 'same-name'
  ) {
    return saved;
  }
  if (captureScope === 'database' || !targetTable || !sourceTableName) {
    return 'same-name';
  }
  if (targetTable === sourceTableName) return 'same-name';
  if (targetTable === `${sourceDatabase}_${sourceTableName}`) return 'database-prefix';
  return 'custom-table';
}

function isCreationPurpose(value: unknown) {
  return value === 'batch' || value === 'cdc' || value === 'kafka' || value === 'sql';
}

function applyJob(job: SyncJob) {
  const cdcYaml = (job.cdcYaml ?? {}) as Record<string, unknown>;
  const cdc = (job.cdc ?? {}) as Record<string, unknown>;
  const jobSource = sources.value.find((source) => source.id === job.sourceId);
  const jobIsPostgres = isPostgresEndpoint(jobSource?.type);
  const jobIsSql = isSqlCdcJob(job);
  const persistedEngine = cdcExecutionSelectionForJob(job);
  const actualEngine = cdcExecutionEngineForJob(job);
  const captureScope = jobIsPostgres || jobIsSql || cdcYaml.captureScope !== 'database' && job.sourceTable !== '*'
    ? 'table'
    : 'database';
  const configuredSourceTableIds = Array.isArray(cdc.sourceTableIds)
    ? cdc.sourceTableIds.map(String).filter(Boolean)
    : Array.isArray(cdcYaml.sourceTableIds)
      ? cdcYaml.sourceTableIds.map(String).filter(Boolean)
      : [];
  const sourceTableIds = captureScope === 'database'
    ? []
    : jobIsSql && sqlCdcSupportsMultipleTables(jobSource?.type)
      ? normalizeSqlSourceTableIds(configuredSourceTableIds.length ? configuredSourceTableIds : [job.sourceTableId])
      : configuredSourceTableIds.length
        ? configuredSourceTableIds
        : [job.sourceTableId].filter(Boolean);
  const sourceTableName = String(
    job.sourceTable && job.sourceTable !== '*' ? job.sourceTable : '',
  ).split('.').pop() ?? '';
  const configuredTargetTable = String(
    job.targetTable || cdcYaml.targetTable || '',
  ).trim();
  let routeMode = inferJobRouteMode(
    cdcYaml.routeMode,
    captureScope,
    sourceTableName,
    configuredTargetTable === '*' ? '' : configuredTargetTable,
    String(job.sourceDatabase || cdcYaml.sourceDatabase || ''),
  );
  const targetTableValue = configuredTargetTable;
  if (props.mode === 'copy' && routeMode === 'custom') {
    routeMode = targetTableValue && !targetTableValue.includes('.')
      ? 'custom-table'
      : 'same-name';
  }
  const customOverride = Boolean(
    job.sqlMode === 'custom' &&
      (job.sqlOverride?.trim() || job.flinkDeploymentOverride?.trim()),
  );
  const persistedTargetSourceId = job.targetSourceId ?? '__lakehouse__';
  const persistedTargetCatalog = String(
    job.targetCatalog ||
      cdcYaml.targetCatalog ||
      (persistedTargetSourceId === '__lakehouse__' ? defaultTargetCatalog.value : ''),
  );
  legacyYamlManaged.value = props.mode === 'edit' && (
    customOverride ||
    cdcYaml.routeMode === 'custom' ||
    cdcYaml.yamlManaged === true
  );
  Object.assign(form, {
    name: props.mode === 'copy' ? '' : job.name,
    executionEngine: props.mode === 'edit' ? persistedEngine : (actualEngine ?? persistedEngine),
    sourceId: job.sourceId ?? '',
    targetSourceId: persistedTargetSourceId,
    captureScope,
    sourceDatabase: String(job.sourceDatabase || cdcYaml.sourceDatabase || ''),
    sourceTableId: sourceTableIds[0] ?? job.sourceTableId ?? '',
    sourceTableIds,
    targetCatalog: persistedTargetCatalog,
    targetDatabase: String(job.targetDatabase || cdcYaml.targetDatabase || ''),
    targetTable: targetTableValue === '*' ? '' : targetTableValue,
    routeMode,
    schemaEvolution:
      (cdcYaml.schemaEvolution as typeof form.schemaEvolution) ?? 'lenient',
    icebergFormatVersion: String(cdcYaml.icebergFormatVersion ?? '2'),
    startupMode: normalizeStartupMode(
      cdc.startupMode ?? cdcYaml.startupMode,
      'initial',
    ),
    startupTimestampMillis: String(cdc.startupTimestampMillis ?? cdcYaml.startupTimestampMillis ?? ''),
    startupOffsetFile: String(cdc.startupOffsetFile ?? cdcYaml.startupOffsetFile ?? ''),
    startupOffsetPos: String(cdc.startupOffsetPos ?? cdcYaml.startupOffsetPos ?? ''),
    serverId: String(cdc.serverId ?? cdcYaml.serverId ?? ''),
    serverTimeZone: String(cdc.serverTimeZone ?? cdcYaml.serverTimeZone ?? 'Asia/Shanghai'),
    upgradeMode: normalizeUpgradeMode(
      cdc.upgradeMode ?? cdcYaml.upgradeMode,
      'last-state',
    ),
    checkpointInterval:
      (cdcYaml.checkpointInterval as typeof form.checkpointInterval) ?? '60s',
    parallelism: job.resources?.parallelism ?? 1,
    taskManagerReplicas: job.resources?.taskManagerReplicas ?? 1,
    slotName: String(cdc.slotName ?? ''),
    publicationName: String(cdc.publicationName ?? ''),
    resources: resourceFormValuesForEdit(job.resources),
    tableTransforms: Array.isArray(cdc.tableTransforms)
      ? cdc.tableTransforms
      : Array.isArray(cdcYaml.tableTransforms)
        ? cdcYaml.tableTransforms
        : [],
  });
  if (jobIsPostgres) {
    form.captureScope = 'table';
    form.startupMode = 'initial';
    form.upgradeMode = 'last-state';
    form.slotName = props.mode === 'copy' ? '' : form.slotName;
  }
  if (props.mode !== 'edit') {
    if (form.executionEngine === 'yaml' && !isYamlExecutionEngineAllowed(sourceType.value)) {
      form.executionEngine = 'auto';
    }
    if (form.executionEngine === 'sql' && !isSqlExecutionEngineAllowed(sourceType.value)) {
      form.executionEngine = 'auto';
    }
  }
  applySqlEngineConstraints();
  if (jobIsPostgres) {
    form.captureScope = 'table';
    form.startupMode = 'initial';
    form.upgradeMode = 'last-state';
  }
  normalizeStartupForSource();
  clearFieldErrors();
}

function reconcileEditSelection() {
  if (form.captureScope === 'database') {
    form.sourceTableId = '';
    form.sourceTableIds = [];
    return;
  }
  const configured = Array.from(new Set(
    (form.sourceTableIds.length ? form.sourceTableIds : [form.sourceTableId])
      .map(String)
      .filter(Boolean),
  ));
  if (configured.length === 0 && props.job) {
    const jobTableName = unqualifiedTableName(props.job.sourceTable);
    const matched = sourceTables.value.find(
      (table) =>
        table.tableName === jobTableName &&
        (!form.sourceDatabase || table.databaseName === form.sourceDatabase),
    );
    if (matched) configured.push(matched.id);
  }
  if (!form.sourceDatabase) {
    const matched = sourceTables.value.find((table) => configured.includes(table.id));
    if (matched) form.sourceDatabase = matched.databaseName;
  }
  const allowed = new Set(
    sourceTables.value
      .filter((table) => !form.sourceDatabase || table.databaseName === form.sourceDatabase)
      .map((table) => table.id),
  );
  let selected = configured.filter((id) => allowed.has(id) || sourceTables.value.length === 0);
  if (selected.length === 0) {
    // Preserve persisted IDs that are no longer in the metadata snapshot.
    selected = configured;
  }
  if (isPostgres.value) selected = selected.slice(0, 1);
  form.sourceTableIds = selected;
  form.sourceTableId = selected[0] ?? '';
  if (selected.length > 1) {
    if (form.routeMode === 'custom-table') form.routeMode = 'same-name';
    form.targetTable = '';
  }
}

async function initialize() {
  const seq = ++jobSeq;
  try {
    await Promise.all([loadSources(), loadPostgresCapability()]);
    if (seq !== jobSeq) return;
    if ((props.mode === 'edit' || props.mode === 'copy') && props.job) {
      applyJob(props.job);
      if (form.sourceId) {
        await loadSourceTables();
        if (seq !== jobSeq) return;
        reconcileEditSelection();
        await loadTableDetails();
      }
      syncedFormSnapshot = cloneFormSnapshot();
      return;
    }
    form.name = '';
    form.executionEngine = 'auto';
    const initialSourceId = props.initialSourceId?.trim() ?? '';
    form.sourceId = sources.value.some((source) => source.id === initialSourceId)
      ? initialSourceId
      : '';
    form.sourceDatabase = '';
    form.sourceTableId = '';
    form.sourceTableIds = [];
    form.targetSourceId = props.initialTargetSourceId?.trim() || (lakehouseAvailable.value ? '__lakehouse__' : '');
    form.targetCatalog = form.targetSourceId === '__lakehouse__' ? defaultTargetCatalog.value : '';
    form.targetDatabase = '';
    form.targetTable = '';
    form.routeMode = 'same-name';
    form.schemaEvolution = 'lenient';
    form.icebergFormatVersion = '2';
    form.startupMode = 'initial';
    form.upgradeMode = 'last-state';
    form.slotName = '';
    form.publicationName = '';
    form.tableTransforms = [];
    form.parallelism = 1;
    form.taskManagerReplicas = 1;
    applyCreateResourceDefaults(true);
    if (form.sourceId) {
      normalizeStartupForSource();
      if (isPostgres.value) {
        form.targetSourceId = lakehouseAvailable.value ? '__lakehouse__' : '';
        if (form.targetSourceId === '__lakehouse__' && !form.targetCatalog.trim()) {
          form.targetCatalog = defaultTargetCatalog.value;
        }
      }
      applySqlEngineConstraints();
      await loadSourceTables();
    }
    clearFieldErrors();
  } finally {
    syncedFormSnapshot = cloneFormSnapshot();
    resolveReady();
  }
}

watch(
  () => props.job,
  async (job) => {
    if (!job || (props.mode !== 'edit' && props.mode !== 'copy')) return;
    const seq = ++jobSeq;
    applyJob(job);
    if (!sources.value.length) return;
    await loadSourceTables();
    if (seq !== jobSeq) return;
    reconcileEditSelection();
    await loadTableDetails();
    syncedFormSnapshot = cloneFormSnapshot();
  },
);

watch(
  () => props.postgresCdcCapability,
  (capability) => {
    if (capability !== undefined) {
      postgresCapability.value = normalizePostgresCdcCapability(capability);
    }
  },
);

watch(
  () => props.initialSourceId,
  (value) => {
    if (props.mode !== 'create' || yamlManaged.value) return;
    const sourceId = value?.trim() ?? '';
    if (!sourceId || sourceId === form.sourceId) return;
    if (!sources.value.some((source) => source.id === sourceId)) return;
    form.sourceId = sourceId;
    void handleSourceChange();
  },
);

// Catalog availability may resolve after this form has mounted. Apply the
// platform lakehouse default only while the target is still untouched, so a
// user (or an initial target) selection is never overwritten.
watch(
  [lakehouseAvailable, defaultTargetCatalog],
  ([available, catalog]) => {
    if (props.mode !== 'create' || yamlManaged.value) return;
    if (!available) return;
    if (!form.targetSourceId) {
      form.targetSourceId = '__lakehouse__';
    }
    if (form.targetSourceId === '__lakehouse__' && !form.targetCatalog.trim()) {
      form.targetCatalog = catalog;
    }
  },
);

function clearFieldErrors() {
  if (Object.keys(fieldErrors.value).length > 0) {
    fieldErrors.value = {};
  }
}

function buildValidationInput(): CdcValidationInput {
  return {
    captureScope: form.captureScope,
    executionEngine: resolvedEngine.value,
    mappingLocked: false,
    name: form.name,
    primaryKeysByTable: Object.fromEntries(selectedTables.value.map((table) => [
      table.id,
      primaryKeysForTable(table, tableDetails.value[table.id]),
    ])),
    publicationName: form.publicationName,
    routeMode: form.routeMode,
    slotName: form.slotName,
    sourceDatabase: form.sourceDatabase,
    sourceId: form.sourceId,
    sourceTableIds: form.sourceTableIds,
    sourceTableNames: Object.fromEntries(selectedTables.value.map((table) => [
      table.id,
      table.tableName,
    ])),
    sourceType: sourceType.value,
    startupMode: form.startupMode,
    startupOffsetFile: form.startupOffsetFile,
    startupOffsetPos: form.startupOffsetPos,
    startupTimestampMillis: form.startupTimestampMillis,
    tableTransforms: form.tableTransforms,
    targetCatalog: form.targetCatalog,
    targetDatabase: form.targetDatabase,
    targetSourceId: form.targetSourceId,
    targetTable: form.targetTable,
    targetType: targetType.value,
  };
}

function validateForm() {
  const issues = validateCdcForm(buildValidationInput());
  const nextErrors: Record<string, string> = {};
  for (const issue of issues) {
    if (!nextErrors[issue.field]) nextErrors[issue.field] = issue.message;
  }
  fieldErrors.value = nextErrors;
  return issues;
}

function escapeSelectorValue(value: string) {
  if (typeof CSS !== 'undefined' && typeof CSS.escape === 'function') {
    return CSS.escape(value);
  }
  return value.replace(/["\\]/g, '\\$&');
}

async function focusIssue(issue: CdcValidationIssue) {
  await nextTick();
  if (typeof document === 'undefined') return;
  const selector = issue.tableId
    ? `[data-cdc-table-id="${escapeSelectorValue(issue.tableId)}"]`
    : `[data-cdc-field="${escapeSelectorValue(issue.field)}"]`;
  const element = document.querySelector(selector)
    ?? document.querySelector(`#job-config-cdc-${issue.section}`);
  if (!element) return;
  element.scrollIntoView({ behavior: 'smooth', block: 'center' });
  const focusable = element.querySelector(
    'input:not([disabled]), textarea:not([disabled]), .ant-select-selector, .ant-segmented-item',
  );
  if (focusable instanceof HTMLElement) {
    focusable.focus();
  }
}

function buildCDCForSubmit() {
  return normalizeCDCForSubmit({
    enabled: true,
    startupMode: form.startupMode,
    startupTimestampMillis: form.startupTimestampMillis,
    startupOffsetFile: form.startupOffsetFile,
    startupOffsetPos: form.startupOffsetPos,
    serverId: form.serverId,
    serverTimeZone: form.serverTimeZone,
    upgradeMode: form.upgradeMode,
  });
}

function buildPayload() {
  const engine = resolvedEngine.value;
  const sqlEngine = engine === 'sql';
  const table = selectedTables.value[0];
  const normalizedTableIds = normalizeSqlSourceTableIds(form.sourceTableIds);
  const multiMongoSql = sqlEngine && sqlCdcSupportsMultipleTables(sourceType.value) && normalizedTableIds.length > 1;
  const singleTable = form.captureScope === 'table' && form.sourceTableIds.length === 1 && !multiMongoSql;
  const effectiveTargetTable = mapping.value.valid || mapping.value.managed
    ? mapping.value.targetTable
    : form.targetTable.trim();
  const targetTable = multiMongoSql
    ? '*'
    : sqlEngine && form.captureScope === 'table' && !singleTable
      ? '*'
      : singleTable
        ? effectiveTargetTable
        : '*';
  const sourceTableName = table?.tableName || tableNameFromTableId(form.sourceTableId);
  const sourceTable = form.captureScope === 'database' && !sqlEngine ? '*' : sourceTableName;
  const targetCatalog = targetType.value === 'lakehouse' || sqlEngine
    ? form.targetCatalog.trim() || (sqlEngine ? defaultTargetCatalog.value : '')
    : '';
  const sqlTableIds = normalizedTableIds.length
    ? normalizedTableIds
    : [form.sourceTableId].filter(Boolean);
  const cdcBase = {
    ...buildCDCForSubmit(),
    executionEngine: form.executionEngine,
    ...(sqlEngine ? { sourceTableIds: sqlTableIds } : {}),
  };
  const payload: Record<string, any> = {
    ...(isPostgres.value
      ? (() => {
          const pg = postgresCdcFields({
            sourceDatabase: form.sourceDatabase,
            sourceTable,
            sourceTableId: form.sourceTableIds[0] ?? '',
            publicationName: form.publicationName,
            slotName: form.slotName,
          });
          return {
            ...pg,
            cdc: { ...pg.cdc, ...cdcBase, publicationName: pg.cdc.publicationName, ...(pg.cdc.slotName ? { slotName: pg.cdc.slotName } : {}) },
          };
        })()
      : {
          cdc: cdcBase,
          sourceDatabase: form.sourceDatabase,
          sourceTable,
          sourceTableId: form.sourceTableIds[0] ?? '',
        }),
    incremental: { conditions: [], enabled: false },
    name: form.name.trim(),
    schedule: { cron: '', enabled: false },
    sourceCatalog: '',
    sourceId: form.sourceId,
    syncMode: 'cdc',
    targetCatalog,
    targetDatabase: form.targetDatabase.trim(),
    targetSourceId: sqlEngine ? '__lakehouse__' : form.targetSourceId,
    targetTable,
    resources: {
      ...(props.mode === 'create' && engine === 'yaml'
        ? cdcYamlCreateResourceValues(form.resources)
        : props.mode === 'create' || props.mode === 'copy'
          ? resourceValuesForCreate(form.resources)
          : { ...form.resources }),
      parallelism: Number(form.parallelism) || 1,
      taskManagerReplicas: Number(form.taskManagerReplicas) || 1,
    },
  };
  if (props.mode === 'create') {
    payload.componentMetricsEnabled = engine === 'yaml';
  } else if (props.mode === 'copy') {
    payload.componentMetricsEnabled = false;
  }
  if (engine === 'yaml') {
    payload.cdcYaml = {
      captureScope: form.captureScope,
      sourceTableIds:
        form.captureScope === 'database' ? [] : form.sourceTableIds,
      targetCatalog: targetCatalog,
      targetDatabase: form.targetDatabase.trim(),
      targetTable: singleTable ? effectiveTargetTable : '',
      routeMode: form.routeMode,
      startupMode: form.startupMode,
      startupTimestampMillis: form.startupMode === 'timestamp'
        ? form.startupTimestampMillis.trim()
        : '',
      startupOffsetFile: form.startupMode === 'specific-offset'
        ? form.startupOffsetFile.trim()
        : '',
      startupOffsetPos: form.startupMode === 'specific-offset'
        ? form.startupOffsetPos.trim()
        : '',
      serverId: form.serverId.trim(),
      serverTimeZone: form.serverTimeZone.trim() || 'Asia/Shanghai',
      upgradeMode: form.upgradeMode,
      checkpointInterval: form.checkpointInterval,
      schemaEvolution: form.schemaEvolution,
      icebergFormatVersion: form.icebergFormatVersion,
      tableTransforms: targetType.value === 'lakehouse' && form.captureScope !== 'database'
        ? normalizeRules()
        : [],
    };
  }
  if (props.mode === 'create' || props.mode === 'copy') {
    payload.jobType = cdcJobTypeForEngine(engine);
    payload.creationPurpose = 'cdc';
  } else {
    const creationPurpose = (props.job as { creationPurpose?: unknown } | null | undefined)?.creationPurpose;
    // Older tasks without an explicit purpose stay without one. The form must
    // not infer a purpose from the execution engine.
    if (isCreationPurpose(creationPurpose)) payload.creationPurpose = creationPurpose;
    const expectedUpdatedAt = props.job?.updatedAt;
    if (typeof expectedUpdatedAt === 'string') {
      payload.expectedUpdatedAt = expectedUpdatedAt;
    }
  }
  return payload;
}

interface CdcFormSubmitOptions {
  artifactOverrides?: Partial<
    Pick<ArtifactPreview, 'sql' | 'flinkDeploymentYaml' | 'cronJobYaml'>
  >;
  expectedUpdatedAt?: string;
  sql?: string;
}

async function submit(options: CdcFormSubmitOptions = {}) {
  if (saving.value || props.saving) return;
  await loadTableDetails();
  const issues = validateForm();
  const firstIssue = issues[0];
  if (firstIssue) {
    message.warning(firstIssue.message);
    await focusIssue(firstIssue);
    return;
  }
  saving.value = true;
  try {
    const payload = buildPayload();
    if (props.mode === 'edit' && props.job) {
      payload.expectedUpdatedAt =
        options.expectedUpdatedAt ?? props.job.updatedAt;
      payload.artifactOverrides = options.artifactOverrides ?? {};
    }
    const saved = props.mode === 'edit' && props.job
      ? await api.updateJob(props.job.id, payload as any)
      : await api.createJob(payload as any);
    fieldErrors.value = {};
    message.success(props.mode === 'edit' ? 'CDC 任务配置已保存' : 'CDC 任务已创建');
    emit('saved', saved);
  } catch (cause) {
    if (isVersionConflict(cause)) {
      message.error('任务已被他人更新，请刷新后重试');
      emit('stale', props.job);
    } else {
      message.error(cause instanceof Error ? cause.message : 'CDC 任务保存失败');
    }
  } finally {
    saving.value = false;
  }
}

function handleLegacySubmit() {
  if (props.mode !== 'create' && props.mode !== 'copy') return;
  void submit();
}

function isVersionConflict(cause: unknown) {
  const record = (cause ?? {}) as {
    response?: { status?: number };
    status?: number;
  };
  const status = record.response?.status ?? record.status;
  return status === 409 || (cause instanceof Error && /expectedUpdatedAt|版本冲突|已被.*更新/.test(cause.message));
}

function normalizeCDCForSubmit(cdc: Record<string, unknown>) {
  const next: Record<string, unknown> = {
    enabled: true,
    startupMode: String(cdc.startupMode ?? form.startupMode),
    startupTimestampMillis: String(cdc.startupTimestampMillis ?? '').trim(),
    startupOffsetFile: String(cdc.startupOffsetFile ?? '').trim(),
    startupOffsetPos: String(cdc.startupOffsetPos ?? '').trim(),
    serverId: String(cdc.serverId ?? '').trim(),
    serverTimeZone: String(cdc.serverTimeZone ?? '').trim() || 'Asia/Shanghai',
    upgradeMode:
      cdc.upgradeMode === 'last-state' ||
      cdc.upgradeMode === 'savepoint' ||
      cdc.upgradeMode === 'stateless'
        ? cdc.upgradeMode
        : form.upgradeMode,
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
  const mysqlConnectionOptions =
    sourceType.value === 'mysql' ? currentMysqlTaskOptions() : '';
  if (mysqlConnectionOptions) next.mysqlConnectionOptions = mysqlConnectionOptions;
  return next;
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

onMounted(initialize);

function applyArtifact(
  artifact: {
    cronJobYaml?: string;
    flinkDeploymentYaml?: string;
    sql?: string;
  },
  options: { markCustom?: boolean; previous?: ArtifactPreview } = {},
) {
  if (!artifact) return;
  const previous = options.previous ?? artifactSnapshot;
  const nextSql = artifact.sql ?? '';
  const previousSql = previous ? String(previous.sql ?? '') : undefined;
  const sqlChanged = previous ? nextSql !== previousSql : true;
  const deploymentChanged =
    !previous || artifact.flinkDeploymentYaml !== previous.flinkDeploymentYaml;
  if (!sqlChanged && !deploymentChanged) return;
  syncingFromArtifact.value = true;
  try {
    if (isSqlEngine.value) {
      if (sqlChanged) {
        const parsedForm = readJobSqlFields(nextSql, form);
        const previousForm = previous
          ? readJobSqlFields(previous.sql ?? '', form)
          : null;
        const nextCdcStartupMode = parsedForm.cdc?.startupMode;
        const previousCdcStartupMode = previousForm?.cdc?.startupMode;
        if (
          nextCdcStartupMode !== undefined &&
          (!previousForm ||
            JSON.stringify(previousCdcStartupMode) !==
              JSON.stringify(nextCdcStartupMode))
        ) {
          form.startupMode = normalizeStartupMode(
            nextCdcStartupMode,
            form.startupMode,
          );
        }
        for (const [key, value] of Object.entries(parsedForm)) {
          if (
            key === 'cdc' ||
            key === 'executionEngine' ||
            !Object.prototype.hasOwnProperty.call(form, key)
          ) {
            continue;
          }
          if (
            previousForm &&
            JSON.stringify(previousForm[key]) === JSON.stringify(value)
          ) {
            continue;
          }
          (form as any)[key] = value;
        }
      }
    } else {
      const parsed = readCdcYamlFormFromArtifacts(
        {
          flinkDeploymentYaml: artifact.flinkDeploymentYaml ?? '',
          sql: nextSql,
        },
        {
          current: form as any,
          sourceTables: sourceTables.value as any,
          sourceType: sourceType.value,
          targetType: targetType.value,
        },
      );
      const parsedPrevious = previous
        ? readCdcYamlFormFromArtifacts(
            {
              flinkDeploymentYaml: previous.flinkDeploymentYaml ?? '',
              sql: previous.sql ?? '',
            },
            {
              current: form as any,
              sourceTables: sourceTables.value as any,
              sourceType: sourceType.value,
              targetType: targetType.value,
            },
          )
        : null;
      const parsedForm = { ...parsed } as Record<string, unknown>;
      for (const key of [
        'mysqlConnectionOptions',
        'mysqlConnectionInherit',
        'mysqlSslMode',
        'mysqlAllowPublicKeyRetrieval',
        'mysqlExtraOptions',
      ]) {
        delete parsedForm[key];
      }
      for (const [key, value] of Object.entries(parsedForm)) {
        if (key === 'executionEngine') continue;
        if (
          parsedPrevious &&
          JSON.stringify((parsedPrevious as any)[key]) ===
            JSON.stringify(value)
        ) {
          continue;
        }
        (form as any)[key] = value;
      }
    }
    if (deploymentChanged) {
      const artifactResources = readArtifactResources(artifact as any);
      const previousResources = previous
        ? readArtifactResources(previous as any)
        : {};
      Object.assign(form.resources, {
        ...Object.fromEntries(
          Object.entries(artifactResources).filter(
            ([key, value]) =>
              value !== undefined &&
              (!previous ||
                JSON.stringify((previousResources as any)[key]) !==
                  JSON.stringify(value)),
          ),
        ),
      });
      syncDeploymentFieldsToForm(
        artifact.flinkDeploymentYaml ?? '',
        previous?.flinkDeploymentYaml ?? '',
      );
    }
    artifactSnapshot = { ...(artifact as ArtifactPreview) };
    syncedFormSnapshot = cloneFormSnapshot();
    void loadTableDetails();
  } finally {
    // Deep watchers flush after this call. Keep the guard through that flush,
    // then resume normal form-to-artifact updates for subsequent edits.
    void nextTick(() => {
      syncingFromArtifact.value = false;
    });
  }
}

function readDeploymentFormFields(yaml: string) {
  const document = YAML.parseDocument(yaml || '{}');
  if (document.errors.length > 0) return null;
  const parallelism = Number(document.getIn(['spec', 'job', 'parallelism']));
  const replicas = Number(document.getIn(['spec', 'taskManager', 'replicas']));
  const upgradeMode = document.getIn(['spec', 'job', 'upgradeMode']);
  const checkpointInterval = document.getIn([
    'spec',
    'flinkConfiguration',
    'execution.checkpointing.interval',
  ]);
  return {
    checkpointInterval:
      checkpointInterval !== undefined && String(checkpointInterval).trim()
        ? String(checkpointInterval).trim()
        : undefined,
    parallelism:
      Number.isFinite(parallelism) && parallelism > 0
        ? Math.floor(parallelism)
        : undefined,
    replicas:
      Number.isFinite(replicas) && replicas > 0
        ? Math.floor(replicas)
        : undefined,
    upgradeMode:
      upgradeMode !== undefined ? String(upgradeMode) : undefined,
  };
}

function syncDeploymentFieldsToForm(yaml: string, previousYaml = '') {
  const current = readDeploymentFormFields(yaml);
  if (!current) return;
  const previous = readDeploymentFormFields(previousYaml);
  if (
    current.parallelism !== undefined &&
    current.parallelism !== previous?.parallelism
  ) {
    const value = current.parallelism;
    form.parallelism = value;
    form.resources.parallelism = value;
  }
  if (
    current.replicas !== undefined &&
    current.replicas !== previous?.replicas
  ) {
    const value = current.replicas;
    form.taskManagerReplicas = value;
    form.resources.taskManagerReplicas = value;
  }
  if (
    current.upgradeMode !== undefined &&
    current.upgradeMode !== previous?.upgradeMode
  ) {
    form.upgradeMode = normalizeUpgradeMode(
      current.upgradeMode,
      form.upgradeMode,
    );
  }
  if (
    current.checkpointInterval !== undefined &&
    current.checkpointInterval !== previous?.checkpointInterval
  ) {
    form.checkpointInterval =
      current.checkpointInterval as typeof form.checkpointInterval;
  }
}

function syncArtifactFromForm(artifact: { flinkDeploymentYaml?: string; sql?: string }) {
  if (syncingFromArtifact.value) return artifact;
  const previousForm = syncedFormSnapshot ?? cloneFormSnapshot();
  const result: Partial<
    Pick<ArtifactPreview, 'sql' | 'flinkDeploymentYaml' | 'cronJobYaml'>
  > = {};
  const pipelineKeys = [
    'name',
    'captureScope',
    'sourceDatabase',
    'sourceTableIds',
    'targetDatabase',
    'targetTable',
    'routeMode',
    'schemaEvolution',
    'icebergFormatVersion',
    'startupMode',
    'startupTimestampMillis',
    'startupOffsetFile',
    'startupOffsetPos',
    'serverId',
    'serverTimeZone',
    'upgradeMode',
    'checkpointInterval',
    'parallelism',
    'taskManagerReplicas',
    'tableTransforms',
  ];
  const deploymentKeys = [
    'parallelism',
    'taskManagerReplicas',
    'upgradeMode',
    'checkpointInterval',
  ];
  const changed = (keys: string[]) =>
    keys.some(
      (key) =>
        JSON.stringify((form as any)[key]) !==
        JSON.stringify(previousForm[key]),
    );
  const resourcesChanged =
    JSON.stringify((form as any).resources) !==
    JSON.stringify((previousForm as any).resources);
  const deploymentChanged = changed(deploymentKeys) || resourcesChanged;
  const context = {
    form: {
      ...form,
      mysqlConnectionOptions: currentMysqlTaskOptions(),
    } as any,
    sourceConnectionOptions: selectedSource.value?.connectionOptions ?? '',
    sourceType: sourceType.value as any,
    targetType: targetType.value as any,
    sourceTables: sourceTables.value as any,
  };
  if (isSqlEngine.value) {
    const patchedSql = patchJobSqlFields(
      artifact.sql ?? '',
      { ...form, cdc: { startupMode: form.startupMode } },
      { ...previousForm, cdc: { startupMode: previousForm.startupMode } },
    );
    if (patchedSql !== (artifact.sql ?? '')) result.sql = patchedSql;
    if (deploymentChanged) {
      const next = patchCdcYamlPreview(
        {
          sql: artifact.sql ?? '',
          flinkDeploymentYaml: artifact.flinkDeploymentYaml ?? '',
        },
        context,
        previousForm as any,
      );
      if (
        next.flinkDeploymentYaml &&
        next.flinkDeploymentYaml !== (artifact.flinkDeploymentYaml ?? '')
      ) {
        result.flinkDeploymentYaml = next.flinkDeploymentYaml;
      }
    }
  } else {
    const next = patchCdcYamlPreview(
      {
        sql: artifact.sql ?? '',
        flinkDeploymentYaml: artifact.flinkDeploymentYaml ?? '',
      },
      context,
      previousForm as any,
    );
    if (changed(pipelineKeys) && next.sql !== (artifact.sql ?? '')) {
      result.sql = next.sql;
    }
    if (
      deploymentChanged &&
      next.flinkDeploymentYaml &&
      next.flinkDeploymentYaml !== (artifact.flinkDeploymentYaml ?? '')
    ) {
      result.flinkDeploymentYaml = next.flinkDeploymentYaml;
    }
  }
  syncedFormSnapshot = cloneFormSnapshot();
  artifactSnapshot = { ...(artifact as any), ...result };
  return result;
}

watch(
  () => [...form.sourceTableIds],
  (tableIds) => {
    if (isPostgres.value && tableIds.length > 1) {
      form.sourceTableIds = tableIds.slice(0, 1);
      return;
    }
    form.sourceTableId = tableIds[0] ?? '';
    form.tableTransforms = form.tableTransforms.filter((rule) => tableIds.includes(rule.sourceTableId));
    if (form.captureScope === 'database' || tableIds.length > 1) {
      if (form.routeMode === 'custom-table') form.routeMode = 'same-name';
      form.targetTable = '';
    } else if (tableIds.length === 0) {
      form.targetTable = '';
    }
    clearFieldErrors();
  },
);

watch(
  () => form.captureScope,
  () => {
    if (form.captureScope === 'database') {
      form.sourceTableId = '';
      form.sourceTableIds = [];
      form.targetTable = '';
      form.routeMode = form.routeMode === 'custom' ? 'custom' : 'same-name';
      form.tableTransforms = [];
    }
    clearFieldErrors();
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
    clearFieldErrors();
    emit('change');
  },
  { deep: true },
);

defineExpose({
  applyArtifact,
  executionEngine: computed(() => form.executionEngine),
  resolvedEngine,
  effectiveMapping: mapping,
  fieldErrors,
  form,
  ready,
  saving,
  submit,
  syncArtifactFromForm,
  validate: validateForm,
  yamlManaged,
});
</script>

<template>
  <LegacyCdcYamlForm
    :back-label="sourceBackLabel"
    :errors="fieldErrors"
    :execution-engine-disabled="executionEngineDisabled"
    :execution-engine-options="executionEngineOptions"
    :form="(form as any)"
    :lakehouse-available="lakehouseAvailable"
    :mapping="(mapping as any)"
    :primary-key-policy="primaryKeyPolicy"
    :read-only-mapping="readOnlyMapping"
    :saving="saving || Boolean(props.saving)"
    :selected-tables="(selectedTables as any)"
    :show-back="showBack ?? false"
    :source-database-options="sourceDatabaseOptions"
    :source-max-count="sourceMaxCount"
    :source-options="sourceOptions"
    :source-type="sourceType"
    :sql-engine="isSqlEngine"
    :table-details="tableDetails"
    :table-loading="sourceTablesLoading"
    :table-options="tableOptions"
    :table-rule-loading-ids="tableRuleLoadingIds"
    :target-catalog-placeholder="defaultTargetCatalog"
    :target-database-options="targetDatabaseOptions"
    :target-options="targetOptions"
    :target-type="targetType"
    submit-label="保存"
    @back="emit('back')"
    @cancel="emit('cancel')"
    @execution-engine-change="handleExecutionEngineChange"
    @load-table-rule="handleTableRuleLoad"
    @scope-change="handleScopeChange"
    @source-change="handleSourceChange"
    @source-database-change="handleSourceDatabaseChange"
    @submit="handleLegacySubmit"
    @switch-to-batch="emit('switch-to-batch')"
    @target-change="handleTargetChange"
  />
</template>
