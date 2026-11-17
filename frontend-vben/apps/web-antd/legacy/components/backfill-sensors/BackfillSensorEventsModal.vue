<template>
  <a-modal
    :open="open"
    wrap-class-name="event-modal-wrap"
    :footer="null"
    destroy-on-close
    @cancel="$emit('close')"
  >
    <template #title>
      <div class="event-modal-title">
        <strong>感知事件</strong>
        <span v-if="sensor">{{ sensor.name }} · {{ sensor.database }}.{{ sensor.table }}</span>
      </div>
    </template>

    <div class="event-modal-toolbar">
      <p class="event-modal-tip">{{ toolbarText }}</p>
      <span class="event-modal-count">{{ countText }}</span>
    </div>

    <a-table
      size="small"
      :columns="columns"
      :data-source="events"
      :loading="loading"
      :locale="tableLocale"
      :pagination="false"
      :row-key="(record: BackfillSensorEventLike) => record.id"
      :scroll="{ x: 'max-content' }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'timeWindow'">
          <div class="event-window">
            <strong>{{ timeWindowTitle(record) }}</strong>
            <span>{{ timeWindowRange(record) }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'snapshot'">
          <span class="event-code">{{ record.snapshotId }}</span>
        </template>

        <template v-else-if="column.key === 'triggerTarget'">
          <div class="event-trigger">
            <a-tag class="event-trigger-tag" :color="triggerTargetColor(triggerTargetInfo(record).type)">
              {{ triggerTargetLabel(triggerTargetInfo(record).type) }}
            </a-tag>
            <div class="event-trigger-copy">
              <strong>{{ triggerTargetInfo(record).name }}</strong>
              <span v-if="triggerTargetInfo(record).id">{{ triggerTargetInfo(record).id }}</span>
            </div>
          </div>
        </template>

        <template v-else-if="column.key === 'runtimeVariables'">
          <div v-if="runtimeVariableItems(record).length" class="event-runtime-variables">
            <span v-for="item in runtimeVariableItems(record)" :key="item.name">
              <code>{{ item.name }}</code>
              {{ item.value }}
            </span>
          </div>
          <span v-else class="event-muted">-</span>
        </template>

        <template v-else-if="column.key === 'status'">
          <a-tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</a-tag>
        </template>

        <template v-else-if="column.key === 'summary'">
          <span class="event-summary">{{ record.summary }}</span>
        </template>
      </template>
    </a-table>

    <div class="event-modal-footer">
      <span>{{ paginationLabel }}</span>
      <a-pagination
        size="small"
        :current="page"
        :page-size="pageSize"
        :total="total"
        show-size-changer
        @change="handlePageChange"
      />
    </div>
  </a-modal>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { TableColumnsType } from 'ant-design-vue'
import type {
  BackfillSensorEvent,
  BackfillSensorEventStatus,
  BackfillSensorGranularity,
  BackfillSensorSummary,
  BackfillSensorTriggerType
} from '../../types/backfill-sensors'

type BackfillSensorEventLike = BackfillSensorEvent

const props = defineProps<{
  open: boolean
  loading: boolean
  errorText?: string
  sensor?: BackfillSensorSummary | null
  events: BackfillSensorEventLike[]
  page: number
  pageSize: number
  total: number
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'page-change', page: number, pageSize: number): void
}>()

const columns: TableColumnsType<BackfillSensorEventLike> = [
  { title: '发生时间', dataIndex: 'happenedAt', key: 'happenedAt', width: 176 },
  { title: '时间窗口', key: 'timeWindow', width: 300 },
  { title: '操作', dataIndex: 'operation', key: 'operation', width: 92 },
  { title: 'Snapshot', key: 'snapshot', width: 150 },
  { title: '触发对象', key: 'triggerTarget', width: 240 },
  { title: '运行变量', key: 'runtimeVariables', width: 300 },
  { title: '状态', key: 'status', width: 96 },
  { title: '说明', key: 'summary', width: 260 }
]

const runtimeVariableOrder = ['backfill_time', 'latest_time', 'last_fill_time']

