<script lang="ts" setup>
import type {
  BackfillSensor,
  BackfillSensorGranularity,
  BackfillSensorTableDetail,
  BackfillSensorTableSummary,
  BackfillSensorTriggerTarget,
  BackfillSensorUpsertPayload,
} from '#/lakehouse-api';

import { computed, reactive, ref, watch } from 'vue';

import {
  Button,
  Drawer,
  Input,
  InputNumber,
  Select,
  Space,
  Tag,
  message,
} from 'ant-design-vue';

import { api } from '#/lakehouse-api';

const props = defineProps<{
  open: boolean;
  sensor: BackfillSensor | null;
}>();

const emit = defineEmits<{
  close: [];
  saved: [];
}>();

const saving = ref(false);
const loadingTables = ref(false);
const loadingDetail = ref(false);
const loadingTargets = ref(false);
const tables = ref<BackfillSensorTableSummary[]>([]);
const targets = ref<BackfillSensorTriggerTarget[]>([]);
const tableDetail = ref<BackfillSensorTableDetail | null>(null);

const form = reactive({
  name: '',
  tableId: '',
  timeField: '',
  granularity: 'day' as BackfillSensorGranularity,
  rangeType: 'recent_windows' as BackfillSensor['rangeType'],
  recentWindowCount: 3,
  specificTimeValues: [] as string[],
  timeRangeStart: '',
  timeRangeEnd: '',
  triggerType: 'job' as BackfillSensor['triggerType'],
  triggerTargetId: '',
  scanIntervalValue: 1,
  scanIntervalUnit: 'hour' as BackfillSensor['scanIntervalUnit'],
});

const granularityOptions = computed(() => {
  const field = tableDetail.value?.timeFields.find(
    (item) => item.name === form.timeField,
  );
  const supported = field?.supportedGranularities ?? ['month', 'day', 'hour'];
  return supported.map((value) => ({
    label: { day: '按天', hour: '按小时', month: '按月' }[value],
    value,
  }));
});

const timeFieldOptions = computed(
  () =>
    tableDetail.value?.timeFields.map((field) => ({
      label: `${field.name} · ${field.dataType}${field.isPartitionKey ? ' · 分区字段' : ''}`,
      value: field.name,
    })) ?? [],
);

const selectedTable = computed(() =>
  tables.value.find((item) => item.id === form.tableId),
);

async function loadTables(query = '') {
  loadingTables.value = true;
  try {
    const result = await api.getBackfillSensorTables(1, 50, { query });
    tables.value = result.items ?? [];
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '湖仓表加载失败');
  } finally {
    loadingTables.value = false;
  }
}

async function loadDetail(tableId: string) {
  if (!tableId) {
    tableDetail.value = null;
    form.timeField = '';
    return;
  }
  loadingDetail.value = true;
  try {
    tableDetail.value = await api.getBackfillSensorTable(tableId);
    if (!tableDetail.value.timeFields.some((item) => item.name === form.timeField)) {
      form.timeField = tableDetail.value.timeFields[0]?.name ?? '';
    }
    if (
      tableDetail.value.timeFields.length &&
      !timeFieldOptions.value.some((item) => item.value === form.timeField)
    ) {
      form.timeField = tableDetail.value.timeFields[0]!.name;
    }
    const supported = granularityOptions.value.map((item) => item.value);
    if (!supported.includes(form.granularity)) {
      form.granularity = supported[0] ?? 'day';
    }
  } catch (cause) {
    tableDetail.value = null;
    message.error(cause instanceof Error ? cause.message : '湖仓表详情加载失败');
  } finally {
    loadingDetail.value = false;
  }
}

async function loadTargets(query = '') {
  loadingTargets.value = true;
  try {
    const result = await api.getBackfillSensorTriggerTargets(
      form.triggerType,
      1,
      50,
      { query },
    );
    targets.value = result.items ?? [];
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '触发对象加载失败');
  } finally {
    loadingTargets.value = false;
  }
}

function resetForm() {
  Object.assign(form, {
    name: '',
    tableId: '',
    timeField: '',
    granularity: 'day',
    rangeType: 'recent_windows',
    recentWindowCount: 3,
    specificTimeValues: [],
    timeRangeStart: '',
    timeRangeEnd: '',
    triggerType: 'job',
    triggerTargetId: '',
    scanIntervalValue: 1,
    scanIntervalUnit: 'hour',
  });
  tableDetail.value = null;
}

