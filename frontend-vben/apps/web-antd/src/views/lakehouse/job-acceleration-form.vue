<script lang="ts" setup>
import type { ArtifactPreview, SyncJob, UsableSource } from '#/lakehouse-api';

import { computed, onMounted, reactive, ref, watch } from 'vue';

import YAML from 'yaml';

import { message } from 'ant-design-vue';

import LegacyAccelerationForm from './components/AntAccelerationJobForm.vue';
import { api } from '#/lakehouse-api';
import { patchAccelerationArtifactFromForm, readArtifactResources } from './utils/jobArtifactPreview';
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
}>();

const emit = defineEmits<{
  (event: 'back'): void;
  (event: 'cancel'): void;
  (event: 'change'): void;
  (event: 'saved', job: SyncJob): void;
}>();

const sources = ref<UsableSource[]>([]);
const catalogTables = ref<Array<{ catalog: string; database: string; table: string }>>([]);
const catalogLoading = ref(false);
const catalogError = ref('');
const structureLoading = ref(false);
const fields = ref<Array<{ isPartitionKey?: boolean; isPrimaryKey?: boolean; label: string; value: string }>>([]);
const inheritedPartitionFields = ref<string[]>([]);
const saving = ref(false);
let resolveReady!: () => void;
const ready = new Promise<void>((resolve) => {
  resolveReady = resolve;
});

const form = reactive({
  name: '',
  sourceCatalog: 'lakehouse',
  sourceDatabase: '',
  sourceTable: '',
  targetSourceId: '',
  resources: {
    ...NEW_JOB_RESOURCE_DEFAULTS,
    taskManagerReplicas: 1,
    parallelism: 1,
  },
  transferMode: 'full' as 'full' | 'incremental',
  cursorFields: [] as string[],
});

const targetOptions = computed(() =>
  sources.value
    .filter((source) => source.type === 'clickhouse')
    .map((source) => ({ label: `${source.name}（ClickHouse）`, value: source.id })),
);
const sourceLakehouseOptions = computed(() => {
  const catalogs = [...new Set(catalogTables.value.map((table) => table.catalog))];
  const databases = [
    ...new Set(
      catalogTables.value
        .filter((table) => table.catalog === form.sourceCatalog)
        .map((table) => table.database),
    ),
  ];
  const tables = [
    ...new Set(
      catalogTables.value
        .filter(
          (table) =>
            table.catalog === form.sourceCatalog &&
            table.database === form.sourceDatabase,
        )
        .map((table) => table.table),
    ),
  ];
  return {
    catalogs: catalogs.map((value) => ({ value })),
    databases: databases.map((value) => ({ value })),
    tables: tables.map((value) => ({ value })),
  };
});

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

async function loadStructure() {
  if (!form.sourceCatalog || !form.sourceDatabase || !form.sourceTable) return;
  structureLoading.value = true;
  try {
    const structure = await api.getLakehouseTableStructure(
      form.sourceCatalog,
      form.sourceDatabase,
      form.sourceTable,
    );
    fields.value = structure.fields.map((field) => ({
      isPartitionKey:
        field.isPartitionKey || structure.partitionFields.includes(field.name),
      isPrimaryKey: field.isPrimaryKey,
      label: `${field.name} · ${field.dataType}`,
      value: field.name,
    }));
    inheritedPartitionFields.value = structure.partitionFields ?? [];
  } catch {
    fields.value = [];
    inheritedPartitionFields.value = [];
  } finally {
    structureLoading.value = false;
  }
}

function applyJob(job: SyncJob) {
  Object.assign(form, {
    name: job.name,
    sourceCatalog: job.sourceCatalog || 'lakehouse',
    sourceDatabase: job.sourceDatabase || '',
    sourceTable: job.sourceTable || '',
    targetSourceId: job.targetSourceId || '',
    resources: {
      ...resourceFormValuesForEdit(job.resources),
    },
    transferMode: job.syncMode === 'incremental' ? 'incremental' : 'full',
    cursorFields: (job.incremental?.conditions ?? []).map((condition) => condition.field),
  });
}

