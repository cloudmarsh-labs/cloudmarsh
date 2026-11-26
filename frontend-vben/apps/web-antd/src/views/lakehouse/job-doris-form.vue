<script lang="ts" setup>
import type { ArtifactPreview, SyncJob, UsableSource } from '#/lakehouse-api';

import { nextTick, onMounted, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { api } from '#/lakehouse-api';
import {
  buildDorisIncrementalPredicate,
  dorisColumnNames,
  dorisScheduleCron,
  patchDorisArtifactFromForm,
} from './doris-form.helpers';
import {
  resourceFormValuesForEdit,
  resourceValuesForCreate,
} from './utils/jobResourceDefaults';

const props = defineProps<{
  job?: null | SyncJob;
  mode: 'create' | 'edit';
  showBack?: boolean;
}>();

const emit = defineEmits<{
  (event: 'back'): void;
  (event: 'cancel'): void;
  (event: 'change'): void;
  (event: 'saved', job: SyncJob): void;
}>();

const sources = ref<UsableSource[]>([]);
const catalogTables = ref<Array<{ catalog: string; database: string; table: string }>>([]);
const structureLoading = ref(false);
const fields = ref<Array<{ dataType: string; label: string; null: boolean; value: string }>>([]);
const busy = ref(false)
const editingSaving = ref(false)
const DORIS_FIELD_ERROR_KEY = 'doris-field-error';
const dorisFieldError = ref('');
let resolveReady!: () => void;
const ready = new Promise<void>((resolve) => {
  resolveReady = resolve;
});
let structureSeq = 0;

const originalLakehouseTable = ref('');
interface DorisEndpointForm {
  id: string;
  key: string;
  name: string;
  sourceCatalog: string;
  sourceDatabase: string;
  sourceTable: string;
  incrementalField: string;
  columnsSql: string;
  fields: Array<{ dataType: string; label: string; null: boolean; value: string }>;
  loading: boolean;
  error: string;
  autoFillColumns: boolean;
  columnsTableKey: string;
  customColumns: boolean;
  structureMismatch: boolean;
}

const multiEndpoint = ref(false);
const endpointRows = ref<DorisEndpointForm[]>([]);
const endpointBusy = ref(false);
let endpointSequence = 0;
// Keep the latest source sample separate from the saved mapping. A changed
// source must be refreshed before its existing mapping can be saved again.
const endpointStructures = new Map<string, ReturnType<typeof api.getLakehouseTableStructure>>();

const form = reactive({
  name: '',
  sourceCatalog: 'lakehouse',
  sourceDatabase: '',
  sourceTable: '',
  targetSourceId: '',
  targetDatabase: '',
  targetTable: '',
  targetHttpPort: 8030,
  syncMode: 'incremental' as 'full' | 'incremental',
  incrementalField: '',
  lookbackHours: 24,
  scheduleHours: 12,
  completionMarginMinutes: 30,
  autoFillColumns: true,
  columnsTableKey: '',
  columnsSql: '',
  customColumns: false,
  taskManagerReplicas: 1,
  parallelism: 1,
});
defineExpose({ form, ready, saving: busy, submit, syncArtifactFromForm });

const dorisTargets = ref<UsableSource[]>([]);
const targetOptions = ref<Array<{ label: string; value: string }>>([]);
const selectedTarget = ref<UsableSource | null>(null);
const tableOptions = ref<Array<{ label: string; value: string }>>([]);
const sourceDatabaseOptions = ref<Array<{ label: string; value: string }>>([]);
const fieldOptions = ref<Array<{ disabled: boolean; label: string; value: string }>>([]);

function refreshOptions() {
  dorisTargets.value = sources.value.filter((source) => source.type === 'doris');
  targetOptions.value = dorisTargets.value.map((source) => ({ label: `${source.name}（Doris）`, value: source.id }));
  selectedTarget.value = dorisTargets.value.find((source) => source.id === form.targetSourceId) ?? null;
  tableOptions.value = catalogTables.value
    .filter((table) => table.catalog === form.sourceCatalog && table.database === form.sourceDatabase)
    .map((table) => ({ label: table.table, value: table.table }));
  sourceDatabaseOptions.value = [...new Set(catalogTables.value.filter((table) => table.catalog === form.sourceCatalog).map((table) => table.database))]
    .map((value) => ({ label: value, value }));
  fieldOptions.value = fields.value.map((field) => ({
    disabled: field.null,
    label: field.null ? `${field.label}（不可作为游标）` : field.label,
    value: field.value,
  }));
}

function lakehouseTableKey() {
  return form.sourceDatabase && form.sourceTable ? `${form.sourceCatalog}.${form.sourceDatabase}.${form.sourceTable}` : '';
}

function clearDorisFieldError() {
  message.destroy(DORIS_FIELD_ERROR_KEY);
  dorisFieldError.value = '';
}

function validateDorisFieldMapping() {
  const columns = dorisColumnNames(form.columnsSql);
  if (!columns.length) return '请填写 Doris Stream Load 字段顺序';
  const duplicate = columns.find((name, index) => columns.indexOf(name) !== index);
  if (duplicate) return `Doris 目标字段 ${duplicate} 重复`;
  if (form.syncMode !== 'incremental') return '';
  if (!form.incrementalField) return '请选择增量字段';
  const sourceField = fields.value.find((field) => field.value === form.incrementalField);
  if (!sourceField) return '请重新选择当前源表的增量字段';
  if (sourceField.null) return `增量字段 ${sourceField.value} 不能为 nullable`;
  const sourceType = sourceField.dataType.toLowerCase().replaceAll(' ', '');
  if (sourceType !== 'date' && sourceType !== 'datetime' && !sourceType.startsWith('timestamp')) {
    return `周期增量需选择时间字段；${sourceField.value} 的类型 ${sourceField.dataType} 无法发现历史记录更新，请改用业务时间字段或选择全量覆盖`;
  }
  // The backend validates the actual Iceberg cursor type and requires the
  // cursor to be part of the Stream Load projection. The Doris target type may
  // legitimately differ (for example TIMESTAMP source into DATE target), so it
  // must not become a second, stricter frontend-only contract.
  return '';
}

function newEndpoint(source: Partial<DorisEndpointForm> = {}): DorisEndpointForm {
  endpointSequence += 1
  const out: DorisEndpointForm = {
    id: `doris-endpoint-${endpointSequence}`,
    key: '',
    name: '',
    sourceCatalog: 'lakehouse',
    sourceDatabase: '',
    sourceTable: '',
    incrementalField: '',
    columnsSql: '',
    fields: [],
    loading: false,
    error: '',
    autoFillColumns: true,
    columnsTableKey: '',
    customColumns: false,
    structureMismatch: false,
  }
  return Object.assign(out, source)
}

function endpointTableKey(endpoint: DorisEndpointForm) {
  return endpoint.sourceDatabase && endpoint.sourceTable
    ? `${endpoint.sourceCatalog || 'lakehouse'}.${endpoint.sourceDatabase}.${endpoint.sourceTable}`
    : ''
}

function endpointTableOptions(endpoint: DorisEndpointForm) {
  return catalogTables.value
    .filter((table) => table.catalog === endpoint.sourceCatalog && table.database === endpoint.sourceDatabase)
    .map((table) => ({ label: table.table, value: table.table }));
}

function endpointDatabaseOptions(endpoint: DorisEndpointForm) {
  return [...new Set(catalogTables.value.filter((table) => table.catalog === endpoint.sourceCatalog).map((table) => table.database))]
    .map((value) => ({ label: value, value }));
}

function endpointFieldOptions(endpoint: DorisEndpointForm) {
  return endpoint.fields.map((field) => ({
    disabled: field.null,
    label: field.null ? `${field.label}（不可作为游标）` : field.label,
    value: field.value,
  }));
}

function columnsSqlForFields(fields: DorisEndpointForm['fields']) {
  if (!fields.length) return '';
  return fields.map((field) => `${field.value} ${field.dataType}`).join(',\n');
}

async function loadEndpointStructure(endpoint: DorisEndpointForm, options: { force?: boolean } = {}) {
  const tableKey = endpointTableKey(endpoint)
  endpoint.key = tableKey
  endpoint.error = ''
  if (!tableKey) {
    endpoint.fields = [];
    return;
  }
  endpoint.loading = true;
  try {
    const [catalog, database, table] = tableKey.split('.')
    const request = options.force || !endpointStructures.has(tableKey)
      ? api.getLakehouseTableStructure(catalog || 'lakehouse', database || '', table || '')
      : endpointStructures.get(tableKey)!;
    endpointStructures.set(tableKey, request);
    const structure = await request;
    if (endpointTableKey(endpoint) !== tableKey) return;
    endpoint.fields = structure.fields.map((field) => ({
      dataType: field.dataType,
      label: `${field.name} · ${field.dataType}`,
      null: field.nullable,
      value: field.name,
    }));
    const previousTableKey = endpoint.columnsTableKey;
    const changedTable = Boolean(previousTableKey && previousTableKey !== tableKey);
    // A manually adjusted mapping stays visible after a source change so it
    // can be reviewed. A generated mapping follows the newly selected table.
    if (endpoint.autoFillColumns || !changedTable) {
      endpoint.columnsSql = columnsSqlForFields(endpoint.fields);
      endpoint.columnsTableKey = tableKey;
    }
    endpoint.structureMismatch = changedTable;
    endpoint.error = changedTable ? '源表已变化，请重新按湖仓结构填充该端字段映射' : '';
    if (endpoint.columnsSql && endpoint.columnsTableKey === tableKey) {
      const sourceColumns = new Set(endpoint.fields.map((field) => field.value.toLowerCase()));
      const missing = dorisColumnNames(endpoint.columnsSql).find((name) => !sourceColumns.has(name.toLowerCase()));
      if (missing) {
        endpoint.error = `字段 ${missing} 不存在于当前源表，请重新核对该端的列映射`;
        endpoint.structureMismatch = true;
      }
    }
    if (form.syncMode === 'incremental' && endpoint.incrementalField) {
      const cursor = endpoint.fields.find((field) => field.value === endpoint.incrementalField);
      if (!cursor) endpoint.error = '当前源表不存在所选增量字段，请重新选择';
      else if (cursor.null) endpoint.error = `增量字段 ${cursor.value} 不能为 nullable`;
    }
  } catch (cause) {
    endpoint.error = cause instanceof Error ? cause.message : '湖仓表结构加载失败';
  } finally {
    if (endpointTableKey(endpoint) === tableKey) endpoint.loading = false;
  }
}

async function addEndpoint() {
  const previous = endpointRows.value.at(-1)
  const endpoint = newEndpoint({
    sourceCatalog: previous?.sourceCatalog || 'lakehouse',
    sourceDatabase: '',
    sourceTable: '',
  });
  endpointRows.value.push(endpoint);
  await nextTick();
}

function endpointFromJob(job: SyncJob, index: number) {
  const item = job.dorisSink?.endpoints?.[index];
  if (!item) {
    return newEndpoint({
      sourceCatalog: job.sourceCatalog || 'lakehouse',
      sourceDatabase: job.sourceDatabase || '',
      sourceTable: job.sourceTable || '',
      incrementalField: job.dorisSink?.incrementalField || '',
      columnsSql: job.dorisSink?.columnsSql || '',
    });
  }
  return newEndpoint({
    sourceCatalog: item.sourceCatalog || 'lakehouse',
    sourceDatabase: item.sourceDatabase || '',
    sourceTable: item.sourceTable || '',
    incrementalField: item.incrementalField || '',
    columnsSql: item.columnsSql || '',
    autoFillColumns: false,
    columnsTableKey: item.columnsSql && item.sourceDatabase && item.sourceTable
      ? `${item.sourceCatalog || 'lakehouse'}.${item.sourceDatabase}.${item.sourceTable}`
      : '',
    customColumns: Boolean(item.columnsSql),
  });
}

function endpointFieldError(endpoint: DorisEndpointForm) {
  if (!endpoint.sourceDatabase.trim() || !endpoint.sourceTable.trim()) return '请选择第 ' + (endpointRows.value.indexOf(endpoint) + 1) + ' 端的湖仓库和表';
  if (!endpoint.columnsSql.trim()) return '请填写该端的 Doris Stream Load 字段顺序';
  if (form.syncMode !== 'incremental') return '';
  if (!endpoint.incrementalField) return '请选择该端的增量字段';
  const field = endpoint.fields.find((item) => item.value === endpoint.incrementalField);
  if (endpoint.fields.length && !field) return '请重新选择当前源表的增量字段';
  if (field?.null) return `增量字段 ${field.value} 不能为 nullable`;
  return '';
}

function endpointCrossError() {
  if (!multiEndpoint.value || form.syncMode !== 'incremental') return '';
  const first = endpointRows.value[0];
  if (!first) return '请至少配置一端';
  const firstColumns = dorisColumnNames(first.columnsSql).map((name) => name.toLowerCase());
  for (let index = 1; index < endpointRows.value.length; index += 1) {
    const endpoint = endpointRows.value[index]!;
    const columns = dorisColumnNames(endpoint.columnsSql).map((name) => name.toLowerCase());
    if (columns.some((name) => firstColumns.includes(name))) {
      return `第 ${index + 1} 端与第 1 端的列名重复；同一次 Stream Load 不能为各端使用相同的字段结构，请分别映射到目标表的不同列。`;
    }
  }
  const sources = endpointRows.value.map((endpoint) => endpointTableKey(endpoint).toLowerCase());
  const duplicateIndex = sources.findIndex((value, index) => value && sources.indexOf(value) !== index);
  if (duplicateIndex >= 0) return `第 ${duplicateIndex + 1} 端的源表重复`;
  return '';
}

function endpointPayload() {
  return endpointRows.value.map((endpoint) => ({
    name: endpoint.name.trim() || undefined,
    sourceCatalog: endpoint.sourceCatalog || 'lakehouse',
    sourceDatabase: endpoint.sourceDatabase.trim(),
    sourceTable: endpoint.sourceTable.trim(),
    incrementalField: form.syncMode === 'incremental' ? endpoint.incrementalField : '',
    columnsSql: endpoint.columnsSql.trim(),
  }));
}

function reportDorisFieldError(value: string) {
  if (!value || dorisFieldError.value === value) return;
  dorisFieldError.value = value;
  message.open({ key: DORIS_FIELD_ERROR_KEY, type: 'warning', content: value });
}

async function loadSourcesAndTables() {
  const [sourceResult, tableResult] = await Promise.allSettled([api.getUsableSources(), api.getLakehouseCatalogTables()]);
  sources.value = sourceResult.status === 'fulfilled' ? sourceResult.value : [];
  catalogTables.value = tableResult.status === 'fulfilled' ? tableResult.value : [];
  if (!form.targetSourceId) form.targetSourceId = targetOptions.value[0]?.value ?? '';
  refreshOptions();
}

function selectTarget(sourceId: string) {
  const target = dorisTargets.value.find((source) => source.id === sourceId);
  if (!target) return;
  form.targetSourceId = target.id;
  form.targetDatabase = target.databaseName || '';
  refreshOptions();
}

function dorisColumnType(icebergType: string) {
  const type = icebergType.toLowerCase().replaceAll(' ', '');
  if (type === 'boolean') return 'BOOLEAN';
  if (type === 'long' || type === 'bigint' || type === 'int64') return 'BIGINT';
  if (type === 'int' || type === 'integer' || type === 'int32') return 'INT';
  if (type === 'float' || type === 'float32') return 'FLOAT';
  if (type === 'double' || type === 'float64') return 'DOUBLE';
  // Doris accepts DECIMAL(p,s) with or without a space after the comma. Keep
  // the original precision/scale compact so the generated SQL/YAML preview and
  // submitted Stream Load columns remain canonical.
  if (type.startsWith('decimal(') || type.startsWith('numeric(')) return type.replace('numeric', 'decimal');
  if (type === 'date') return 'DATE';
  if (type.startsWith('timestamp') || type === 'datetime') return 'DATETIME(3)';
  return 'VARCHAR(65533)';
}

function columnsSqlFromForm() {
  return form.columnsSql.split('\n').map((line) => line.trim().replace(/,$/, '')).filter(Boolean).join(',\n');
}

function fillColumnsFromStructure() {
  form.autoFillColumns = true;
  form.columnsTableKey = lakehouseTableKey();
  form.columnsSql = fields.value.map((field) => `\`${field.value}\` ${dorisColumnType(field.dataType)}`).join(',\n');
}

async function loadFields() {
  const seq = ++structureSeq;
  const tableKey = lakehouseTableKey();
  if (!form.sourceDatabase || !form.sourceTable) {
    fields.value = [];
    refreshOptions();
    return;
  }
  structureLoading.value = true;
  try {
    const structure = await api.getLakehouseTableStructure(form.sourceCatalog, form.sourceDatabase, form.sourceTable);
    if (seq !== structureSeq || tableKey !== lakehouseTableKey()) return;
    fields.value = structure.fields.map((field) => ({
      dataType: field.dataType,
      label: `${field.name} · ${field.dataType}`,
      null: field.nullable,
      value: field.name,
    }));
    if (form.autoFillColumns || (form.columnsSql && form.columnsTableKey !== lakehouseTableKey())) {
      fillColumnsFromStructure();
    }

    const fieldError = validateDorisFieldMapping();
    if (fieldError) reportDorisFieldError(fieldError);
  } catch (cause) {
    if (seq !== structureSeq) return;
    fields.value = [];
    reportDorisFieldError(cause instanceof Error ? cause.message : '湖仓表结构加载失败');
  } finally {
    if (seq === structureSeq) {
      structureLoading.value = false;
      refreshOptions();
      emit('change');
    }
  }
}

function applyJob(job: SyncJob) {
  const fields = (job.incremental?.conditions ?? []).map((condition) => condition.field);
  multiEndpoint.value = Boolean(job.dorisSink?.multiEndpointEnabled);
  endpointRows.value = multiEndpoint.value
    ? (job.dorisSink?.endpoints ?? []).map((_, index) => endpointFromJob(job, index))
    : [];
  Object.assign(form, {
    name: job.name,
    sourceCatalog: job.sourceCatalog || 'lakehouse',
    sourceDatabase: job.sourceDatabase || '',
    sourceTable: job.sourceTable || '',
    targetSourceId: job.targetSourceId || '',
    targetDatabase: job.targetDatabase || '',
    targetTable: job.targetTable || '',
    syncMode: job.syncMode === 'incremental' ? 'incremental' : 'full',
    incrementalField: job.dorisSink?.incrementalField || fields[0] || '',
    lookbackHours: job.dorisSink?.lookbackHours ?? 24,
    scheduleHours: job.dorisSink?.scheduleHours === 24 ? 24 : 12,
    completionMarginMinutes: job.dorisSink?.completionMarginMinutes ?? 30,
    autoFillColumns: !job.dorisSink?.columnsSql,
    columnsTableKey: job.dorisSink?.columnsSql ? lakehouseTableKey() : '',
    columnsSql: job.dorisSink?.columnsSql || '',
    customColumns: Boolean(job.dorisSink?.columnsSql),
    ...resourceFormValuesForEdit(job.resources),
  });
}

function syncArtifactFromForm(artifact: ArtifactPreview) {
  // The backend preview is authoritative for the managed staging table and
  // every endpoint projection. Form values update resources and the schedule;
  // saving regenerates SQL from the persisted endpoint configuration.
  return patchDorisArtifactFromForm(artifact, form);
}

async function submit() {
  clearDorisFieldError();
  if (!form.name.trim()) {
    message.warning('请填写任务名');
    return;
  }
  if (multiEndpoint.value) {
    if (!endpointRows.value.length) {
      message.warning('请至少配置一端');
      return;
    }
    const endpointError = endpointRows.value.map(endpointFieldError).find(Boolean) || endpointCrossError();
    if (endpointError) {
      message.warning(endpointError);
      return;
    }
    if (!form.targetSourceId || !form.targetDatabase.trim() || !form.targetTable.trim()) {
      message.warning('请选择 Doris 目标源并填写目标库表');
      return;
    }
    endpointBusy.value = true;
    try {
      await Promise.all(endpointRows.value.map((endpoint) => loadEndpointStructure(endpoint, { force: true })));
    } finally {
      endpointBusy.value = false;
    }
    if (endpointRows.value.some((endpoint) => endpoint.structureMismatch || endpoint.loading)) {
      message.warning('源表结构尚未确认，请等待加载或重新选择源表');
      return;
    }
    const loadedEndpointError = endpointRows.value.map(endpointFieldError).find(Boolean) || endpointCrossError();
    if (loadedEndpointError) {
      message.warning(loadedEndpointError);
      return;
    }
  } else {
    if (!form.sourceDatabase.trim() || !form.sourceTable.trim()) {
      message.warning('请填写任务名并选择湖仓源表');
      return;
    }
    if (!columnsSqlFromForm()) {
      message.warning('请填写 Doris Stream Load 字段顺序');
      return;
    }
    if (form.syncMode === 'incremental' && !form.incrementalField) {
      message.warning('请选择非空时间字段作为增量字段');
      return;
    }
  }
  if (!form.targetSourceId || !form.targetDatabase.trim() || !form.targetTable.trim()) {
    message.warning('请选择 Doris 目标源并填写目标库表');
    return;
  }
  if (Number(form.completionMarginMinutes) * 60 >= Number(form.scheduleHours) * 3600) {
    message.warning('上次任务完成等待时间必须小于同步间隔');
    return;
  }
  if (!multiEndpoint.value) {
    const fieldError = validateDorisFieldMapping();
    if (fieldError) {
      message.warning(fieldError);
      return;
    }
  }
  busy.value = true;
  editingSaving.value = props.mode === 'edit';
  try {
    const endpointConfig = endpointPayload();
    const primary = endpointConfig[0];
    const primarySourceCatalog = multiEndpoint.value ? primary?.sourceCatalog ?? 'lakehouse' : form.sourceCatalog;
    const primarySourceDatabase = multiEndpoint.value ? primary?.sourceDatabase ?? '' : form.sourceDatabase.trim();
    const primarySourceTable = multiEndpoint.value ? primary?.sourceTable ?? '' : form.sourceTable.trim();
    const primaryIncrementalField = multiEndpoint.value ? primary?.incrementalField ?? '' : form.incrementalField;
    const primaryColumnsSQL = multiEndpoint.value ? primary?.columnsSql ?? '' : columnsSqlFromForm();
    const payload = {
      name: form.name.trim(),
      sourceId: '__lakehouse__',
      sourceTableId: '',
      sourceCatalog: primarySourceCatalog,
      sourceDatabase: primarySourceDatabase,
      sourceTable: primarySourceTable,
      targetSourceId: form.targetSourceId,
      targetCatalog: '',
      targetDatabase: form.targetDatabase.trim(),
      targetTable: form.targetTable.trim(),
      syncMode: form.syncMode === 'incremental' ? 'incremental' : 'overwrite',
      sqlMode: 'template',
      schedule: form.syncMode === 'incremental'
        ? { enabled: true, cron: dorisScheduleCron(form.scheduleHours) }
        : { enabled: false, cron: '' },
      resources: resourceValuesForCreate({
        taskManagerReplicas: form.taskManagerReplicas,
        parallelism: form.parallelism,
      }),
      incremental: {
        enabled: form.syncMode === 'incremental',
        conditions: form.syncMode === 'incremental' && primaryIncrementalField
          ? [{ field: primaryIncrementalField }]
          : [],
      },
      dorisSink: {
        incrementalField: form.syncMode === 'incremental' ? primaryIncrementalField : '',
        lookbackHours: Math.max(0, Math.min(720, Math.trunc(Number(form.lookbackHours) || 0))),
        scheduleHours: Number(form.scheduleHours) === 24 ? 24 : 12,
        // Zero is a valid backend value, so `|| 30` would silently turn an
        // explicit no-wait configuration into a 30-minute wait.
        completionMarginMinutes: Math.max(0, Math.min(720, Math.trunc(Number(form.completionMarginMinutes) || 0))),
        columnsSql: primaryColumnsSQL,
        // Omitting endpoints preserves single-table task semantics. Sending
        // them explicitly switches the task to managed multi-endpoint SQL.
        multiEndpointEnabled: multiEndpoint.value,
        ...(multiEndpoint.value ? { endpoints: endpointConfig } : {}),
      },
    };
    const saved = props.mode === 'edit' && props.job
      ? await api.updateJob(props.job.id, payload as any)
      : await api.createJob({ ...payload, jobType: 'doris_sync' } as any);
    // Saving this form switches the task to the managed template. A separate
    // reset is needed for earlier custom artifacts stored on this task.
    if (props.mode === 'edit' && props.job && (props.job.sqlMode === 'custom' || props.job.sqlOverride || props.job.flinkDeploymentOverride)) {
      await api.resetJobArtifacts(props.job.id).catch((cause) => {
        throw new Error(cause instanceof Error ? `配置已更新，但管理产物重置失败：${cause.message}` : '管理产物重置失败');
      });
    }
    const persisted = props.mode === 'edit' ? await api.getJob(saved.id) : saved;
    if (props.mode === 'edit') {
      applyJob(persisted);
      originalLakehouseTable.value = lakehouseTableKey();
    }
    message.success(props.mode === 'edit' ? 'Doris 同步配置已保存' : 'Doris 同步任务已创建');
    emit('saved', persisted);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : 'Doris 同步配置保存失败');
  } finally {
    busy.value = false;
    editingSaving.value = false;
  }
}

