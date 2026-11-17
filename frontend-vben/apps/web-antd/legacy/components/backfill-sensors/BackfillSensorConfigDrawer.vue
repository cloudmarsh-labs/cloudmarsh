<template>
  <a-drawer
    :open="open"
    :title="drawerTitle"
    width="560"
    destroy-on-close
    @close="$emit('close')"
  >
    <template #footer>
      <a-space>
        <a-button @click="$emit('close')">取消</a-button>
        <a-button type="primary" :loading="saving" :disabled="saveBlocked || !canSave" @click="handleSave">保存</a-button>
      </a-space>
    </template>

    <a-alert v-if="showLoadError" class="sensor-load-alert" :message="loadError" show-icon type="error">
      <template #action>
        <a-button type="link" size="small" @click="$emit('reload-sensor')">重试</a-button>
      </template>
    </a-alert>

    <a-spin :spinning="loading">
      <div :class="['sensor-form-shell', { 'sensor-form-shell--blocked': editDraftUnavailable }]">
        <a-form layout="vertical" :model="draft" @finish="handleSave">
          <a-form-item label="任务名称" required>
            <a-input v-model:value="draft.name" placeholder="例如 collector 历史窗口感知" />
          </a-form-item>

          <a-form-item label="监控表" required>
            <a-select
              v-model:value="draft.tableId"
              show-search
              :filter-option="false"
              :loading="tableOptionsLoading"
              :options="tableOptions"
              placeholder="请选择湖仓表"
              @focus="handleTableFocus"
              @search="handleTableSearch"
              @change="handleTableChange"
            />
            <div v-if="showTablePagination" class="sensor-select-pagination">
              <span>{{ tablePaginationLabel }}</span>
              <a-pagination
                size="small"
                simple
                :current="tableOptionsPage"
                :page-size="tableOptionsPageSize"
                :total="tableOptionsTotal"
                :disabled="tableOptionsLoading"
                @change="handleTablePageChange"
              />
            </div>
            <p v-if="tableOptionsError" class="sensor-field-tip sensor-field-tip--danger">{{ tableOptionsError }}</p>
          </a-form-item>

          <div class="sensor-form-hint">
            <div class="sensor-hint-header">
              <div>
                <span>表详情按需加载</span>
                <strong>{{ selectedTablePath || '尚未选择湖仓表' }}</strong>
              </div>
              <a-tag v-if="selectedTable?.latestWrite" color="default">最近写入 {{ selectedTable.latestWrite }}</a-tag>
            </div>
            <a-spin :spinning="tableDetailLoading">
              <p v-if="tableDetailError" class="sensor-field-tip">{{ tableDetailError }}</p>
              <template v-else-if="selectedTableDetail">
                <p>
                  分区字段：
                  <template v-if="selectedTableDetail.partitionFields.length">
                    {{ selectedTableDetail.partitionFields.join(' / ') }}
                  </template>
                  <template v-else>未配置</template>
                </p>
                <p>
                  可选业务时间字段：
                  {{ selectedTableDetail.timeFields.length ? `${selectedTableDetail.timeFields.length} 个` : '未发现可用于回溯感知的字段' }}
                </p>
              </template>
              <p v-else class="sensor-field-tip">选择表后加载业务时间字段、分区键和可用粒度。</p>
            </a-spin>
          </div>

          <a-form-item label="业务时间字段" required>
            <a-select
              v-model:value="draft.timeField"
              :disabled="tableDetailLoading || !timeFieldOptions.length"
              :options="timeFieldOptions"
              placeholder="请选择业务时间字段"
            />
            <p class="sensor-field-tip">{{ timeFieldHint }}</p>
          </a-form-item>

          <a-form-item label="时间颗粒度" required>
            <div class="sensor-choice-grid">
              <a-button
                v-for="option in granularityOptions"
                :key="option.value"
                class="sensor-choice-button"
                :type="draft.granularity === option.value ? 'primary' : 'default'"
                @click="draft.granularity = option.value"
              >
                {{ option.label }}
              </a-button>
            </div>
            <p class="sensor-field-tip">{{ strategyHint }}</p>
          </a-form-item>

          <a-form-item label="感知范围">
            <div class="sensor-choice-grid">
              <a-button
                v-for="option in rangeTypeOptions"
                :key="option.value"
                class="sensor-choice-button"
                :type="draft.rangeType === option.value ? 'primary' : 'default'"
                @click="draft.rangeType = option.value"
              >
                {{ option.label }}
              </a-button>
            </div>
          </a-form-item>

          <a-form-item v-if="draft.rangeType === 'recent_windows'" label="最近时间窗口">
            <a-input-number
              v-model:value="draft.recentWindowCount"
              :min="1"
              :max="BACKFILL_SENSOR_MAX_WINDOWS"
              :precision="0"
              :step="1"
              class="full-width"
            />
            <p class="sensor-field-tip">默认不包含当前窗口，从上一时间窗口开始向前感知最近 N 个历史时间窗口。</p>
            <p v-if="showRangeValidationMessage" class="sensor-field-tip sensor-field-tip--danger">{{ rangeValidation.message }}</p>
          </a-form-item>

          <a-form-item v-if="draft.rangeType === 'specific_times'" label="指定业务时间">
            <a-select
              v-model:value="draft.specificTimeValues"
              mode="tags"
              class="full-width"
              :token-separators="[',']"
              :open="false"
              :placeholder="`输入一个或多个时间值，例如 ${timeValueExample}`"
            />
            <p class="sensor-field-tip">按回车或英文逗号确认一个时间值。</p>
            <p v-if="showRangeValidationMessage" class="sensor-field-tip sensor-field-tip--danger">{{ rangeValidation.message }}</p>
          </a-form-item>

          <div v-if="draft.rangeType === 'time_range'" class="sensor-date-row">
            <a-form-item label="起始时间">
              <a-input v-model:value="draft.timeRangeStart" :placeholder="timeValueExample" />
            </a-form-item>
            <a-form-item label="结束时间">
              <a-input v-model:value="draft.timeRangeEnd" :placeholder="timeValueExample" />
            </a-form-item>
          </div>
          <p v-if="draft.rangeType === 'time_range'" class="sensor-field-tip">按业务时间区间感知历史提交窗口。</p>
          <p
            v-if="draft.rangeType === 'time_range' && showRangeValidationMessage"
            class="sensor-field-tip sensor-field-tip--danger"
          >
            {{ rangeValidation.message }}
          </p>

          <a-form-item label="触发感知对象">
            <div class="sensor-choice-grid sensor-choice-grid--compact">
              <a-button
                v-for="option in triggerTypeOptions"
                :key="option.value"
                class="sensor-choice-button"
                :type="draft.triggerType === option.value ? 'primary' : 'default'"
                @click="handleTriggerTypeChange(option.value)"
              >
                {{ option.label }}
              </a-button>
            </div>
          </a-form-item>

          <a-form-item label="触发对象" required>
            <a-select
              v-model:value="draft.triggerTargetId"
              :disabled="triggerTargetLoading"
              :loading="triggerTargetLoading"
              option-label-prop="label"
              popup-class-name="sensor-trigger-target-dropdown"
              show-search
              :filter-option="false"
              :placeholder="triggerTargetPlaceholder"
              @focus="handleTriggerTargetFocus"
              @search="handleTriggerTargetSearch"
              @change="handleTriggerTargetChange"
            >
              <a-select-option
                v-for="option in triggerTargetSelectItems"
                :key="`${option.type}:${option.value}`"
                :value="option.value"
                :label="option.label"
              >
                <div class="sensor-trigger-target-option">
                  <span
                    class="sensor-trigger-target-badge"
                    :class="option.type === 'dag' ? 'is-dag' : 'is-job'"
                  >
                    {{ option.type === 'dag' ? 'DAG任务' : '任务' }}
                  </span>
                  <strong>{{ option.name }}</strong>
                  <span class="sensor-trigger-target-id">{{ option.identifier }}</span>
                </div>
              </a-select-option>
            </a-select>
            <div v-if="showTriggerTargetPagination" class="sensor-select-pagination">
              <span>{{ triggerPaginationLabel }}</span>
              <a-pagination
                size="small"
                simple
                :current="triggerTargetPage"
                :page-size="triggerTargetPageSize"
                :total="triggerTargetTotal"
                :disabled="triggerTargetLoading"
                @change="handleTriggerTargetPageChange"
              />
            </div>
            <p v-if="triggerTargetError" class="sensor-field-tip sensor-field-tip--danger">{{ triggerTargetError }}</p>
          </a-form-item>

          <a-form-item label="感知频率">
            <a-space-compact class="sensor-interval-row">
              <a-input-number
                v-model:value="draft.scanIntervalValue"
                :min="1"
                :precision="0"
                :step="1"
                class="sensor-interval-input"
              />
              <a-select
                v-model:value="draft.scanIntervalUnit"
                class="sensor-interval-unit"
                :options="intervalUnitOptions"
              />
            </a-space-compact>
          </a-form-item>

          <div class="sensor-preview">
            <strong>生效预览</strong>
            <code>table={{ selectedTablePath || '-' }}</code>
            <code>time_field={{ draft.timeField || 'biz_time' }} · {{ granularityLevelLabel(draft.granularity) }}</code>
            <code>range={{ draftRangeSummary }}</code>
            <code>schedule={{ scanIntervalLabel(draft.scanIntervalValue, draft.scanIntervalUnit) }}</code>
            <code>target={{ draft.triggerType === 'dag' ? 'dag' : 'job' }}:{{ draft.triggerTargetName || draft.triggerTargetId || '-' }}</code>
            <code>match={{ strategyLabel(resolvedStrategy) }}</code>
          </div>

          <div class="sensor-runtime-variables">
            <div class="sensor-runtime-variable-title">
              <strong>任务 SQL 可用变量</strong>
              <span>触发任务或 DAG 时自动渲染到运行产物</span>
            </div>
            <dl>
              <template v-for="variable in runtimeVariables" :key="variable.name">
                <dt>
                  <code>{{ variable.syntax }}</code>
                  <span>{{ variable.example }}</span>
                </dt>
                <dd>{{ variable.description }}</dd>
              </template>
            </dl>
          </div>
          <p v-if="selectedTableDetailIsFallback" class="sensor-field-tip sensor-field-tip--warning">
            当前只拿到了兜底表结构信息，无法确认这张表是否支持可靠的增量时间感知，请等待权威元数据接口恢复后再保存。
          </p>
        </a-form>
      </div>
    </a-spin>
  </a-drawer>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import type { SelectProps } from 'ant-design-vue'