const paginationLabel = computed(() => {
  if (props.loading) {
    return '正在加载事件...'
  }
  if (props.errorText?.trim() && !props.events.length) {
    return props.errorText.trim()
  }
  if (!props.total) {
    return '暂无事件'
  }
  const start = (props.page - 1) * props.pageSize + 1
  const end = Math.min(props.page * props.pageSize, props.total)
  return `${start}-${end} / ${props.total} 条事件`
})

const toolbarText = computed(() => {
  if (props.loading) {
    return '正在加载最近命中的历史时间窗口。'
  }
  if (props.errorText?.trim() && !props.events.length) {
    return '最近一次事件查询没有成功返回结果。'
  }
  if (!props.total) {
    return '当前任务还没有产生感知事件。'
  }
  return '按发生时间查看最近命中的历史时间窗口。'
})

const countText = computed(() => {
  if (props.loading) {
    return '加载中'
  }
  if (props.errorText?.trim() && !props.events.length) {
    return '加载失败'
  }
  return `共 ${props.total} 条`
})

const tableLocale = computed(() => ({
  emptyText: props.loading
    ? '正在加载感知事件...'
    : props.errorText?.trim()
      ? props.errorText.trim()
      : '当前任务还没有感知事件'
}))

function handlePageChange(nextPage: number, nextPageSize: number) {
  emit('page-change', nextPage, nextPageSize)
}

function granularityLabel(granularity: BackfillSensorGranularity) {
  if (granularity === 'month') return '月'
  if (granularity === 'hour') return '小时'
  return '天'
}

function statusLabel(status: BackfillSensorEventStatus) {
  if (status === 'triggered') return '已触发'
  if (status === 'pending') return '待处理'
  if (status === 'skipped') return '已忽略'
  return '失败'
}

function statusColor(status: BackfillSensorEventStatus) {
  if (status === 'triggered') return 'green'
  if (status === 'pending') return 'gold'
  if (status === 'skipped') return 'default'
  return 'red'
}

function triggerTargetInfo(record: BackfillSensorEventLike) {
  return {
    type: record.triggerTarget.type,
    id: record.triggerTarget.id,
    name: record.triggerTarget.name || '未配置触发对象'
  }
}

function triggerTargetLabel(type?: BackfillSensorTriggerType) {
  return type === 'dag' ? 'DAG任务' : '任务'
}

function triggerTargetColor(type?: BackfillSensorTriggerType) {
  return type === 'dag' ? 'purple' : 'geekblue'
}

function runtimeVariableItems(record: BackfillSensorEventLike) {
  const variables = record.runtimeVariables ?? {}
  const orderedNames = [
    ...runtimeVariableOrder,
    ...Object.keys(variables).filter((name) => !runtimeVariableOrder.includes(name)).sort()
  ]
  return orderedNames
    .map((name) => ({ name, value: String(variables[name] ?? '').trim() }))
    .filter((item) => item.value)
}

function timeWindowTitle(record: BackfillSensorEventLike) {
  const windowDetail = resolveTimeWindow(record)
  return `${windowDetail.field} · ${granularityLabel(windowDetail.granularity)}窗口`
}

function timeWindowRange(record: BackfillSensorEventLike) {
  const windowDetail = resolveTimeWindow(record)
  if (windowDetail.start && windowDetail.end) {
    return `${windowDetail.start} 至 ${windowDetail.end}`
  }
  return windowDetail.value || '未返回时间窗口'
}

function resolveTimeWindow(record: BackfillSensorEventLike) {
  const detail = record.timeWindow
  const field = detail.field || '-'
  const granularity = detail.granularity
  const value = detail.value || ''
  const start = firstNonEmpty(detail.start)
  const end = firstNonEmpty(detail.end)
  if (start && end) {
    return { field, granularity, value, start, end }
  }
  const derivedRange = deriveWindowRange(value, granularity)
  return {
    field,
    granularity,
    value,
    start: derivedRange?.start ?? '',
    end: derivedRange?.end ?? ''
  }
}

