<template>
  <section class="job-observe-panel">
    <header class="job-observe-head">
      <div class="job-observe-title">
        <h3>Flink Web UI</h3>
        <span v-if="flink" class="job-status" :class="`is-${flinkStateTone(flink.status)}`">
          <i></i>
          {{ flinkStateLabel(flink.status) }}
        </span>
      </div>
      <div class="job-observe-actions">
        <a-button size="small" :disabled="!canRenderDashboard" @click="reloadFrame">刷新</a-button>
        <a-button
          v-if="canRenderDashboard"
          size="small"
          :href="dashboardUrl"
          target="_blank"
          rel="noreferrer"
        >
          新窗口打开
        </a-button>
      </div>
    </header>

    <p class="job-observe-meta">
      <template v-if="flink">
        <span><span class="job-observe-meta-label">Job ID</span><b class="job-mono">{{ flink.flinkJobId }}</b></span>
        <span><span class="job-observe-meta-label">运行时长</span><b>{{ formatDurationSeconds(flink.uptimeSeconds) }}</b></span>
        <span><span class="job-observe-meta-label">最近 Checkpoint</span><b>{{ formatMilliseconds(flink.checkpoints.lastDurationMs) }}</b></span>
        <span><span class="job-observe-meta-label">重启</span><b>{{ formatCount(flink.restarts) }}</b></span>
      </template>
    </p>

    <div v-if="!canRenderDashboard" class="job-empty">
      <strong>{{ runtimeEmptyTitle }}</strong>
      <p>{{ runtimeEmptyNote }}</p>
    </div>

    <div v-else class="job-observe-embed">
      <MockFlinkDashboard v-if="mockMode && flink" :flink="flink" />
      <div v-else-if="mockMode" class="job-empty">
        <strong>正在采集 Flink 运行指标</strong>
        <p>首次打开会等待几十秒，刷新页面后再试一次。</p>
      </div>
      <iframe
        v-else
        :key="frameKey"
        ref="frameRef"
        class="job-observe-frame"
        :src="dashboardUrl"
        loading="lazy"
        title="Flink Dashboard"
        @load="handleFrameLoad"
      />
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'

import MockFlinkDashboard from './MockFlinkDashboard.vue'
import type { SyncJob } from '../../types/domain'
import type { JobObservability } from '../../types/job-observability'
import {
  flinkDashboardPath,
  flinkJobDashboardPath,
  flinkStateLabel,
  flinkStateTone,
  formatCount,
  formatDurationSeconds,
  formatMilliseconds
} from '../../utils/jobObservability'

const props = defineProps<{
  job: SyncJob
  observability: JobObservability | null
  mockMode: boolean
}>()

const frameKey = ref(0)
const frameRef = ref<HTMLIFrameElement | null>(null)
const flink = computed(() => props.observability?.flink ?? null)
const isPublished = computed(() => props.job.status === 'published')
const isBatch = computed(() => props.job.jobType !== 'cdc_yaml' && props.job.syncMode !== 'cdc')
const terminalRun = computed(() => ['success', 'failed', 'canceled', 'offline'].includes(props.job.lastRun?.status ?? ''))
const canRenderDashboard = computed(() => isPublished.value && Boolean(flink.value))
const flinkJobId = computed(() => props.job.lastRun?.flinkJobId?.trim() ?? '')
const dashboardUrl = computed(() => {
  if (!flinkJobId.value) {
    return flinkDashboardPath(props.job.id)
  }
  return flinkJobDashboardPath(props.job.id, flinkJobId.value, props.job.lastRun?.status === 'running')
})

const runtimeEmptyTitle = computed(() => {
  if (isBatch.value && terminalRun.value && !flink.value) return '批任务已完成，运行资源已清理'
  if (props.job.status === 'paused') return '任务已暂停'
  if (!isPublished.value) return '任务尚未发布'
  return '运行资源暂不可用'
})
const runtimeEmptyNote = computed(() =>
  isBatch.value && terminalRun.value && !flink.value
    ? '该批任务的 Flink 资源已按生命周期清理，历史运行记录和日志仍可查看。'
    : props.job.status === 'paused'
    ? '重新发布到 Kubernetes 并拉起 FlinkDeployment 后，这里会展示 Flink 自身的 Dashboard。'
    : '发布到 Kubernetes 并拉起 FlinkDeployment 后，这里会展示 Flink 自身的 Dashboard。'
)

function reloadFrame() {
  frameKey.value += 1
}

// Flink 1.20 的 Web UI 没有“默认收起侧边栏”配置。
// iframe 通过后端同源代理加载，所以这里在 load 后注入最小 CSS：
// - 隐藏左侧导航和顶部的折叠按钮；
// - 让内容区占满宽度。
// 如果 Flink UI 升级导致选择器变化，只是侧边栏恢复展开，不影响功能。
function handleFrameLoad() {
  try {
    const document = frameRef.value?.contentDocument
    if (!document || document.getElementById('lakehouse-flink-embed-style')) {
      return
    }
    const style = document.createElement('style')
    style.id = 'lakehouse-flink-embed-style'
    style.textContent = `
      .ant-layout-sider { display: none !important; }
      .anticon.trigger { display: none !important; }
      .ant-layout { min-width: 0 !important; }
    `
    document.head.appendChild(style)
  } catch {
    // 跨域时无法访问 iframe DOM，保留 Flink 默认布局。
  }
}
</script>