import { api } from '../../api/client'
import { BACKFILL_SENSOR_MAX_WINDOWS } from '../../types/backfill-sensors'
import type {
  BackfillSensor,
  BackfillSensorDraft,
  BackfillSensorGranularity,
  BackfillSensorIntervalUnit,
  BackfillSensorRangeType,
  BackfillSensorSummary,
  BackfillSensorStrategy,
  BackfillSensorTableDetail,
  BackfillSensorTableFieldOption,
  BackfillSensorTableSummary,
  BackfillSensorTriggerTarget,
  BackfillSensorTriggerType
} from '../../types/backfill-sensors'
import {
  backfillSensorIntervalLabel,
  backfillSensorIntervalSeconds,
  backfillSensorGranularityLabel,
  backfillSensorGranularityLevelLabel,
  backfillSensorStrategyLabel,
  buildBackfillSensorRangeSummary,
  deriveBackfillSensorInterval
} from './backfillSensorPresentation'
import {
  isPagedEndpointMissing,
  listBackfillSensorTablesPage,
  listBackfillSensorTriggerTargetsPage,
  listFallbackBackfillTriggerTargetsPage,
  type BackfillPagedResult
} from './backfillSensorPagedApi'
import {
  type BackfillTriggerTargetOption,
  buildFallbackDetail,
  formatPaginationLabel,
  mergeSelectedFirst,
  normalizeRecentWindowCount,
  tableOptionsCacheKey,
  timeFieldOptionLabel,
  toTriggerTargetOption,
  triggerTargetCacheKey,
  triggerTargetLookupKey,
  uniqueGranularities
} from './backfillSensorConfigSupport'
import { validateBackfillSensorRange } from './backfillSensorRangeValidation'

