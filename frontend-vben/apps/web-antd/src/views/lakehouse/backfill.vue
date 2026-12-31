<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';

import { Page } from '@vben/common-ui';

import { buildManualBackfillRange, MANUAL_BACKFILL_MAX_INSTANCES, manualBackfillValueFormat } from '../../../legacy/utils/manualBackfillRange';
import { buildRuntimeVariables, currentExecutionTime, currentRuntimePartition } from '../../../legacy/utils/runtimeVariables';
import BackfillSensorDrawer from './backfill-sensor-drawer.vue';
import { Button, Card, Modal, Space, Tag, message } from 'ant-design-vue';

import {
  api,
  type BackfillSensorEvent,
  type BackfillSensorEventStatus,
  type BackfillSensor,
  type BackfillSensorStatus,
  type BackfillSensorSummary,
  type CreateManualBackfillBatchPayload,
  type ManualBackfillBatch,
  type ManualBackfillBatchDetail,
  type ManualBackfillBatchStatus,
  type ManualBackfillGranularity,
  type ManualBackfillInstance,
  type ManualBackfillSelectionMode,
  type ManualBackfillTarget,
  type ManualBackfillTargetType,
} from '#/lakehouse-api';

type WorkspaceTab = 'manual' | 'sensors' | 'records';

const activeTab = ref<WorkspaceTab>('manual');
const loading = ref(false);
const error = ref('');
const keyword = ref('');
const sensorStatus = ref<BackfillSensorStatus | undefined>();
const sensors = ref<BackfillSensorSummary[]>([]);
const sensorTotal = ref(0);
const sensorPage = ref(1);
const sensorPageSize = ref(20);
const eventsOpen = ref(false);
const eventsLoading = ref(false);
const eventsError = ref('');
const events = ref<BackfillSensorEvent[]>([]);
const eventsTotal = ref(0);
const eventsPage = ref(1);
const eventsPageSize = ref(20);
const activeSensor = ref<BackfillSensorSummary | null>(null);
const actionLoading = ref<Record<string, 'run' | 'toggle'>>({});

const targetType = ref<ManualBackfillTargetType>('job');
const targets = ref<ManualBackfillTarget[]>([]);
const targetLoading = ref(false);
const selectedTargetId = ref('');
const submitting = ref(false);

const manualForm = reactive<{
  selectionMode: ManualBackfillSelectionMode;
  granularity: ManualBackfillGranularity;
  start: string;
  end: string;
  specificValue: string;
  specificValues: string[];
  concurrency: number;
}>({
  selectionMode: 'specific',
  granularity: 'day',
  start: currentRuntimePartition('day'),
  end: currentRuntimePartition('day'),
  specificValue: '',
  specificValues: [currentRuntimePartition('day')],
  concurrency: 1,
});

const targetDetail = ref<ManualBackfillTarget | null>(null);
const targetDetailLoading = ref(false);
const targetDetailReady = computed(() => Boolean(selectedTarget.value?.runtimeVariables));
const selectedTarget = computed(
  () => targetDetail.value ?? targets.value.find((target) => target.id === selectedTargetId.value) ?? null,
);
const manualStep = ref<'partition' | 'review' | 'target'>('target');
const targetKeyword = ref('');
const reviewShardsExpanded = ref(false);
const reviewVariablesOpen = ref(false);
const reviewSelectedIndex = ref(0);
const reviewExecutionTime = ref(currentExecutionTime());
const REVIEW_SHARD_LIMIT = 8;
const targetTypeOptions = [
  { label: '同步任务', value: 'job' },
  { label: 'DAG 编排', value: 'dag' },
];
const selectionModeOptions = [
  { label: '指定分区', value: 'specific' },
  { label: '连续范围', value: 'range' },
];
const granularityOptions = [
  { label: '按天', value: 'day' },
  { label: '按小时', value: 'hour' },
  { label: '按月', value: 'month' },
];
const granularityLabels: Record<ManualBackfillGranularity, string> = {
  day: '按天',
  hour: '按小时',
  month: '按月',
};

const rangePreview = computed(() => {
  if (manualForm.selectionMode === 'specific') {
    const uniqueValues = Array.from(
      new Set(manualForm.specificValues.map((value) => value.trim()).filter(Boolean)),
    );
    const validValues = uniqueValues.filter(
      (value) =>
        buildManualBackfillRange(value, value, manualForm.granularity, 1).values.length === 1,
    );
    return {
      exceedsLimit: validValues.length > MANUAL_BACKFILL_MAX_INSTANCES,
      values: validValues.slice(0, MANUAL_BACKFILL_MAX_INSTANCES),
    };
  }
  return buildManualBackfillRange(
    manualForm.start,
    manualForm.end,
    manualForm.granularity,
    MANUAL_BACKFILL_MAX_INSTANCES,
  );
});

const slots = computed(() => rangePreview.value.values);
const slotCount = computed(() => slots.value.length);
const nodeRunCount = computed(
  () => (selectedTarget.value?.nodeCount ?? 0) * slotCount.value,
);
const filteredTargets = computed(() => {
  const query = targetKeyword.value.trim().toLowerCase();
  if (!query) return targets.value;
  return targets.value.filter((target) =>
    [target.id, target.name, target.description, target.targetLabel]
      .filter(Boolean)
      .some((value) => value.toLowerCase().includes(query)),
  );
});
const selectedTargetVisible = computed(
  () =>
    Boolean(selectedTargetId.value) &&
    filteredTargets.value.some((target) => target.id === selectedTargetId.value),
);
const partitionSummary = computed(() => {
  const granularity = granularityLabels[manualForm.granularity];
  if (manualForm.selectionMode === 'range') {
    return `${manualForm.start || '-'} 至 ${manualForm.end || '-'}，${granularity}`;
  }
  return `${slotCount.value} 个分区，${granularity}`;
});
const manualSteps = computed(() => [
  {
    key: 'target' as const,
    summary: selectedTarget.value
      ? `${selectedTarget.value.targetLabel}（${selectedTarget.value.name}）`
      : '选择批任务或 DAG',
    title: '选择对象',
  },
  {
    key: 'partition' as const,
    summary: partitionSummary.value,
    title: '配置分区',
  },
  {
    key: 'review' as const,
    summary: `${slotCount.value} 个实例，并发 ${manualForm.concurrency}`,
    title: '核对提交',
  },
]);
const manualStepIndex = computed(() =>
  ['target', 'partition', 'review'].indexOf(manualStep.value),
);
const partitionWarning = computed(() => {
  if (rangePreview.value.exceedsLimit) {
    return `单次最多提交 ${MANUAL_BACKFILL_MAX_INSTANCES} 个运行实例，请缩小补数范围`;
  }
  if (!slots.value.length) {
    return manualForm.selectionMode === 'range'
      ? '请选择有效的补数范围'
      : '请添加至少一个有效分区';
  }
  return '';
});
const canGoNext = computed(() => {
  if (!selectedTargetVisible.value || !targetDetailReady.value) return false;
  if (manualStep.value === 'target') return true;
  if (manualStep.value === 'partition') {
    return !rangePreview.value.exceedsLimit && slots.value.length > 0;
  }
  return false;
});
const visibleReviewSlots = computed(() =>
  reviewShardsExpanded.value
    ? slots.value
    : slots.value.slice(0, REVIEW_SHARD_LIMIT),
);
const selectedReviewSlot = computed(
  () => slots.value[reviewSelectedIndex.value] ?? slots.value[0] ?? '',
);
const reviewRuntimeVariables = computed(() => {
  const partitionValue = selectedReviewSlot.value;
  if (!partitionValue) return null;
  return buildRuntimeVariables(
    partitionValue,
    manualForm.granularity,
    reviewExecutionTime.value,
  );
});
const runtimeVariableLabels: Record<string, string> = {
  backfill_time: '补数时间',
  window_start: '窗口起点（含）',
  window_end: '窗口终点（不含）',
  latest_time: '执行时间',
  last_fill_time: '上一周期起点',
};
const reviewRuntimeRows = computed(() => {
  const variables = reviewRuntimeVariables.value;
  if (!variables) return [];
  return Object.entries(variables).map(([name, value]) => ({
    key: name,
    label: runtimeVariableLabels[name] ?? '运行变量',
    name,
    value,
  }));
});
function splitRuntimeMoment(value?: string) {
  const [date = '', time = ''] = (value ?? '').split(' ');
  const [hour = '00', minute = '00'] = time.split(':');
  return { date, time: time ? `${hour}:${minute}` : '' };
}
const reviewWindow = computed(() => {
  const variables = reviewRuntimeVariables.value;
  if (!variables) return null;
  const start = splitRuntimeMoment(variables.window_start);
  const end = splitRuntimeMoment(variables.window_end);
  if (!start.date || !end.date) return null;
  return {
    start,
    end,
    crossBoundary: start.date !== end.date,
    boundaryLabel: manualForm.granularity === 'month' ? '跨月' : '跨天',
    spanLabel:
      manualForm.granularity === 'hour'
        ? '1 小时'
        : manualForm.granularity === 'month'
          ? '1 个月'
          : '1 天',
  };
});
function selectReviewSlot(index: number) {
  if (index < 0 || index >= slots.value.length) return;
  reviewSelectedIndex.value = index;
}
function toggleReviewShards() {
  reviewShardsExpanded.value = !reviewShardsExpanded.value;
  if (
    !reviewShardsExpanded.value &&
    reviewSelectedIndex.value >= REVIEW_SHARD_LIMIT
  ) {
    reviewSelectedIndex.value = 0;
  }
}
const instanceLimit = MANUAL_BACKFILL_MAX_INSTANCES;
const partitionFormat = computed(() => manualBackfillValueFormat(manualForm.granularity));
const partitionPicker = computed(() =>
  manualForm.granularity === 'month' ? 'month' : 'date',
);
const partitionShowTime = computed(() => manualForm.granularity === 'hour');
const targetDetailHint = computed(() => {
  if (!selectedTarget.value) return '';
  if (targetDetailLoading.value) return '正在加载执行对象运行信息';
  if (!targetDetailReady.value) return '执行对象运行信息未加载，暂时不能提交';
  return '';
});

