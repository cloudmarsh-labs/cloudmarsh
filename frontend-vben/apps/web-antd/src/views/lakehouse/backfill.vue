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
const runtimeRows = computed(() => {
  const partitionValue = slots.value[0];
  if (!partitionValue) return [];
  const variables = buildRuntimeVariables(
    partitionValue,
    manualForm.granularity,
    currentExecutionTime(),
  );
  return Object.entries(variables).map(([name, value]) => ({
    key: name,
    name,
    source:
      name === 'backfill_time'
        ? '当前补数分片时间'
        : name === 'window_start'
          ? '当前分片窗口起点'
          : name === 'window_end'
            ? '下一分片窗口起点'
            : name === 'last_fill_time'
              ? '上一分片起始时间'
              : name === 'latest_time'
                ? '本次执行冻结时间'
                : '系统运行变量',
    value,
  }));
});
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
let recordsTimer: number | undefined;
const sensorDrawerOpen = ref(false);
const sensorDetailLoading = ref(false);
const editingSensor = ref<BackfillSensor | null>(null);

const instanceColumns = [
  { title: '序号', key: 'sequence', width: 70 },
  { title: '时间分片', key: 'partition', width: 250 },
  { title: '类型', key: 'type', width: 100 },
  { title: '关联任务', key: 'related', width: 300 },
  { title: '运行状态', key: 'status', width: 160 },
  { title: '执行时间', key: 'time', width: 230 },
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
watch(targetType, () => void loadTargets());
watch(selectedTargetId, async (id) => {
  targetDetail.value = null;
  resetManualDraft();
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
        <div class="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_420px]">
          <Card :bordered="false" class="backfill-panel backfill-panel--primary">
            <div class="mb-4">
              <div class="text-base font-medium">发起手动补数</div>
            </div>
            <a-alert
              v-if="targetDetailHint"
              class="mb-4"
              :message="targetDetailHint"
              show-icon
              type="info"
            />
            <a-alert
              v-if="rangePreview.exceedsLimit"
              class="mb-4"
              :message="`单次最多提交 ${instanceLimit} 个运行实例，请缩小补数范围`"
              show-icon
              type="error"
            />
            <a-form layout="vertical">
              <a-form-item label="执行对象" required>
                <Space.Compact class="w-full">
                  <a-select v-model:value="targetType" style="width: 120px">
                    <a-select-option value="job">同步任务</a-select-option>
                    <a-select-option value="dag">DAG 编排</a-select-option>
                  </a-select>
                  <a-select
                    v-model:value="selectedTargetId"
                    class="w-full"
                    :loading="targetLoading"
                    option-filter-prop="label"
                    placeholder="选择任务或 DAG"
                    show-search
                  >
                    <a-select-option
                      v-for="target in targets"
                      :key="target.id"
                      :label="target.name"
                      :value="target.id"
                    >
                      {{ target.name }}
                    </a-select-option>
                  </a-select>
                </Space.Compact>
              </a-form-item>
              <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
                <a-form-item label="补数方式">
                  <a-radio-group v-model:value="manualForm.selectionMode">
                    <a-radio value="specific">指定分区</a-radio>
                    <a-radio value="range">连续范围</a-radio>
                  </a-radio-group>
                </a-form-item>
                <a-form-item label="时间粒度">
                  <a-select v-model:value="manualForm.granularity" class="w-full">
                    <a-select-option value="day">按天</a-select-option>
                    <a-select-option value="hour">按小时</a-select-option>
                    <a-select-option value="month">按月</a-select-option>
                  </a-select>
                </a-form-item>
              </div>
              <div v-if="manualForm.selectionMode === 'range'" class="grid grid-cols-1 gap-3 md:grid-cols-2">
                <a-form-item label="开始时间" required>
                  <a-date-picker
                    v-model:value="manualForm.start"
                    :picker="partitionPicker"
                    :show-time="partitionShowTime"
                    :value-format="partitionFormat"
                    class="w-full"
                  />
                </a-form-item>
                <a-form-item label="结束时间" required>
                  <a-date-picker
                    v-model:value="manualForm.end"
                    :picker="partitionPicker"
                    :show-time="partitionShowTime"
                    :value-format="partitionFormat"
                    class="w-full"
                  />
                </a-form-item>
              </div>
              <a-form-item v-else label="指定分区" required>
                <div class="flex gap-2">
                  <a-date-picker
                    v-model:value="manualForm.specificValue"
                    :picker="partitionPicker"
                    :show-time="partitionShowTime"
                    :value-format="partitionFormat"
                    class="flex-1"
                  />
                  <Button :disabled="!manualForm.specificValue" @click="addSpecificValue">添加</Button>
                </div>
                <div v-if="manualForm.specificValues.length" class="mt-2 flex flex-wrap gap-1.5">
                  <Tag
                    v-for="value in manualForm.specificValues"
                    :key="value"
                    closable
                    @close="removeSpecificValue(value)"
                  >
                    {{ value }}
                  </Tag>
                </div>
              </a-form-item>
              <a-form-item label="运行并发">
                <a-input-number v-model:value="manualForm.concurrency" :max="8" :min="1" class="w-full" />
              </a-form-item>
            </a-form>
            <div class="flex flex-wrap items-center justify-between gap-3">
              <span class="text-xs text-muted-foreground">
                {{ manualForm.selectionMode === 'range' ? `${manualForm.start || '-'} 至 ${manualForm.end || '-'}` : `${slotCount} 个离散分区` }}
              </span>
              <Space>
                <Button @click="resetManualDraft">重置</Button>
                <Button
                  :disabled="rangePreview.exceedsLimit || !slotCount || !targetDetailReady"
                  :loading="submitting"
                  type="primary"
                  @click="submitManualBackfill"
                >
                  提交 {{ slotCount }} 个实例
                </Button>
              </Space>
            </div>
          </Card>

          <Card :bordered="false" class="backfill-panel backfill-panel--preview" title="执行预览">
            <template #extra><Tag color="blue">{{ slotCount }} 个实例</Tag></template>
            <div class="grid grid-cols-2 gap-4 text-sm">
              <div>
                <div class="text-muted-foreground">补数对象</div>
                <div class="mt-1 truncate font-medium" :title="selectedTarget?.name">{{ selectedTarget?.name || '-' }}</div>
              </div>
              <div>
                <div class="text-muted-foreground">指定分区</div>
                <div class="mt-1">{{ slotCount }} 个{{ manualForm.selectionMode === 'range' ? '连续分片' : '离散分区' }}</div>
              </div>
              <div>
                <div class="text-muted-foreground">预计节点运行</div>
                <div class="mt-1">{{ nodeRunCount }} 次</div>
              </div>
              <div>
                <div class="text-muted-foreground">运行并发</div>
                <div class="mt-1">{{ manualForm.concurrency }}</div>
              </div>
            </div>
            <div class="mt-4">
              <div class="mb-2 flex items-center justify-between">
                <span class="text-sm font-medium">时间分片</span>
              </div>
              <div class="flex flex-wrap gap-1.5">
                <Tag v-for="slot in slots.slice(0, 8)" :key="slot">{{ slot }}</Tag>
                <span v-if="slots.length > 8" class="text-muted-foreground text-xs">+{{ slots.length - 8 }}</span>
                <span v-if="!slots.length" class="text-muted-foreground text-xs">请选择时间范围或指定分区</span>
              </div>
            </div>
            <div class="mt-4">
              <div class="mb-2 text-sm font-medium">运行变量</div>
              <table class="w-full text-sm">
                <thead>
                  <tr class="text-muted-foreground">
                    <th class="pb-2 text-left font-normal">变量</th>
                    <th class="pb-2 text-left font-normal">本次渲染值</th>
                    <th class="pb-2 text-left font-normal">来源</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="row in runtimeRows" :key="row.key">
                    <td class="py-1 font-mono">{{ row.name }}</td>
                    <td class="py-1 font-mono">{{ row.value }}</td>
                    <td class="text-muted-foreground py-1">{{ row.source }}</td>
                  </tr>
                </tbody>
              </table>
              <div v-if="!runtimeRows.length" class="text-muted-foreground text-xs">
                {{ slots.length ? '提交时由服务端冻结运行变量' : '选择有效分区后展示运行变量' }}
              </div>
            </div>
          </Card>
        </div>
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
      :width="1120"
      title="补数任务明细"
      @close="batchDetailOpen = false"
    >
      <template #extra>
        <Space>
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
          <div class="backfill-detail-summary mb-4 grid grid-cols-2 gap-4 rounded-lg border border-border/70 p-4 md:grid-cols-4">
            <div>
              <div class="text-sm text-muted-foreground">执行对象</div>
              <div class="mt-1 flex items-center gap-2">
                <Tag :color="batchDetail.batch.targetType === 'dag' ? 'purple' : 'geekblue'">
                  {{ batchDetail.batch.targetType === 'dag' ? 'DAG' : '任务' }}
                </Tag>
                <span class="truncate font-medium">{{ batchDetail.batch.targetName }}</span>
              </div>
            </div>
            <div>
              <div class="text-sm text-muted-foreground">补数范围</div>
              <div class="mt-1 font-medium">{{ batchDetail.batch.rangeLabel }}</div>
            </div>
            <div>
              <div class="text-sm text-muted-foreground">批次状态</div>
              <div class="mt-1">
                <Tag :color="batchStatusColor(batchDetail.batch.status)">
                  {{ batchStatusLabel(batchDetail.batch.status) }}
                </Tag>
              </div>
            </div>
            <div>
              <div class="text-sm text-muted-foreground">实例进度</div>
              <div class="mt-1 font-medium">
                {{ batchDetail.batch.completedCount }} / {{ batchDetail.batch.instanceCount }}
              </div>
            </div>
            <div>
              <div class="text-sm text-muted-foreground">并发数</div>
              <div class="mt-1 font-medium">{{ batchDetail.batch.concurrency ?? '-' }}</div>
            </div>
            <div>
              <div class="text-sm text-muted-foreground">提交信息</div>
              <div class="mt-1 text-sm">{{ batchDetail.batch.submittedBy }}</div>
              <div class="text-xs text-muted-foreground">{{ formatDate(batchDetail.batch.submittedAt) }}</div>
            </div>
            <div>
              <div class="text-sm text-muted-foreground">开始时间</div>
              <div class="mt-1 text-sm">{{ formatDate(batchDetail.batch.startedAt) }}</div>
            </div>
            <div>
              <div class="text-sm text-muted-foreground">完成时间</div>
              <div class="mt-1 text-sm">{{ formatDate(batchDetail.batch.finishedAt) }}</div>
            </div>
          </div>

          <a-alert
            v-if="batchDetail.batch.errorSummary"
            class="mb-4"
            :message="batchDetail.batch.errorSummary"
            show-icon
            type="error"
          />

          <div class="backfill-detail-section mb-3 flex flex-wrap items-center justify-between gap-3">
            <div>
              <div class="font-medium">运行实例</div>
            </div>
            <Space wrap>
              <Tag>排队 {{ batchDetail.batch.queuedCount ?? batchDetail.instances.filter((item) => item.status === 'queued').length }}</Tag>
              <Tag color="processing">运行 {{ batchDetail.batch.runningCount ?? 0 }}</Tag>
              <Tag color="success">成功 {{ batchDetail.batch.successCount ?? 0 }}</Tag>
              <Tag color="error">失败 {{ batchDetail.batch.failedCount ?? 0 }}</Tag>
              <Tag color="warning">取消 {{ batchDetail.batch.canceledCount ?? 0 }}</Tag>
            </Space>
          </div>

          <a-table
            :columns="instanceColumns"
            :data-source="batchDetail.instances"
            :pagination="{ pageSize: 10, showSizeChanger: true, showSizeChange: () => undefined }"
            :scroll="{ x: 1090 }"
            row-key="id"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'sequence'">
                <strong>#{{ record.sequence }}</strong>
              </template>
              <template v-else-if="column.key === 'partition'">
                <div class="font-medium">{{ record.partitionValue || record.backfillTime || '-' }}</div>
                <div class="text-xs text-muted-foreground">
                  <span v-if="record.windowStart && record.windowEnd">
                    {{ record.windowStart }} 至 {{ record.windowEnd }}
                  </span>
                  <span v-else-if="record.windowStart">起点：{{ record.windowStart }}</span>
                </div>
              </template>
              <template v-else-if="column.key === 'type'">
                <Tag :color="relatedType(record) === 'dag' ? 'purple' : 'geekblue'">
                  {{ detailRelatedTypeLabel(record) }}
                </Tag>
              </template>
              <template v-else-if="column.key === 'related'">
                <div v-if="record.relatedTask">
                  <div class="font-medium">{{ record.relatedTask.name }}</div>
                  <div class="text-xs text-muted-foreground">{{ record.relatedTask.id }}</div>
                  <div v-if="record.relatedTask.runtimeName" class="text-xs text-muted-foreground">
                    {{ record.relatedTask.runtimeName }}
                  </div>
                </div>
                <span v-else class="text-xs text-muted-foreground">等待创建克隆</span>
              </template>
              <template v-else-if="column.key === 'status'">
                <Tag :color="instanceStatusColor(record.status)">
                  {{ instanceStatusLabel(record.status) }}
                </Tag>
                <div v-if="record.errorSummary" class="mt-1 text-xs text-red-500">
                  {{ record.errorSummary }}
                </div>
              </template>
              <template v-else-if="column.key === 'time'">
                <div class="text-xs">开始：{{ formatDate(record.startedAt) }}</div>
                <div class="text-xs text-muted-foreground">结束：{{ formatDate(record.finishedAt) }}</div>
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

.backfill-panel--preview {
  background: hsl(var(--muted) / 0.16);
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
</style>