type SensorRecordLike = BackfillSensor
type SensorSummaryLike = BackfillSensorSummary
type SensorSource = SensorRecordLike | SensorSummaryLike
type TableSummary = BackfillSensorTableSummary
type TimeFieldOption = BackfillSensorTableFieldOption
type TableDetail = BackfillSensorTableDetail & { fallback?: boolean }
type TriggerTargetOption = BackfillTriggerTargetOption

type CachedPage<T> = BackfillPagedResult<T>

type SensorDraftPayload = Omit<
  BackfillSensorDraft,
  'timeField' | 'granularity' | 'recentWindowCount' | 'specificTimeValues' | 'timeRangeStart' | 'timeRangeEnd'
> & {
  timeField: string
  granularity: BackfillSensorGranularity
  recentWindowCount: number
  specificTimeValues: string[]
  timeRangeStart: string
  timeRangeEnd: string
  strategy: BackfillSensorStrategy
  isTimePartitionKey: boolean
  partitionTransform: string
}

interface RangeTypeOption {
  label: string
  value: BackfillSensorRangeType
}

interface TriggerTypeOption {
  label: string
  value: BackfillSensorTriggerType
}

interface GranularityOption {
  label: string
  value: BackfillSensorGranularity
}

interface IntervalUnitOption {
  label: string
  value: BackfillSensorIntervalUnit
}

const props = defineProps<{
  open: boolean
  sensor?: SensorRecordLike | null
  sensorSummary?: SensorSummaryLike | null
  loading?: boolean
  loadError?: string
  saving?: boolean
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'reload-sensor'): void
  (event: 'save', draft: SensorDraftPayload): void
}>()

const rangeTypeOptions: RangeTypeOption[] = [
  { label: '最近窗口', value: 'recent_windows' },
  { label: '指定时间', value: 'specific_times' },
  { label: '时间范围', value: 'time_range' }
]

const triggerTypeOptions: TriggerTypeOption[] = [
  { label: '任务', value: 'job' },
  { label: 'DAG任务', value: 'dag' }
]

const granularityChoiceOptions: GranularityOption[] = [
  { label: '月', value: 'month' },
  { label: '天', value: 'day' },
  { label: '小时', value: 'hour' }
]

const intervalUnitOptions: IntervalUnitOption[] = [
  { label: '小时', value: 'hour' },
  { label: '天', value: 'day' },
  { label: '月', value: 'month' }
]

const runtimeVariables = [
  {
    name: 'backfill_time',
    syntax: '${backfill_time}',
    example: '2026-07-07 10:00:00',
    description: '本次命中的历史业务时间窗口'
  },
  {
    name: 'latest_time',
    syntax: '${latest_time}',
    example: '2026-07-07 15:32:18',
    description: '本轮扫描冻结的当前最新时间'
  },
  {
    name: 'last_fill_time',
    syntax: '${last_fill_time}',
    example: '2026-07-07 09:00:00',
    description: '上一次已回补完成的时间水位'
  }
]

const draft = reactive<SensorDraftPayload>({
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
  triggerTargetName: '',
  scanIntervalValue: 1,
  scanIntervalUnit: 'hour',
  scanIntervalSeconds: 3600,
  strategy: 'data_files',
  isTimePartitionKey: false,
  partitionTransform: ''
})

const tableDetailCache = ref<Record<string, TableDetail>>({})
const tableLookup = ref<Record<string, TableSummary>>({})
const tableOptionsCache = ref<Record<string, CachedPage<TableSummary>>>({})
const tableOptionsItems = ref<TableSummary[]>([])
const tableOptionsHydrated = ref(false)
const tableOptionsLoading = ref(false)
const tableOptionsError = ref('')
const tableOptionsQuery = ref('')
const tableOptionsPage = ref(1)
const tableOptionsPageSize = ref(20)
const tableOptionsTotal = ref(0)
const tableDetailLoading = ref(false)
const tableDetailError = ref('')
const triggerTargetOptionsCache = ref<Record<string, CachedPage<TriggerTargetOption>>>({})
const triggerTargetLoading = ref(false)
const triggerTargetError = ref('')
const triggerTargetItems = ref<TriggerTargetOption[]>([])
const triggerTargetHydrated = ref(false)
const triggerTargetLookup = ref<Record<string, TriggerTargetOption>>({})
const triggerTargetQuery = ref('')
const triggerTargetPage = ref(1)
const triggerTargetPageSize = ref(20)
const triggerTargetTotal = ref(0)
let tableOptionsLoadId = 0
let triggerTargetLoadId = 0
let tableDetailLoadId = 0
let resetId = 0
let tableSearchTimer: ReturnType<typeof window.setTimeout> | undefined
let triggerSearchTimer: ReturnType<typeof window.setTimeout> | undefined