const batchesLoading = ref(false);
const batchesError = ref('');
const batches = ref<ManualBackfillBatch[]>([]);
const batchTotal = ref(0);
const batchPage = ref(1);
const batchPageSize = ref(20);
const batchStatus = ref<ManualBackfillBatchStatus | undefined>();
const batchActionLoading = ref<Record<string, 'cancel' | 'delete'>>({});
const batchDetailOpen = ref(false);
const batchDetailLoading = ref(false);
const batchDetailError = ref('');
const batchDetail = ref<ManualBackfillBatchDetail | null>(null);
const detailActionLoading = ref(false);
const detailMetaOpen = ref(false);
const detailErrorExpanded = ref(false);
let recordsTimer: number | undefined;
const sensorDrawerOpen = ref(false);
const sensorDetailLoading = ref(false);
const editingSensor = ref<BackfillSensor | null>(null);

const instanceColumns = [
  { title: '#', key: 'sequence', width: 48 },
  { title: '分区', key: 'partition', width: 158 },
  { title: '关联任务', key: 'related' },
  { title: '状态', key: 'status', width: 96 },
  { title: '执行时间', key: 'time', width: 180 },
];

async function openCreateSensor() {
  editingSensor.value = null;
  sensorDrawerOpen.value = true;
}

async function openEditSensor(sensor: BackfillSensorSummary) {
  sensorDetailLoading.value = true;
  try {
    editingSensor.value = await api.getBackfillSensor(sensor.id);
    sensorDrawerOpen.value = true;
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '感知规则详情加载失败');
  } finally {
    sensorDetailLoading.value = false;
  }
}

async function loadSensors(nextPage = sensorPage.value) {
  loading.value = true;
  error.value = '';
  try {
    const result = await api.getBackfillSensors(nextPage, sensorPageSize.value, {
      query: keyword.value,
      status: sensorStatus.value,
    });
    sensors.value = result.items ?? [];
    sensorTotal.value = Number(result.total ?? 0);
    sensorPage.value = Number(result.page ?? nextPage);
    sensorPageSize.value = Number(result.pageSize ?? sensorPageSize.value);
  } catch (cause) {
    sensors.value = [];
    sensorTotal.value = 0;
    error.value = cause instanceof Error ? cause.message : '回溯感知任务加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

async function loadEvents(sensor: BackfillSensorSummary, nextPage = eventsPage.value) {
  activeSensor.value = sensor;
  eventsOpen.value = true;
  eventsLoading.value = true;
  eventsError.value = '';
  try {
    const result = await api.getBackfillSensorEvents(sensor.id, nextPage, eventsPageSize.value);
    events.value = result.items ?? [];
    eventsTotal.value = Number(result.total ?? 0);
    eventsPage.value = Number(result.page ?? nextPage);
    eventsPageSize.value = Number(result.pageSize ?? eventsPageSize.value);
  } catch (cause) {
    events.value = [];
    eventsTotal.value = 0;
    eventsError.value = cause instanceof Error ? cause.message : '感知事件加载失败';
    message.error(eventsError.value);
  } finally {
    eventsLoading.value = false;
  }
}

async function toggleSensor(sensor: BackfillSensorSummary) {
  const nextStatus: BackfillSensorStatus = sensor.status === 'active' ? 'paused' : 'active';
  actionLoading.value = { ...actionLoading.value, [sensor.id]: 'toggle' };
  try {
    const updated = await api.setBackfillSensorStatus(sensor.id, nextStatus);
    sensors.value = sensors.value.map((item) => (item.id === sensor.id ? { ...item, ...updated } : item));
    message.success(nextStatus === 'active' ? '感知任务已启用' : '感知任务已暂停');
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '感知任务状态更新失败');
  } finally {
    const next = { ...actionLoading.value };
    delete next[sensor.id];
    actionLoading.value = next;
  }
}

async function runSensor(sensor: BackfillSensorSummary) {
  actionLoading.value = { ...actionLoading.value, [sensor.id]: 'run' };
  try {
    const updated = await api.runBackfillSensor(sensor.id);
    sensors.value = sensors.value.map((item) => (item.id === sensor.id ? { ...item, ...updated } : item));
    message.success('已提交一次手动感知');
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '手动感知提交失败');
  } finally {
    const next = { ...actionLoading.value };
    delete next[sensor.id];
    actionLoading.value = next;
  }
}

async function loadTargets() {
  targetLoading.value = true;
  try {
    const result = await api.getManualBackfillTargets(targetType.value, 1, 100);
    targets.value = result.items ?? [];
    if (!targets.value.some((target) => target.id === selectedTargetId.value)) {
      selectedTargetId.value = targets.value[0]?.id ?? '';
    }
  } catch (cause) {
    targets.value = [];
    selectedTargetId.value = '';
    message.error(cause instanceof Error ? cause.message : '补数对象加载失败');
  } finally {
    targetLoading.value = false;
  }
}