function previewIncrementalFilter() {
  if (!form.incrementalField) return '';
  return buildDorisIncrementalPredicate(form.incrementalField);
}

function restoreManagedColumns() {
  if (fields.value.length) fillColumnsFromStructure();
  form.customColumns = false;
}

onMounted(async () => {
  try {
    await loadSourcesAndTables();
    if (props.job) {
      applyJob(props.job);
      originalLakehouseTable.value = lakehouseTableKey();
      await (multiEndpoint.value
        ? Promise.all(endpointRows.value.map((endpoint) => loadEndpointStructure(endpoint)))
        : loadFields());
    }
    await nextTick();
  } finally {
    resolveReady();
  }
});
watch(form, () => {
  refreshOptions();
  emit('change');
  if (multiEndpoint.value) {
    clearDorisFieldError();
  } else if (dorisFieldError.value) {
    const next = validateDorisFieldMapping();
    if (!next) clearDorisFieldError();
    else reportDorisFieldError(next);
  }
  for (const endpoint of endpointRows.value) {
    if (!endpoint.fields.length && endpointTableKey(endpoint) && !endpoint.loading) {
      void loadEndpointStructure(endpoint);
    }
  }
}, { deep: true });
watch(
  lakehouseTableKey,
  () => {
    const tableChanged = originalLakehouseTable.value && lakehouseTableKey() !== originalLakehouseTable.value;
    if (tableChanged) {
      form.incrementalField = '';
      form.columnsTableKey = '';
      clearDorisFieldError();
    }
    void loadFields();
  },
);
watch(
  () => props.job,
  (job, previous) => {
    if (!job || props.mode !== 'edit' || sameFormJob(job, previous)) return;
    // The parent refreshes only the preview after a save. Re-reading the job here
    // would replace unsaved mappings the user has just entered.
    if (editingSaving.value) return;
    applyJob(job);
    originalLakehouseTable.value = lakehouseTableKey();
    void (multiEndpoint.value
      ? Promise.all(endpointRows.value.map((endpoint) => loadEndpointStructure(endpoint)))
      : loadFields());
  },
);