const sensorSource = computed<SensorSource | null>(() => props.sensor ?? props.sensorSummary ?? null)
const isEditMode = computed(() => Boolean(sensorSource.value))
const drawerTitle = computed(() => isEditMode.value ? '编辑感知任务' : '新建感知任务')
const showLoadError = computed(() => Boolean(isEditMode.value && props.loadError?.trim()))
const editDraftUnavailable = computed(() => Boolean(isEditMode.value && (!props.sensor || props.loadError?.trim())))
const saveBlocked = computed(() => Boolean(props.loading || editDraftUnavailable.value))
const tableSelectItems = computed(() => mergeSelectedFirst(selectedTable.value, tableOptionsItems.value))
const tableOptions = computed<NonNullable<SelectProps['options']>>(() =>
  tableSelectItems.value.map((table) => ({
    label: `${table.catalog}.${table.database}.${table.table}`,
    value: table.id
  }))
)
const selectedTable = computed(() => tableLookup.value[draft.tableId] ?? null)
const selectedTablePath = computed(() => {
  if (!selectedTable.value) return ''
  return `${selectedTable.value.catalog}.${selectedTable.value.database}.${selectedTable.value.table}`
})
const selectedTableDetail = computed(() => tableDetailCache.value[draft.tableId] ?? null)
const selectedTableDetailIsFallback = computed(() => Boolean(selectedTableDetail.value?.fallback))
const selectedTimeField = computed(() =>
  selectedTableDetail.value?.timeFields.find((field) => field.name === draft.timeField) ?? null
)
const timeFieldOptions = computed<NonNullable<SelectProps['options']>>(() =>
  (selectedTableDetail.value?.timeFields ?? []).map((field) => ({
    label: timeFieldOptionLabel(field, selectedTableDetailIsFallback.value),
    value: field.name
  }))
)
const selectedTriggerTarget = computed(() => {
  if (!draft.triggerTargetId) {
    return null
  }
  return triggerTargetLookup.value[triggerTargetLookupKey(draft.triggerType, draft.triggerTargetId)] ?? null
})
const triggerTargetSelectItems = computed(() => mergeSelectedFirst(selectedTriggerTarget.value, triggerTargetItems.value))
const granularityOptions = computed(() => {
  const supported = exactGranularitiesForField(selectedTimeField.value)
  return granularityChoiceOptions.filter((option) => supported.includes(option.value))
})
const selectedGranularityHasExactStrategy = computed(() =>
  granularityOptions.value.some((option) => option.value === draft.granularity)
)
const resolvedStrategy = computed<BackfillSensorStrategy>(() => {
  const field = selectedTimeField.value
  if (!field) return 'data_files'
  if (field.dataFileStrategyGranularities?.includes(draft.granularity)) {
    return 'data_files'
  }
  if (field.partitionStrategyGranularities.includes(draft.granularity)) {
    return 'partition'
  }
  return 'data_files'
})
const timeValueExample = computed(() => {
  if (draft.granularity === 'month') return '2026-06'
  if (draft.granularity === 'hour') return '2026-06-27 13:00:00'
  return '2026-06-27'
})
const draftRangeSummary = computed(() => buildBackfillSensorRangeSummary({
  rangeType: draft.rangeType,
  granularity: draft.granularity,
  recentWindowCount: draft.recentWindowCount,
  specificTimeValues: draft.specificTimeValues,
  timeRangeStart: draft.timeRangeStart,
  timeRangeEnd: draft.timeRangeEnd
}))
const rangeValidation = computed(() => validateBackfillSensorRange(draft, draft.granularity))
const showRangeValidationMessage = computed(() => {
  if (rangeValidation.value.valid) {
    return false
  }
  if (draft.rangeType === 'recent_windows') {
    return draft.recentWindowCount !== undefined && draft.recentWindowCount !== null
  }
  if (draft.rangeType === 'specific_times') {
    return draft.specificTimeValues.some((item) => item.trim())
  }
  return Boolean(draft.timeRangeStart.trim() || draft.timeRangeEnd.trim())
})
const timeFieldHint = computed(() => {
  const field = selectedTimeField.value
  if (!field) {
    return selectedTableDetail.value ? '请选择一个可以表达业务时间的字段。' : '先选择湖仓表，再加载字段信息。'
  }
  const exact = exactGranularitiesForField(field)
  if (!exact.length) {
    return `${field.dataType}，当前不能稳定做时间增量感知。`
  }
  const supported = exact.map((value) => granularityLabel(value)).join(' / ')
  return `${field.dataType}，可稳定感知 ${supported} 粒度。`
})
const strategyHint = computed(() => {
  if (selectedTableDetailIsFallback.value) {
    return '当前字段信息来自兜底元数据，仅用于查看，不作为可保存的可靠配置依据。'
  }
  const detail = selectedTableDetail.value
  const field = selectedTimeField.value
  if (!field) {
    return '业务时间字段和粒度决定回溯感知的时间桶。'
  }
  if (!selectedGranularityHasExactStrategy.value) {
    return detail?.dataFileStrategyReason?.trim() || '当前字段和粒度组合无法稳定读取增量业务时间，请改用分区键字段或支持增量读取的表。'
  }
  if (resolvedStrategy.value === 'partition') {
    const transform = field.partitionTransform ? `（${field.partitionTransform}）` : ''
    return `当前会按分区提交感知，字段 ${field.name} 是分区键${transform}。`
  }
  const format = detail?.defaultDataFileFormat?.trim() || 'PARQUET'
  return `当前会按增量 data file 精确读取业务时间列，表默认文件格式为 ${format}。`
})
const showTablePagination = computed(() => (
  tableOptionsLoading.value
  || tableOptionsTotal.value > tableOptionsPageSize.value
  || Boolean(tableOptionsQuery.value.trim())
))
const tablePaginationLabel = computed(() => formatPaginationLabel(tableOptionsPage.value, tableOptionsPageSize.value, tableOptionsTotal.value, '张表'))
const triggerTargetPlaceholder = computed(() => (
  triggerTargetLoading.value
    ? `正在加载${draft.triggerType === 'dag' ? 'DAG任务' : '任务'}列表`
    : `请选择${draft.triggerType === 'dag' ? 'DAG任务' : '任务'}`
))
const showTriggerTargetPagination = computed(() => (
  triggerTargetLoading.value
  || triggerTargetTotal.value > triggerTargetPageSize.value
  || Boolean(triggerTargetQuery.value.trim())
))
const triggerPaginationLabel = computed(() => (
  formatPaginationLabel(triggerTargetPage.value, triggerTargetPageSize.value, triggerTargetTotal.value, draft.triggerType === 'dag' ? '个 DAG' : '个任务')
))
const canSave = computed(() => (
  Boolean(
    !editDraftUnavailable.value
    && draft.name.trim()
    && draft.tableId
    && selectedTableDetail.value
    && !selectedTableDetailIsFallback.value
    && selectedTimeField.value
    && selectedGranularityHasExactStrategy.value
    && draft.triggerTargetId
    && rangeValidation.value.valid
  )
))

