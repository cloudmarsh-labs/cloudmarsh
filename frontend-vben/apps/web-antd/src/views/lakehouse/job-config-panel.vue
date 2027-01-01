<script lang="ts" setup>
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  watch,
} from 'vue';
import { Button, Card, Space, message } from 'ant-design-vue';
import YAML from 'yaml';

import SqlEditor from '#/components/SqlEditor.vue';
import LegacyArtifactViewer from '../../../legacy/components/ArtifactViewer.vue';
import JobAccelerationForm from './job-acceleration-form.vue';
import JobSqlForm from './job-sql-form.vue';
import JobCdcYamlForm from './job-cdc-yaml-form.vue';
import {
  api,
  type ArtifactPreview,
  type GenerateJobSqlDraftPayload,
  type SyncJob,
} from '#/lakehouse-api';
import {
  resourceFormValuesForEdit,
} from './utils/jobResourceDefaults';
import { isSqlCdcJob as isSqlCdcJobRecord } from './utils/cdcExecutionEngine';
import { dshEnabled } from '#/platform-features';
import { parseJobSaveError } from './utils/jobSaveError';
import {
  applySqlCandidate,
  cancelSqlCandidate,
  createSqlDraft,
  diffSqlLines,
  editSqlDraft,
  isSqlDraftDirty,
  markSqlDraftSaved,
  setSqlCandidate,
  type SqlDiffLine,
} from './utils/sqlDraft';

type ArtifactField = 'sql' | 'flinkDeploymentYaml' | 'cronJobYaml';
type ArtifactOverrides = Partial<Pick<ArtifactPreview, ArtifactField>>;
interface FormSubmitOptions {
  artifactOverrides?: ArtifactOverrides;
  expectedUpdatedAt?: string;
  sql?: string;
}
interface ArtifactApplyOptions {
  markCustom?: boolean;
  previous?: ArtifactPreview;
}
interface PendingSaveSnapshot {
  form: string;
  artifact: ArtifactPreview | null;
  sqlDraft: ReturnType<typeof createSqlDraft>;
}

const ARTIFACT_FIELDS: ArtifactField[] = [
  'sql',
  'flinkDeploymentYaml',
  'cronJobYaml',
];

const props = defineProps<{ jobId: string }>();
const emit = defineEmits<{
  close: [];
  saved: [job: SyncJob];
  'sync-failed': [job: SyncJob];
}>();
const loading = ref(false);
let loadSeq = 0;
const error = ref('');
const job = ref<SyncJob | null>(null);
const artifact = ref<ArtifactPreview | null>(null);
const baselineArtifact = ref<ArtifactPreview | null>(null);
const lastValidArtifact = ref<ArtifactPreview | null>(null);
const artifactLoading = ref(false);
const artifactEditMode = ref(false);
const formMountKey = ref(0);
const formBaselineSnapshot = ref('');
const applyingArtifact = ref(false);
const hydratingForm = ref(false);
const sqlDraft = ref(createSqlDraft());
const candidateOpen = ref(false);
const publishDiffOpen = ref(false);
const publishDiffLines = ref<SqlDiffLine[]>([]);
const savingAsSql = ref(false);
const publishing = ref(false);
const manualFields = reactive<Record<ArtifactField, boolean>>({
  sql: false,
  flinkDeploymentYaml: false,
  cronJobYaml: false,
});
let pendingSaveSnapshot: PendingSaveSnapshot | null = null;
let previewRefreshSeq = 0;
let baselineResetSeq = 0;

const sqlFormRef = ref<null | {
  applyArtifact?: (artifact: any, options?: ArtifactApplyOptions) => void;
  form?: Record<string, any>;
  generateMultiSqlCandidate?: () => Promise<string>;
  hasMultiSourceConfig?: () => boolean;
  ready?: Promise<void>;
  syncArtifactFromForm?: (artifact: ArtifactPreview) => Partial<ArtifactPreview>;
  saving: boolean;
  submit: (payload?: FormSubmitOptions) => void;
}>(null);
const cdcFormRef = ref<null | {
  applyArtifact?: (artifact: any, options?: ArtifactApplyOptions) => void;
  form?: Record<string, any>;
  ready?: Promise<void>;
  syncArtifactFromForm?: (artifact: any) => Partial<ArtifactPreview> | ArtifactPreview;
  saving: boolean;
  submit: (payload?: FormSubmitOptions) => void;
}>(null);
const accelerationFormRef = ref<null | {
  applyArtifact?: (artifact: any, options?: ArtifactApplyOptions) => void;
  form?: Record<string, any>;
  ready?: Promise<void>;
  syncArtifactFromForm?: (artifact: ArtifactPreview) => Partial<ArtifactPreview>;
  saving: boolean;
  submit: (payload?: FormSubmitOptions) => void;
  transferMode?: 'full' | 'incremental';
}>(null);
const artifactViewerRef = ref<null | { flush?: () => void }>(null);

const aiOpen = ref(false);
const aiPrompt = ref('');
const aiGenerating = ref(false);
const aiApplying = ref(false);
const aiError = ref('');
const aiSuggestion = ref<{ currentSql: string; generatedSql: string } | null>(null);
const flinkAiOpen = ref(false);
const flinkAiPrompt = ref('');
const flinkAiLoading = ref(false);
const flinkAiError = ref('');
const flinkAiResult = ref<{ message: string; sql: string; warnings: string[] } | null>(null);
const planOpen = ref(false);
const planLoading = ref(false);
const planResult = ref('');

