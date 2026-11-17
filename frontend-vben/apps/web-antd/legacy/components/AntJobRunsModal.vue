<template>
  <a-modal
    class="ant-job-runs-modal"
    centered
    :open="open"
    title="任务详情"
    width="min(1120px, calc(100vw - 48px))"
    :footer="null"
    @cancel="$emit('close')"
  >
    <div class="ant-job-runs-layout">
      <section class="ant-job-runs-head">
        <div>
          <p class="ant-job-runs-eyebrow">Sync Job</p>
          <h3>{{ job?.name ?? '任务详情' }}</h3>
          <p class="ant-job-runs-muted">
            <template v-if="job">
              {{ jobTargetPath(job) }} · {{ job.schedule.enabled ? job.schedule.cron : '未启用调度' }}
            </template>
            <template v-else>查看最近 20 次同步执行记录。</template>
          </p>
        </div>
        <a-button type="primary" :loading="loading" :disabled="!job" @click="$emit('refresh')">
          刷新详情
        </a-button>
      </section>

      <a-alert v-if="error" show-icon type="error" :message="error" />

      <section class="ant-job-run-summary">
        <article>
          <span>最近结果</span>
          <strong>{{ latestRun ? runStatusLabel(latestRun.status) : '暂无' }}</strong>
        </article>
        <article>
          <span>执行记录</span>
          <strong>{{ runs.length }}</strong>
        </article>
        <article>
          <span>成功</span>
          <strong>{{ successCount }}</strong>
        </article>
        <article>
          <span>失败</span>
          <strong>{{ failedCount }}</strong>
        </article>
      </section>

      <p v-if="overview" class="ant-job-runs-refresh">更新于 {{ formatDate(overview.refreshedAt) }}</p>

      <a-table
        class="ant-job-runs-table"
        size="small"
        :columns="columns"
        :data-source="runs"
        :loading="loading"
        :pagination="{ pageSize: 8, size: 'small' }"
        :row-key="rowKey"
        table-layout="fixed"
        :scroll="{ x: 940 }"
      >
        <template #expandedRowRender="{ record }">
          <AntJobRunEvents :events="record.events ?? []" />
        </template>

        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'status'">
            <span class="ant-job-run-pill" :class="runStatusClass(record.status)">
              <span></span>
              {{ runStatusLabel(record.status) }}
            </span>
          </template>

          <template v-else-if="column.key === 'triggeredAt'">
            <span>{{ formatDate(record.triggeredAt) }}</span>
          </template>

          <template v-else-if="column.key === 'duration'">
            <div class="ant-job-run-time">
              <span>{{ formatDuration(record.startedAt, record.finishedAt) }}</span>
              <small>{{ formatDate(record.startedAt) }} / {{ formatDate(record.finishedAt) }}</small>
            </div>
          </template>

          <template v-else-if="column.key === 'flinkJobId'">
            <span class="ant-job-run-code" :title="record.flinkJobId || '-'">{{ record.flinkJobId || '-' }}</span>
          </template>

          <template v-else-if="column.key === 'kubernetesJobName'">
            <span class="ant-job-run-code" :title="record.kubernetesJobName || '-'">
              {{ record.kubernetesJobName || '-' }}
            </span>
          </template>

          <template v-else-if="column.key === 'errorSummary'">
            <span class="ant-job-run-error ant-job-run-wrap" :title="record.errorSummary || '-'">
              {{ record.errorSummary || '-' }}
            </span>
          </template>
        </template>
      </a-table>

      <p v-if="!loading && !runs.length" class="ant-job-runs-empty">当前还没有采集到执行记录。</p>
    </div>
  </a-modal>
</template>

<script setup lang="ts">
import { computed } from 'vue'

import AntJobRunEvents from './AntJobRunEvents.vue'
import type { JobRun, JobRunOverview, SyncJob } from '../types/domain'

const props = defineProps<{
  open: boolean
  job: SyncJob | null
  overview: JobRunOverview | null
  loading: boolean
  error: string
}>()

defineEmits<{
  (event: 'close'): void
  (event: 'refresh'): void
}>()

const columns = [
  { title: '结果', key: 'status', width: 110 },
  { title: '触发时间', key: 'triggeredAt', width: 150 },
  { title: '耗时 / 起止时间', key: 'duration', width: 190 },
  { title: 'Flink Job ID', key: 'flinkJobId', width: 170 },
  { title: 'K8s Job', key: 'kubernetesJobName', width: 130 },
  { title: '错误摘要', key: 'errorSummary', width: 300 }
]