watch(
  () => props.open,
  (open) => {
    if (open) {
      void resetDraft()
      return
    }
    clearSearchTimers()
  },
  { immediate: true }
)

watch(
  [() => props.sensor, () => props.sensorSummary],
  ([sensor, summary], [previousSensor, previousSummary]) => {
    if (!props.open || (sensor === previousSensor && summary === previousSummary)) {
      return
    }
    void resetDraft()
  }
)

watch(
  () => draft.timeField,
  () => {
    syncGranularityToField()
  }
)

watch(
  () => draft.granularity,
  () => {
    applyResolvedStrategy()
  }
)

async function resetDraft() {
  const currentResetId = ++resetId
  const sensor = sensorSource.value
  const detailedSensor = isFullSensor(sensor) ? sensor : null
  const sourceIntervalSeconds = sensor?.scanIntervalSeconds ?? detailedSensor?.scanIntervalSeconds ?? 3600
  const derivedInterval = deriveBackfillSensorInterval(sourceIntervalSeconds)
  clearSearchTimers()
  Object.assign(draft, {
    id: sensor?.id,
    name: sensor?.name ?? '',
    tableId: sensor?.tableId ?? '',
    timeField: sensor?.timeField ?? '',
    granularity: sensor?.granularity ?? 'day',
    rangeType: normalizeRangeType(detailedSensor?.rangeType),
    recentWindowCount: detailedSensor?.recentWindowCount ?? 3,
    specificTimeValues: [...(detailedSensor?.specificTimeValues ?? [])],
    timeRangeStart: detailedSensor?.timeRangeStart ?? '',
    timeRangeEnd: detailedSensor?.timeRangeEnd ?? '',
    triggerType: sensor?.triggerType ?? 'job',
    triggerTargetId: sensor?.triggerTargetId ?? '',
    triggerTargetName: sensor?.triggerTargetName ?? '',
    scanIntervalValue: sensor?.scanIntervalValue ?? detailedSensor?.scanIntervalValue ?? derivedInterval.value,
    scanIntervalUnit: sensor?.scanIntervalUnit ?? detailedSensor?.scanIntervalUnit ?? derivedInterval.unit,
    scanIntervalSeconds: sourceIntervalSeconds,
    strategy: detailedSensor?.strategy ?? 'data_files',
    isTimePartitionKey: detailedSensor?.isTimePartitionKey ?? false,
    partitionTransform: detailedSensor?.partitionTransform ?? ''
  })
  tableOptionsHydrated.value = false
  tableOptionsQuery.value = ''
  tableOptionsPage.value = 1
  tableOptionsTotal.value = 0
  tableOptionsError.value = ''
  tableOptionsItems.value = []
  triggerTargetHydrated.value = false
  triggerTargetQuery.value = ''
  triggerTargetPage.value = 1
  triggerTargetTotal.value = 0
  triggerTargetError.value = ''
  triggerTargetItems.value = []
  tableDetailError.value = ''

  const seededTable = summarizeSensorTable(sensor)
  if (seededTable) {
    rememberTables([seededTable])
    tableOptionsItems.value = [seededTable]
  }
  if (draft.triggerTargetId) {
    rememberTriggerTargets(draft.triggerType, [{
      value: draft.triggerTargetId,
      label: draft.triggerTargetName || draft.triggerTargetId,
      type: draft.triggerType,
      name: draft.triggerTargetName || draft.triggerTargetId,
      identifier: draft.triggerTargetId
    }])
  }

  if (!draft.tableId) {
    return
  }

  await ensureTableDetail(draft.tableId)
  if (currentResetId !== resetId) return

  syncTimeFieldToDetail(sensor?.timeField, sensor?.granularity, true)
  applyResolvedStrategy()
  if (!draft.name.trim() && selectedTable.value) {
    draft.name = `${selectedTable.value.table} 历史窗口感知`
  }
}

async function handleTableChange() {
  if (selectedTable.value && !draft.name.trim()) {
    draft.name = `${selectedTable.value.table} 历史窗口感知`
  }
  await ensureTableDetail(draft.tableId)
  syncTimeFieldToDetail('', draft.granularity, false)
  applyResolvedStrategy()
}

function handleTriggerTypeChange(nextType: BackfillSensorTriggerType) {
  if (draft.triggerType === nextType) return
  draft.triggerType = nextType
  triggerTargetHydrated.value = false
  triggerTargetQuery.value = ''
  triggerTargetPage.value = 1
  triggerTargetTotal.value = 0
  triggerTargetItems.value = []
  triggerTargetError.value = ''
  draft.triggerTargetId = ''
  draft.triggerTargetName = ''
  void loadTriggerTargetOptions(nextType, {
    page: 1,
    query: ''
  })
}