function createManualBackfillRequestKey() {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID();
  }
  return `vben-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

async function submitManualBackfill() {
  if (!selectedTargetId.value) {
    message.warning('请选择补数对象');
    return;
  }
  if (!targetDetailReady.value) {
    message.warning('执行对象运行信息未加载完成，请稍后重试');
    return;
  }
  if (rangePreview.value.exceedsLimit) {
    message.error(`单次最多提交 ${instanceLimit} 个运行实例，请缩小补数范围`);
    return;
  }
  if (!slots.value.length) {
    message.warning(
      manualForm.selectionMode === 'range'
        ? '请选择有效的补数范围'
        : '请添加至少一个有效分区',
    );
    return;
  }
  submitting.value = true;
  try {
    const payload: CreateManualBackfillBatchPayload = {
      targetType: targetType.value,
      targetId: selectedTargetId.value,
      selectionMode: manualForm.selectionMode,
      granularity: manualForm.granularity,
      start: manualForm.start.trim(),
      end: manualForm.end.trim(),
      specificValues: manualForm.selectionMode === 'specific' ? [...slots.value] : [],
      concurrency: Math.min(8, Math.max(1, Number(manualForm.concurrency) || 1)),
      requestKey: createManualBackfillRequestKey(),
    };
    const batch = await api.createManualBackfillBatch(payload);
    message.success(`补数批次已提交，共 ${batch.instanceCount} 个运行实例`);
    activeTab.value = 'records';
    await loadBatches(1);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '补数批次提交失败');
  } finally {
    submitting.value = false;
  }
}

async function loadBatches(nextPage = batchPage.value) {
  batchesLoading.value = true;
  batchesError.value = '';
  try {
    const result = await api.getManualBackfillBatches(nextPage, batchPageSize.value, { status: batchStatus.value });
    batches.value = result.items ?? [];
    batchTotal.value = Number(result.total ?? 0);
    batchPage.value = Number(result.page ?? nextPage);
    batchPageSize.value = Number(result.pageSize ?? batchPageSize.value);
  } catch (cause) {
    batches.value = [];
    batchTotal.value = 0;
    batchesError.value = cause instanceof Error ? cause.message : '补数记录加载失败';
    message.error(batchesError.value);
  } finally {
    batchesLoading.value = false;
  }
}

function confirmCancel(batch: ManualBackfillBatch) {
  Modal.confirm({
    title: '取消补数批次',
    content: `确认取消“${batch.targetName}”的补数批次吗？`,
    okText: '确认取消',
    cancelText: '返回',
    async onOk() {
      batchActionLoading.value = { ...batchActionLoading.value, [batch.id]: 'cancel' };
      try {
        await api.cancelManualBackfillBatch(batch.id);
        message.success('补数批次已取消');
        await loadBatches(batchPage.value);
      } finally {
        const next = { ...batchActionLoading.value };
        delete next[batch.id];
        batchActionLoading.value = next;
      }
    },
  });
}

function confirmDelete(batch: ManualBackfillBatch) {
  Modal.confirm({
    title: '删除补数记录',
    content: `确认删除“${batch.targetName}”的补数记录吗？`,
    okText: '确认删除',
    okType: 'danger',
    cancelText: '返回',
    async onOk() {
      batchActionLoading.value = { ...batchActionLoading.value, [batch.id]: 'delete' };
      try {
        await api.deleteManualBackfillBatch(batch.id);
        message.success('补数记录已删除');
        await loadBatches(batchPage.value);
      } finally {
        const next = { ...batchActionLoading.value };
        delete next[batch.id];
        batchActionLoading.value = next;
      }
    },
  });
}

function instanceStatusLabel(status?: ManualBackfillInstance['status']) {
  const labels: Record<string, string> = {
    canceled: '已取消',
    dispatching: '调度中',
    failed: '失败',
    queued: '排队中',
    running: '运行中',
    success: '成功',
  };
  return labels[status ?? ''] ?? status ?? '-';
}

function instanceStatusColor(status?: ManualBackfillInstance['status']) {
  const colors: Record<string, string> = {
    canceled: 'default',
    dispatching: 'processing',
    failed: 'red',
    queued: 'default',
    running: 'processing',
    success: 'green',
  };
  return colors[status ?? ''] ?? 'default';
}

function relatedType(instance: ManualBackfillInstance) {
  return instance.relatedTask?.type ?? batchDetail.value?.batch.targetType ?? 'job';
}

function detailRelatedTypeLabel(instance: ManualBackfillInstance) {
  return relatedType(instance) === 'dag' ? 'DAG' : '任务';
}

const canCancelDetail = computed(
  () =>
    batchDetail.value?.batch.status === 'queued' ||
    batchDetail.value?.batch.status === 'running',
);
const detailProgressPercent = computed(() => {
  const batch = batchDetail.value?.batch;
  if (!batch?.instanceCount) return 0;
  return Math.min(100, Math.round((batch.completedCount / batch.instanceCount) * 100));
});
const detailStatusCounts = computed(() => {
  const batch = batchDetail.value?.batch;
  const instances = batchDetail.value?.instances ?? [];
  const countFor = (
    field: keyof ManualBackfillBatch,
    status: ManualBackfillInstance['status'],
  ) => {
    const value = batch?.[field];
    return typeof value === 'number'
      ? value
      : instances.filter((item) => item.status === status).length;
  };
  return [
    { key: 'queued', label: '排队', color: 'default', count: countFor('queuedCount', 'queued') },
    { key: 'running', label: '运行', color: 'processing', count: countFor('runningCount', 'running') },
    { key: 'success', label: '成功', color: 'success', count: countFor('successCount', 'success') },
    { key: 'failed', label: '失败', color: 'error', count: countFor('failedCount', 'failed') },
    { key: 'canceled', label: '取消', color: 'warning', count: countFor('canceledCount', 'canceled') },
  ].filter((item) => item.count > 0);
});

async function loadBatchDetail(id?: string) {
  const batchId = id ?? batchDetail.value?.batch.id ?? '';
  if (!batchId) return;
  batchDetailLoading.value = true;
  batchDetailError.value = '';
  try {
    batchDetail.value = await api.getManualBackfillBatch(batchId);
  } catch (cause) {
    batchDetailError.value =
      cause instanceof Error ? cause.message : '补数明细加载失败';
  } finally {
    batchDetailLoading.value = false;
  }
}

async function openBatchDetail(batch: ManualBackfillBatch) {
  batchDetail.value = null;
  detailMetaOpen.value = false;
  detailErrorExpanded.value = false;
  batchDetailOpen.value = true;
  await loadBatchDetail(batch.id);
}

async function cancelDetailBatch() {
  const batch = batchDetail.value?.batch;
  if (!batch) return;
  detailActionLoading.value = true;
  try {
    await api.cancelManualBackfillBatch(batch.id);
    message.success('补数批次已取消');
    await Promise.all([loadBatchDetail(batch.id), loadBatches(batchPage.value)]);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '取消补数批次失败');
  } finally {
    detailActionLoading.value = false;
  }
}

function confirmDeleteDetailBatch() {
  const batch = batchDetail.value?.batch;
  if (!batch) return;
  Modal.confirm({
    title: '删除补数记录',
    content: `确认删除“${batch.targetName}”的补数记录吗？克隆任务和运行记录会一并删除。`,
    okText: '确认删除',
    okType: 'danger',
    cancelText: '返回',
    async onOk() {
      detailActionLoading.value = true;
      try {
        await api.deleteManualBackfillBatch(batch.id);
        message.success('补数记录已删除');
        batchDetailOpen.value = false;
        await loadBatches(batchPage.value);
      } finally {
        detailActionLoading.value = false;
      }
    },
  });
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-';
}

function instanceWindowText(instance: ManualBackfillInstance) {
  if (instance.windowStart && instance.windowEnd) {
    return `${instance.windowStart} 至 ${instance.windowEnd}`;
  }
  if (instance.windowStart) return `起点：${instance.windowStart}`;
  return '-';
}

function instanceRelatedTitle(instance: ManualBackfillInstance) {
  const task = instance.relatedTask;
  if (!task) return '';
  return [task.name, `ID：${task.id}`, task.runtimeName ? `运行名：${task.runtimeName}` : '']
    .filter(Boolean)
    .join('\n');
}

function instanceTimeTitle(instance: ManualBackfillInstance) {
  return `开始：${formatDate(instance.startedAt)}，结束：${formatDate(instance.finishedAt)}`;
}

function isLongText(value?: string) {
  return Boolean(value && (value.includes('\n') || value.length > 48));
}

function sensorStatusLabel(value: BackfillSensorStatus) {
  return { active: '运行中', paused: '已暂停', error: '异常' }[value] ?? value;
}

function sensorStatusColor(value: BackfillSensorStatus) {
  return { active: 'green', paused: 'orange', error: 'red' }[value] ?? 'default';
}

function eventStatusLabel(value: BackfillSensorEventStatus) {
  return { triggered: '已触发', pending: '待处理', skipped: '已忽略', failed: '失败' }[value] ?? value;
}

function eventStatusColor(value: BackfillSensorEventStatus) {
  return { triggered: 'green', pending: 'gold', skipped: 'default', failed: 'red' }[value] ?? 'default';
}

function batchStatusLabel(value: ManualBackfillBatchStatus) {
  return { queued: '排队中', running: '运行中', success: '成功', failed: '失败', canceled: '已取消' }[value] ?? value;
}

function batchStatusColor(value: ManualBackfillBatchStatus) {
  return { queued: 'blue', running: 'processing', success: 'green', failed: 'red', canceled: 'default' }[value] ?? 'default';
}

function resetManualDraft() {
  const partition = currentRuntimePartition('day');
  Object.assign(manualForm, {
    selectionMode: 'specific',
    granularity: 'day',
    start: partition,
    end: partition,
    specificValue: '',
    specificValues: [partition],
    concurrency: 1,
  });
}

function canOpenManualStep(step: 'partition' | 'review' | 'target') {
  if (step === 'target') return true;
  if (step === 'partition') return selectedTargetVisible.value;
  return (
    selectedTargetVisible.value &&
    targetDetailReady.value &&
    !rangePreview.value.exceedsLimit &&
    slots.value.length > 0
  );
}

function goToManualStep(step: 'partition' | 'review' | 'target') {
  if (!canOpenManualStep(step)) return;
  manualStep.value = step;
}

function goNextManualStep() {
  if (!canGoNext.value) return;
  if (manualStep.value === 'target') manualStep.value = 'partition';
  else if (manualStep.value === 'partition') manualStep.value = 'review';
}

function goPrevManualStep() {
  if (manualStep.value === 'review') manualStep.value = 'partition';
  else if (manualStep.value === 'partition') manualStep.value = 'target';
}

function addSpecificValue() {
  const value = manualForm.specificValue.trim();
  if (!value || manualForm.specificValues.includes(value)) return;
  manualForm.specificValues = [...manualForm.specificValues, value];
  manualForm.specificValue = '';
}

function removeSpecificValue(value: string) {
  manualForm.specificValues = manualForm.specificValues.filter((item) => item !== value);
}

function startRecordsRefresh() {
  stopRecordsRefresh();
  recordsTimer = window.setInterval(() => {
    if (activeTab.value === 'records' && document.visibilityState === 'visible') {
      void loadBatches();
    }
  }, 30_000);
}

function stopRecordsRefresh() {
  if (recordsTimer) window.clearInterval(recordsTimer);
  recordsTimer = undefined;
}

function handleVisibilityChange() {
  if (document.visibilityState === 'visible' && activeTab.value === 'records') {
    void loadBatches();
  }
}

watch([keyword, sensorStatus], () => {
  sensorPage.value = 1;
  void loadSensors(1);
});
watch(targetType, () => {
  targetKeyword.value = '';
  void loadTargets();
});
watch(selectedTargetId, async (id) => {
  targetDetail.value = null;
  if (!id) return;
  targetDetailLoading.value = true;
  try {
    targetDetail.value = await api.getManualBackfillTarget(targetType.value, id);
  } catch {
    targetDetail.value = null;
  } finally {
    targetDetailLoading.value = false;
  }
});
watch(
  () => manualForm.granularity,
  (granularity) => {
    const partition = currentRuntimePartition(granularity);
    manualForm.start = partition;
    manualForm.end = partition;
    manualForm.specificValue = '';
    manualForm.specificValues = partition ? [partition] : [];
  },
);
watch(
  () => slots.value.join('|'),
  () => {
    if (reviewSelectedIndex.value >= slots.value.length) {
      reviewSelectedIndex.value = 0;
    }
    reviewShardsExpanded.value = false;
  },
);
watch(manualStep, (step) => {
  if (step === 'review') {
    reviewExecutionTime.value = currentExecutionTime();
    reviewSelectedIndex.value = 0;
    reviewVariablesOpen.value = false;
    reviewShardsExpanded.value = false;
  }
});
watch(activeTab, (tab) => {
  if (tab === 'sensors') void loadSensors();
  if (tab === 'records') {
    void loadBatches();
    startRecordsRefresh();
  } else {
    stopRecordsRefresh();
  }
});

onMounted(() => {
  void loadTargets();
  document.addEventListener('visibilitychange', handleVisibilityChange);
});

onBeforeUnmount(() => {
  stopRecordsRefresh();
  document.removeEventListener('visibilitychange', handleVisibilityChange);
});
</script>

<template>
  <Page title="回溯与补数">
    <div class="backfill-workspace">
    <a-tabs v-model:active-key="activeTab">
      <a-tab-pane key="manual" tab="手动补数">
        <Card :bordered="false" class="backfill-panel backfill-panel--primary">
          <div class="backfill-flow">
            <div class="backfill-steps" role="tablist" aria-label="手动补数步骤">
              <button
                v-for="(step, index) in manualSteps"
                :key="step.key"
                type="button"
                class="backfill-step"
                :class="{
                  'backfill-step--active': manualStep === step.key,
                  'backfill-step--done': index < manualStepIndex && canOpenManualStep(step.key),
                  'backfill-step--reachable': canOpenManualStep(step.key),
                }"
                :aria-current="manualStep === step.key ? 'step' : undefined"
                :disabled="!canOpenManualStep(step.key)"
                @click="goToManualStep(step.key)"
              >
                <span class="backfill-step-index">
                  <template v-if="index < manualStepIndex && canOpenManualStep(step.key)">✓</template>
                  <template v-else>{{ index + 1 }}</template>
                </span>
                <span class="backfill-step-copy">
                  <span class="backfill-step-title">{{ step.title }}</span>
                  <span class="backfill-step-summary" :title="step.summary">{{ step.summary }}</span>
                </span>
              </button>
            </div>

            <a-alert
              v-if="targetDetailHint"
              class="backfill-flow-alert"
              :message="targetDetailHint"
              show-icon
              type="info"
            />
            <a-alert
              v-if="partitionWarning && manualStep !== 'target'"
              class="backfill-flow-alert"
              :message="partitionWarning"
              show-icon
              :type="rangePreview.exceedsLimit ? 'error' : 'warning'"
            />

            <div v-if="manualStep === 'target'" class="backfill-step-body">
              <div class="backfill-target-toolbar">
                <a-segmented v-model:value="targetType" :options="targetTypeOptions" />
                <a-input-search
                  v-model:value="targetKeyword"
                  allow-clear
                  class="backfill-target-search"
                  placeholder="搜索任务或 DAG"
                />
              </div>
              <a-spin :spinning="targetLoading">
                <div v-if="filteredTargets.length" class="backfill-target-grid">
                  <button
                    v-for="target in filteredTargets"
                    :key="target.id"
                    type="button"
                    class="backfill-target-card"
                    :class="{ 'backfill-target-card--selected': selectedTargetId === target.id }"
                    @click="selectedTargetId = target.id"
                  >
                    <span class="backfill-target-main">
                      <span class="backfill-target-name">{{ target.name }}</span>
                      <span class="backfill-target-id" :title="target.id">{{ target.id }}</span>
                    </span>
                    <span class="backfill-target-side">
                      <span v-if="target.type === 'dag'" class="backfill-target-nodes">
                        {{ target.nodeCount }} 个节点
                      </span>
                      <span
                        v-if="selectedTargetId === target.id"
                        class="backfill-target-check"
                        aria-hidden="true"
                      >
                        ✓
                      </span>
                    </span>
                  </button>
                </div>
                <a-empty
                  v-else-if="!targetLoading"
                  :description="targetKeyword ? '没有匹配的执行对象' : '暂无可选执行对象'"
                />
              </a-spin>
            </div>

            <div v-else-if="manualStep === 'partition'" class="backfill-step-body">
              <div class="backfill-config-grid">
                <div class="backfill-field">
                  <span class="backfill-field-label">补数方式</span>
                  <a-segmented
                    v-model:value="manualForm.selectionMode"
                    block
                    :options="selectionModeOptions"
                  />
                </div>
                <div class="backfill-field">
                  <span class="backfill-field-label">时间粒度</span>
                  <a-segmented
                    v-model:value="manualForm.granularity"
                    block
                    :options="granularityOptions"
                  />
                </div>
                <div class="backfill-field backfill-field--concurrency">
                  <span class="backfill-field-label">运行并发</span>
                  <a-input-number
                    v-model:value="manualForm.concurrency"
                    :max="8"
                    :min="1"
                    :precision="0"
                    :step="1"
                    class="backfill-concurrency-input"
                  />
                </div>
              </div>

              <div v-if="manualForm.selectionMode === 'range'" class="backfill-range-grid">
                <div class="backfill-field">
                  <span class="backfill-field-label">开始时间</span>
                  <a-date-picker
                    v-model:value="manualForm.start"
                    :picker="partitionPicker"
                    :show-time="partitionShowTime"
                    :value-format="partitionFormat"
                    class="w-full"
                  />
                </div>
                <div class="backfill-field">
                  <span class="backfill-field-label">结束时间</span>
                  <a-date-picker
                    v-model:value="manualForm.end"
                    :picker="partitionPicker"
                    :show-time="partitionShowTime"
                    :value-format="partitionFormat"
                    class="w-full"
                  />
                </div>
              </div>
              <div v-else class="backfill-field">
                <span class="backfill-field-label">指定分区</span>
                <div class="flex flex-wrap gap-2">
                  <a-date-picker
                    v-model:value="manualForm.specificValue"
                    :picker="partitionPicker"
                    :show-time="partitionShowTime"
                    :value-format="partitionFormat"
                    class="backfill-specific-picker"
                  />
                  <Button :disabled="!manualForm.specificValue" @click="addSpecificValue">添加</Button>
                </div>
                <div v-if="manualForm.specificValues.length" class="backfill-specific-list">
                  <Tag
                    v-for="value in manualForm.specificValues"
                    :key="value"
                    closable
                    @close="removeSpecificValue(value)"
                  >
                    {{ value }}
                  </Tag>
                </div>
              </div>
            </div>

            <div v-else class="backfill-step-body">
              <section class="backfill-review" aria-label="执行预览">
                <header class="backfill-review-head">
                  <div class="backfill-review-target">
                    <div class="backfill-review-title-line">
                      <span class="backfill-review-kind">
                        {{ selectedTarget?.type === 'dag' ? 'DAG' : '同步任务' }}
                      </span>
                      <h3
                        class="backfill-review-title"
                        :title="selectedTarget ? `${selectedTarget.name}（ID：${selectedTarget.id}）` : undefined"
                      >
                        {{ selectedTarget?.name || '-' }}
                      </h3>
                    </div>
                  </div>
                  <div class="backfill-review-workload">
                    <template v-if="selectedTarget?.type === 'dag'">
                      <span>
                        {{ slotCount }} 个分区 × {{ selectedTarget.nodeCount }} 个节点 =
                      </span>
                      <strong>{{ nodeRunCount }}</strong>
                      <span>次节点运行</span>
                    </template>
                    <template v-else>
                      <span>预计</span>
                      <strong>{{ slotCount }}</strong>
                      <span>次运行</span>
                    </template>
                  </div>
                </header>

                <section class="backfill-review-window">
                  <div class="backfill-window-head">
                    <span class="backfill-section-title">补数窗口</span>
                  </div>
                  <div v-if="slotCount > 1" class="backfill-shard-picker">
                    <div class="backfill-shard-chips">
                      <button
                        v-for="(slot, index) in visibleReviewSlots"
                        :key="slot"
                        type="button"
                        class="backfill-shard-chip"
                        :class="{ 'backfill-shard-chip--active': reviewSelectedIndex === index }"
                        :aria-pressed="reviewSelectedIndex === index"
                        @click="selectReviewSlot(index)"
                      >
                        {{ slot }}
                      </button>
                    </div>
                    <button
                      v-if="slots.length > REVIEW_SHARD_LIMIT"
                      type="button"
                      class="backfill-link-btn backfill-shard-toggle"
                      @click="toggleReviewShards"
                    >
                      {{ reviewShardsExpanded ? '收起' : `查看全部 ${slots.length}` }}
                    </button>
                  </div>
                  <div v-if="reviewWindow" class="backfill-timeline">
                    <div class="backfill-timeline-top">
                      <div class="backfill-timeline-endpoint">
                        <span class="backfill-timeline-date">{{ reviewWindow.start.date }}</span>
                        <span class="backfill-timeline-time">{{ reviewWindow.start.time }}</span>
                      </div>
                      <div class="backfill-timeline-span">
                        <span v-if="reviewWindow.crossBoundary" class="backfill-timeline-boundary">
                          {{ reviewWindow.boundaryLabel }}
                        </span>
                        <span>{{ reviewWindow.spanLabel }}</span>
                      </div>
                      <div class="backfill-timeline-endpoint backfill-timeline-endpoint--end">
                        <span class="backfill-timeline-date">{{ reviewWindow.end.date }}</span>
                        <span class="backfill-timeline-time">{{ reviewWindow.end.time }}</span>
                      </div>
                    </div>
                    <div class="backfill-timeline-axis" aria-hidden="true">
                      <span class="backfill-timeline-line"></span>
                      <span class="backfill-timeline-pin backfill-timeline-pin--start"></span>
                      <span class="backfill-timeline-pin backfill-timeline-pin--end"></span>
                    </div>
                    <div class="backfill-timeline-rules">
                      <span>含起点</span>
                      <span class="backfill-timeline-rule--end">不含终点</span>
                    </div>
                  </div>
                  <span v-else class="backfill-muted-empty">选择有效分区后展示补数窗口</span>
                </section>

                <section class="backfill-review-vars">
                  <button
                    type="button"
                    class="backfill-disclosure"
                    :aria-expanded="reviewVariablesOpen"
                    @click="reviewVariablesOpen = !reviewVariablesOpen"
                  >
                    <span class="backfill-section-title">运行变量</span>
                    <span class="backfill-disclosure-meta">
                      {{ reviewRuntimeRows.length ? `${reviewRuntimeRows.length} 项` : '暂无' }}
                      <span
                        class="backfill-disclosure-arrow"
                        :class="{ 'backfill-disclosure-arrow--open': reviewVariablesOpen }"
                      >
                        ▾
                      </span>
                    </span>
                  </button>
                  <div v-show="reviewVariablesOpen" class="backfill-variable-wrap">
                    <div v-if="reviewRuntimeRows.length" class="backfill-variable-list">
                      <div
                        v-for="row in reviewRuntimeRows"
                        :key="row.key"
                        class="backfill-variable-row"
                      >
                        <span class="backfill-variable-label">{{ row.label }}</span>
                        <span class="backfill-variable-name">{{ row.name }}</span>
                        <span class="backfill-variable-value">{{ row.value }}</span>
                      </div>
                    </div>
                    <span v-else class="backfill-muted-empty">
                      {{ selectedReviewSlot ? '暂无可用运行变量' : '选择有效分区后展示运行变量' }}
                    </span>
                  </div>
                </section>
              </section>
            </div>

            <div class="backfill-step-footer">
              <div class="backfill-step-footer-left">
                <Button v-if="manualStep !== 'target'" @click="resetManualDraft">重置</Button>
                <span
                  v-if="manualStep === 'target' && selectedTarget && !selectedTargetVisible"
                  class="backfill-selected-hint"
                >
                  当前对象不在搜索结果中
                </span>
                <span
                  v-else-if="manualStep === 'target' && selectedTarget"
                  class="backfill-selected-hint"
                >
                  已选 <span class="font-medium">{{ selectedTarget.name }}</span>
                </span>
              </div>
              <Space>
                <Button v-if="manualStep !== 'target'" @click="goPrevManualStep">上一步</Button>
                <Button
                  v-if="manualStep !== 'review'"
                  :disabled="!canGoNext"
                  type="primary"
                  @click="goNextManualStep"
                >
                  下一步
                </Button>
                <Button
                  v-else
                  :disabled="rangePreview.exceedsLimit || !slotCount || !targetDetailReady"
                  :loading="submitting"
                  type="primary"
                  @click="submitManualBackfill"
                >
                  提交 {{ slotCount }} 个实例
                </Button>
              </Space>
            </div>
          </div>
        </Card>
      </a-tab-pane>

      <a-tab-pane key="sensors" tab="自动感知">
        <Card :bordered="false" class="backfill-panel">
          <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
            <Space wrap><a-input-search v-model:value="keyword" allow-clear placeholder="搜索任务、表名、时间字段" style="width: 300px" @search="loadSensors(1)" /><a-select v-model:value="sensorStatus" allow-clear placeholder="状态" style="width: 130px"><a-select-option value="active">运行中</a-select-option><a-select-option value="paused">已暂停</a-select-option><a-select-option value="error">异常</a-select-option></a-select></Space>
            <Space wrap>
              <Button v-if="false" />
              <Button :loading="loading" @click="loadSensors()">刷新</Button>
              <Button :loading="sensorDetailLoading" type="primary" @click="openCreateSensor">新建感知</Button>
            </Space>
          </div>
          <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />
          <div class="backfill-table-shell">
          <a-table :columns="[{ title: '任务', key: 'name', width: 300 }, { title: '业务时间', key: 'businessTime', width: 190 }, { title: '感知范围', dataIndex: 'rangeSummary', key: 'range', width: 220 }, { title: '触发对象', key: 'trigger', width: 220 }, { title: '状态', key: 'status', width: 110 }, { title: '最近结果', key: 'last', width: 240 }, { title: '操作', key: 'actions', width: 250, fixed: 'right' } ]" :data-source="sensors" :loading="loading" :pagination="false" :scroll="{ x: 1500 }" row-key="id">
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'name'"><div class="min-w-0"><div class="truncate font-medium" :title="record.name">{{ record.name }}</div><div class="truncate text-xs text-muted-foreground">{{ record.catalog }}.{{ record.database }}.{{ record.table }}</div></div></template>
              <template v-else-if="column.key === 'businessTime'"><Tag color="cyan">{{ record.timeField || '未配置字段' }}</Tag><div class="mt-1 text-xs text-muted-foreground">{{ record.granularity === 'hour' ? '小时' : record.granularity === 'month' ? '月' : '天' }}窗口</div></template>
              <template v-else-if="column.key === 'trigger'"><Tag :color="record.triggerType === 'dag' ? 'purple' : 'geekblue'">{{ record.triggerType === 'dag' ? 'DAG' : '任务' }}</Tag><span class="ml-2 text-xs">{{ record.triggerTargetName || record.triggerTargetId || '-' }}</span></template>
              <template v-else-if="column.key === 'status'"><Tag :color="sensorStatusColor(record.status)">{{ sensorStatusLabel(record.status) }}</Tag><div class="mt-1 text-xs text-muted-foreground">{{ record.eventCount }} 次事件</div></template>
              <template v-else-if="column.key === 'last'"><div class="text-xs">{{ record.lastResult || '尚未扫描' }}</div><div class="text-muted-foreground text-xs">扫描 {{ record.lastScanAt || '无' }}</div></template>
              <template v-else-if="column.key === 'actions'"><Space :size="0"><a-button type="link" @click="openEditSensor(record)">编辑</a-button><a-button type="link" @click="loadEvents(record)">事件</a-button><a-button type="link" :loading="actionLoading[record.id] === 'run'" :disabled="Boolean(actionLoading[record.id])" @click="runSensor(record)">立即感知</a-button><a-button type="link" :loading="actionLoading[record.id] === 'toggle'" :disabled="Boolean(actionLoading[record.id])" @click="toggleSensor(record)">{{ record.status === 'active' ? '暂停' : '启用' }}</a-button></Space></template>
            </template>
          </a-table>
          </div>
          <div class="mt-4 flex justify-end"><a-pagination :current="sensorPage" :page-size="sensorPageSize" :page-size-options="['20', '50', '100']" :show-size-changer="true" :total="sensorTotal" size="small" @change="(page: number, size: number) => { sensorPageSize = size; loadSensors(page); }" /></div>
        </Card>
      </a-tab-pane>

      <a-tab-pane key="records" tab="补数记录">
        <Card :bordered="false" class="backfill-panel">
          <div class="mb-4 flex items-center justify-between gap-3"><a-select v-model:value="batchStatus" allow-clear placeholder="状态" style="width: 140px" @change="() => { batchPage = 1; loadBatches(1); }"><a-select-option value="queued">排队中</a-select-option><a-select-option value="running">运行中</a-select-option><a-select-option value="success">成功</a-select-option><a-select-option value="failed">失败</a-select-option><a-select-option value="canceled">已取消</a-select-option></a-select><Button :loading="batchesLoading" @click="loadBatches()">刷新</Button></div>
          <a-alert v-if="batchesError" :message="batchesError" class="mb-4" show-icon type="error" />
          <div class="backfill-table-shell">
          <a-table :columns="[{ title: '执行对象', key: 'target', width: 260 }, { title: '范围', dataIndex: 'rangeLabel', key: 'range', width: 220 }, { title: '实例数', dataIndex: 'instanceCount', key: 'instances', width: 100 }, { title: '进度', key: 'progress', width: 140 }, { title: '状态', key: 'status', width: 110 }, { title: '提交时间', key: 'submittedAt', width: 170 }, { title: '操作', key: 'actions', width: 200, fixed: 'right' } ]" :data-source="batches" :loading="batchesLoading" :pagination="false" :scroll="{ x: 1100 }" row-key="id">
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'target'"><div class="font-medium">{{ record.targetName }}</div><div class="text-xs text-muted-foreground">{{ record.targetLabel }}</div></template>
              <template v-else-if="column.key === 'progress'"><span>{{ record.completedCount }} / {{ record.instanceCount }}</span></template>
              <template v-else-if="column.key === 'status'"><Tag :color="batchStatusColor(record.status)">{{ batchStatusLabel(record.status) }}</Tag></template>
              <template v-else-if="column.key === 'submittedAt'"><span class="text-xs">{{ formatDate(record.submittedAt) }}</span></template>
              <template v-else-if="column.key === 'actions'"><Space :size="0"><a-button type="link" @click="openBatchDetail(record)">详情</a-button><a-button v-if="['queued', 'running'].includes(record.status)" :loading="batchActionLoading[record.id] === 'cancel'" type="link" @click="confirmCancel(record)">取消</a-button><a-button danger type="link" :loading="batchActionLoading[record.id] === 'delete'" @click="confirmDelete(record)">删除</a-button></Space></template>
            </template>
          </a-table>
          </div>
          <div class="mt-4 flex justify-end"><a-pagination :current="batchPage" :page-size="batchPageSize" :page-size-options="['20', '50', '100']" :show-size-changer="true" :total="batchTotal" size="small" @change="(page: number, size: number) => { batchPageSize = size; loadBatches(page); }" /></div>
        </Card>
      </a-tab-pane>
    </a-tabs>
    </div>

    <a-drawer
      :open="batchDetailOpen"
      :width="'min(1120px, 100vw)'"
      title="补数任务明细"
      @close="batchDetailOpen = false"
    >
      <template #extra>
        <Space wrap>
          <Button :loading="batchDetailLoading" @click="loadBatchDetail()">刷新</Button>
          <Button
            v-if="canCancelDetail"
            :loading="detailActionLoading"
            danger
            @click="cancelDetailBatch"
          >
            取消批次
          </Button>
          <Button danger :loading="detailActionLoading" @click="confirmDeleteDetailBatch">
            删除任务
          </Button>
        </Space>
      </template>

      <a-alert
        v-if="batchDetailError"
        class="mb-4"
        :message="batchDetailError"
        show-icon
        type="error"
      />

      <a-spin :spinning="batchDetailLoading">
        <template v-if="batchDetail">
          <div class="backfill-detail-hero">
            <div class="backfill-detail-hero-main">
              <div class="backfill-detail-title-line">
                <Tag
                  :color="batchDetail.batch.targetType === 'dag' ? 'purple' : 'geekblue'"
                  class="m-0 shrink-0"
                >
                  {{ batchDetail.batch.targetType === 'dag' ? 'DAG' : '任务' }}
                </Tag>
                <span class="backfill-detail-title" :title="batchDetail.batch.targetId">
                  {{ batchDetail.batch.targetName }}
                </span>
                <Tag
                  :color="batchStatusColor(batchDetail.batch.status)"
                  class="m-0 shrink-0"
                >
                  {{ batchStatusLabel(batchDetail.batch.status) }}
                </Tag>
              </div>
              <div class="backfill-detail-range" :title="batchDetail.batch.rangeLabel">
                {{ batchDetail.batch.rangeLabel }}
              </div>
            </div>
            <div class="backfill-detail-progress">
              <div class="backfill-detail-progress-head">
                <span class="backfill-detail-progress-label">完成进度</span>
                <span class="backfill-detail-progress-value">
                  {{ batchDetail.batch.completedCount }} / {{ batchDetail.batch.instanceCount }}
                </span>
              </div>
              <a-progress
                :percent="detailProgressPercent"
                :show-info="false"
                size="small"
              />
            </div>
          </div>

          <div v-if="batchDetail.batch.errorSummary" class="backfill-detail-error">
            <span class="backfill-detail-error-badge" aria-hidden="true">!</span>
            <div class="backfill-detail-error-body">
              <div
                class="backfill-detail-error-text"
                :class="{ 'backfill-detail-error-text--expanded': detailErrorExpanded }"
                :title="batchDetail.batch.errorSummary"
              >
                {{ batchDetail.batch.errorSummary }}
              </div>
              <button
                v-if="isLongText(batchDetail.batch.errorSummary)"
                type="button"
                class="backfill-link-btn"
                @click="detailErrorExpanded = !detailErrorExpanded"
              >
                {{ detailErrorExpanded ? '收起' : '查看全文' }}
              </button>
            </div>
          </div>

          <section class="backfill-detail-meta">
            <button
              type="button"
              class="backfill-disclosure"
              :aria-expanded="detailMetaOpen"
              @click="detailMetaOpen = !detailMetaOpen"
            >
              <span class="backfill-section-title">提交与执行信息</span>
              <span class="backfill-disclosure-meta">
                <span
                  class="backfill-disclosure-arrow"
                  :class="{ 'backfill-disclosure-arrow--open': detailMetaOpen }"
                >
                  ▾
                </span>
              </span>
            </button>
            <div v-show="detailMetaOpen" class="backfill-detail-meta-grid">
              <div class="backfill-detail-meta-item">
                <span class="backfill-detail-meta-label">提交人</span>
                <span class="backfill-detail-meta-value">
                  {{ batchDetail.batch.submittedBy || '-' }}
                </span>
              </div>
              <div class="backfill-detail-meta-item">
                <span class="backfill-detail-meta-label">提交时间</span>
                <span class="backfill-detail-meta-value">
                  {{ formatDate(batchDetail.batch.submittedAt) }}
                </span>
              </div>
              <div class="backfill-detail-meta-item">
                <span class="backfill-detail-meta-label">开始时间</span>
                <span class="backfill-detail-meta-value">
                  {{ formatDate(batchDetail.batch.startedAt) }}
                </span>
              </div>
              <div class="backfill-detail-meta-item">
                <span class="backfill-detail-meta-label">完成时间</span>
                <span class="backfill-detail-meta-value">
                  {{ formatDate(batchDetail.batch.finishedAt) }}
                </span>
              </div>
              <div class="backfill-detail-meta-item">
                <span class="backfill-detail-meta-label">并发数</span>
                <span class="backfill-detail-meta-value">
                  {{ batchDetail.batch.concurrency ?? '-' }}
                </span>
              </div>
            </div>
          </section>

          <div class="backfill-detail-section mb-3 flex flex-wrap items-center justify-between gap-3">
            <span class="backfill-section-title">运行实例</span>
            <Space v-if="detailStatusCounts.length" wrap :size="[6, 6]">
              <Tag
                v-for="item in detailStatusCounts"
                :key="item.key"
                :color="item.color"
                class="m-0"
              >
                {{ item.label }} {{ item.count }}
              </Tag>
            </Space>
          </div>

          <a-table
            :columns="instanceColumns"
            :data-source="batchDetail.instances"
            :pagination="{ pageSize: 10, showSizeChanger: true, showSizeChange: () => undefined }"
            :scroll="{ x: 740 }"
            row-key="id"
            size="small"
          >
            <template #expandedRowRender="{ record }">
              <div class="backfill-instance-detail">
                <div
                  v-if="record.errorSummary"
                  class="backfill-detail-error backfill-detail-error--inline"
                >
                  <span class="backfill-detail-error-badge" aria-hidden="true">!</span>
                  <div class="backfill-detail-error-body">
                    <div class="backfill-detail-error-text backfill-detail-error-text--expanded">
                      {{ record.errorSummary }}
                    </div>
                  </div>
                </div>
                <div class="backfill-instance-detail-grid">
                  <div class="backfill-instance-detail-item">
                    <span class="backfill-instance-detail-label">运行 ID</span>
                    <span class="backfill-instance-detail-value backfill-instance-detail-value--mono">
                      {{ record.id || '-' }}
                    </span>
                  </div>
                  <div class="backfill-instance-detail-item">
                    <span class="backfill-instance-detail-label">关联任务 ID</span>
                    <span class="backfill-instance-detail-value backfill-instance-detail-value--mono">
                      {{ record.relatedTask?.id || '-' }}
                    </span>
                  </div>
                  <div class="backfill-instance-detail-item">
                    <span class="backfill-instance-detail-label">运行名</span>
                    <span class="backfill-instance-detail-value backfill-instance-detail-value--mono">
                      {{ record.relatedTask?.runtimeName || '-' }}
                    </span>
                  </div>
                  <div class="backfill-instance-detail-item">
                    <span class="backfill-instance-detail-label">时间窗口</span>
                    <span class="backfill-instance-detail-value">
                      {{ instanceWindowText(record) }}
                    </span>
                  </div>
                  <div class="backfill-instance-detail-item">
                    <span class="backfill-instance-detail-label">开始时间</span>
                    <span class="backfill-instance-detail-value">
                      {{ formatDate(record.startedAt) }}
                    </span>
                  </div>
                  <div class="backfill-instance-detail-item">
                    <span class="backfill-instance-detail-label">结束时间</span>
                    <span class="backfill-instance-detail-value">
                      {{ formatDate(record.finishedAt) }}
                    </span>
                  </div>
                </div>
              </div>
            </template>
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'sequence'">
                <span class="backfill-instance-sequence">#{{ record.sequence }}</span>
              </template>
              <template v-else-if="column.key === 'partition'">
                <span
                  class="backfill-instance-partition"
                  :title="`时间窗口：${instanceWindowText(record)}`"
                >
                  {{ record.partitionValue || record.backfillTime || '-' }}
                </span>
              </template>
              <template v-else-if="column.key === 'related'">
                <div v-if="record.relatedTask" class="flex min-w-0 items-center gap-2">
                  <Tag
                    :color="relatedType(record) === 'dag' ? 'purple' : 'geekblue'"
                    class="m-0 shrink-0"
                  >
                    {{ detailRelatedTypeLabel(record) }}
                  </Tag>
                  <span
                    class="truncate font-medium"
                    :title="instanceRelatedTitle(record)"
                  >
                    {{ record.relatedTask.name }}
                  </span>
                </div>
                <span v-else class="text-muted-foreground">等待创建克隆</span>
              </template>
              <template v-else-if="column.key === 'status'">
                <Tag :color="instanceStatusColor(record.status)">
                  {{ instanceStatusLabel(record.status) }}
                </Tag>
                <div
                  v-if="record.errorSummary"
                  class="backfill-detail-row-error"
                  :title="record.errorSummary"
                >
                  {{ record.errorSummary }}
                </div>
              </template>
              <template v-else-if="column.key === 'time'">
                <span :title="instanceTimeTitle(record)">
                  {{ formatDate(record.startedAt || record.finishedAt) }}
                </span>
              </template>
            </template>
          </a-table>
        </template>
        <a-empty v-else-if="!batchDetailLoading" description="暂无补数明细" />
      </a-spin>
    </a-drawer>

    <BackfillSensorDrawer
      :open="sensorDrawerOpen"
      :sensor="editingSensor"
      @close="sensorDrawerOpen = false"
      @saved="loadSensors()"
    />

    <a-modal :footer="null" :open="eventsOpen" :title="activeSensor ? `感知事件 · ${activeSensor.name}` : '感知事件'" width="1100px" @cancel="eventsOpen = false">
      <a-alert v-if="eventsError" :message="eventsError" class="mb-4" show-icon type="error" />
      <a-table :columns="[{ title: '发生时间', dataIndex: 'happenedAt', key: 'happenedAt', width: 170 }, { title: '时间窗口', key: 'window', width: 280 }, { title: '操作', dataIndex: 'operation', key: 'operation', width: 90 }, { title: '触发对象', key: 'target', width: 200 }, { title: '状态', key: 'status', width: 100 }, { title: '说明', dataIndex: 'summary', key: 'summary', width: 260 } ]" :data-source="events" :loading="eventsLoading" :pagination="false" :scroll="{ x: 1100 }" row-key="id">
        <template #bodyCell="{ column, record }"><template v-if="column.key === 'window'"><div>{{ record.timeWindow?.field || '-' }} · {{ record.timeWindow?.value || '未返回值' }}</div><div class="text-xs text-muted-foreground">{{ record.timeWindow?.start || '-' }} 至 {{ record.timeWindow?.end || '-' }}</div></template><template v-else-if="column.key === 'target'"><Tag :color="record.triggerTarget?.type === 'dag' ? 'purple' : 'geekblue'">{{ record.triggerTarget?.type === 'dag' ? 'DAG' : '任务' }}</Tag><span class="ml-2 text-xs">{{ record.triggerTarget?.name || record.triggerTarget?.id || '-' }}</span></template><template v-else-if="column.key === 'status'"><Tag :color="eventStatusColor(record.status)">{{ eventStatusLabel(record.status) }}</Tag></template></template>
      </a-table>
      <div class="mt-4 flex justify-end"><a-pagination :current="eventsPage" :page-size="eventsPageSize" :page-size-options="['20', '50', '100']" :show-size-changer="true" :total="eventsTotal" size="small" @change="(page: number, size: number) => { eventsPageSize = size; loadEvents(activeSensor!, page); }" /></div>
    </a-modal>
  </Page>
</template>

<style scoped>
.backfill-workspace :deep(.ant-tabs-nav) {
  margin-bottom: 16px;
}

.backfill-workspace :deep(.ant-tabs-tab) {
  padding: 9px 16px;
  font-weight: 500;
}

.backfill-panel {
  border: 1px solid hsl(var(--border) / 0.7);
  border-radius: 12px;
  box-shadow: 0 4px 16px hsl(var(--foreground) / 0.04);
}

.backfill-panel--primary {
  border-color: hsl(var(--primary) / 0.22);
}

.backfill-panel--primary :deep(.ant-card-body) {
  padding: 18px 20px;
}

.backfill-flow {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.backfill-steps {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.backfill-step {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  padding: 9px 12px;
  color: inherit;
  text-align: left;
  cursor: pointer;
  background: hsl(var(--background));
  border: 1px solid hsl(var(--border) / 0.7);
  border-radius: 10px;
  transition:
    border-color 0.18s ease,
    background-color 0.18s ease,
    box-shadow 0.18s ease;
}

.backfill-step:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.backfill-step--reachable:not(:disabled):hover {
  border-color: hsl(var(--primary) / 0.45);
}

.backfill-step--done {
  background: hsl(var(--muted) / 0.22);
}

.backfill-step--active {
  background: hsl(var(--primary) / 0.06);
  border-color: hsl(var(--primary) / 0.65);
  box-shadow: 0 0 0 1px hsl(var(--primary) / 0.16);
}

.backfill-step-index {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  font-size: 12px;
  font-weight: 600;
  color: hsl(var(--muted-foreground));
  background: hsl(var(--muted));
  border-radius: 50%;
}

.backfill-step--active .backfill-step-index {
  color: hsl(var(--primary-foreground, var(--foreground)));
  background: hsl(var(--primary));
}

.backfill-step--done .backfill-step-index {
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 0.12);
}

.backfill-step-copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.backfill-step-title {
  font-size: 13px;
  font-weight: 600;
  line-height: 18px;
}

.backfill-step-summary {
  overflow: hidden;
  font-size: 12px;
  line-height: 17px;
  color: hsl(var(--muted-foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.backfill-flow-alert {
  margin: 0;
}

.backfill-step-body {
  min-height: 140px;
}

.backfill-target-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.backfill-target-search {
  width: 260px;
  max-width: 100%;
}

.backfill-target-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 10px;
  max-height: 372px;
  padding: 1px;
  overflow-y: auto;
}

.backfill-target-card {
  position: relative;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
  padding: 11px 12px;
  color: inherit;
  text-align: left;
  cursor: pointer;
  background: hsl(var(--background));
  border: 1px solid hsl(var(--border) / 0.7);
  border-radius: 10px;
  transition:
    border-color 0.18s ease,
    background-color 0.18s ease,
    box-shadow 0.18s ease;
}

.backfill-target-card:hover {
  background: hsl(var(--muted) / 0.15);
  border-color: hsl(var(--primary) / 0.45);
}

.backfill-target-card--selected {
  background: hsl(var(--primary) / 0.06);
  border-color: hsl(var(--primary) / 0.7);
  box-shadow: 0 0 0 1px hsl(var(--primary) / 0.14);
}

.backfill-target-main {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}

.backfill-target-name {
  overflow: hidden;
  font-size: 14px;
  font-weight: 600;
  line-height: 20px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.backfill-target-side {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
}

.backfill-target-nodes {
  font-size: 11px;
  line-height: 16px;
  color: hsl(var(--muted-foreground));
  white-space: nowrap;
}

.backfill-target-id {
  overflow: hidden;
  font-size: 11px;
  line-height: 16px;
  color: hsl(var(--muted-foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.backfill-target-check {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  font-size: 12px;
  font-weight: 700;
  line-height: 1;
  color: hsl(var(--primary-foreground, var(--foreground)));
  background: hsl(var(--primary));
  border-radius: 50%;
}

.backfill-config-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 1.15fr) minmax(0, 0.7fr);
  gap: 12px;
  align-items: end;
}

.backfill-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.backfill-field-label {
  font-size: 12px;
  font-weight: 500;
  line-height: 18px;
  color: hsl(var(--muted-foreground));
}

.backfill-concurrency-input {
  width: 100%;
  max-width: 120px;
}

.backfill-range-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-top: 14px;
}

.backfill-config-grid + .backfill-field {
  margin-top: 14px;
}

.backfill-specific-picker {
  width: 240px;
  max-width: 100%;
}

.backfill-specific-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  max-height: 94px;
  margin-top: 4px;
  overflow-y: auto;
}

.backfill-review {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: linear-gradient(180deg, hsl(var(--primary) / 0.045), hsl(var(--muted) / 0.1) 150px);
  border: 1px solid hsl(var(--border) / 0.7);
  border-radius: 12px;
}

.backfill-review-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px 20px;
  padding: 16px 18px 14px;
}

.backfill-review-target {
  flex: 1 1 260px;
  min-width: 0;
}

.backfill-review-title-line {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
}

.backfill-review-kind {
  flex: none;
  font-size: 11px;
  font-weight: 600;
  line-height: 18px;
  color: hsl(var(--primary));
  letter-spacing: 0.04em;
}

.backfill-review-title {
  min-width: 0;
  margin: 0;
  overflow-wrap: anywhere;
  font-size: 17px;
  font-weight: 600;
  line-height: 24px;
  color: hsl(var(--foreground));
}

.backfill-review-id {
  margin-top: 3px;
  overflow: hidden;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11px;
  line-height: 16px;
  color: hsl(var(--muted-foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.backfill-review-workload {
  display: inline-flex;
  flex: none;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px;
  max-width: 100%;
  padding-top: 2px;
  font-size: 12px;
  line-height: 20px;
  color: hsl(var(--muted-foreground));
  font-variant-numeric: tabular-nums;
}

.backfill-review-workload strong {
  font-size: 15px;
  font-weight: 650;
  color: hsl(var(--primary));
}

.backfill-review-window,
.backfill-review-vars {
  padding: 14px 18px;
  border-top: 1px solid hsl(var(--border) / 0.6);
}

.backfill-window-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 4px 12px;
  margin-bottom: 10px;
}

.backfill-window-scope {
  font-size: 12px;
  line-height: 18px;
  color: hsl(var(--muted-foreground));
}

.backfill-shard-picker {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 6px 10px;
  margin-bottom: 10px;
}

.backfill-shard-chips {
  display: flex;
  flex: 1 1 240px;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.backfill-shard-chip {
  max-width: 100%;
  padding: 3px 9px;
  overflow: hidden;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11px;
  line-height: 18px;
  color: hsl(var(--muted-foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
  cursor: pointer;
  background: hsl(var(--background) / 0.78);
  border: 1px solid hsl(var(--border) / 0.75);
  border-radius: 6px;
  transition:
    border-color 0.18s ease,
    background-color 0.18s ease,
    color 0.18s ease;
}

.backfill-shard-chip:hover {
  color: hsl(var(--foreground));
  border-color: hsl(var(--primary) / 0.45);
}

.backfill-shard-chip--active {
  font-weight: 600;
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 0.1);
  border-color: hsl(var(--primary) / 0.55);
  box-shadow: 0 0 0 1px hsl(var(--primary) / 0.08);
}

.backfill-shard-toggle {
  flex: none;
  margin-top: 4px;
}

.backfill-timeline {
  padding: 14px 16px 12px;
  background: hsl(var(--background) / 0.68);
  border-radius: 10px;
}

.backfill-timeline-top {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  gap: 10px;
  align-items: start;
}

.backfill-timeline-endpoint {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.backfill-timeline-endpoint--end {
  align-items: flex-end;
  text-align: right;
}

.backfill-timeline-date {
  font-size: 14px;
  font-weight: 600;
  line-height: 20px;
  color: hsl(var(--foreground));
  font-variant-numeric: tabular-nums;
}

.backfill-timeline-time {
  font-size: 12px;
  line-height: 18px;
  color: hsl(var(--muted-foreground));
  font-variant-numeric: tabular-nums;
}

.backfill-timeline-span {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 3px;
  padding-top: 1px;
  font-size: 11px;
  line-height: 16px;
  color: hsl(var(--muted-foreground));
  white-space: nowrap;
}

.backfill-timeline-boundary {
  padding: 0 6px;
  font-weight: 500;
  line-height: 17px;
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 0.1);
  border-radius: 999px;
}

.backfill-timeline-axis {
  position: relative;
  height: 16px;
  margin: 8px 0 4px;
}

.backfill-timeline-line {
  position: absolute;
  top: 50%;
  right: 4px;
  left: 4px;
  height: 2px;
  background: linear-gradient(90deg, hsl(var(--primary) / 0.35), hsl(var(--primary)));
  border-radius: 999px;
  transform: translateY(-50%);
}

.backfill-timeline-pin {
  position: absolute;
  top: 50%;
  width: 9px;
  height: 9px;
  background: hsl(var(--background));
  border: 2px solid hsl(var(--primary));
  border-radius: 50%;
  box-shadow: 0 0 0 2px hsl(var(--primary) / 0.12);
  transform: translateY(-50%);
}

.backfill-timeline-pin--start {
  left: 0;
}

.backfill-timeline-pin--end {
  right: 0;
}

.backfill-timeline-rules {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  font-size: 11px;
  line-height: 16px;
  color: hsl(var(--muted-foreground));
}

.backfill-timeline-rule--end {
  text-align: right;
}

.backfill-muted-empty {
  font-size: 12px;
  line-height: 18px;
  color: hsl(var(--muted-foreground));
}

.backfill-section-title {
  font-size: 13px;
  font-weight: 600;
}

.backfill-link-btn {
  padding: 0;
  font-size: 12px;
  color: hsl(var(--primary));
  cursor: pointer;
  background: none;
  border: 0;
}

.backfill-link-btn:hover {
  text-decoration: underline;
}

.backfill-disclosure {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  padding: 0;
  color: inherit;
  cursor: pointer;
  background: none;
  border: 0;
}

.backfill-disclosure-meta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.backfill-disclosure-arrow {
  display: inline-block;
  transition: transform 0.18s ease;
}

.backfill-disclosure-arrow--open {
  transform: rotate(180deg);
}

.backfill-variable-wrap {
  margin-top: 10px;
}

.backfill-variable-list {
  display: flex;
  flex-direction: column;
}

.backfill-variable-row {
  display: grid;
  grid-template-columns: minmax(96px, 0.75fr) minmax(110px, 0.9fr) minmax(0, 1.35fr);
  gap: 10px;
  align-items: baseline;
  padding: 7px 0;
  font-size: 12px;
  line-height: 18px;
  border-top: 1px solid hsl(var(--border) / 0.45);
}

.backfill-variable-row:first-child {
  padding-top: 2px;
  border-top: 0;
}

.backfill-variable-label {
  color: hsl(var(--muted-foreground));
}

.backfill-variable-name,
.backfill-variable-value {
  overflow-wrap: anywhere;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-variant-numeric: tabular-nums;
}

.backfill-variable-name {
  color: hsl(var(--muted-foreground));
}

.backfill-variable-value {
  color: hsl(var(--foreground));
}

.backfill-step-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 12px;
  border-top: 1px solid hsl(var(--border) / 0.6);
}

.backfill-step-footer-left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-height: 32px;
}

.backfill-selected-hint {
  max-width: 280px;
  overflow: hidden;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 900px) {
  .backfill-config-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .backfill-field--concurrency {
    grid-column: 1 / -1;
  }

  .backfill-concurrency-input {
    max-width: none;
  }

  .backfill-review-head {
    padding: 14px;
  }

  .backfill-review-window,
  .backfill-review-vars {
    padding-right: 14px;
    padding-left: 14px;
  }
}

@media (max-width: 640px) {
  .backfill-panel--primary :deep(.ant-card-body) {
    padding: 14px;
  }

  .backfill-steps {
    gap: 6px;
  }

  .backfill-step {
    gap: 6px;
    padding: 8px;
  }

  .backfill-step-index {
    width: 22px;
    height: 22px;
    font-size: 11px;
  }

  .backfill-step-title {
    font-size: 12px;
  }

  .backfill-step-summary {
    display: none;
  }

  .backfill-step-body {
    min-height: 120px;
  }

  .backfill-target-toolbar {
    align-items: stretch;
  }

  .backfill-target-toolbar :deep(.ant-segmented) {
    width: 100%;
  }

  .backfill-target-search {
    width: 100%;
  }

  .backfill-target-grid {
    grid-template-columns: 1fr;
    max-height: 360px;
  }

  .backfill-config-grid {
    grid-template-columns: 1fr;
  }

  .backfill-field--concurrency {
    grid-column: auto;
  }

  .backfill-range-grid {
    grid-template-columns: 1fr;
  }

  .backfill-review-title {
    font-size: 16px;
  }

  .backfill-review-workload {
    flex-basis: 100%;
  }

  .backfill-timeline {
    padding: 12px;
  }

  .backfill-timeline-date {
    font-size: 13px;
  }

  .backfill-variable-row {
    grid-template-columns: 1fr;
    gap: 1px;
    padding: 8px 0;
  }

  .backfill-specific-picker {
    flex: 1 1 180px;
    width: 100%;
  }

  .backfill-step-footer :deep(.ant-space) {
    width: 100%;
    justify-content: flex-end;
  }
}

.backfill-table-shell {
  overflow: hidden;
  border: 1px solid hsl(var(--border) / 0.7);
  border-radius: 8px;
}

.backfill-detail-summary {
  background: hsl(var(--muted) / 0.18);
}

.backfill-detail-section {
  padding-top: 4px;
}

.backfill-detail-hero {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 16px;
  align-items: center;
  justify-content: space-between;
  padding: 10px 12px;
  margin-bottom: 10px;
  background: hsl(var(--muted) / 0.24);
  border: 1px solid hsl(var(--border) / 0.7);
  border-radius: 10px;
}

.backfill-detail-hero-main {
  flex: 1 1 240px;
  min-width: 0;
}

.backfill-detail-title-line {
  display: flex;
  gap: 6px;
  align-items: center;
  min-width: 0;
  white-space: nowrap;
}

.backfill-detail-title {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  font-size: 15px;
  font-weight: 600;
  line-height: 1.4;
  color: hsl(var(--foreground));
  text-overflow: ellipsis;
}

.backfill-detail-range {
  margin-top: 2px;
  overflow: hidden;
  font-size: 12px;
  line-height: 1.4;
  color: hsl(var(--muted-foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.backfill-detail-progress {
  flex: 0 0 220px;
  min-width: 180px;
  max-width: 100%;
}

.backfill-detail-progress-head {
  display: flex;
  gap: 8px;
  align-items: baseline;
  justify-content: space-between;
  margin-bottom: 2px;
}

.backfill-detail-progress-label {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.backfill-detail-progress-value {
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  font-weight: 600;
  color: hsl(var(--foreground));
}

.backfill-detail-progress :deep(.ant-progress) {
  display: block;
  margin: 0;
  line-height: 1;
}

.backfill-detail-progress :deep(.ant-progress-outer) {
  padding-inline-end: 0;
}

.backfill-detail-error {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  padding: 8px 10px;
  margin-bottom: 10px;
  font-size: 12px;
  background: hsl(var(--destructive) / 0.06);
  border: 1px solid hsl(var(--destructive) / 0.22);
  border-radius: 8px;
}

.backfill-detail-error--inline {
  margin-bottom: 8px;
  background: hsl(var(--destructive) / 0.05);
}

.backfill-detail-error-badge {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  margin-top: 1px;
  font-size: 11px;
  font-weight: 700;
  line-height: 1;
  color: hsl(var(--destructive));
  background: hsl(var(--destructive) / 0.14);
  border-radius: 999px;
}

.backfill-detail-error-body {
  flex: 1 1 auto;
  min-width: 0;
}

.backfill-detail-error-text {
  display: -webkit-box;
  overflow: hidden;
  line-height: 1.5;
  color: hsl(var(--destructive));
  overflow-wrap: anywhere;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.backfill-detail-error-text--expanded {
  display: block;
  overflow: visible;
  -webkit-line-clamp: unset;
}

.backfill-detail-meta {
  margin-bottom: 10px;
  border: 1px solid hsl(var(--border) / 0.7);
  border-radius: 8px;
}

.backfill-detail-meta :deep(.backfill-disclosure) {
  padding: 6px 10px;
}

.backfill-detail-meta-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
  gap: 8px 16px;
  padding: 8px 10px 10px;
  border-top: 1px solid hsl(var(--border) / 0.55);
}

.backfill-detail-meta-item {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.backfill-detail-meta-label {
  font-size: 11px;
  line-height: 1.4;
  color: hsl(var(--muted-foreground));
}

.backfill-detail-meta-value {
  overflow: hidden;
  font-size: 12px;
  line-height: 1.5;
  color: hsl(var(--foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.backfill-detail-row-error {
  max-width: 220px;
  margin-top: 4px;
  overflow: hidden;
  font-size: 12px;
  line-height: 1.4;
  color: hsl(var(--destructive));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.backfill-instance-detail {
  padding: 8px 4px;
}

.backfill-instance-detail-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 8px 16px;
}

.backfill-instance-detail-item {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.backfill-instance-detail-label {
  font-size: 11px;
  line-height: 1.4;
  color: hsl(var(--muted-foreground));
}

.backfill-instance-detail-value {
  overflow: hidden;
  font-size: 12px;
  line-height: 1.5;
  color: hsl(var(--foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.backfill-instance-detail-value--mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11px;
}

.backfill-instance-sequence {
  font-variant-numeric: tabular-nums;
  color: hsl(var(--muted-foreground));
}

.backfill-instance-partition {
  display: inline-block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}

.dark .backfill-detail-hero {
  background: hsl(var(--muted) / 0.16);
  border-color: hsl(var(--border) / 0.85);
}

.dark .backfill-detail-error {
  background: hsl(var(--destructive) / 0.1);
}

@media (max-width: 640px) {
  .backfill-detail-hero {
    align-items: stretch;
  }

  .backfill-detail-hero-main {
    flex-basis: 100%;
  }

  .backfill-detail-progress {
    flex-basis: 100%;
  }

  .backfill-detail-title-line {
    flex-wrap: wrap;
    white-space: normal;
  }

  .backfill-detail-title {
    flex-basis: 100%;
    white-space: normal;
    overflow-wrap: anywhere;
    text-overflow: clip;
  }

  .backfill-detail-range {
    white-space: normal;
    overflow-wrap: anywhere;
    text-overflow: clip;
  }

  .backfill-detail-meta-grid,
  .backfill-instance-detail-grid {
    grid-template-columns: 1fr;
  }

  .backfill-detail-meta-value,
  .backfill-instance-detail-value {
    white-space: normal;
    overflow-wrap: anywhere;
    text-overflow: clip;
  }

  .backfill-detail-row-error {
    max-width: 100%;
    white-space: normal;
    overflow-wrap: anywhere;
  }
}
</style>