function sameFormJob(current: null | undefined | SyncJob, previous: null | undefined | SyncJob) {
  return Boolean(current && previous && current.id === previous.id && current.updatedAt === previous.updatedAt);
}
</script>

<template>
  <div class="space-y-4">
    <a-card :bordered="false" title="湖仓到 Doris">
      <a-alert
        class="mb-4"
        :message="form.syncMode === 'incremental'
          ? `周期任务按业务时间字段选取已完成小时，回看最近 ${form.lookbackHours} 小时；上一轮结束后再等待 ${form.completionMarginMinutes} 分钟启动。下一小时的数据会留给下一轮，避免遗漏尚未完成的数据。`
          : '全量覆盖读取当前湖仓表快照；多端覆盖时，各端按顺序写入同一个 Doris 目标表。'"
        show-icon
        type="info"
      />
      <a-radio-group v-model:value="multiEndpoint" button-style="solid" class="mb-4" @change="emit('change')">
        <a-radio-button :value="false">单表同步</a-radio-button>
        <a-radio-button :value="true">多端同步</a-radio-button>
      </a-radio-group>
      <a-alert
        v-if="multiEndpoint"
        class="mb-4"
        message="每个端独立选择源表、增量游标和 Doris 列映射，共用同一个目标库表与调度。Stream Load 一次只能加载一种记录结构，因此多端字段名必须互不重叠。"
        show-icon
        type="info"
      />
      <a-alert v-if="dorisFieldError" class="mb-4" :message="dorisFieldError" show-icon type="warning" />
      <a-form layout="vertical">
        <a-form-item label="任务名" required>
          <a-input v-model:value="form.name" placeholder="例如 orders-doris-sync" />
        </a-form-item>
        <div v-if="!multiEndpoint" class="grid grid-cols-1 gap-4 md:grid-cols-3">
          <a-form-item label="湖仓库" required>
            <a-select v-model:value="form.sourceDatabase" :options="sourceDatabaseOptions" />
          </a-form-item>
          <a-form-item label="湖仓表" required>
            <a-select v-model:value="form.sourceTable" :options="tableOptions" />
          </a-form-item>
          <a-form-item label="同步方式">
            <a-radio-group v-model:value="form.syncMode">
              <a-radio-button value="incremental">周期增量</a-radio-button>
              <a-radio-button value="full">全量覆盖</a-radio-button>
            </a-radio-group>
          </a-form-item>
        </div>
        <div class="grid grid-cols-1 gap-4 md:grid-cols-3">
          <a-form-item label="Doris 目标源" required>
            <a-select
              v-model:value="form.targetSourceId"
              :options="targetOptions"
              placeholder="请先配置 Doris 数据源"
              @change="(value: any) => selectTarget(String(value ?? ''))"
            />
          </a-form-item>
          <a-form-item label="Doris 库" required><a-input v-model:value="form.targetDatabase" /></a-form-item>
          <a-form-item label="Doris 表" required><a-input v-model:value="form.targetTable" /></a-form-item>
        </div>
        <a-alert
          v-if="selectedTarget"
          class="mb-4"
          :message="`Stream Load 使用 ${selectedTarget.name} 数据源配置的 FE HTTP 地址 ${selectedTarget.streamLoadHttpPort ?? 8030}。`"
          show-icon
          type="info"
        />
        <div v-if="multiEndpoint" class="mb-5 space-y-3">
          <a-card v-for="(endpoint, index) in endpointRows" :key="endpoint.id" size="small" :title="`第 ${index + 1} 端`">
            <template #extra>
              <a-button danger size="small" type="text" @click="endpointRows.splice(index, 1)">移除</a-button>
            </template>
            <div class="grid grid-cols-1 gap-4 md:grid-cols-3">
              <a-form-item label="湖仓库" required>
                <a-select
                  v-model:value="endpoint.sourceDatabase"
                  :options="endpointDatabaseOptions(endpoint)"
                  @change="() => { endpoint.sourceTable = ''; endpoint.incrementalField = ''; endpoint.columnsSql = ''; void loadEndpointStructure(endpoint); }"
                />
              </a-form-item>
              <a-form-item label="湖仓表" required>
                <a-select
                  v-model:value="endpoint.sourceTable"
                  :options="endpointTableOptions(endpoint)"
                  @change="() => { endpoint.incrementalField = ''; void loadEndpointStructure(endpoint); }"
                />
              </a-form-item>
              <a-form-item label="同步方式">
                <a-radio-group v-model:value="form.syncMode">
                  <a-radio-button value="incremental">周期增量</a-radio-button>
                  <a-radio-button value="full">全量覆盖</a-radio-button>
                </a-radio-group>
              </a-form-item>
              <a-form-item v-if="form.syncMode === 'incremental'" label="增量时间字段" required>
                <a-select
                  v-model:value="endpoint.incrementalField"
                  :loading="endpoint.loading"
                  :options="endpointFieldOptions(endpoint)"
                  placeholder="例如 updated_at"
                  show-search
                />
              </a-form-item>
            </div>
            <a-form-item label="该端的 Doris 列映射（按目标表字段顺序）" required>
              <a-button class="mb-2" size="small" :loading="endpoint.loading" @click="endpoint.columnsSql = columnsSqlForFields(endpoint.fields); endpoint.columnsTableKey = endpointTableKey(endpoint); endpoint.structureMismatch = false; endpoint.error = ''; endpoint.customColumns = false">按湖仓结构填充</a-button>
              <a-textarea v-model:value="endpoint.columnsSql" :rows="6" placeholder="order_id BIGINT,&#10;dt DATE" @input="endpoint.customColumns = true" />
              <div v-if="endpoint.customColumns" class="mt-1 text-xs text-amber-700">请核对目标表列顺序；同名列需在不同端之间区分。</div>
              <div v-if="endpoint.error" class="mt-1 text-xs text-red-600">{{ endpoint.error }}</div>
            </a-form-item>
          </a-card>
          <div class="flex justify-end">
            <a-button :disabled="endpointBusy" @click="addEndpoint">添加同步端</a-button>
          </div>
        </div>
        <template v-if="form.syncMode === 'incremental' && !multiEndpoint">
          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <a-form-item label="增量时间字段（源表非空时间字段）" required>
              <a-select
                v-model:value="form.incrementalField"
                :loading="structureLoading"
                :options="fieldOptions"
                placeholder="例如 updated_at"
                show-search
              />
              <div class="mt-1 text-xs text-muted-foreground">仅支持 Date、Timestamp；普通数值或字符串游标可能漏掉历史修改。</div>
            </a-form-item>
          </div>
        </template>
        <template v-if="form.syncMode === 'incremental'">
          <div class="grid grid-cols-1 gap-4 md:grid-cols-3">
            <a-form-item label="回看小时数"><a-input-number v-model:value="form.lookbackHours" :max="720" :min="1" class="w-full" /></a-form-item>
            <a-form-item label="同步间隔">
              <a-select v-model:value="form.scheduleHours" :options="[{ label: '每 12 小时', value: 12 }, { label: '每 24 小时', value: 24 }]" />
            </a-form-item>
            <a-form-item label="上轮完成后等待（分钟）"><a-input-number v-model:value="form.completionMarginMinutes" :max="720" :min="0" class="w-full" /></a-form-item>
          </div>
          <a-alert v-if="!multiEndpoint && previewIncrementalFilter()" class="mb-4" :message="previewIncrementalFilter()" type="info" />
        </template>
        <a-form-item v-if="!multiEndpoint" label="Doris Stream Load 字段顺序（一行一个字段，包含增量字段）" required>
          <a-button class="mb-2" @click="restoreManagedColumns">按湖仓表结构填充</a-button>
          <a-textarea v-model:value="form.columnsSql" :class="{ 'border-amber-400': form.customColumns }" :rows="8" placeholder="id INT,&#10;updated_at DATETIME,&#10;name VARCHAR(255),&#10;amount DECIMAL(20, 6)" @input="form.customColumns = true" />
          <div v-if="form.customColumns" class="mt-1 text-xs text-amber-700">
            当前字段顺序包含手工调整，保存前请核对 Doris 目标表字段，确保每行字段顺序一致。
          </div>
        </a-form-item>
        <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
          <a-form-item label="并行度"><a-input-number v-model:value="form.parallelism" :min="1" class="w-full" /></a-form-item>
          <a-form-item label="TaskManager 副本"><a-input-number v-model:value="form.taskManagerReplicas" :min="1" class="w-full" /></a-form-item>
        </div>
      </a-form>
    </a-card>
    <div class="flex justify-end gap-2">
      <a-button v-if="showBack" :disabled="busy" @click="emit('back')">返回</a-button>
      <a-button :disabled="busy" @click="emit('cancel')">取消</a-button>
      <a-button :loading="busy" type="primary" @click="submit">保存任务</a-button>
    </div>
  </div>
</template>