function handleTriggerTargetChange(value: string) {
  draft.triggerTargetId = value
  const option = selectedTriggerTarget.value ?? triggerTargetSelectItems.value.find((item) => item.value === value)
  draft.triggerTargetName = String(option?.label ?? value)
}

function handleTableFocus() {
  if (!tableOptionsHydrated.value && !tableOptionsLoading.value) {
    void loadTableOptions({ page: 1, query: tableOptionsQuery.value })
  }
}

function handleTableSearch(value: string) {
  tableOptionsQuery.value = value
  if (tableSearchTimer) {
    window.clearTimeout(tableSearchTimer)
  }
  tableSearchTimer = window.setTimeout(() => {
    void loadTableOptions({ page: 1, query: value })
  }, 180)
}

function handleTablePageChange(nextPage: number) {
  void loadTableOptions({ page: nextPage, query: tableOptionsQuery.value })
}

function handleTriggerTargetFocus() {
  if (!triggerTargetHydrated.value && !triggerTargetLoading.value) {
    void loadTriggerTargetOptions(draft.triggerType, {
      keepSelection: Boolean(draft.triggerTargetId),
      page: 1,
      query: triggerTargetQuery.value
    })
  }
}

function handleTriggerTargetSearch(value: string) {
  triggerTargetQuery.value = value
  if (triggerSearchTimer) {
    window.clearTimeout(triggerSearchTimer)
  }
  triggerSearchTimer = window.setTimeout(() => {
    void loadTriggerTargetOptions(draft.triggerType, {
      keepSelection: Boolean(draft.triggerTargetId),
      page: 1,
      query: value
    })
  }, 180)
}

function handleTriggerTargetPageChange(nextPage: number) {
  void loadTriggerTargetOptions(draft.triggerType, {
    keepSelection: Boolean(draft.triggerTargetId),
    page: nextPage,
    query: triggerTargetQuery.value
  })
}

function handleSave() {
  if (!canSave.value) return
  applyResolvedStrategy()
  const scanIntervalValue = Math.max(1, Math.trunc(Number(draft.scanIntervalValue) || 1))
  const scanIntervalUnit = draft.scanIntervalUnit
  emit('save', {
    ...draft,
    name: draft.name.trim(),
    timeField: draft.timeField.trim(),
    recentWindowCount: normalizeRecentWindowCount(draft.recentWindowCount, BACKFILL_SENSOR_MAX_WINDOWS),
    specificTimeValues: rangeValidation.value.normalizedSpecificTimeValues,
    timeRangeStart: draft.timeRangeStart.trim(),
    timeRangeEnd: draft.timeRangeEnd.trim(),
    scanIntervalValue,
    scanIntervalUnit,
    scanIntervalSeconds: backfillSensorIntervalSeconds(scanIntervalValue, scanIntervalUnit)
  })
}

async function loadTableOptions(options: { page?: number; query?: string } = {}) {
  const nextPage = options.page ?? tableOptionsPage.value
  const nextQuery = options.query ?? tableOptionsQuery.value
  const cacheKey = tableOptionsCacheKey(nextPage, nextQuery)
  const currentLoadId = ++tableOptionsLoadId
  tableOptionsError.value = ''
  tableOptionsQuery.value = nextQuery

  const cached = tableOptionsCache.value[cacheKey]
  if (cached) {
    tableOptionsLoading.value = false
    applyTableOptionsPage(cached)
    return
  }

  tableOptionsLoading.value = true

  try {
    const result = await listBackfillSensorTablesPage(nextPage, tableOptionsPageSize.value, {
      query: nextQuery
    })
    if (currentLoadId !== tableOptionsLoadId) return
    tableOptionsCache.value = {
      ...tableOptionsCache.value,
      [cacheKey]: result
    }
    applyTableOptionsPage(result)
  } catch (error) {
    if (currentLoadId !== tableOptionsLoadId) return
    tableOptionsError.value = error instanceof Error ? error.message : '湖仓表加载失败'
    if (!tableOptionsItems.value.length && selectedTable.value) {
      tableOptionsItems.value = [selectedTable.value]
    }
  } finally {
    if (currentLoadId === tableOptionsLoadId) {
      tableOptionsLoading.value = false
    }
  }
}

async function ensureTableDetail(tableId: string, force = false) {
  if (!tableId) {
    tableDetailError.value = ''
    return
  }
  const cachedDetail = tableDetailCache.value[tableId]
  if (!force && cachedDetail) {
    tableDetailError.value = ''
    if (cachedDetail.fallback) {
      void ensureTableDetail(tableId, true)
    }
    return
  }

  const currentLoadId = ++tableDetailLoadId
  tableDetailLoading.value = true
  tableDetailError.value = ''

  try {
    const table = tableLookup.value[tableId] ?? summarizeSensorTable(sensorSource.value, tableId)
    const detail = await loadTableDetail(table ?? {
      id: tableId,
      catalog: '',
      database: '',
      table: ''
    })
    if (currentLoadId !== tableDetailLoadId) return
    rememberTables([{
      id: detail.id,
      catalog: detail.catalog,
      database: detail.database,
      table: detail.table
    }])
    tableDetailCache.value = {
      ...tableDetailCache.value,
      [tableId]: detail
    }
  } catch (error) {
    if (currentLoadId !== tableDetailLoadId) return
    tableDetailError.value = error instanceof Error ? error.message : '表详情加载失败'
  } finally {
    if (currentLoadId === tableDetailLoadId) {
      tableDetailLoading.value = false
    }
  }
}

async function loadTableDetail(table: TableSummary): Promise<TableDetail> {
  try {
    return await api.getBackfillSensorTable(table.id)
  } catch (error) {
    const status = typeof error === 'object' && error !== null ? Number((error as { status?: unknown }).status ?? 0) : 0
    if (status !== 404) {
      throw (error instanceof Error ? error : new Error('表详情加载失败'))
    }
    if (!table.id || (!table.catalog && !table.database && !table.table)) {
      throw (error instanceof Error ? error : new Error('表详情加载失败'))
    }
    return buildFallbackDetail(table)
  }
}

