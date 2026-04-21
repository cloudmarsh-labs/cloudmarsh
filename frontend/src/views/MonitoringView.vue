<template>
  <section class="monitor-console">
    <PanelCard class="monitor-toolbar-card" title="任务监控">
      <div class="monitor-console-head">
        <div class="monitor-console-copy">
          <h3>{{ selectedMonitor?.jobName ?? '选择任务实例' }}</h3>
        </div>
        <div class="monitor-console-actions">
          <label class="monitor-picker">
            <span>任务实例</span>
            <SearchSelect
              v-model="selectedJobId"
              :options="monitorOptions"
              placeholder="选择任务实例"
              searchable
              @change="handleSelectionChange"
            />
          </label>
          <button class="ghost-button" type="button" @click="reloadMonitors">刷新</button>
          <button class="primary-button" type="button" :disabled="!selectedMonitor?.available" @click="reloadDashboard">
            刷新面板
          </button>
        </div>
      </div>

      <div v-if="selectedMonitor" class="monitor-inline-meta">
        <span class="monitor-inline-chip">
          <span class="status-dot" :class="selectedMonitor.available ? 'monitor-dot-ready' : 'monitor-dot-pending'"></span>
          {{ selectedMonitor.available ? '实例可访问' : '实例未就绪' }}
        </span>
        <span class="monitor-inline-chip">{{ selectedMonitor.namespace }}</span>
        <span class="monitor-inline-chip">{{ selectedMonitor.serviceName }}</span>
      </div>

      <p v-if="errorMessage" class="notice-banner error">{{ errorMessage }}</p>
      <p v-else-if="!selectedMonitor" class="notice-banner error">当前还没有可展示的任务实例。</p>
    </PanelCard>

    <PanelCard class="monitor-dashboard-card" title="Flink Dashboard">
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
    </PanelCard>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { api } from '../api/client'
import { authState } from '../auth'
import PanelCard from '../components/PanelCard.vue'
import SearchSelect from '../components/SearchSelect.vue'
import type { JobMonitor } from '../types/domain'

const route = useRoute()
const router = useRouter()
const monitors = ref<JobMonitor[]>([])
const selectedJobId = ref('')
const frameKey = ref(0)
const errorMessage = ref('')

const selectedMonitor = computed(() => monitors.value.find((item) => item.jobId === selectedJobId.value) ?? null)
const dashboardURL = computed(() => `/api/v1/jobs/${selectedJobId.value}/dashboard/`)
const monitorOptions = computed(() =>
  monitors.value.map((monitor) => ({
    label: monitor.jobName,
    value: monitor.jobId,
    description: monitor.available ? '实例可访问' : '实例未就绪',
    keywords: [monitor.namespace, monitor.serviceName]
  }))
)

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
