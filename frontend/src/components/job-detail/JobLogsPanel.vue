<template>
  <section class="job-logs-panel">
    <header class="job-logs-head">
      <div>
        <h3>运行日志</h3>
        <div class="job-logs-meta">
          <span v-if="logs">Pod {{ logs.podName }}</span>
          <span v-if="logs">{{ formatDateTime(logs.collectedAt) }}</span>
          <span v-else>等待日志</span>
        </div>
      </div>
      <a-space>
        <a-button :loading="loading" @click="load(true)">
          <template #icon><ReloadOutlined /></template>
          刷新
        </a-button>
        <a-button :disabled="!logs?.content" @click="copyLogs">
          <template #icon>
            <CheckOutlined v-if="copied" />
            <CopyOutlined v-else />
          </template>
          {{ copied ? '已复制' : '复制' }}
        </a-button>
      </a-space>
    </header>

    <div class="job-logs-bar">
      <a-tag color="processing">自动刷新 10s</a-tag>
      <span>{{ lineCount }} 行</span>
      <span v-if="error" class="job-logs-error">{{ error }}</span>
    </div>

    <div class="job-logs-shell">
      <a-spin v-if="loading && !logs" class="job-logs-loading" />
      <div v-else ref="contentRef" class="job-logs-content">
        <div
          v-for="(line, index) in logLines"
          :key="index"
          class="job-log-line"
          :class="lineTone(line)"
        >
          {{ line || ' ' }}
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { CheckOutlined, CopyOutlined, ReloadOutlined } from '@ant-design/icons-vue'

import { api } from '../../api/client'
import type { RuntimeLogSnapshot, SyncJob } from '../../types/domain'
import { formatDateTime } from '../../utils/jobObservability'

const props = defineProps<{
  job: SyncJob
}>()

const REFRESH_INTERVAL_MS = 10_000
const logs = ref<RuntimeLogSnapshot | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const error = ref('')
const copied = ref(false)
const contentRef = ref<HTMLElement | null>(null)
let refreshTimer: number | null = null
let copyTimer: number | null = null

const logLines = computed(() => {
  const content = logs.value?.content ?? ''
  return content ? content.split('\n') : ['暂无日志输出。']
})
const lineCount = computed(() => (logs.value?.content ? logLines.value.length : 0))

function lineTone(line: string) {
  if (/\bERROR\b|\bFATAL\b/i.test(line)) return 'is-error'
  if (/\bWARN\b/i.test(line)) return 'is-warn'
  return ''
}

function isNearBottom() {
  const element = contentRef.value
  if (!element) return true
  return element.scrollHeight - element.scrollTop - element.clientHeight < 48
}

async function load(manual = false) {
  if (refreshing.value) return
  refreshing.value = true
  if (manual) {
    loading.value = true
  }
  const followTail = isNearBottom()
  try {
    const snapshot = await api.jobRuntimeLogs(props.job.id)
    logs.value = snapshot
    error.value = ''
    await nextTick()
    if (manual || followTail) {
      const element = contentRef.value
      if (element) {
        element.scrollTop = element.scrollHeight
      }
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : '日志加载失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function copyLogs() {
  const content = logs.value?.content ?? ''
  if (!content) return
  try {
    await navigator.clipboard.writeText(content)
    copied.value = true
    if (copyTimer) window.clearTimeout(copyTimer)
    copyTimer = window.setTimeout(() => {
      copied.value = false
      copyTimer = null
    }, 1400)
  } catch {
    error.value = '复制失败，请检查浏览器剪贴板权限'
  }
}

function startAutoRefresh() {
  stopAutoRefresh()
  refreshTimer = window.setInterval(() => {
    if (!document.hidden) {
      void load()
    }
  }, REFRESH_INTERVAL_MS)
}

function stopAutoRefresh() {
  if (refreshTimer === null) return
  window.clearInterval(refreshTimer)
  refreshTimer = null
}

function resetState() {
  logs.value = null
  error.value = ''
  copied.value = false
  if (copyTimer) {
    window.clearTimeout(copyTimer)
    copyTimer = null
  }
}

watch(
  () => props.job.id,
  () => {
    resetState()
    void load(true)
  }
)

onMounted(() => {
  void load(true)
  startAutoRefresh()
})

onBeforeUnmount(() => {
  stopAutoRefresh()
  if (copyTimer) window.clearTimeout(copyTimer)
})
</script>
