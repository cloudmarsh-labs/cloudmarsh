<template>
  <div class="job-info-panel">
    <section class="job-section">
      <header class="job-section-head">
        <h3><InfoCircleOutlined class="job-section-icon" />基本信息</h3>
      </header>

      <a-descriptions class="job-info-descriptions" :column="descriptionColumns" size="small" layout="vertical" :colon="false">
        <a-descriptions-item label="任务 ID">
          <span class="job-mono">{{ job.id }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="任务类型">
          <a-tag color="blue">{{ jobTypeLabel(job) }}</a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="发布状态">
          <a-tag :color="jobStatusColor">{{ jobStatusLabel }}</a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="同步模式">{{ syncModeLabel(job) }}</a-descriptions-item>
        <a-descriptions-item label="调度策略">{{ scheduleLabel }}</a-descriptions-item>
        <a-descriptions-item label="创建时间">{{ formatDateTime(job.createdAt) }}</a-descriptions-item>
        <a-descriptions-item label="更新时间">{{ formatDateTime(job.updatedAt) }}</a-descriptions-item>
      </a-descriptions>
    </section>

    <section class="job-section">
      <header class="job-section-head">
        <h3><ApartmentOutlined class="job-section-icon" />同步链路</h3>
      </header>

      <div class="job-pipeline">
        <div class="job-pipeline-end">
          <div class="job-pipeline-end-head">
            <span class="job-pipeline-label">同步源</span>
            <strong>{{ sourceTitle }}</strong>
          </div>
          <div class="job-pipeline-sub">
            <span class="job-mono">{{ jobSourcePath(job) || '-' }}</span>
            <span class="job-pipeline-dot"></span>
            <span>{{ sourceType }}</span>
            <span v-if="sourceDatabaseLabel">{{ sourceDatabaseLabel }}</span>
          </div>
        </div>

        <div class="job-pipeline-arrow">→</div>

        <div class="job-pipeline-end">
          <div class="job-pipeline-end-head">
            <span class="job-pipeline-label">同步目标</span>
            <strong>{{ targetTitle }}</strong>
          </div>
          <div class="job-pipeline-sub">
            <span class="job-mono">{{ jobTargetPath(job) || '-' }}</span>
            <span class="job-pipeline-dot"></span>
            <span>{{ targetType }}</span>
            <span v-if="targetDatabaseLabel">{{ targetDatabaseLabel }}</span>
          </div>
        </div>
      </div>
    </section>

    <section class="job-section">
      <header class="job-section-head">
        <h3><CloudServerOutlined class="job-section-icon" />Kubernetes 资源</h3>
      </header>

      <a-descriptions v-if="artifact" class="job-info-descriptions" :column="descriptionColumns" size="small" layout="vertical" :colon="false">
        <a-descriptions-item label="Namespace">
          <span class="job-mono">{{ artifact.resources.namespace }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="FlinkDeployment">
          <span class="job-mono">{{ artifact.resources.flinkDeploymentName }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="ConfigMap">
          <span class="job-mono">{{ artifact.resources.configMapName }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="CronJob">{{ cronJobLabel }}</a-descriptions-item>
        <a-descriptions-item label="Flink REST Service">
          <span class="job-mono">{{ flinkRestService }}</span>
        </a-descriptions-item>
        <a-descriptions-item label="资源标签">
          <div v-if="labelSelectorItems.length" class="job-label-tags">
            <a-tag
              v-for="label in labelSelectorItems"
              :key="label"
              class="job-label-tag"
              :title="label"
            >
              {{ label }}
            </a-tag>
          </div>
          <span v-else class="muted">-</span>
        </a-descriptions-item>
      </a-descriptions>
      <p v-else class="job-inline-empty">
        {{ artifactError || 'Kubernetes 资源预览还在生成，稍后刷新即可查看资源名称。' }}
      </p>

      <div class="job-subsection">
        <h4>资源规格</h4>
        <dl class="job-resource-grid">
          <div>
            <dt>JobManager CPU</dt>
            <dd>{{ resourceValues.jobManagerCpu || '未配置' }}</dd>
          </div>
          <div>
            <dt>JobManager Memory</dt>
            <dd>{{ resourceValues.jobManagerMemory || '-' }}</dd>
          </div>
          <div>
            <dt>TaskManager CPU</dt>
            <dd>{{ resourceValues.taskManagerCpu || '未配置' }}</dd>
          </div>
          <div>
            <dt>TaskManager Memory</dt>
            <dd>{{ resourceValues.taskManagerMemory || '-' }}</dd>
          </div>
          <div>
            <dt>TaskManager 副本</dt>
            <dd>{{ resourceValues.taskManagerReplicas || '-' }}</dd>
          </div>
          <div>
            <dt>Parallelism</dt>
            <dd>{{ resourceValues.parallelism || '-' }}</dd>
          </div>
        </dl>
      </div>
    </section>

    <section v-if="runs" class="job-section">
      <header class="job-section-head">
        <h3><HistoryOutlined class="job-section-icon" />最近运行</h3>
        <router-link
          class="job-section-link"
          :to="{ path: `/lakehouse/jobs/${job.id}`, query: { tab: 'runs' } }"
        >查看全部</router-link>
      </header>

      <div v-if="recentRuns.length" class="job-runs-table-wrap">
        <table class="job-detail-table">
          <thead>
            <tr>
              <th>结果</th>
              <th>触发时间</th>
              <th>耗时</th>
              <th>Flink Job ID</th>
              <th>错误摘要</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="run in recentRuns" :key="run.id">
              <td>
                <a-tag :color="runStatusColor(run.status)">{{ runStatusLabel(run.status) }}</a-tag>
              </td>
              <td>{{ formatDateTime(run.triggeredAt) }}</td>
              <td>{{ formatDurationBetween(run.startedAt, run.finishedAt) }}</td>
              <td class="job-mono">{{ run.flinkJobId || '-' }}</td>
              <td class="job-run-error">{{ run.errorSummary || '-' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else class="job-inline-empty">当前还没有采集到执行记录。</p>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { ApartmentOutlined, CloudServerOutlined, HistoryOutlined, InfoCircleOutlined } from '@ant-design/icons-vue'

import type { UsableSource } from '../../api/client'
import type { ArtifactPreview, JobRun, JobRunOverview, SyncJob } from '../../types/domain'
import {
  formatDateTime,
  formatDurationBetween,
  isLakehouseEndpoint,
  isStreamMonitoringJob,
  jobSourcePath,
  jobTargetPath,
  jobTypeLabel,
  sourceTypeLabel,
  syncModeLabel
} from '../../utils/jobObservability'

const props = defineProps<{
  job: SyncJob
  artifact: ArtifactPreview | null
  artifactError: string
  runs: JobRunOverview | null
  sources: UsableSource[]
}>()

const streamCapable = computed(() => isStreamMonitoringJob(props.job))
const descriptionColumns = { xs: 1, sm: 2, md: 3, lg: 3, xl: 3, xxl: 3 }
const recentRuns = computed(() => (props.runs?.recentRuns ?? []).slice(0, 5))
const resourceValues = computed(() => {
  const persisted = props.job.resources ?? {}
  return {
    jobManagerCpu: persisted.jobManagerCpu || '',
    jobManagerMemory: persisted.jobManagerMemory || '',
    taskManagerCpu: persisted.taskManagerCpu || '',
    taskManagerMemory: persisted.taskManagerMemory || '',
    taskManagerReplicas: persisted.taskManagerReplicas,
    parallelism: persisted.parallelism,
  }
})
const labelSelectorItems = computed(() =>
  (props.artifact?.resources.labelSelector ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
)

const source = computed(() => props.sources.find((item) => item.id === props.job.sourceId) ?? null)
const target = computed(() => props.sources.find((item) => item.id === props.job.targetSourceId) ?? null)

const sourceTitle = computed(() => {
  if (source.value) return source.value.name
  return isLakehouseEndpoint(props.job.sourceId) ? '湖仓（Iceberg）' : props.job.sourceId || '-'
})

const targetTitle = computed(() => {
  if (target.value) return target.value.name
  return isLakehouseEndpoint(props.job.targetSourceId) ? '湖仓（Iceberg）' : props.job.targetSourceId || '-'
})

const sourceType = computed(() => {
  if (source.value) return sourceTypeLabel(source.value.type)
  return isLakehouseEndpoint(props.job.sourceId) ? '湖仓' : '外部数据源'
})

const targetType = computed(() => {
  if (target.value) return sourceTypeLabel(target.value.type)
  return isLakehouseEndpoint(props.job.targetSourceId) ? '湖仓 Iceberg' : '外部数据源'
})

const sourceDatabaseLabel = computed(() => source.value?.databaseName || props.job.sourceDatabase || '-')
const targetDatabaseLabel = computed(() => target.value?.databaseName || props.job.targetDatabase || '-')

const jobStatusLabel = computed(() => {
  if (props.job.status === 'published') return '已发布'
  if (props.job.status === 'paused') return '已暂停'
  return '草稿'
})

const jobStatusColor = computed(() => {
  if (props.job.status === 'published') return 'success'
  if (props.job.status === 'paused') return 'warning'
  return 'default'
})

const scheduleLabel = computed(() => {
  if (!streamCapable.value && props.job.jobType !== 'acceleration') {
    return props.job.schedule.enabled ? props.job.schedule.cron : '单次执行'
  }
  if (props.job.jobType === 'acceleration') return '单次执行'
  return '常驻运行'
})

const cronJobLabel = computed(() => {
  if (!props.artifact) return '-'
  if (streamCapable.value) return '不使用（常驻任务）'
  if (props.job.jobType === 'acceleration') return '不使用（单次执行）'
  return props.job.schedule.enabled ? props.artifact.resources.cronJobName : '未启用'
})

const flinkRestService = computed(() => (props.artifact ? `${props.artifact.resources.flinkDeploymentName}-rest` : '-'))

function runStatusLabel(status: JobRun['status']) {
  if (status === 'deploying') return '发布中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  if (status === 'offline') return '已下线'
  return '运行中'
}

function runStatusColor(status: JobRun['status']) {
  if (status === 'success') return 'success'
  if (status === 'failed') return 'error'
  if (status === 'running') return 'processing'
  if (status === 'deploying') return 'warning'
  return 'default'
}
</script>
