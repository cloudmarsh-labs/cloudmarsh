<template>
  <section class="job-runs-page">
    <PanelCard class="job-runs-hero" title="任务详情">
      <div class="job-runs-hero-head">
        <div>
          <h3>{{ job?.name ?? '任务详情' }}</h3>
          <p class="muted">
            <template v-if="job">
              {{ job.targetDatabase }}.{{ job.targetTable }} · {{ job.schedule.enabled ? job.schedule.cron : '未启用调度' }}
            </template>
            <template v-else>查看最近 20 次同步执行记录。</template>
          </p>
        </div>
        <div class="job-runs-actions">
          <button class="ghost-button" type="button" @click="goBack">返回任务列表</button>
          <button class="primary-button" type="button" :disabled="loading" @click="loadData">
            {{ loading ? '刷新中...' : '刷新详情' }}
          </button>
        </div>
      </div>
      <p v-if="errorMessage" class="notice-banner error">{{ errorMessage }}</p>
    </PanelCard>

    <section class="job-runs-grid">
      <PanelCard class="job-runs-card" title="最近 20 次执行结果">
        <p v-if="overview" class="run-refresh-note">更新于 {{ formatDate(overview.refreshedAt) }}</p>
        <div v-if="overview?.recentRuns.length" class="admin-table-wrap">
          <table class="admin-table job-runs-table">
            <thead>
              <tr>
                <th>结果</th>
                <th>触发时间</th>
                <th>开始时间</th>
                <th>结束时间</th>
                <th>Flink Job ID</th>
                <th>K8s Job</th>
                <th>错误摘要</th>
              </tr>
            </thead>
            <tbody>
              <template v-for="run in overview.recentRuns" :key="run.id">
                <tr>
                  <td>
                    <span class="run-pill" :class="runStatusClass(run.status)">
                      <span class="run-pill-dot"></span>
                      {{ runStatusLabel(run.status) }}
                    </span>
                  </td>
                  <td>{{ formatDate(run.triggeredAt) }}</td>
                  <td>{{ formatDate(run.startedAt) }}</td>
                  <td>{{ formatDate(run.finishedAt) }}</td>
                  <td class="job-runs-mono">{{ run.flinkJobId || '-' }}</td>
                  <td class="job-runs-mono">{{ run.kubernetesJobName || '-' }}</td>
                  <td class="job-runs-error">{{ run.errorSummary || '-' }}</td>
                </tr>
                <tr class="job-runs-events-row">
                  <td colspan="7">
                    <AntJobRunEvents :events="run.events ?? []" />
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <p v-else class="muted">当前还没有采集到执行记录。</p>
      </PanelCard>
    </section>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { api } from '../api/client'
import AntJobRunEvents from '../components/AntJobRunEvents.vue'
import PanelCard from '../components/PanelCard.vue'
import type { JobRun, JobRunOverview, SyncJob } from '../types/domain'

const route = useRoute()
const router = useRouter()

const job = ref<SyncJob | null>(null)
const overview = ref<JobRunOverview | null>(null)
const loading = ref(false)
const errorMessage = ref('')

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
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
  return `run-status-${status}`
}

async function loadData() {
  const jobId = String(route.params.jobId ?? '')
  if (!jobId) {
    return
  }

  loading.value = true
  errorMessage.value = ''
  try {
    const [jobPayload, overviewPayload] = await Promise.all([api.getJob(jobId), api.getJobRuns(jobId)])
    job.value = jobPayload
    overview.value = overviewPayload
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '加载任务详情失败'
  } finally {
    loading.value = false
  }
}

async function goBack() {
  await router.push('/jobs')
}

watch(
  () => route.params.jobId,
  () => {
    void loadData()
  }
)

onMounted(loadData)
</script>

<style scoped>
.job-runs-page {
  display: grid;
  gap: 1rem;
}

.job-runs-hero-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 1rem;
}

.job-runs-actions {
  display: flex;
  gap: 0.75rem;
  align-items: center;
}

.job-runs-card {
  min-height: 100%;
}

.job-runs-grid {
  display: grid;
}

.run-refresh-note {
  margin: 0 0 0.85rem;
  color: #64748b;
  font-size: 0.82rem;
}

.run-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  width: fit-content;
  padding: 0.42rem 0.72rem;
  border-radius: 999px;
  border: 1px solid transparent;
  font-size: 0.8rem;
  font-weight: 700;
}

.run-pill-dot {
  width: 0.45rem;
  height: 0.45rem;
  border-radius: 999px;
  background: currentColor;
  box-shadow: 0 0 0 0.18rem rgba(255, 255, 255, 0.42);
}

.run-status-running {
  background: rgba(14, 165, 233, 0.12);
  border-color: rgba(14, 165, 233, 0.2);
  color: #0369a1;
}

.run-status-deploying {
  background: rgba(245, 158, 11, 0.14);
  border-color: rgba(245, 158, 11, 0.24);
  color: #b45309;
}

.run-status-success {
  background: rgba(16, 185, 129, 0.14);
  border-color: rgba(16, 185, 129, 0.22);
  color: #047857;
}

.run-status-failed {
  background: rgba(239, 68, 68, 0.12);
  border-color: rgba(239, 68, 68, 0.2);
  color: #b91c1c;
}

.run-status-canceled {
  background: rgba(148, 163, 184, 0.18);
  border-color: rgba(148, 163, 184, 0.24);
  color: #475569;
}

.run-status-offline {
  background: rgba(100, 116, 139, 0.14);
  border-color: rgba(100, 116, 139, 0.24);
  color: #475569;
}

.job-runs-table {
  min-width: 1080px;
}

.job-runs-mono {
  font-family: "IBM Plex Mono", "SFMono-Regular", monospace;
  font-size: 0.8rem;
  color: #334155;
}

.job-runs-error {
  min-width: 280px;
  white-space: normal;
  line-height: 1.5;
  color: #475569;
}

.job-runs-events-row td {
  padding: 0.35rem 0.5rem 1rem;
  background: #f8fafc;
}

@media (max-width: 720px) {
  .job-runs-hero-head,
  .job-runs-actions {
    flex-direction: column;
    align-items: stretch;
  }

  .job-runs-actions {
    width: 100%;
  }
}
</style>
