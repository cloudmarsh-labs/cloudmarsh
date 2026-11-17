<template>
  <a-card class="ant-jobs-card" :bordered="false">
    <template #title>
      <div class="ant-jobs-title">
        <span>任务列表</span>
        <a-tag color="blue">{{ total }} 个任务</a-tag>
      </div>
    </template>

    <div class="ant-jobs-toolbar">
      <div class="ant-jobs-filterbar">
        <a-input-search
          :value="searchTerm"
          allow-clear
          class="ant-jobs-search"
          placeholder="搜索任务名 / Job ID / 目标表"
          @search="handleSearch"
          @update:value="handleSearch"
        />
        <div class="ant-jobs-status-field">
          <span class="ant-jobs-filter-label">模式</span>
          <a-select
            :value="syncModeFilter || undefined"
            allow-clear
            class="ant-jobs-status-filter"
            :options="syncModeFilterOptions"
            placeholder="全部"
            @change="handleSyncModeChange"
          />
        </div>
        <div class="ant-jobs-status-field">
          <span class="ant-jobs-filter-label">最近状态</span>
          <a-select
            :value="runStatusFilter || undefined"
            allow-clear
            class="ant-jobs-status-filter"
            :options="runStatusFilterOptions"
            placeholder="全部"
            @change="handleRunStatusChange"
          />
        </div>
      </div>
      <a-space class="ant-jobs-actions" wrap>
        <a-button v-if="!batchMode" @click="$emit('enter-batch')">
          <template #icon><BarsOutlined /></template>
          批量操作
        </a-button>
        <a-button :loading="loading" @click="$emit('refresh')">
          <template #icon><ReloadOutlined /></template>
          刷新列表
        </a-button>
      </a-space>
    </div>

    <a-alert
      v-if="batchMode"
      class="ant-jobs-batch"
      type="info"
      show-icon
      :message="`批量模式 · 已选择 ${selectedJobIds.length} 个任务`"
    >
      <template #action>
        <a-space>
          <a-button
            size="small"
            :disabled="!selectedJobIds.length || batchActionLoading"
            :loading="batchAction === 'release'"
            @click="$emit('batch-release')"
          >
            <template #icon><CloudUploadOutlined /></template>
            发布选中
          </a-button>
          <a-button
            size="small"
            danger
            :disabled="!selectedJobIds.length || batchActionLoading"
            :loading="batchAction === 'offline'"
            @click="$emit('batch-offline')"
          >
            下线选中
          </a-button>
          <a-button size="small" :disabled="batchActionLoading" @click="$emit('exit-batch')">退出批量</a-button>
        </a-space>
      </template>
    </a-alert>

    <p v-if="searchTerm || syncModeFilter || runStatusFilter" class="ant-jobs-hint">
      当前页匹配 {{ jobs.length }} 个任务
    </p>

    <a-table
      class="ant-jobs-table"
      size="small"
      :columns="columns"
      :data-source="jobs"
      :loading="loading"
      :pagination="false"
      :row-key="rowKey"
      :row-selection="rowSelection"
      :scroll="{ x: 1180 }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'name'">
          <div class="ant-job-name">
            <div class="ant-job-name-head">
              <router-link class="ant-job-name-link" :to="`/jobs/${record.id}`" :title="`查看 ${record.name} 的任务详情`">
                <strong>{{ record.name }}</strong>
                <RightOutlined class="ant-job-name-arrow" />
              </router-link>
            </div>
            <span class="ant-job-id" :title="record.id">{{ record.id }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'target'">
          <span class="ant-code-text" :title="jobTargetPath(record)">{{ jobTargetPath(record) }}</span>
        </template>

        <template v-else-if="column.key === 'targetSource'">
          <a-tag :color="targetEndpointColor(record)">{{ targetEndpointLabel(record) }}</a-tag>
        </template>

        <template v-else-if="column.key === 'syncMode'">
          <a-tag :color="jobModeTagColor(record)">{{ jobModeLabel(record) }}</a-tag>
        </template>

        <template v-else-if="column.key === 'schedule'">
          <span class="ant-nowrap-text">{{ record.schedule.enabled ? record.schedule.cron : '单次执行' }}</span>
        </template>

        <template v-else-if="column.key === 'status'">
          <a-tag :color="jobStatusColor(record.status)">{{ jobStatusLabel(record.status) }}</a-tag>
        </template>

        <template v-else-if="column.key === 'componentMetrics'">
          <a-tag :color="record.componentMetricsEnabled ? 'green' : 'default'">
            {{ record.componentMetricsEnabled ? '已启用' : '未启用' }}
          </a-tag>
        </template>

        <template v-else-if="column.key === 'lastRun'">
          <a-tag v-if="record.lastRun" :color="runStatusColor(record.lastRun.status)">
            {{ runStatusLabel(record.lastRun.status) }}
          </a-tag>
          <span v-else class="ant-muted-text">暂无记录</span>
        </template>

        <template v-else-if="column.key === 'updatedAt'">
          <span>{{ formatDate(record.updatedAt) }}</span>
        </template>

        <template v-else-if="column.key === 'actions'">
          <a-space :size="2" class="ant-job-actions">
            <a-button type="link" size="small" @click="$emit('configure', record.id)">配置</a-button>
            <a-button type="link" size="small" @click="$emit('details', record.id)">详情</a-button>
            <a-button
              type="link"
              size="small"
              :loading="logLoading && runtimeLogJobId === record.id"
              :disabled="logLoading && runtimeLogJobId !== record.id"
              @click="$emit('logs', record)"
            >
              日志
            </a-button>
            <a-dropdown :trigger="['hover', 'click']">
              <a-button type="link" size="small">
                更多
              </a-button>
              <template #overlay>
                <a-menu @click="handleMoreAction($event, record)">
                  <a-menu-item key="monitor" :disabled="record.status !== 'published'">
                    同步状态
                  </a-menu-item>
                  <a-menu-item key="component-metrics" :disabled="metricsTogglingJobId === record.id">
                    {{ metricsMenuLabel(record) }}
                  </a-menu-item>
                  <a-menu-item key="clone">
                    克隆
                  </a-menu-item>
                  <a-menu-divider />
                  <a-menu-item key="delete" danger :disabled="deletingJobId === record.id">
                    {{ deletingJobId === record.id ? '删除中...' : '删除' }}
                  </a-menu-item>
                </a-menu>
              </template>
            </a-dropdown>
          </a-space>
        </template>
      </template>
    </a-table>

    <div class="ant-jobs-pagination">
      <span class="ant-muted-text">
        第 {{ page }} / {{ pageCount }} 页 · 共 {{ total }} 个任务 · 每页 {{ pageSize }} 条
      </span>
      <a-pagination
        :current="page"
        :page-size="pageSize"
        :page-size-options="['20', '50', '100']"
        :total="total"
        size="small"
        show-size-changer
        show-less-items
        @change="handlePageChange"
        @show-size-change="handlePageChange"
      />
    </div>
  </a-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { BarsOutlined, CloudUploadOutlined, ReloadOutlined, RightOutlined } from '@ant-design/icons-vue'

import type { JobRun, JobRunStatus, JobStatus, SyncJob, SyncMode } from '../types/domain'
import { syncModeLabel, syncModeTagColor } from '../utils/syncMode'

const props = defineProps<{
  jobs: SyncJob[]
  searchTerm: string
  syncModeFilter: SyncMode | ''
  runStatusFilter: JobRunStatus | ''
  batchMode: boolean
  selectedJobIds: string[]
  batchAction: 'release' | 'offline' | ''
  batchActionLoading: boolean
  loading: boolean
  page: number
  pageSize: number
  total: number
  pageCount: number
  logLoading: boolean
  runtimeLogJobId: string
  deletingJobId: string
  metricsTogglingJobId: string
}>()

const emit = defineEmits<{
  (event: 'update:searchTerm', value: string): void
  (event: 'update:syncModeFilter', value: SyncMode | ''): void
  (event: 'update:runStatusFilter', value: JobRunStatus | ''): void
  (event: 'update:selectedJobIds', value: string[]): void
  (event: 'create'): void
  (event: 'refresh'): void
  (event: 'enter-batch'): void
  (event: 'exit-batch'): void
  (event: 'batch-release'): void
  (event: 'batch-offline'): void
  (event: 'configure', id: string): void
  (event: 'details', id: string): void
  (event: 'logs', job: SyncJob): void
  (event: 'monitor', job: SyncJob): void
  (event: 'component-metrics', job: SyncJob): void
  (event: 'clone', job: SyncJob): void
  (event: 'delete', job: SyncJob): void
  (event: 'page', page: number, pageSize: number): void
}>()

const columns = [
  { title: '任务名', key: 'name', width: 280 },
  { title: '目标表', key: 'target', width: 240 },
  { title: '目标源', key: 'targetSource', width: 104 },
  { title: '模式', key: 'syncMode', width: 104 },
  { title: '调度', key: 'schedule', width: 132 },
  { title: '状态', key: 'status', width: 92 },
  { title: '组件监控', key: 'componentMetrics', width: 100 },
  { title: '最近运行', key: 'lastRun', width: 104 },
  { title: '更新时间', key: 'updatedAt', width: 136 },
  { title: '操作', key: 'actions', width: 176, fixed: 'right' as const }
]

const runStatusFilterOptions: Array<{ label: string; value: JobRunStatus }> = [
  { label: '运行中', value: 'running' },
  { label: '成功', value: 'success' },
  { label: '失败', value: 'failed' },
  { label: '发布中', value: 'deploying' },
  { label: '已取消', value: 'canceled' },
  { label: '已下线', value: 'offline' }
]

const syncModeFilterOptions: Array<{ label: string; value: SyncMode }> = [
  { label: '全量', value: 'overwrite' },
  { label: '增量', value: 'incremental' },
  { label: 'CDC', value: 'cdc' }
]

const rowSelection = computed(() => {
  if (!props.batchMode) {
    return undefined
  }
  return {
    selectedRowKeys: props.selectedJobIds,
    onChange: (keys: Array<string | number>) => emit('update:selectedJobIds', keys.map(String))
  }
})

function rowKey(record: SyncJob) {
  return record.id
}

function handleSearch(value: string) {
  emit('update:searchTerm', value)
}

function handleRunStatusChange(value: JobRunStatus | undefined) {
  emit('update:runStatusFilter', value ?? '')
}

function handleSyncModeChange(value: SyncMode | undefined) {
  emit('update:syncModeFilter', value ?? '')
}

function handlePageChange(page: number, pageSize: number) {
  emit('page', page, pageSize)
}

function metricsMenuLabel(job: SyncJob) {
  if (props.metricsTogglingJobId === job.id) {
    return '处理中...'
  }
  return job.componentMetricsEnabled ? '关闭组件监控' : '启用组件监控'
}

function handleMoreAction(event: { key: string | number }, job: SyncJob) {
  if (event.key === 'monitor') {
    emit('monitor', job)
    return
  }
  if (event.key === 'component-metrics') {
    emit('component-metrics', job)
    return
  }
  if (event.key === 'clone') {
    emit('clone', job)
    return
  }
  if (event.key === 'delete') {
    emit('delete', job)
  }
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function jobTargetPath(job: SyncJob) {
  return `${job.targetDatabase}.${job.targetTable}`
}

function jobModeLabel(job: SyncJob) {
  if (job.cloneKind === 'manual_backfill') return '补数'
  if (job.jobType === 'acceleration') return '数据加速'
  if (job.jobType === 'cdc_yaml') return 'CDC YAML'
  return syncModeLabel(job.syncMode)
}

function jobModeTagColor(job: SyncJob) {
  if (job.cloneKind === 'manual_backfill') return 'volcano'
  if (job.jobType === 'acceleration') return 'gold'
  if (job.jobType === 'cdc_yaml') return 'purple'
  return syncModeTagColor(job.syncMode)
}

function targetEndpointLabel(job: SyncJob) {
  if (!job.targetSourceId || job.targetSourceId === '__lakehouse__') return '湖仓'
  if (job.targetSourceId.includes('clickhouse') || job.targetSourceId.includes('ck')) return 'ClickHouse'
  if (job.targetSourceId.includes('mongodb') || job.targetSourceId.includes('mongo')) return 'MongoDB'
  return '外部目标'
}

function targetEndpointColor(job: SyncJob) {
  if (!job.targetSourceId || job.targetSourceId === '__lakehouse__') return 'cyan'
  if (job.targetSourceId.includes('clickhouse') || job.targetSourceId.includes('ck')) return 'gold'
  if (job.targetSourceId.includes('mongodb') || job.targetSourceId.includes('mongo')) return 'green'
  return 'default'
}

function jobStatusLabel(status: JobStatus) {
  if (status === 'published') return '已发布'
  if (status === 'paused') return '已暂停'
  return '草稿'
}

function jobStatusColor(status: JobStatus) {
  if (status === 'published') return 'green'
  if (status === 'paused') return 'orange'
  return 'default'
}

function runStatusLabel(status: JobRun['status']) {
  if (status === 'deploying') return '发布中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  if (status === 'offline') return '已下线'
  return '运行中'
}

function runStatusColor(status: JobRun['status']) {
  if (status === 'success') return 'green'
  if (status === 'failed') return 'red'
  if (status === 'offline' || status === 'canceled') return 'default'
  if (status === 'deploying') return 'blue'
  return 'processing'
}
</script>

<style scoped>
.ant-jobs-card {
  border: 1px solid rgba(148, 163, 184, 0.18);
  box-shadow: 0 18px 48px rgba(15, 23, 42, 0.08);
  min-width: 0;
  overflow: hidden;
}

.ant-jobs-title,
.ant-jobs-toolbar,
.ant-jobs-pagination {
  display: flex;
  align-items: center;
}

.ant-jobs-title {
  gap: 10px;
}

.ant-jobs-toolbar {
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
  flex-wrap: wrap;
}

.ant-jobs-filterbar {
  display: flex;
  align-items: center;
  flex: 1 1 560px;
  gap: 10px;
  min-width: 0;
  flex-wrap: wrap;
}

.ant-jobs-search {
  width: min(100%, 360px);
}

.ant-jobs-status-field {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.ant-jobs-filter-label {
  color: #64748b;
  font-size: 13px;
  white-space: nowrap;
}

.ant-jobs-status-filter {
  width: 132px;
}

.ant-jobs-actions {
  margin-left: auto;
}

.ant-jobs-batch {
  margin-bottom: 12px;
}

.ant-jobs-hint {
  margin: 0 0 10px;
  color: #64748b;
}

.ant-job-name {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.ant-job-name-head {
  align-items: center;
  display: flex;
  gap: 8px;
  min-width: 0;
}

.ant-job-name-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  padding: 1px 0;
  color: #0369a1;
  transition: color 160ms ease;
}

.ant-job-name-link:hover strong {
  color: #0284c7;
}

.ant-job-name-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.ant-job-name-arrow {
  flex: none;
  color: #7dd3fc;
  font-size: 10px;
  opacity: 0.45;
  transition: 160ms ease;
}

.ant-job-name-link:hover .ant-job-name-arrow {
  color: #0284c7;
  opacity: 1;
}

.ant-job-name strong {
  color: inherit;
  overflow-wrap: anywhere;
  white-space: normal;
  word-break: break-word;
}

.ant-job-name span,
.ant-muted-text {
  color: #64748b;
  font-size: 12px;
}

.ant-job-id {
  display: block;
  max-width: 100%;
  overflow: hidden;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ant-code-text {
  color: #0f172a;
  display: inline-block;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  max-width: 100%;
  overflow-wrap: anywhere;
  vertical-align: bottom;
  white-space: normal;
  word-break: break-word;
}

.ant-job-actions,
.ant-nowrap-text {
  white-space: nowrap;
}

.ant-job-actions :deep(.ant-btn-sm) {
  height: 24px;
  padding-inline: 4px;
}

.ant-jobs-pagination {
  justify-content: space-between;
  gap: 16px;
  margin-top: 16px;
  flex-wrap: wrap;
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
</style>