async function initialize() {
  resetForm();
  const sensor = props.sensor;
  if (sensor) {
    Object.assign(form, {
      name: sensor.name,
      tableId: sensor.tableId,
      timeField: sensor.timeField,
      granularity: sensor.granularity,
      rangeType: sensor.rangeType,
      recentWindowCount: sensor.recentWindowCount,
      specificTimeValues: [...(sensor.specificTimeValues ?? [])],
      timeRangeStart: sensor.timeRangeStart ?? '',
      timeRangeEnd: sensor.timeRangeEnd ?? '',
      triggerType: sensor.triggerType,
      triggerTargetId: sensor.triggerTargetId,
      scanIntervalValue: sensor.scanIntervalValue,
      scanIntervalUnit: sensor.scanIntervalUnit,
    });
  }
  await Promise.all([loadTables(), loadTargets(), sensor ? loadDetail(sensor.tableId) : Promise.resolve()]);
}

watch(
  () => props.open,
  (open) => {
    if (open) void initialize();
  },
);

function handleTableChange(value: unknown) {
  const tableId = String(value ?? '');
  form.tableId = tableId;
  form.timeField = '';
  void loadDetail(tableId);
}

function handleTriggerTypeChange(value: unknown) {
  form.triggerType = (value === 'dag' ? 'dag' : 'job');
  form.triggerTargetId = '';
  void loadTargets();
}

function intervalSeconds() {
  const value = Math.max(1, Math.trunc(Number(form.scanIntervalValue) || 1));
  return form.scanIntervalUnit === 'hour'
    ? value * 3600
    : form.scanIntervalUnit === 'day'
      ? value * 86400
      : value * 2592000;
}