const jobType = computed(() => job.value?.jobType ?? 'sql_sync');
const isCdcYamlJob = computed(() => jobType.value === 'cdc_yaml');
const isAccelerationJob = computed(() => jobType.value === 'acceleration');
const isBatchJob = computed(() => job.value?.creationPurpose === 'batch');
// SQL CDC (PostgreSQL, MongoDB and MySQL Flink SQL CDC) reuses the SQL
// execution engine (jobType=sql_sync) but is a CDC task edited by the CDC form.
const isSqlCdcJob = computed(
  () => Boolean(job.value && isSqlCdcJobRecord(job.value)),
);
const isCdcFormJob = computed(
  () => isCdcYamlJob.value || isSqlCdcJob.value,
);
const isSqlJob = computed(
  () => jobType.value === 'sql_sync' && !isSqlCdcJob.value,
);

const canPublishSql = computed(() => isSqlJob.value && !isBatchJob.value);
const artifactPrimaryLabel = computed(() =>
  isCdcYamlJob.value
    ? 'pipeline.yaml'
    : isSqlCdcJob.value
      ? '平台产物'
      : isAccelerationJob.value && isAccelerationPrimaryYaml(artifact.value)
        ? '配置YAML'
        : 'Flink SQL',
);
const showArtifactCron = computed(
  () => isSqlJob.value && !isAccelerationJob.value && !isBatchJob.value,
);
const sqlCandidateSummary = computed(() => {
  const candidate = sqlDraft.value.candidateSql;
  if (candidate === undefined) return { added: 0, removed: 0 };
  const lines = diffSqlLines(sqlDraft.value.draftSql, candidate);
  return {
    added: lines.filter((line) => line.kind === 'added').length,
    removed: lines.filter((line) => line.kind === 'removed').length,
  };
});

function cloneValue<T>(value: T): T {
  if (value === null || value === undefined) return value;
  try {
    return JSON.parse(JSON.stringify(value)) as T;
  } catch {
    return value;
  }
}

function artifactSignature(value: ArtifactPreview | null) {
  if (!value) return '';
  return [
    value.sql ?? '',
    value.flinkDeploymentYaml ?? '',
    value.cronJobYaml ?? '',
    JSON.stringify(value.resources ?? {}),
  ].join('\u0000');
}

function resetManualFields() {
  for (const field of ARTIFACT_FIELDS) manualFields[field] = false;
}

function isInvalidYaml(value?: string) {
  if (!String(value ?? '').trim()) return false;
  try {
    return YAML.parseDocument(String(value)).errors.length > 0;
  } catch {
    return true;
  }
}

function isAccelerationPrimaryYaml(value: ArtifactPreview | null) {
  if (!value) return false;
  return /^\s*(?:iceberg|clickhouse|sync)\s*:/m.test(String(value.sql ?? ''));
}

function validateArtifactYaml(value: ArtifactPreview | null) {
  if (!value) return '';
  if (
    isInvalidYaml(value.flinkDeploymentYaml) ||
    isInvalidYaml(value.cronJobYaml)
  ) {
    return 'YAML 格式无效，请修正后再保存';
  }
  if (
    (isCdcYamlJob.value ||
      (isAccelerationJob.value && isAccelerationPrimaryYaml(value))) &&
    isInvalidYaml(value.sql)
  ) {
    return 'YAML 格式无效，请修正后再保存';
  }
  return '';
}

const artifactYamlError = computed(() => validateArtifactYaml(artifact.value));

function hasExistingCustomOverride(field: ArtifactField) {
  const currentJob = job.value;
  if (!currentJob) return false;
  const cdcCustom =
    isCdcYamlJob.value &&
    (currentJob.cdcYaml?.yamlManaged === true ||
      currentJob.cdcYaml?.routeMode === 'custom');
  if (field === 'sql') {
    return currentJob.sqlMode === 'custom' || cdcCustom;
  }
  if (field === 'flinkDeploymentYaml') {
    return Boolean(currentJob.flinkDeploymentOverride?.trim()) || cdcCustom;
  }
  return Boolean(currentJob.cronJobOverride?.trim());
}

function buildArtifactOverrides(): ArtifactOverrides {
  const current = artifact.value;
  const baseline = baselineArtifact.value;
  if (!current || !baseline) return {};
  const overrides: ArtifactOverrides = {};
  for (const field of ARTIFACT_FIELDS) {
    if (!manualFields[field] && !hasExistingCustomOverride(field)) continue;
    const nextValue = current[field] ?? '';
    const baseValue = baseline[field] ?? '';
    if (nextValue !== baseValue) overrides[field] = nextValue;
  }
  return overrides;
}

function activeFormRef() {
  if (isCdcFormJob.value) return cdcFormRef.value;
  if (isAccelerationJob.value) return accelerationFormRef.value;
  return sqlFormRef.value;
}

const DERIVED_FORM_FIELDS = new Set(['sqlMode', 'sqlOverride']);

function canonicalFormValue(value: any): any {
  if (Array.isArray(value)) return value.map((item) => canonicalFormValue(item));
  if (value && typeof value === 'object') {
    if (value instanceof Date) return value.toISOString();
    const result: Record<string, any> = {};
    for (const key of Object.keys(value).sort()) {
      if (DERIVED_FORM_FIELDS.has(key)) continue;
      const child = value[key];
      if (child === undefined) continue;
      result[key] = canonicalFormValue(child);
    }
    return result;
  }
  return value;
}