async function loadTriggerTargetOptions(
  type: BackfillSensorTriggerType,
  options: { keepSelection?: boolean; page?: number; query?: string } = {}
) {
  const keepSelection = Boolean(options.keepSelection)
  const nextPage = options.page ?? triggerTargetPage.value
  const nextQuery = options.query ?? triggerTargetQuery.value
  const cacheKey = triggerTargetCacheKey(type, nextPage, nextQuery)
  const currentLoadId = ++triggerTargetLoadId
  triggerTargetError.value = ''
  triggerTargetQuery.value = nextQuery
  if (!keepSelection) {
    draft.triggerTargetId = ''
    draft.triggerTargetName = ''
  }

  const cached = triggerTargetOptionsCache.value[cacheKey]
  if (cached) {
    triggerTargetLoading.value = false
    applyTriggerTargetPage(type, cached, keepSelection)
    return
  }

  triggerTargetLoading.value = true

  try {
    let result: BackfillPagedResult<BackfillSensorTriggerTarget>
    try {
      result = await listBackfillSensorTriggerTargetsPage(type, nextPage, triggerTargetPageSize.value, {
        query: nextQuery
      })
    } catch (error) {
      if (!isPagedEndpointMissing(error)) {
        throw error
      }
      result = await listFallbackBackfillTriggerTargetsPage(type, nextPage, triggerTargetPageSize.value, {
        query: nextQuery
      })
    }

    if (currentLoadId !== triggerTargetLoadId) return
    const nextOptions: CachedPage<TriggerTargetOption> = {
      items: result.items.map((item) => toTriggerTargetOption(type, item)).filter((item) => item.label && item.value),
      total: result.total,
      page: result.page,
      pageSize: result.pageSize
    }
    triggerTargetOptionsCache.value = {
      ...triggerTargetOptionsCache.value,
      [cacheKey]: nextOptions
    }
    applyTriggerTargetPage(type, nextOptions, keepSelection)
  } catch (error) {
    if (currentLoadId !== triggerTargetLoadId) return
    triggerTargetError.value = error instanceof Error ? error.message : '触发对象加载失败'
    if (!triggerTargetItems.value.length && selectedTriggerTarget.value) {
      triggerTargetItems.value = [selectedTriggerTarget.value]
    }
  } finally {
    if (currentLoadId === triggerTargetLoadId) {
      triggerTargetLoading.value = false
    }
  }
}

function syncTimeFieldToDetail(
  preferredField = draft.timeField,
  preferredGranularity = draft.granularity,
  preserveExistingOnFallback = false
) {
  const detail = selectedTableDetail.value
  if (!detail) {
    if (!preserveExistingOnFallback) {
      draft.timeField = ''
    }
    return
  }

  if (detail.fallback) {
    if (!preserveExistingOnFallback) {
      draft.timeField = ''
    } else if (preferredField?.trim()) {
      draft.timeField = preferredField.trim()
      draft.granularity = preferredGranularity
    }
    return
  }

  const preferred = detail.timeFields.find((field) => field.name === preferredField)
  const resolved = preferred ?? detail.timeFields[0] ?? null
  draft.timeField = resolved?.name ?? ''

  const supported = exactGranularitiesForField(resolved)
  draft.granularity = supported.includes(preferredGranularity) ? preferredGranularity : supported[0] ?? 'day'
}

function syncGranularityToField() {
  const supported = exactGranularitiesForField(selectedTimeField.value)
  if (!supported.length) {
    draft.granularity = 'day'
    return
  }
  if (!supported.includes(draft.granularity)) {
    draft.granularity = supported[0]
  }
}

function syncTriggerSelection(keepSelection = false) {
  const matched = selectedTriggerTarget.value
  if (!keepSelection || !draft.triggerTargetId || !matched) {
    draft.triggerTargetId = ''
    draft.triggerTargetName = ''
    return
  }
  draft.triggerTargetName = String(matched.label ?? draft.triggerTargetName)
}

function normalizeRangeType(rangeType?: BackfillSensorRangeType) {
  return rangeType ?? 'recent_windows'
}

function applyResolvedStrategy() {
  const field = selectedTimeField.value
  draft.strategy = resolvedStrategy.value
  draft.isTimePartitionKey = Boolean(field?.isPartitionKey)
  draft.partitionTransform = field?.partitionTransform ?? ''
}

function exactGranularitiesForField(field?: TimeFieldOption | null) {
  if (!field) {
    return [] as BackfillSensorGranularity[]
  }
  return uniqueGranularities([
    ...(field.partitionStrategyGranularities ?? []),
    ...(field.dataFileStrategyGranularities ?? [])
  ])
}

function granularityLabel(value: BackfillSensorGranularity) {
 return backfillSensorGranularityLabel(value)
}

function granularityLevelLabel(value: BackfillSensorGranularity) {
  return backfillSensorGranularityLevelLabel(value)
}

function strategyLabel(value: BackfillSensorStrategy) {
  return backfillSensorStrategyLabel(value)
}

function scanIntervalLabel(value: number, unit: BackfillSensorIntervalUnit) {
  return backfillSensorIntervalLabel(value, unit)
}

function applyTableOptionsPage(result: CachedPage<TableSummary>) {
  rememberTables(result.items)
  tableOptionsItems.value = result.items
  tableOptionsTotal.value = result.total
  tableOptionsPage.value = result.page
  tableOptionsPageSize.value = result.pageSize
  tableOptionsHydrated.value = true
}

