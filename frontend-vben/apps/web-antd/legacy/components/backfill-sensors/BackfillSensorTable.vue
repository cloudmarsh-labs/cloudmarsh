<template>
  <a-card class="sensor-card" :bordered="false">
    <template #title>
      <div class="sensor-card-title">
        <span>回溯感知任务</span>
        <a-tag color="blue">{{ total }} 个任务</a-tag>
      </div>
    </template>

    <div class="sensor-toolbar">
      <div class="sensor-filterbar">
        <a-input-search
          :value="keyword"
          allow-clear
          class="sensor-search"
          placeholder="搜索任务、表名、时间字段、触发对象"
          @change="handleKeywordChange"
          @search="(value: string) => $emit('update:keyword', value)"
        />
        <div class="sensor-status-field">
          <span class="sensor-filter-label">状态</span>
          <a-select
            :value="status || undefined"
            allow-clear
            class="sensor-status-filter"
            :options="statusOptions"
            placeholder="全部"
            @change="handleStatusChange"
          />
        </div>
      </div>
      <a-space class="sensor-actions" wrap>
        <a-button :loading="loading" @click="$emit('refresh')">刷新</a-button>
        <a-button type="primary" @click="$emit('create')">新建感知任务</a-button>
      </a-space>
    </div>

    <p v-if="keyword || status" class="sensor-hint">当前条件匹配 {{ total }} 条规则，本页展示 {{ sensors.length }} 条</p>

    <a-table
      class="sensor-table"
      size="small"
      :columns="columns"
      :data-source="sensors"
      :loading="loading"
      :locale="tableLocale"
      :pagination="false"
      :row-key="(record: SensorRecordLike) => record.id"
      :scroll="{ x: 1500 }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'name'">
          <div class="sensor-name">
            <strong>{{ record.name }}</strong>
            <span>{{ record.catalog }}.{{ record.database }}.{{ record.table }}</span>
            <code v-if="record.cronJobName" class="sensor-resource">CronJob: {{ record.cronJobName }}</code>
          </div>
        </template>

        <template v-else-if="column.key === 'businessTime'">
          <div class="sensor-business-time">
            <div class="sensor-tag-row">
              <a-tag color="cyan">{{ record.timeField || '未配置字段' }}</a-tag>
              <a-tag color="default">{{ granularityLabel(record.granularity) }}</a-tag>
            </div>
            <span>{{ granularityLevelLabel(record.granularity) }}时间窗口</span>
          </div>
        </template>

        <template v-else-if="column.key === 'range'">
          <div class="sensor-range">
            <strong>{{ record.rangeSummary || '未配置范围' }}</strong>
            <span>{{ record.scanIntervalLabel || '1 小时' }} 感知一次</span>
          </div>
        </template>

        <template v-else-if="column.key === 'trigger'">
          <div class="sensor-trigger">
            <a-tag class="sensor-trigger-tag" :color="record.triggerType === 'dag' ? 'purple' : 'geekblue'">
              {{ record.triggerType === 'dag' ? 'DAG任务' : '任务' }}
            </a-tag>
            <div class="sensor-trigger-copy">
              <strong>{{ record.triggerTargetName || '未配置触发对象' }}</strong>
              <span v-if="record.triggerTargetId">{{ record.triggerTargetId }}</span>
            </div>
          </div>
        </template>

        <template v-else-if="column.key === 'status'">
          <div class="sensor-status-cell">
            <a-tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</a-tag>
            <span>{{ record.eventCount }} 次事件</span>
          </div>
        </template>

        <template v-else-if="column.key === 'last'">
          <div class="sensor-last">
            <strong>{{ record.lastResult }}</strong>
            <span>扫描 {{ record.lastScanAt }} · 事件 {{ record.lastEventAt }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'action'">
          <a-space :size="4" class="sensor-action-group">
            <a-button type="link" size="small" @click="$emit('events', record.id)">事件</a-button>
            <a-button type="link" size="small" @click="$emit('edit', record.id)">配置</a-button>
            <a-button
              type="link"
              size="small"
              :loading="actionLoadingById?.[record.id] === 'run'"
              :disabled="Boolean(actionLoadingById?.[record.id])"
              @click="$emit('run', record.id)"
            >
              立即感知
            </a-button>
            <a-button
              type="link"
              size="small"
              :loading="actionLoadingById?.[record.id] === 'toggle'"
              :disabled="Boolean(actionLoadingById?.[record.id])"
              @click="$emit('toggle', record.id)"
            >
              {{ record.status === 'active' ? '暂停' : '启用' }}
            </a-button>
          </a-space>
        </template>
      </template>
    </a-table>

    <div class="sensor-footer">
      <span>{{ footerLabel }}</span>
      <a-pagination
        :current="page"
        :page-size="pageSize"
        :total="total"
        size="small"
        show-size-changer
        @change="(nextPage: number, nextSize: number) => $emit('page-change', nextPage, nextSize)"
      />
    </div>
  </a-card>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { computed } from 'vue'
import type { TableColumnsType } from 'ant-design-vue'
import type { BackfillSensorGranularity, BackfillSensorStatus, BackfillSensorSummary } from '../../types/backfill-sensors'
import {
  backfillSensorGranularityLabel,
  backfillSensorGranularityLevelLabel,
  backfillSensorStatusColor,
  backfillSensorStatusLabel
} from './backfillSensorPresentation'

type SensorRecordLike = BackfillSensorSummary

const props = defineProps<{
  sensors: SensorRecordLike[]
  keyword: string
  status: BackfillSensorStatus | ''
  loading: boolean
  actionLoadingById?: Record<string, 'run' | 'toggle'>
  errorText?: string
  page: number
  pageSize: number
  total: number
}>()

const emit = defineEmits<{
  (event: 'update:keyword', value: string): void
  (event: 'update:status', value: BackfillSensorStatus | ''): void
  (event: 'page-change', page: number, pageSize: number): void
  (event: 'refresh'): void
  (event: 'create'): void
  (event: 'edit', id: string): void
  (event: 'events', id: string): void
  (event: 'run', id: string): void
  (event: 'toggle', id: string): void
}>()

const statusOptions = [
  { label: '运行中', value: 'active' },
  { label: '已暂停', value: 'paused' },
  { label: '异常', value: 'error' }
]

const columns: TableColumnsType<SensorRecordLike> = [
  { title: '任务', key: 'name', width: 360 },
  { title: '业务时间', key: 'businessTime', width: 220 },
  { title: '感知范围', key: 'range', width: 260 },
  { title: '触发对象', key: 'trigger', width: 240 },
  { title: '状态', key: 'status', width: 124 },
  { title: '最近结果', key: 'last', width: 320 },
  { title: '操作', key: 'action', width: 236, fixed: 'right' }
]

const hasFilter = computed(() => Boolean(props.keyword || props.status))

const tableLocale = computed(() => ({
  emptyText: props.loading
    ? '正在加载回溯感知任务...'
    : props.errorText?.trim()
      ? props.errorText.trim()
      : hasFilter.value
        ? '当前筛选暂无匹配的感知任务'
        : '暂无回溯感知任务'
}))

const footerLabel = computed(() => {
  if (props.loading) {
    return '正在加载任务...'
  }
  if (props.errorText?.trim() && !props.sensors.length) {
    return props.errorText.trim()
  }
  if (!props.total) {
    return hasFilter.value ? '当前筛选暂无匹配结果' : '暂无回溯感知任务'
  }
  return `共 ${props.total} 条规则`
})

function handleKeywordChange(event: Event) {
  const target = event.target as HTMLInputElement | null
  emit('update:keyword', target?.value ?? '')
}

function handleStatusChange(value?: BackfillSensorStatus) {
  emit('update:status', value || '')
}

const granularityLabel = backfillSensorGranularityLabel
const granularityLevelLabel = backfillSensorGranularityLevelLabel
const statusLabel = backfillSensorStatusLabel
const statusColor = backfillSensorStatusColor
</script>

<style scoped>
.sensor-card {
  border: 1px solid rgba(148, 163, 184, 0.18);
  border-radius: 8px;
  box-shadow: 0 18px 48px rgba(15, 23, 42, 0.08);
  min-width: 0;
  overflow: hidden;
}

.sensor-card-title,
.sensor-toolbar,
.sensor-footer {
  display: flex;
  align-items: center;
}

.sensor-card-title {
  gap: 10px;
}

.sensor-toolbar {
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
  flex-wrap: wrap;
}

.sensor-filterbar {
  display: flex;
  align-items: center;
  flex: 1 1 560px;
  gap: 10px;
  min-width: 0;
  flex-wrap: wrap;
}

.sensor-search {
  width: min(100%, 360px);
}

.sensor-status-field {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.sensor-filter-label {
  color: #64748b;
  font-size: 13px;
  white-space: nowrap;
}

.sensor-status-filter {
  width: 132px;
}

.sensor-actions {
  margin-left: auto;
  justify-content: flex-end;
}

.sensor-hint {
  margin: 0 0 10px;
  color: #64748b;
  font-size: 12px;
}

.sensor-name {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.sensor-resource {
  display: inline-flex;
  align-self: flex-start;
  max-width: 100%;
  padding: 2px 8px;
  border-radius: 6px;
  background: #f8fafc;
  color: #475569;
  font-size: 12px;
  line-height: 1.5;
  white-space: normal;
  word-break: break-all;
}

.sensor-name strong,
.sensor-name span,
.sensor-last strong,
.sensor-last span,
.sensor-range strong,
.sensor-range span,
.sensor-business-time span,
.sensor-trigger-copy strong,
.sensor-trigger-copy span {
  display: block;
}

.sensor-name strong,
.sensor-last strong,
.sensor-range strong,
.sensor-trigger-copy strong {
  color: #0f172a;
  overflow-wrap: anywhere;
  font-weight: 600;
  white-space: normal;
  word-break: break-word;
}

.sensor-name span,
.sensor-last span,
.sensor-range span,
.sensor-business-time span,
.sensor-trigger-copy span,
.sensor-status-cell span {
  color: #64748b;
  font-size: 12px;
}

.sensor-business-time,
.sensor-range,
.sensor-trigger,
.sensor-status-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.sensor-trigger-copy {
  min-width: 0;
}

.sensor-trigger-copy strong,
.sensor-trigger-copy span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sensor-tag-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.sensor-trigger :deep(.sensor-trigger-tag.ant-tag) {
  align-self: flex-start;
  width: auto;
  margin-inline-end: 0;
  display: inline-flex;
  align-items: center;
  min-height: 22px;
  white-space: nowrap;
  padding-inline: 10px;
}

.sensor-status-cell :deep(.ant-tag) {
  width: fit-content;
}

.sensor-action-group,
.sensor-nowrap-text {
  white-space: nowrap;
}

.sensor-action-group :deep(.ant-btn-sm) {
  height: 24px;
  padding-inline: 4px;
}

.sensor-footer {
  justify-content: space-between;
  gap: 16px;
  margin-top: 16px;
  flex-wrap: wrap;
}

.sensor-footer > span {
  color: #64748b;
  font-size: 13px;
}

:deep(.ant-card-head) {
  min-height: 52px;
}

:deep(.ant-card-body) {
  min-width: 0;
  padding-top: 18px;
}

:deep(.ant-table-wrapper),
:deep(.ant-table-container) {
  min-width: 0;
}

:deep(.ant-table-cell) {
  vertical-align: middle;
}

@media (max-width: 760px) {
  .sensor-toolbar,
  .sensor-filterbar,
  .sensor-footer {
    flex-direction: column;
    align-items: stretch;
  }

  .sensor-search,
  .sensor-status-filter {
    width: 100%;
  }

  .sensor-status-field {
    justify-content: space-between;
  }

  .sensor-actions {
    justify-content: flex-start;
    margin-left: 0;
  }
}
</style>