async function save() {
  if (!form.name.trim()) {
    message.warning('请填写感知任务名称');
    return;
  }
  if (!form.tableId) {
    message.warning('请选择监控表');
    return;
  }
  if (!form.timeField) {
    message.warning('请选择业务时间字段');
    return;
  }
  if (!form.triggerTargetId) {
    message.warning('请选择触发对象');
    return;
  }
  if (form.rangeType === 'specific_times' && !form.specificTimeValues.length) {
    message.warning('请填写至少一个业务时间值');
    return;
  }
  if (
    form.rangeType === 'time_range' &&
    (!form.timeRangeStart.trim() || !form.timeRangeEnd.trim())
  ) {
    message.warning('请填写起始和结束时间');
    return;
  }
  const payload: BackfillSensorUpsertPayload = {
    granularity: form.granularity,
    name: form.name.trim(),
    rangeType: form.rangeType,
    recentWindowCount: Math.max(1, Math.trunc(Number(form.recentWindowCount) || 1)),
    scanIntervalSeconds: intervalSeconds(),
    scanIntervalUnit: form.scanIntervalUnit,
    scanIntervalValue: Math.max(1, Math.trunc(Number(form.scanIntervalValue) || 1)),
    specificTimeValues: form.specificTimeValues.map((item) => item.trim()).filter(Boolean),
    tableId: form.tableId,
    timeField: form.timeField,
    timeRangeEnd: form.timeRangeEnd.trim(),
    timeRangeStart: form.timeRangeStart.trim(),
    triggerTargetId: form.triggerTargetId,
    triggerType: form.triggerType,
  };
  saving.value = true;
  try {
    if (props.sensor) {
      await api.updateBackfillSensor(props.sensor.id, payload);
      message.success('感知规则已更新');
    } else {
      await api.createBackfillSensor(payload);
      message.success('感知规则已创建');
    }
    emit('saved');
    emit('close');
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '感知规则保存失败');
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <Drawer
    :open="open"
    :title="sensor ? '编辑补数感知规则' : '新建补数感知规则'"
    :width="560"
    destroy-on-close
    @close="emit('close')"
  >
    <div class="space-y-5">
      <div>
        <div class="mb-1 text-sm font-medium">任务名称 <span class="text-red-500">*</span></div>
        <Input v-model:value="form.name" placeholder="例如 collector 历史窗口感知" />
      </div>

      <div>
        <div class="mb-1 text-sm font-medium">监控表 <span class="text-red-500">*</span></div>
        <Select
          v-model:value="form.tableId"
          :loading="loadingTables"
          :options="tables.map((table) => ({ label: `${table.catalog}.${table.database}.${table.table}`, value: table.id }))"
          placeholder="选择湖仓表"
          show-search
          @change="handleTableChange"
          @focus="loadTables()"
        />
        <div v-if="selectedTable" class="mt-2 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <span>{{ selectedTable.catalog }} / {{ selectedTable.database }}</span>
          <Tag v-if="selectedTable.latestWrite">最近写入 {{ selectedTable.latestWrite }}</Tag>
        </div>
      </div>

      <div class="rounded-lg border border-border/70 bg-muted/40 p-3 text-sm">
        <div class="flex items-center justify-between gap-2">
          <span class="text-muted-foreground">表详情</span>
          <Tag v-if="tableDetail">{{ tableDetail.timeFields.length }} 个可选时间字段</Tag>
        </div>
        <div v-if="loadingDetail" class="mt-2 text-xs text-muted-foreground">加载中…</div>
        <template v-else-if="tableDetail">
          <div class="mt-2 text-xs text-muted-foreground">
            分区字段：{{ tableDetail.partitionFields.length ? tableDetail.partitionFields.join(' / ') : '未配置' }}
          </div>
          <div class="mt-1 text-xs text-muted-foreground">
            可选业务时间字段：{{ tableDetail.timeFields.map((item) => item.name).join(' / ') || '未发现' }}
          </div>
        </template>
        <div v-else class="mt-2 text-xs text-muted-foreground">选择表后加载分区键和业务时间字段。</div>
      </div>

      <div class="grid grid-cols-2 gap-3">
        <div>
          <div class="mb-1 text-sm font-medium">业务时间字段 <span class="text-red-500">*</span></div>
          <Select
            v-model:value="form.timeField"
            :disabled="!tableDetail"
            :options="timeFieldOptions"
            placeholder="选择字段"
          />
        </div>
        <div>
          <div class="mb-1 text-sm font-medium">时间颗粒度</div>
          <Select v-model:value="form.granularity" :options="granularityOptions" />
        </div>
      </div>

      <div>
        <div class="mb-1 text-sm font-medium">感知范围</div>
        <div class="flex flex-wrap gap-2">
          <Button
            v-for="option in [
              { label: '最近时间窗口', value: 'recent_windows' },
              { label: '指定业务时间', value: 'specific_times' },
              { label: '时间区间', value: 'time_range' },
            ]"
            :key="option.value"
            :type="form.rangeType === option.value ? 'primary' : 'default'"
            size="small"
            @click="form.rangeType = option.value as BackfillSensor['rangeType']"
          >
            {{ option.label }}
          </Button>
        </div>
      </div>

      <div v-if="form.rangeType === 'recent_windows'">
        <div class="mb-1 text-sm font-medium">最近时间窗口数</div>
        <InputNumber v-model:value="form.recentWindowCount" :max="256" :min="1" class="w-full" />
        <div class="mt-1 text-xs text-muted-foreground">
          默认从上一时间窗口开始向前感知最近 N 个历史时间窗口。
        </div>
      </div>
      <div v-else-if="form.rangeType === 'specific_times'">
        <div class="mb-1 text-sm font-medium">指定业务时间</div>
        <Select
          v-model:value="form.specificTimeValues"
          mode="tags"
          placeholder="输入一个或多个时间值，回车确认"
        />
      </div>
      <div v-else class="grid grid-cols-2 gap-3">
        <div>
          <div class="mb-1 text-sm font-medium">起始时间</div>
          <Input v-model:value="form.timeRangeStart" placeholder="例如 2026-11-01 00:00:00" />
        </div>
        <div>
          <div class="mb-1 text-sm font-medium">结束时间</div>
          <Input v-model:value="form.timeRangeEnd" placeholder="例如 2026-11-10 00:00:00" />
        </div>
      </div>

      <div class="grid grid-cols-2 gap-3">
        <div>
          <div class="mb-1 text-sm font-medium">触发对象类型</div>
          <Select
            v-model:value="form.triggerType"
            :options="[
              { label: '同步任务', value: 'job' },
              { label: 'DAG', value: 'dag' },
            ]"
            @change="handleTriggerTypeChange"
          />
        </div>
        <div>
          <div class="mb-1 text-sm font-medium">触发对象 <span class="text-red-500">*</span></div>
          <Select
            v-model:value="form.triggerTargetId"
            :loading="loadingTargets"
            :options="targets.map((item) => ({ label: item.name, value: item.id }))"
            placeholder="选择触发对象"
            show-search
            @focus="loadTargets()"
          />
        </div>
      </div>

      <div class="grid grid-cols-2 gap-3">
        <div>
          <div class="mb-1 text-sm font-medium">扫描间隔</div>
          <InputNumber v-model:value="form.scanIntervalValue" :min="1" class="w-full" />
        </div>
        <div>
          <div class="mb-1 text-sm font-medium">间隔单位</div>
          <Select
            v-model:value="form.scanIntervalUnit"
            :options="[
              { label: '小时', value: 'hour' },
              { label: '天', value: 'day' },
              { label: '月', value: 'month' },
            ]"
          />
        </div>
      </div>
    </div>

    <template #footer>
      <Space class="flex justify-end">
        <Button @click="emit('close')">取消</Button>
        <Button :loading="saving" type="primary" @click="save">保存</Button>
      </Space>
    </template>
  </Drawer>
</template>