function serializeActiveForm() {
  const model = activeFormRef()?.form;
  if (!model) return '';
  try {
    return JSON.stringify(canonicalFormValue(model));
  } catch {
    return '';
  }
}

const formDirty = computed(() => {
  const snapshot = formBaselineSnapshot.value;
  const current = serializeActiveForm();
  if (!snapshot || !current) return false;
  return snapshot !== current;
});

const hasUnsavedChanges = computed(
  () =>
    formDirty.value ||
    Object.keys(buildArtifactOverrides()).length > 0 ||
    isSqlDraftDirty(sqlDraft.value) ||
    sqlDraft.value.candidateSql !== undefined,
);

function captureFormBaseline() {
  baselineResetSeq += 1;
  formBaselineSnapshot.value = serializeActiveForm();
}

async function resetFormBaseline() {
  const seq = ++baselineResetSeq;
  await nextTick();
  await nextTick();
  if (seq !== baselineResetSeq) return;
  formBaselineSnapshot.value = serializeActiveForm();
}

function displayArtifactForJob(
  jobRecord: SyncJob | null,
  preview: ArtifactPreview | null,
): ArtifactPreview | null {
  if (!preview) return null;
  if (jobRecord?.sqlMode === 'custom') {
    return { ...preview, sql: jobRecord.sqlOverride ?? '' };
  }
  return { ...preview };
}

async function waitForActiveFormReady() {
  for (let attempt = 0; attempt < 20; attempt += 1) {
    await nextTick();
    const activeForm = activeFormRef();
    if (activeForm?.ready) {
      await activeForm.ready;
      return;
    }
  }
}

async function loadJob() {
  const id = props.jobId;
  if (!id) return;
  const seq = ++loadSeq;
  loading.value = true;
  hydratingForm.value = true;
  artifactEditMode.value = false;
  previewRefreshSeq += 1;
  baselineResetSeq += 1;
  formMountKey.value += 1;
  pendingSaveSnapshot = null;
  formBaselineSnapshot.value = '';
  artifact.value = null;
  baselineArtifact.value = null;
  lastValidArtifact.value = null;
  resetManualFields();
  try {
    const loadedJob = await api.getJob(id);
    if (seq !== loadSeq) return;
    let loadedArtifact: ArtifactPreview | null = null;
    artifactLoading.value = true;
    try {
      const preview = await api.previewJob(id);
      if (seq !== loadSeq) return;
      loadedArtifact = preview;
    } catch {
      if (seq !== loadSeq) return;
      loadedArtifact = null;
    } finally {
      artifactLoading.value = false;
    }
    if (seq !== loadSeq) return;
    const nextArtifact = displayArtifactForJob(loadedJob, loadedArtifact);
    artifact.value = nextArtifact ? { ...nextArtifact } : null;
    baselineArtifact.value = nextArtifact ? { ...nextArtifact } : null;
    lastValidArtifact.value = nextArtifact ? { ...nextArtifact } : null;
    const effectiveResources = resourceFormValuesForEdit(loadedJob.resources);
    job.value = { ...loadedJob, resources: effectiveResources };
    sqlDraft.value = createSqlDraft(nextArtifact?.sql ?? '', loadedJob.updatedAt);
    await waitForActiveFormReady();
    if (seq !== loadSeq) return;
    await nextTick();
    await nextTick();
    if (seq !== loadSeq) return;
    hydratingForm.value = false;
    syncArtifactFromActiveForm();
    await nextTick();
    if (seq === loadSeq) captureFormBaseline();
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '任务配置加载失败';
    message.error(error.value);
  } finally {
    if (seq === loadSeq) {
      loading.value = false;
      hydratingForm.value = false;
    }
  }
}

function updateSqlDraftFromArtifact(nextArtifact: ArtifactPreview) {
  if (sqlDraft.value.draftSql !== nextArtifact.sql) {
    sqlDraft.value = editSqlDraft(sqlDraft.value, nextArtifact.sql ?? '');
  }
}

function syncArtifactFromActiveForm() {
  if (
    hydratingForm.value ||
    applyingArtifact.value ||
    artifactEditMode.value ||
    !artifact.value
  ) {
    return;
  }
  const sync = activeFormRef()?.syncArtifactFromForm;
  if (!sync) return;
  const next = sync(artifact.value) as Partial<ArtifactPreview> | ArtifactPreview;
  if (!next) return;
  const merged = { ...artifact.value, ...next };
  if (artifactSignature(merged) === artifactSignature(artifact.value)) return;
  artifact.value = merged;
  previewRefreshSeq += 1;
  updateSqlDraftFromArtifact(merged);
  if (!validateArtifactYaml(merged)) {
    lastValidArtifact.value = { ...merged };
  }
}

function applyArtifactToActiveForm(
  nextArtifact: ArtifactPreview,
  previous: ArtifactPreview,
) {
  applyingArtifact.value = true;
  try {
    const options: ArtifactApplyOptions = { markCustom: true, previous };
    if (isCdcFormJob.value) {
      cdcFormRef.value?.applyArtifact?.(nextArtifact, options);
    } else if (isAccelerationJob.value) {
      accelerationFormRef.value?.applyArtifact?.(nextArtifact, options);
    } else {
      sqlFormRef.value?.applyArtifact?.(nextArtifact, options);
    }
  } finally {
    // Keep the guard through the child deep-watch flush.
    void nextTick(() => {
      applyingArtifact.value = false;
    });
  }
}

