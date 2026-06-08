<template>
  <section class="admin-page monitor-console">
    <a-card class="monitor-toolbar-card" :bordered="false">
      <div class="monitor-console-head">
        <div class="monitor-console-copy">
          <h3>{{ selectedMonitor?.jobName ?? '选择任务实例' }}</h3>
          <p class="muted">选择已发布任务后，平台会内嵌对应 Flink REST Dashboard。</p>
        </div>
        <a-space class="monitor-console-actions" wrap>
          <a-select
            v-model:value="selectedJobId"
            class="monitor-picker"
            show-search
            :options="monitorSelectOptions"
            :filter-option="filterMonitorOption"
            placeholder="选择任务实例"
            @change="handleSelectionChange"
          />
          <a-button :loading="monitorsLoading" @click="reloadMonitors">
            <template #icon><ReloadOutlined /></template>
            刷新
          </a-button>
          <a-button type="primary" :disabled="!selectedMonitor?.available" @click="reloadDashboard">
            刷新面板
          </a-button>
        </a-space>
      </div>

      <div v-if="selectedMonitor" class="monitor-inline-meta">
        <a-tag :color="selectedMonitor.available ? 'green' : 'orange'">
          {{ selectedMonitor.available ? '实例可访问' : '实例未就绪' }}
        </a-tag>
        <a-tag color="blue">{{ selectedMonitor.namespace }}</a-tag>
        <a-tag>{{ selectedMonitor.serviceName }}</a-tag>
      </div>

      <a-alert v-if="errorMessage" show-icon type="error" :message="errorMessage" />
      <a-alert v-else-if="!selectedMonitor" show-icon type="warning" message="当前还没有可展示的任务实例。" />
    </a-card>

    <a-card class="monitor-dashboard-card" title="Flink Dashboard" :bordered="false">
      <div class="monitor-dashboard-shell">
        <iframe
          v-if="selectedMonitor?.available"
          :key="frameKey"
          class="monitor-dashboard-frame"
          :src="dashboardURL"
          loading="lazy"
        />
        <div v-else class="monitor-dashboard-empty">
          <p>当前任务还没有可访问的 Flink REST Service。请先确认任务已发布，并等待实例与 `-rest` Service 就绪。</p>
        </div>
      </div>
    </a-card>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ReloadOutlined } from '@ant-design/icons-vue'

import { api } from '../api/client'
import { authState } from '../auth'
import type { JobMonitor } from '../types/domain'

const route = useRoute()
const router = useRouter()
const monitors = ref<JobMonitor[]>([])
const selectedJobId = ref('')
const frameKey = ref(0)
const errorMessage = ref('')
const monitorsLoading = ref(false)

const selectedMonitor = computed(() => monitors.value.find((item) => item.jobId === selectedJobId.value) ?? null)
const dashboardURL = computed(() => `/api/v1/jobs/${selectedJobId.value}/dashboard/`)
const monitorSelectOptions = computed(() =>
  monitors.value.map((monitor) => ({
    label: monitor.jobName,
    value: monitor.jobId,
    description: monitor.available ? '实例可访问' : '实例未就绪',
    keywords: [monitor.namespace, monitor.serviceName, monitor.jobId]
  }))
)

function filterMonitorOption(input: string, option?: { label?: string; value?: string; description?: string; keywords?: string[] }) {
  const keyword = input.trim().toLowerCase()
  if (!keyword) return true
  return [option?.label, option?.value, option?.description, ...(option?.keywords ?? [])]
    .filter(Boolean)
    .some((value) => String(value).toLowerCase().includes(keyword))
}

function pickInitialJobId(items: JobMonitor[]) {
  const routeJobId = String(route.params.jobId ?? '')
  if (routeJobId && items.some((item) => item.jobId === routeJobId)) {
    return routeJobId
  }
  const preferred = items.find((item) => item.available)
  return preferred?.jobId ?? items[0]?.jobId ?? ''
}

async function syncRouteToVisibleMonitor(items: JobMonitor[], nextJobId: string) {
  const routeJobId = String(route.params.jobId ?? '')
  if (routeJobId && !items.some((item) => item.jobId === routeJobId)) {
    await router.replace(nextJobId ? `/monitoring/${nextJobId}` : '/monitoring')
  }
}

async function loadMonitors() {
  errorMessage.value = ''
  monitorsLoading.value = true
  try {
    const items = await api.listJobMonitors()
    monitors.value = items
    const nextJobId = pickInitialJobId(items)
    if (!selectedJobId.value || !items.some((item) => item.jobId === selectedJobId.value)) {
      selectedJobId.value = nextJobId
    }
    await syncRouteToVisibleMonitor(items, nextJobId)
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '加载监控实例失败'
  } finally {
    monitorsLoading.value = false
  }
}

async function reloadMonitors() {
  await loadMonitors()
}

async function handleSelectionChange() {
  if (!selectedJobId.value) {
    return
  }
  await router.replace(`/monitoring/${selectedJobId.value}`)
  reloadDashboard()
}

function reloadDashboard() {
  frameKey.value += 1
}

watch(
  () => route.params.jobId,
  (value) => {
    const routeJobId = String(value ?? '')
    if (routeJobId && routeJobId !== selectedJobId.value) {
      selectedJobId.value = routeJobId
      reloadDashboard()
      return
    }
    if (!routeJobId && selectedJobId.value) {
      reloadDashboard()
    }
  }
)

watch(
  () => authState.currentTenantId,
  async () => {
    selectedJobId.value = ''
    monitors.value = []
    await loadMonitors()
  }
)

onMounted(loadMonitors)
</script>

<style scoped>
.monitor-console {
  display: grid;
  gap: 16px;
}

.monitor-toolbar-card,
.monitor-dashboard-card {
  border: 1px solid rgba(148, 163, 184, 0.18);
  box-shadow: 0 18px 48px rgba(15, 23, 42, 0.08);
}

.monitor-console-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.monitor-console-copy {
  min-width: 0;
}

.monitor-console-copy h3 {
  margin: 0 0 4px;
  color: #0f172a;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.monitor-console-copy p {
  margin: 0;
}

.monitor-console-actions {
  justify-content: flex-end;
}

.monitor-picker {
  width: min(420px, 46vw);
}

.monitor-inline-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 14px;
}

.monitor-inline-meta :deep(.ant-tag) {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.monitor-dashboard-shell {
  min-height: min(66vh, 760px);
}

.monitor-dashboard-frame {
  width: 100%;
  height: min(66vh, 760px);
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #ffffff;
}

.monitor-dashboard-empty {
  min-height: min(66vh, 760px);
  display: grid;
  place-items: center;
  border: 1px dashed #cbd5e1;
  border-radius: 8px;
  background: #f8fafc;
  color: #64748b;
  text-align: center;
}

.monitor-dashboard-empty p {
  max-width: 560px;
  margin: 0;
  line-height: 1.7;
}

@media (max-width: 820px) {
  .monitor-console-head {
    flex-direction: column;
  }

  .monitor-console-actions,
  .monitor-picker {
    width: 100%;
  }
}
</style>