const runs = computed(() => props.overview?.recentRuns ?? [])
const latestRun = computed(() => runs.value[0] ?? null)
const successCount = computed(() => runs.value.filter((run) => run.status === 'success').length)
const failedCount = computed(() => runs.value.filter((run) => run.status === 'failed').length)

function rowKey(record: JobRun) {
  return record.id
}

function jobTargetPath(job: SyncJob) {
  return `${job.targetDatabase}.${job.targetTable}`
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function formatDuration(startedAt?: string, finishedAt?: string) {
  if (!startedAt || !finishedAt) return '-'
  const duration = new Date(finishedAt).getTime() - new Date(startedAt).getTime()
  if (!Number.isFinite(duration) || duration < 0) return '-'
  if (duration < 1000) return `${duration}ms`
  if (duration < 60_000) return `${Math.round(duration / 1000)}s`
  return `${Math.round(duration / 60_000)}min`
}

function runStatusLabel(status: JobRun['status']) {
  if (status === 'deploying') return '发布中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  if (status === 'offline') return '已下线'
  return '运行中'
}

function runStatusClass(status: JobRun['status']) {
  return `is-${status}`
}
</script>

<style scoped>
.ant-job-runs-layout {
  display: grid;
  gap: 16px;
  min-width: 0;
}

.ant-job-runs-head {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: flex-start;
}

.ant-job-runs-eyebrow,
.ant-job-runs-muted,
.ant-job-runs-refresh,
.ant-job-runs-empty {
  margin: 0;
  color: #64748b;
  font-size: 12px;
}

.ant-job-runs-head h3 {
  margin: 3px 0 4px;
  color: #0f172a;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.ant-job-runs-muted {
  overflow-wrap: anywhere;
  word-break: break-word;
}

.ant-job-run-summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.ant-job-run-summary article {
  display: grid;
  gap: 6px;
  padding: 14px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #f8fafc;
}

.ant-job-run-summary span {
  color: #64748b;
  font-size: 12px;
}

.ant-job-run-summary strong {
  color: #0f172a;
  font-size: 22px;
}

.ant-job-run-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  width: fit-content;
  padding: 4px 9px;
  border: 1px solid transparent;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  white-space: nowrap;
}

.ant-job-run-pill span {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: currentColor;
}

.ant-job-run-pill.is-running {
  border-color: rgba(14, 165, 233, 0.2);
  background: rgba(14, 165, 233, 0.12);
  color: #0369a1;
}

.ant-job-run-pill.is-deploying {
  border-color: rgba(245, 158, 11, 0.24);
  background: rgba(245, 158, 11, 0.14);
  color: #b45309;
}

.ant-job-run-pill.is-success {
  border-color: rgba(16, 185, 129, 0.22);
  background: rgba(16, 185, 129, 0.14);
  color: #047857;
}

.ant-job-run-pill.is-failed {
  border-color: rgba(239, 68, 68, 0.2);
  background: rgba(239, 68, 68, 0.12);
  color: #b91c1c;
}

.ant-job-run-pill.is-canceled,
.ant-job-run-pill.is-offline {
  border-color: rgba(100, 116, 139, 0.24);
  background: rgba(100, 116, 139, 0.14);
  color: #475569;
}

.ant-job-run-time {
  display: grid;
  gap: 2px;
}

.ant-job-run-time small {
  color: #64748b;
  font-size: 11px;
}

.ant-job-run-code,
.ant-job-run-error {
  display: inline-block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: bottom;
  white-space: nowrap;
}

.ant-job-run-code {
  color: #334155;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
}

.ant-job-run-error {
  color: #475569;
}

.ant-job-run-wrap {
  display: block;
  max-height: 7.2em;
  overflow: auto;
  text-overflow: initial;
  white-space: normal;
  word-break: break-word;
  overflow-wrap: anywhere;
  line-height: 1.6;
}

:global(.ant-job-runs-modal .ant-modal-content) {
  max-width: calc(100vw - 48px);
}

:global(.ant-job-runs-modal .ant-modal-body) {
  max-height: calc(100vh - 140px);
  overflow: auto;
}

.ant-job-runs-table :deep(.ant-table-cell) {
  vertical-align: middle;
}

@media (max-width: 720px) {
  .ant-job-runs-head {
    align-items: stretch;
    flex-direction: column;
  }

  .ant-job-run-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