function handleArtifactChange(next: any) {
  if (!artifactEditMode.value || !artifact.value || !next) return;
  const before = artifact.value;
  const previousValid = lastValidArtifact.value ?? before;
  const nextArtifact = {
    ...before,
    ...(next as Partial<ArtifactPreview>),
  } as ArtifactPreview;
  if (artifactSignature(nextArtifact) === artifactSignature(before)) return;
  previewRefreshSeq += 1;
  const changedFields = ARTIFACT_FIELDS.filter(
    (field) => nextArtifact[field] !== before[field],
  );
  if (changedFields.includes('sql')) {
    sqlDraft.value = editSqlDraft(sqlDraft.value, nextArtifact.sql ?? '');
  }
  const baseline = baselineArtifact.value;
  for (const field of changedFields) {
    manualFields[field] =
      (nextArtifact[field] ?? '') !== (baseline?.[field] ?? '');
  }
  artifact.value = nextArtifact;
  // Invalid YAML may be typed and shown, but it must not pollute the form
  // model. Recovery diffs against the last valid artifact snapshot.
  if (validateArtifactYaml(nextArtifact)) return;
  lastValidArtifact.value = { ...nextArtifact };
  applyArtifactToActiveForm(nextArtifact, previousValid);
}

const activeFormSaving = computed(() => Boolean(activeFormRef()?.saving));
const activeSaveLabel = computed(() =>
  isCdcFormJob.value ? '保存任务' : '保存任务配置',
);

async function submitActiveForm() {
  if (activeFormSaving.value || !job.value) return;
  artifactViewerRef.value?.flush?.();
  await nextTick();
  const sqlForm = sqlFormRef.value;
  if (
    sqlForm?.hasMultiSourceConfig?.() &&
    sqlDraft.value.candidateSql !== undefined
  ) {
    message.warning('存在未应用的候选 SQL，请先对比应用或取消候选后再保存');
    return;
  }
  const yamlError = validateArtifactYaml(artifact.value);
  if (yamlError) {
    message.warning(yamlError);
    return;
  }
  const overrides = buildArtifactOverrides();
  previewRefreshSeq += 1;
  pendingSaveSnapshot = {
    form: serializeActiveForm(),
    artifact: artifact.value ? cloneValue(artifact.value) : null,
    sqlDraft: cloneValue(sqlDraft.value),
  };
  const options: FormSubmitOptions = {
    artifactOverrides: overrides,
    expectedUpdatedAt: job.value.updatedAt,
  };
  activeFormRef()?.submit(options);
}

async function refreshSavedPreview(jobId: string, token: number) {
  if (!job.value || job.value.id !== jobId) return;
  try {
    const preview = await api.previewJob(jobId);
    if (
      token !== previewRefreshSeq ||
      artifactEditMode.value ||
      hasUnsavedChanges.value ||
      !job.value ||
      job.value.id !== jobId
    ) {
      return;
    }
    const nextArtifact = displayArtifactForJob(job.value, preview);
    if (!nextArtifact) return;
    artifact.value = { ...nextArtifact };
    baselineArtifact.value = { ...nextArtifact };
    lastValidArtifact.value = { ...nextArtifact };
    resetManualFields();
    sqlDraft.value = markSqlDraftSaved(
      sqlDraft.value,
      nextArtifact.sql ?? '',
      job.value.updatedAt,
    );
  } catch {
    // Keep the locally confirmed saved state when the read-only preview refresh fails.
  }
}

function handleFormSaved(updated: SyncJob) {
  const submitted = pendingSaveSnapshot;
  pendingSaveSnapshot = null;
  const currentArtifact = artifact.value ? { ...artifact.value } : null;
  const savedArtifact = submitted?.artifact
    ? cloneValue(submitted.artifact)
    : currentArtifact;
  const artifactChangedDuringSave =
    artifactSignature(currentArtifact) !== artifactSignature(savedArtifact);
  const formChangedDuringSave = Boolean(
    submitted && serializeActiveForm() !== submitted.form,
  );
  const nextJob = {
    ...updated,
    resources: resourceFormValuesForEdit(updated.resources),
  };
  job.value = nextJob;
  if (savedArtifact) {
    baselineArtifact.value = { ...savedArtifact };
    artifact.value =
      artifactChangedDuringSave && currentArtifact
        ? { ...currentArtifact }
        : { ...savedArtifact };
    if (!validateArtifactYaml(artifact.value)) {
      lastValidArtifact.value = { ...artifact.value };
    } else {
      lastValidArtifact.value = { ...savedArtifact };
    }
  }
  if (submitted) {
    const submittedSql = savedArtifact?.sql ?? '';
    if (sqlDraft.value.draftSql === submitted.sqlDraft.draftSql) {
      sqlDraft.value = markSqlDraftSaved(
        sqlDraft.value,
        submittedSql,
        updated.updatedAt,
      );
    } else {
      sqlDraft.value = {
        ...sqlDraft.value,
        savedSql: submittedSql,
        savedUpdatedAt: updated.updatedAt,
      };
    }
  } else if (savedArtifact) {
    sqlDraft.value = markSqlDraftSaved(
      sqlDraft.value,
      savedArtifact.sql ?? '',
      updated.updatedAt,
    );
  }
  if (!artifactChangedDuringSave) resetManualFields();
  applyingArtifact.value = false;
  hydratingForm.value = false;
  emit('saved', job.value ?? updated);
  void resetFormBaseline();
  if (artifactChangedDuringSave || formChangedDuringSave) return;
  const token = ++previewRefreshSeq;
  void refreshSavedPreview(updated.id, token);
}