function firstNonEmpty(...values: Array<string | undefined>) {
  return values.find((value) => typeof value === 'string' && value.trim())?.trim() ?? ''
}

function deriveWindowRange(value: string, granularity: BackfillSensorGranularity) {
  const trimmed = value.trim()
  if (!trimmed) return null

  if (granularity === 'month') {
    const match = /^(\d{4})-(\d{2})$/.exec(trimmed)
    if (!match) return null
    const year = Number(match[1])
    const month = Number(match[2]) - 1
    const start = new Date(year, month, 1, 0, 0, 0)
    const end = new Date(year, month + 1, 1, 0, 0, 0)
    return {
      start: formatWindowPoint(start),
      end: formatWindowPoint(end)
    }
  }

  if (granularity === 'day') {
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(trimmed)
    if (!match) return null
    const year = Number(match[1])
    const month = Number(match[2]) - 1
    const day = Number(match[3])
    const start = new Date(year, month, day, 0, 0, 0)
    const end = new Date(year, month, day + 1, 0, 0, 0)
    return {
      start: formatWindowPoint(start),
      end: formatWindowPoint(end)
    }
  }

  const match = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2})(?::(\d{2}))?(?::(\d{2}))?/.exec(trimmed)
  if (!match) return null
  const year = Number(match[1])
  const month = Number(match[2]) - 1
  const day = Number(match[3])
  const hour = Number(match[4])
  const minute = Number(match[5] ?? '0')
  const second = Number(match[6] ?? '0')
  const start = new Date(year, month, day, hour, minute, second)
  const end = new Date(year, month, day, hour + 1, minute, second)
  return {
    start: formatWindowPoint(start),
    end: formatWindowPoint(end)
  }
}

function formatWindowPoint(date: Date) {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  const hour = String(date.getHours()).padStart(2, '0')
  const minute = String(date.getMinutes()).padStart(2, '0')
  return `${year}-${month}-${day} ${hour}:${minute}`
}
</script>

<style scoped>
:global(.event-modal-wrap .ant-modal) {
  width: fit-content !important;
  max-width: calc(100vw - 48px);
}

:global(.event-modal-wrap .ant-modal-content) {
  max-width: inherit;
}

:global(.event-modal-wrap .ant-modal-body) {
  padding-top: 18px;
}

.event-modal-title {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.event-modal-title strong {
  color: #0f172a;
  font-size: 15px;
}

.event-modal-title span {
  color: #64748b;
  font-size: 12px;
}

.event-modal-toolbar,
.event-modal-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.event-modal-toolbar {
  margin: 0 0 10px;
}

.event-modal-tip,
.event-modal-count,
.event-modal-footer span {
  margin: 0;
  color: #64748b;
  font-size: 12px;
}

.event-window,
.event-trigger {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.event-trigger :deep(.event-trigger-tag.ant-tag) {
  align-self: flex-start;
  width: auto;
  margin-inline-end: 0;
  display: inline-flex;
  align-items: center;
  min-height: 22px;
  white-space: nowrap;
  padding-inline: 10px;
}

.event-window strong,
.event-trigger-copy strong {
  color: #0f172a;
  font-weight: 600;
}

.event-window span,
.event-summary,
.event-muted {
  color: #475569;
  font-size: 12px;
}

.event-trigger-copy strong,
.event-trigger-copy span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.event-trigger-copy span {
  color: #64748b;
  font-size: 12px;
}

.event-code {
  color: #334155;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
}

.event-runtime-variables {
  display: grid;
  gap: 4px;
}

.event-runtime-variables span {
  color: #475569;
  font-size: 12px;
  white-space: nowrap;
}

.event-runtime-variables code {
  display: inline-block;
  min-width: 88px;
  color: #1d4ed8;
  font-size: 11px;
}

.event-modal-footer {
  margin-top: 16px;
  flex-wrap: wrap;
}

:global(.event-modal-wrap .ant-table-cell) {
  vertical-align: middle;
}

@media (max-width: 760px) {
  .event-modal-toolbar,
  .event-modal-footer {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
