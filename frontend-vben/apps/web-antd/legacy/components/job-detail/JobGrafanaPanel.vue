<template>
  <section class="job-observe-panel">
    <header class="job-observe-head">
      <div class="job-observe-title">
        <h3>Grafana 任务监控</h3>
        <span class="job-observe-sub">{{ grafana?.title || 'Flink CDC 数据健康' }}</span>
      </div>
      <div class="job-observe-actions">
        <a-button size="small" :disabled="!canRenderDashboard" :loading="signedLoading" @click="reloadFrame">刷新</a-button>
        <a-button
          v-if="canRenderDashboard && grafana"
          size="small"
          :href="grafana.url"
          target="_blank"
          rel="noreferrer"
        >
          打开 Grafana
        </a-button>
      </div>
    </header>

    <p class="job-observe-meta">
      <template v-if="grafana">
        <span><span class="job-observe-meta-label">看板</span><b class="job-mono">{{ grafana.dashboardUid }}</b></span>
        <span>
          <span class="job-observe-meta-label">job_name</span>
          <b class="job-mono job-observe-meta-strong" :title="grafana.jobName">{{ grafana.jobName }}</b>
        </span>
        <span><span class="job-observe-meta-label">范围</span><b>Last 3 hours · {{ grafana.refresh }}</b></span>
      </template>
    </p>

    <div v-if="!streamCapable" class="job-empty">
      <strong>批任务暂未接入 Grafana 任务监控</strong>
      <p>当前只对 CDC 实时任务映射 Flink CDC 看板，后续版本会补充批任务的监控面板。</p>
    </div>

    <div v-else-if="!canRenderDashboard" class="job-empty">
      <strong>{{ runtimeEmptyTitle }}</strong>
      <p>{{ runtimeEmptyNote }}</p>
    </div>

    <div v-else class="job-observe-embed">
      <MockGrafanaDashboard v-if="showMock && flink && grafana" :flink="flink" :grafana="grafana" />
      <div v-else-if="showMock" class="job-empty">
        <strong>正在采集 Grafana 指标</strong>
        <p>刷新页面后会重新拉取 Flink CDC 看板数据。</p>
      </div>
      <div v-else-if="signedError" class="job-empty">
        <strong>Grafana 单点登录未配置</strong>
        <p>{{ signedError }}</p>
      </div>
      <div v-else-if="signedMode && !signedUrl" class="job-empty">
        <strong>正在获取 Grafana 访问凭证</strong>
        <p>正在用当前湖仓账号换取 Grafana 临时访问地址。</p>
      </div>
      <iframe
        v-else
        :key="frameKey"
        class="job-observe-frame"
        :src="embedUrl"
        loading="lazy"
        referrerpolicy="no-referrer"
        title="Grafana 任务监控"
      />
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'

import { api } from '../../api/client'
import MockGrafanaDashboard from './MockGrafanaDashboard.vue'
import type { SyncJob } from '../../types/domain'
import type { GrafanaDashboardRef, JobObservability } from '../../types/job-observability'
import {
  buildGrafanaEmbedUrl,
  canUseGrafanaDevProxy,
  isStreamMonitoringJob,
  type GrafanaEmbedMode
} from '../../utils/jobObservability'

const props = defineProps<{
  job: SyncJob
  observability: JobObservability | null
  grafana: GrafanaDashboardRef | null
  mockMode: boolean
}>()

const frameKey = ref(0)
const signedUrl = ref('')
const signedError = ref('')
const signedLoading = ref(false)
let signedRequestSeq = 0

const flink = computed(() => props.observability?.flink ?? null)
const streamCapable = computed(() => isStreamMonitoringJob(props.job))
const isPublished = computed(() => props.job.status === 'published')
const canRenderDashboard = computed(() => streamCapable.value && isPublished.value && Boolean(flink.value))

const legacyMode = computed<GrafanaEmbedMode | null>(() => {
  if (props.mockMode) return 'mock'
  // 生产构建只走后端 JWT SSO，避免环境变量误配成直连/开发代理。
  if (!import.meta.env.DEV) return null
  const configured = String(import.meta.env.VITE_GRAFANA_EMBED_MODE ?? '').toLowerCase()
  if (configured === 'direct') return 'direct'
  if (configured === 'proxy' && canUseGrafanaDevProxy()) return 'proxy'
  return null
})
const showMock = computed(() => props.mockMode)
const signedMode = computed(() => !props.mockMode && !legacyMode.value)
const embedUrl = computed(() => {
  if (signedMode.value) return signedUrl.value
  if (legacyMode.value && props.grafana) return buildGrafanaEmbedUrl(props.grafana, legacyMode.value)
  return ''
})

const runtimeEmptyTitle = computed(() => {
  if (streamCapable.value && isPublished.value && !flink.value) return '运行资源暂不可用'
  return props.job.status === 'paused' ? '任务已暂停' : '任务尚未发布'
})
const runtimeEmptyNote = computed(() =>
  streamCapable.value && isPublished.value && !flink.value
    ? '当前没有可用的 Flink 运行资源，历史运行记录和日志仍可查看。'
    : props.job.status === 'paused'
    ? '重新发布并拉起 Flink 作业后，任务监控会按 Flink job_name 自动映射到 Grafana 看板。'
    : '发布并拉起 Flink 作业后，任务监控会按 Flink job_name 自动映射到 Grafana 看板。'
)

async function loadSignedUrl() {
  if (!signedMode.value || !canRenderDashboard.value) return
  const seq = ++signedRequestSeq
  signedLoading.value = true
  signedError.value = ''
  try {
    const result = await api.getJobGrafanaEmbedUrl(props.job.id)
    if (seq !== signedRequestSeq) return
    signedUrl.value = result.url
    frameKey.value += 1
  } catch (error) {
    if (seq !== signedRequestSeq) return
    signedUrl.value = ''
    signedError.value = error instanceof Error ? error.message : 'Grafana 访问地址获取失败'
  } finally {
    if (seq === signedRequestSeq) {
      signedLoading.value = false
    }
  }
}

function reloadFrame() {
  if (signedMode.value) {
    void loadSignedUrl()
    return
  }
  frameKey.value += 1
}

onMounted(() => {
  void loadSignedUrl()
})

watch(
  () => props.job.id,
  () => {
    signedUrl.value = ''
    signedError.value = ''
    void loadSignedUrl()
  }
)

watch(canRenderDashboard, (value) => {
  if (value) {
    void loadSignedUrl()
  }
})
</script>