function handleAccelerationSaved(updated: SyncJob) {
  handleFormSaved(updated);
}

function handleCdcSaved(updated: SyncJob) {
  handleFormSaved(updated);
}

function handleSqlSaved(updated: SyncJob) {
  handleFormSaved(updated);
}

async function refreshArtifact(jobId: string) {
  if (job.value?.id !== jobId) return;
  artifactLoading.value = true;
  const token = previewRefreshSeq;
  try {
    const preview = await api.previewJob(jobId);
    if (
      job.value?.id !== jobId ||
      token !== previewRefreshSeq ||
      artifactEditMode.value ||
      hasUnsavedChanges.value
    ) {
      return;
    }
    const nextArtifact = displayArtifactForJob(job.value, preview);
    artifact.value = nextArtifact ? { ...nextArtifact } : null;
    baselineArtifact.value = nextArtifact ? { ...nextArtifact } : null;
    lastValidArtifact.value = nextArtifact ? { ...nextArtifact } : null;
    resetManualFields();
    if (nextArtifact) {
      sqlDraft.value = createSqlDraft(
        nextArtifact.sql ?? '',
        job.value?.updatedAt,
      );
    }
    captureFormBaseline();
  } catch {
    if (job.value?.id === jobId) artifact.value = null;
  } finally {
    artifactLoading.value = false;
  }
}

function openAISql() {
  aiOpen.value = true;
  aiPrompt.value = '';
  aiSuggestion.value = null;
}

async function generateAISql() {
  if (!job.value) return;
  if (!aiPrompt.value.trim()) {
    message.warning('请先描述希望如何调整 SQL');
    return;
  }
  const jobId = job.value.id;
  aiGenerating.value = true;
  aiError.value = '';
  try {
    const suggestion = await api.generateJobAISQL(jobId, {
      currentSql: artifact.value?.sql || job.value.sqlOverride || '',
      userPrompt: aiPrompt.value.trim(),
    });
    if (job.value?.id !== jobId) return;
    aiSuggestion.value = suggestion;
  } catch (cause) {
    if (job.value?.id !== jobId) return;
    aiError.value = cause instanceof Error ? cause.message : 'AI 生成 SQL 失败';
  } finally {
    aiGenerating.value = false;
  }
}

function applyAISql() {
  if (!aiSuggestion.value) return;
  aiApplying.value = false;
  sqlDraft.value = setSqlCandidate(
    sqlDraft.value,
    aiSuggestion.value.generatedSql,
  );
  candidateOpen.value = true;
  aiOpen.value = false;
  message.info('AI SQL 已放入候选稿，请对比确认后应用');
}

async function planFlinkSql() {
  if (!job.value || !artifact.value) return;
  const jobId = job.value.id;
  planOpen.value = true;
  planLoading.value = true;
  planResult.value = '';
  try {
    const result = await api.planFlinkSQL(jobId, artifact.value.sql);
    if (job.value?.id !== jobId) return;
    planResult.value = JSON.stringify(result, null, 2);
  } catch (cause) {
    if (job.value?.id !== jobId) return;
    planResult.value = cause instanceof Error ? cause.message : 'SQL 计划失败';
  } finally {
    planLoading.value = false;
  }
}

function openFlinkAi() {
  flinkAiPrompt.value = '';
  flinkAiError.value = '';
  flinkAiResult.value = null;
  flinkAiOpen.value = true;
}

async function chatFlinkSql() {
  if (!job.value) return;
  if (!flinkAiPrompt.value.trim()) {
    message.warning('请输入希望 AI 如何调整 SQL');
    return;
  }
  const jobId = job.value.id;
  flinkAiLoading.value = true;
  flinkAiError.value = '';
  try {
    const result = await api.flinkSQLAgentChat(jobId, {
      currentSql: artifact.value?.sql ?? '',
      message: flinkAiPrompt.value.trim(),
    });
    if (job.value?.id !== jobId) return;
    flinkAiResult.value = result;
  } catch (cause) {
    if (job.value?.id !== jobId) return;
    flinkAiError.value = cause instanceof Error ? cause.message : 'Flink SQL AI 对话失败';
  } finally {
    flinkAiLoading.value = false;
  }
}

function applyFlinkAiSql() {
  if (!flinkAiResult.value?.sql) return;
  sqlDraft.value = setSqlCandidate(sqlDraft.value, flinkAiResult.value.sql);
  candidateOpen.value = true;
  flinkAiOpen.value = false;
  message.info('AI SQL 已放入候选稿，请对比确认后应用');
}

function applyCandidateSql() {
  const candidate = sqlDraft.value.candidateSql;
  if (candidate === undefined || !artifact.value) return;
  const before = artifact.value;
  sqlDraft.value = applySqlCandidate(sqlDraft.value);
  const nextArtifact = { ...artifact.value, sql: candidate };
  artifact.value = nextArtifact;
  manualFields.sql =
    candidate !== (baselineArtifact.value?.sql ?? '');
  candidateOpen.value = false;
  if (!validateArtifactYaml(nextArtifact)) {
    lastValidArtifact.value = { ...nextArtifact };
    applyArtifactToActiveForm(nextArtifact, before);
  }
  message.success('候选 SQL 已应用到当前草稿，保存后生效');
}