function applyTriggerTargetPage(
  type: BackfillSensorTriggerType,
  result: CachedPage<TriggerTargetOption>,
  keepSelection = false
) {
  rememberTriggerTargets(type, result.items)
  triggerTargetItems.value = result.items
  triggerTargetTotal.value = result.total
  triggerTargetPage.value = result.page
  triggerTargetPageSize.value = result.pageSize
  triggerTargetHydrated.value = true
  syncTriggerSelection(keepSelection)
}

function rememberTables(items: TableSummary[]) {
  if (!items.length) {
    return
  }
  tableLookup.value = items.reduce<Record<string, TableSummary>>((accumulator, item) => {
    if (item.id) {
      accumulator[item.id] = item
    }
    return accumulator
  }, { ...tableLookup.value })
}

function rememberTriggerTargets(type: BackfillSensorTriggerType, items: TriggerTargetOption[]) {
  if (!items.length) {
    return
  }
  triggerTargetLookup.value = items.reduce<Record<string, TriggerTargetOption>>((accumulator, item) => {
    if (item.value) {
      accumulator[triggerTargetLookupKey(type, item.value)] = item
    }
    return accumulator
  }, { ...triggerTargetLookup.value })
}

function isFullSensor(sensor: SensorSource | null | undefined): sensor is SensorRecordLike {
  return Boolean(sensor && 'createdAt' in sensor)
}

function summarizeSensorTable(sensor?: SensorSource | null, tableID = sensor?.tableId ?? '') {
  if (!sensor || !tableID) {
    return null
  }
  return {
    id: tableID,
    catalog: sensor.catalog,
    database: sensor.database,
    table: sensor.table
  } satisfies TableSummary
}

function clearSearchTimers() {
  if (tableSearchTimer) {
    window.clearTimeout(tableSearchTimer)
    tableSearchTimer = undefined
  }
  if (triggerSearchTimer) {
    window.clearTimeout(triggerSearchTimer)
    triggerSearchTimer = undefined
  }
}

onBeforeUnmount(() => {
  clearSearchTimers()
})
</script>

<style scoped>
.sensor-load-alert {
  margin-bottom: 16px;
}

.sensor-form-shell--blocked {
  pointer-events: none;
  opacity: 0.72;
}

.sensor-form-hint,
.sensor-preview,
.sensor-runtime-variables {
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  background: #f8fafc;
  padding: 10px 12px;
}

.sensor-form-hint {
  margin-bottom: 18px;
}

.sensor-hint-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.sensor-field-tip {
  margin: 6px 0 0;
  color: #64748b;
  font-size: 12px;
}

.sensor-field-tip--danger {
  color: #b91c1c;
}

.sensor-field-tip--warning {
  color: #b45309;
}

.sensor-select-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 8px;
}

.sensor-select-pagination span {
  color: #64748b;
  font-size: 12px;
}

.sensor-form-hint span,
.sensor-preview strong {
  display: block;
  color: #64748b;
  font-size: 12px;
}

.sensor-form-hint strong {
  display: block;
  margin-top: 4px;
  color: #0f172a;
}

.sensor-form-hint p {
  margin: 6px 0 0;
  color: #64748b;
  font-size: 12px;
}

.sensor-choice-grid {
  display: grid;
  gap: 8px;
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.sensor-choice-grid--compact {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.sensor-choice-button {
  width: 100%;
  height: 38px;
}

.sensor-date-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.full-width {
  width: 100%;
}

.sensor-interval-row {
  width: 100%;
}

.sensor-interval-input {
  width: calc(100% - 112px);
}

.sensor-interval-unit {
  width: 112px;
}

.sensor-preview {
  display: grid;
  gap: 6px;
  margin-top: 4px;
}

.sensor-preview code {
  color: #334155;
  font-size: 12px;
  white-space: normal;
  word-break: break-all;
}

.sensor-runtime-variables {
  display: grid;
  gap: 10px;
  margin-top: 10px;
}

.sensor-runtime-variable-title {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.sensor-runtime-variable-title strong {
  color: #0f172a;
  font-size: 13px;
}

.sensor-runtime-variable-title span {
  color: #64748b;
  font-size: 12px;
  text-align: right;
}

.sensor-runtime-variables dl {
  display: grid;
  gap: 8px;
  margin: 0;
}

.sensor-runtime-variables dt {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-width: 0;
}

.sensor-runtime-variables dt code {
  color: #1d4ed8;
  font-size: 12px;
  word-break: break-all;
}

.sensor-runtime-variables dt span {
  flex: 0 0 auto;
  color: #64748b;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 11px;
}

.sensor-runtime-variables dd {
  margin: 2px 0 0;
  color: #475569;
  font-size: 12px;
}

.sensor-trigger-target-option {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  min-width: 0;
  padding: 1px 0;
}

.sensor-trigger-target-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  align-self: flex-start;
  flex: 0 0 auto;
  width: auto;
  min-height: 22px;
  max-width: 100%;
  box-sizing: border-box;
  border: 1px solid #bfdbfe;
  border-radius: 999px;
  background: #f8fbff;
  color: #1d4ed8;
  font-size: 12px;
  font-weight: 600;
  line-height: 16px;
  white-space: nowrap;
  padding: 2px 9px;
}

.sensor-trigger-target-badge.is-dag {
  border-color: #e9d5ff;
  background: #faf5ff;
  color: #6d28d9;
}

.sensor-trigger-target-option strong {
  display: block;
  color: #0f172a;
  font-size: 13px;
  font-weight: 700;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.sensor-trigger-target-id {
  display: block;
  color: #64748b;
  font-size: 12px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

:global(.sensor-trigger-target-dropdown .ant-select-item-option-content) {
  white-space: normal;
}

@media (max-width: 760px) {
  .sensor-hint-header,
  .sensor-date-row,
  .sensor-select-pagination {
    grid-template-columns: 1fr;
    display: grid;
  }

  .sensor-choice-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