function applyArtifact(artifact: ArtifactPreview) {
  const resources = readArtifactResources(artifact);
  Object.assign(form.resources, {
    ...Object.fromEntries(
      Object.entries(resources).filter(([, value]) => value !== undefined),
    ),
  });
  // The acceleration runner config is the primary artifact shown in the
  // editor. Keep its persisted source/target values round-trippable when the
  // operator explicitly edits and saves the artifact.
  try {
    const parsed = YAML.parse(artifact.sql ?? '') as Record<string, any>;
    const iceberg = parsed?.iceberg ?? {};
    const clickhouse = parsed?.clickhouse ?? {};
    if (iceberg.catalogName) form.sourceCatalog = String(iceberg.catalogName);
    if (iceberg.database) form.sourceDatabase = String(iceberg.database);
    if (iceberg.table) form.sourceTable = String(iceberg.table);
    if (clickhouse.database) form.sourceDatabase = String(iceberg.database ?? form.sourceDatabase);
    if (parsed?.sync?.startMode === 'table_scan_then_incremental') {
      form.transferMode = 'incremental';
    }
  } catch {
    // Keep the database-backed form when a draft artifact is incomplete.
  }
}

function syncArtifactFromForm(artifact: ArtifactPreview) {
  return patchAccelerationArtifactFromForm(artifact, form);
}

async function initialize() {
  try {
    await Promise.all([loadSources(), loadCatalogTables()]);
    if (props.mode === 'edit' && props.job) {
      applyJob(props.job);
    }
    await loadStructure();
  } finally {
    resolveReady();
  }
}

async function submit() {
  if (!form.name.trim()) {
    message.warning('请输入任务名');
    return;
  }
  if (!form.sourceCatalog.trim() || !form.sourceDatabase.trim() || !form.sourceTable.trim()) {
    message.warning('请补全湖仓源表');
    return;
  }
  if (!form.targetSourceId) {
    message.warning('请选择 ClickHouse 目标');
    return;
  }
  if (form.transferMode === 'incremental' && !form.cursorFields.length) {
    message.warning('请选择增量字段');
    return;
  }
  saving.value = true;
  try {
    const payload: Record<string, unknown> = {
      name: form.name.trim(),
      sourceCatalog: form.sourceCatalog.trim(),
      sourceDatabase: form.sourceDatabase.trim(),
      sourceTable: form.sourceTable.trim(),
      targetSourceId: form.targetSourceId,
      targetCatalog: '',
      targetDatabase: form.sourceDatabase.trim(),
      targetTable: form.sourceTable.trim(),
      syncMode: form.transferMode === 'incremental' ? 'incremental' : 'overwrite',
      schedule: { enabled: false, cron: '' },
      resources:
        props.mode === 'create'
          ? resourceValuesForCreate(form.resources)
          : { ...form.resources },
      incremental: {
        conditions:
          form.transferMode === 'incremental'
            ? form.cursorFields.map((field) => ({ field }))
            : [],
        enabled: form.transferMode === 'incremental',
      },
      cdc: {
        enabled: false,
        startupMode: 'timestamp',
        startupTimestampMillis: '',
        startupOffsetFile: '',
        startupOffsetPos: '',
        serverId: '',
        serverTimeZone: 'Asia/Shanghai',
        upgradeMode: 'savepoint',
      },
    };
    // Match the legacy detail form: a published/paused task keeps its source
    // identity immutable, while a draft may still carry the lakehouse source
    // fields during editing.
    if (props.mode === 'create' || props.job?.status === 'draft') {
      payload.sourceId = '__lakehouse__';
      payload.sourceTableId = '';
    }
    const saved =
      props.mode === 'edit' && props.job
        ? await api.updateJob(props.job.id, payload as any)
        : await api.createJob({ ...payload, jobType: 'acceleration' } as any);
    message.success(props.mode === 'edit' ? '数据加速配置已保存' : '数据加速任务已创建');
    emit('saved', saved);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '数据加速保存失败');
  } finally {
    saving.value = false;
  }
}

onMounted(initialize);

// Preserve the legacy form-to-artifact live update for acceleration tasks.
watch(
  form,
  () => emit('change'),
  { deep: true },
);

watch(
  () => props.job,
  async (job) => {
    if (!job || props.mode !== 'edit') return;
    applyJob(job);
    if (sources.value.length) await loadStructure();
  },
);

defineExpose({
  applyJob,
  applyArtifact,
  form,
  ready,
  saving,
  submit,
  syncArtifactFromForm,
  transferMode: computed(() => form.transferMode),
});
</script>

<template>
  <LegacyAccelerationForm
    :field-options="fields"
    :form="(form as any)"
    :inherited-partition-fields="inheritedPartitionFields"
    :lakehouse-catalog-error="catalogError"
    :lakehouse-catalog-loading="catalogLoading"
    :saving="saving || Boolean(props.saving)"
    :show-back="showBack ?? false"
    :source-lakehouse-options="sourceLakehouseOptions"
    :table-structure-loading="structureLoading"
    :target-options="targetOptions"
    submit-label="保存"
    @back="emit('back')"
    @cancel="emit('cancel')"
    @submit="submit"
  />
</template>