function discardCandidateSql() {
  sqlDraft.value = cancelSqlCandidate(sqlDraft.value);
  candidateOpen.value = false;
}

async function generatePlatformSqlBody(): Promise<string> {
  if (!job.value) return '';
  const sqlForm = sqlFormRef.value;
  if (sqlForm?.hasMultiSourceConfig?.()) {
    if (!sqlForm.generateMultiSqlCandidate) {
      throw new Error('多表 SQL 生成器不可用，请先生成候选 SQL');
    }
    return await sqlForm.generateMultiSqlCandidate();
  }
  const currentForm = sqlForm?.form;
  if (!currentForm) return '';
  const incremental = currentForm.incremental ?? {
    conditions: [],
    enabled: false,
  };
  const payload: GenerateJobSqlDraftPayload = {
    sourceId: currentForm.sourceId ?? '',
    sourceTableId: currentForm.sourceTableId ?? '',
    sourceCatalog: currentForm.sourceCatalog ?? '',
    sourceDatabase: currentForm.sourceDatabase ?? '',
    sourceTable: currentForm.sourceTable ?? '',
    targetSourceId: currentForm.targetSourceId ?? '',
    targetCatalog: currentForm.targetCatalog ?? '',
    targetDatabase: currentForm.targetDatabase ?? '',
    targetTable: currentForm.targetTable ?? '',
    syncMode:
      currentForm.syncMode === 'incremental' ? 'incremental' : 'overwrite',
    incremental: {
      enabled: Boolean(incremental.enabled),
      conditions: (incremental.conditions ?? []).map((condition: any) => ({
        field: condition.field,
        logic: condition.logic,
      })),
    },
  };
  const result = await api.generateJobSqlDraft(payload);
  return result.sql ?? '';
}

async function regenerateSqlCandidate() {
  if (!job.value) return;
  const jobId = job.value.id;
  artifactLoading.value = true;
  try {
    const candidate = await generatePlatformSqlBody();
    if (job.value?.id !== jobId) return;
    if (!candidate.trim()) {
      message.warning('平台未生成可用的 SQL 预览');
      return;
    }
    if (candidate === sqlDraft.value.draftSql) {
      message.info('平台生成的 SQL 与当前草稿一致');
      return;
    }
    sqlDraft.value = setSqlCandidate(sqlDraft.value, candidate);
    candidateOpen.value = true;
  } catch (cause) {
    if (job.value?.id !== jobId) return;
    message.error(cause instanceof Error ? cause.message : '重新生成 SQL 预览失败');
  } finally {
    artifactLoading.value = false;
  }
}

async function doPublishSql() {
  if (!job.value) return;
  publishing.value = true;
  try {
    await api.releaseJob(job.value.id, job.value.updatedAt);
    message.success('已按确认的已保存版本发布 Flink SQL');
    if (!artifactEditMode.value) await refreshArtifact(job.value.id);
  } catch (cause) {
    const info = parseJobSaveError(cause);
    message.error(info.message || 'Flink SQL 发布失败');
  } finally {
    publishing.value = false;
  }
}

function requestPublishSql() {
  if (!job.value) return;
  if (!canPublishSql.value || isSqlCdcJob.value) {
    message.warning('该任务的产物由平台生成，不能直接发布');
    return;
  }
  if (sqlDraft.value.candidateSql !== undefined) {
    message.warning('存在未应用的候选 SQL，请先对比确认或取消候选');
    return;
  }
  publishDiffLines.value = diffSqlLines(
    sqlDraft.value.savedSql,
    sqlDraft.value.draftSql,
  );
  publishDiffOpen.value = true;
}

function confirmPublishSavedSql() {
  publishDiffOpen.value = false;
  void doPublishSql();
}

async function discardArtifactChanges() {
  await loadJob();
  message.success('已恢复上次保存的产物与 SQL');
}

function toggleArtifactEdit() {
  if (!artifactEditMode.value) {
    artifactEditMode.value = true;
    return;
  }
  artifactViewerRef.value?.flush?.();
  artifactEditMode.value = false;
}

async function saveAsSqlTask() {
  if (!job.value) return;
  savingAsSql.value = true;
  try {
    const body = await generatePlatformSqlBody();
    if (!body.trim()) {
      message.warning('平台未生成可复制的 SQL 正文');
      return;
    }
    const created = await api.createJob({
      creationPurpose: 'sql',
      jobType: 'sql_sync',
      name: `${job.value.name} - SQL 加工`,
      sourceId: job.value.sourceId ?? '',
      sourceTableId: job.value.sourceTableId ?? '',
      sourceCatalog: job.value.sourceCatalog ?? '',
      sourceDatabase: job.value.sourceDatabase ?? '',
      sourceTable: job.value.sourceTable ?? '',
      targetSourceId: job.value.targetSourceId,
      targetCatalog: job.value.targetCatalog ?? '',
      targetDatabase: job.value.targetDatabase,
      targetTable: job.value.targetTable,
      syncMode: job.value.syncMode,
      sqlMode: 'custom',
      sqlOverride: body,
      schedule: job.value.schedule ?? { enabled: false, cron: '' },
      resources: job.value.resources ?? {
        taskManagerReplicas: 1,
        parallelism: 1,
      },
      clickHouseSink: job.value.clickHouseSink,
      incremental: job.value.incremental ?? {
        enabled: false,
        conditions: [],
      },
      cdc: { enabled: false },
    });
    message.success('已另存为独立的 SQL 加工任务，原同步任务未改变');
    emit('saved', created);
  } catch (cause) {
    const info = parseJobSaveError(cause);
    message.error(info.message || '另存为 SQL 加工失败');
  } finally {
    savingAsSql.value = false;
  }
}

function handleBeforeUnload(event: BeforeUnloadEvent) {
  if (!hasUnsavedChanges.value) return;
  event.preventDefault();
  event.returnValue = '';
}

onMounted(() => {
  window.addEventListener('beforeunload', handleBeforeUnload);
});
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', handleBeforeUnload);
});

defineExpose({ hasUnsavedChanges });

watch(
  () => props.jobId,
  (id) => {
    if (id) void loadJob();
  },
  { immediate: true },
);
</script>

<template>
  <div class="job-config-panel space-y-4">
    <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />
    <div class="job-config-forms">
      <JobAccelerationForm
        v-if="job && isAccelerationJob"
        :key="`acceleration-${formMountKey}`"
        ref="accelerationFormRef"
        :job="job"
        mode="edit"
        @cancel="emit('close')"
        @change="syncArtifactFromActiveForm"
        @saved="handleAccelerationSaved"
      />

      <JobCdcYamlForm
        v-if="job && isCdcFormJob"
        :key="`cdc-${formMountKey}`"
        ref="cdcFormRef"
        :job="job"
        mode="edit"
        @cancel="emit('close')"
        @change="syncArtifactFromActiveForm"
        @saved="handleCdcSaved"
      />

      <JobSqlForm
        v-if="job && isSqlJob"
        :key="`sql-${formMountKey}`"
        ref="sqlFormRef"
        :job="job"
        :creation-purpose="job?.creationPurpose"
        hide-save-as-sql
        mode="edit"
        @cancel="emit('close')"
        @change="syncArtifactFromActiveForm"
        @saved="handleSqlSaved"
      />
    </div>

    <Card v-if="job" :bordered="false" class="mt-4" title="任务产物">
      <template #extra>
        <Space>
          <Button
            v-if="isBatchJob"
            :loading="savingAsSql"
            @click="saveAsSqlTask"
          >另存为 SQL 加工</Button>
          <Button
            v-if="canPublishSql"
            :loading="publishing"
            @click="requestPublishSql"
          >发布已保存 SQL</Button>
          <Button
            v-if="canPublishSql"
            @click="regenerateSqlCandidate"
          >重新生成候选</Button>
          <Button
            v-if="hasUnsavedChanges"
            danger
            @click="discardArtifactChanges"
          >放弃未保存修改</Button>
          <Button
            v-if="artifact"
            @click="toggleArtifactEdit"
          >{{ artifactEditMode ? '退出编辑' : '编辑' }}</Button>
          <template v-if="false">
            <Button @click="openAISql">AI 生成 SQL</Button>
            <Button v-if="dshEnabled" @click="openFlinkAi">Flink SQL AI</Button>
            <Button @click="planFlinkSql">SQL 计划</Button>
            <Button :loading="publishing" @click="requestPublishSql">发布 SQL</Button>
          </template>
        </Space>
      </template>
      <a-alert
        v-if="sqlDraft.candidateSql !== undefined"
        class="mb-3"
        show-icon
        type="warning"
      >
        <template #message>
          检测到新的 SQL 建议（+{{ sqlCandidateSummary.added }} / -{{ sqlCandidateSummary.removed }} 行），尚未替换当前手写草稿。
        </template>
        <template #action>
          <Space>
            <Button size="small" @click="candidateOpen = true">对比并应用</Button>
            <Button size="small" @click="discardCandidateSql">取消候选</Button>
          </Space>
        </template>
      </a-alert>
      <a-alert
        v-if="artifactYamlError"
        class="mb-3"
        :message="artifactYamlError"
        show-icon
        type="error"
      />
      <a-spin :spinning="artifactLoading">
        <LegacyArtifactViewer
          v-if="artifact"
          ref="artifactViewerRef"
          :artifact="(artifact as any)"
          :editable="artifactEditMode"
          :primary-label="artifactPrimaryLabel"
          :saving="activeFormSaving"
          :show-actions="false"
          :show-cron="showArtifactCron"
          :sql-draft-key="`${job?.id ?? ''}-${formMountKey}`"
          :sql-job-id="job?.id ?? ''"
          :sql-job-name="job?.name ?? ''"
          @change="handleArtifactChange"
        />
        <a-empty v-else description="暂无任务产物" />
      </a-spin>
    </Card>

    <div v-if="job" class="job-config-actions">
      <Button :loading="activeFormSaving" type="primary" @click="submitActiveForm">{{ activeSaveLabel }}</Button>
      <Button @click="emit('close')">关闭</Button>
    </div>

    <a-modal
      v-model:open="candidateOpen"
      ok-text="应用候选 SQL"
      title="SQL 候选稿与当前草稿"
      width="980px"
      @ok="applyCandidateSql"
    >
      <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div>
          <div class="mb-1 text-xs text-muted-foreground">当前草稿</div>
          <pre class="max-h-[420px] overflow-auto whitespace-pre-wrap rounded-lg border border-border bg-muted/40 p-3 text-xs">{{ sqlDraft.draftSql }}</pre>
        </div>
        <div>
          <div class="mb-1 text-xs text-muted-foreground">候选 SQL</div>
          <pre class="max-h-[420px] overflow-auto whitespace-pre-wrap rounded-lg border border-border bg-muted/40 p-3 text-xs">{{ sqlDraft.candidateSql }}</pre>
        </div>
      </div>
    </a-modal>

    <a-modal
      v-model:open="publishDiffOpen"
      ok-text="发布已保存版本"
      title="发布确认：仅发布已保存版本"
      width="900px"
      @ok="confirmPublishSavedSql"
    >
      <a-alert
        class="mb-3"
        message="发布只使用上次保存的 SQL。下面是对当前草稿的差异，未保存内容不会进入发布版本。"
        show-icon
        type="warning"
      />
      <pre class="max-h-[420px] overflow-auto rounded-lg border border-border bg-muted/40 p-3 text-xs"><span
        v-for="(line, index) in publishDiffLines"
        :key="index"
        :class="line.kind === 'added' ? 'text-emerald-600' : line.kind === 'removed' ? 'text-red-500' : ''"
      >{{ line.kind === 'added' ? '+ ' : line.kind === 'removed' ? '- ' : '  ' }}{{ line.text }}
</span></pre>
    </a-modal>


    <a-modal v-model:open="planOpen" :footer="null" title="Flink SQL 计划" width="900px">
      <a-spin :spinning="planLoading">
        <pre v-if="planResult" class="max-h-[520px] overflow-auto whitespace-pre-wrap rounded-lg border border-border bg-muted/40 p-4 text-xs">{{ planResult }}</pre>
        <a-empty v-else description="暂无计划结果" />
      </a-spin>
    </a-modal>

    <a-modal v-model:open="flinkAiOpen" :footer="null" title="Flink SQL AI" width="980px">
      <div class="space-y-4">
        <div>
          <div class="mb-1 text-sm font-medium">需求</div>
          <a-textarea
            v-model:value="flinkAiPrompt"
            :auto-size="{ minRows: 3, maxRows: 5 }"
            placeholder="例如：把目标表改成 dws.orders_day，并增加 dt 分区过滤"
          />
        </div>
        <div class="flex justify-end">
          <Button :loading="flinkAiLoading" type="primary" @click="chatFlinkSql">生成 SQL</Button>
        </div>
        <a-alert v-if="flinkAiError" :message="flinkAiError" show-icon type="error" />
        <div v-if="flinkAiResult" class="space-y-3">
          <div class="text-sm">{{ flinkAiResult.message }}</div>
          <a-alert v-for="warning in flinkAiResult.warnings" :key="warning" :message="warning" show-icon type="warning" />
          <SqlEditor v-model="flinkAiResult.sql" height="320px" mode="sql" />
          <div class="flex justify-end">
            <Button type="primary" @click="applyFlinkAiSql">应用 SQL</Button>
          </div>
        </div>
      </div>
    </a-modal>

    <a-modal
      v-model:open="aiOpen"
      :confirm-loading="aiApplying"
      :ok-button-props="{ disabled: !aiSuggestion }"
      ok-text="应用并保存"
      title="AI 生成 SQL"
      width="960px"
      @ok="applyAISql"
    >
      <div class="space-y-4">
        <div>
          <div class="mb-1 text-sm font-medium">调整需求</div>
          <a-textarea
            v-model:value="aiPrompt"
            :auto-size="{ minRows: 3, maxRows: 5 }"
            placeholder="例如：增加 dt 分区过滤，只同步最近 7 天；或把目标表改成 dws.orders_day"
          />
        </div>
        <a-alert v-if="aiError" :message="aiError" show-icon type="error" />
        <div class="flex justify-end">
          <Button :loading="aiGenerating" type="primary" @click="generateAISql">生成 SQL</Button>
        </div>
        <div v-if="aiSuggestion" class="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <div>
            <div class="mb-1 text-xs text-muted-foreground">当前 SQL</div>
            <SqlEditor :model-value="aiSuggestion.currentSql" height="320px" mode="sql" readonly />
          </div>
          <div>
            <div class="mb-1 text-xs text-muted-foreground">AI 生成 SQL</div>
            <SqlEditor v-model="aiSuggestion.generatedSql" height="320px" mode="sql" />
          </div>
        </div>
      </div>
    </a-modal>

    <Card v-if="!loading && !job" :bordered="false"><div class="py-12 text-center text-muted-foreground">任务不存在或无权访问。</div></Card>
  </div>
</template>

<style scoped>
.job-config-forms :deep(.ant-job-config-footer),
.job-config-forms :deep(.cdc-yaml-footer),
.job-config-forms :deep(.ant-acceleration-job-footer) {
  display: none;
}

.job-config-panel :deep(.artifact-code-preview) {
  user-select: text;
}

.job-config-panel > .job-config-actions {
  position: static;
  inset: auto;
  z-index: auto;
  width: 100%;
  flex-wrap: wrap;
  justify-content: flex-end;
  padding-top: 12px;
  border-top: 1px solid hsl(var(--border));
}
</style>
