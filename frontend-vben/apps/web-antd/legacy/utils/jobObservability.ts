import type { SyncJob } from '../types/domain'
import type { FlinkJobState, GrafanaDashboardRef } from '../types/job-observability'

const DEFAULT_GRAFANA_BASE_URL = 'http://localhost:3000'
const DEFAULT_GRAFANA_DASHBOARD_UID = 'flink-cdc-lag'
const DEFAULT_GRAFANA_DASHBOARD_SLUG = 'flink-cdc-e695b0-e68dae-e581a5-e5bab7'
const DEFAULT_GRAFANA_DASHBOARD_TITLE = 'Flink CDC 数据健康'
const DEFAULT_GRAFANA_TIMEZONE = 'Asia/Shanghai'
const DEFAULT_GRAFANA_FROM = 'now-3h'
const DEFAULT_GRAFANA_TO = 'now'
const DEFAULT_GRAFANA_REFRESH = '30s'
const DEFAULT_GRAFANA_PROXY_PORT = '3001'
const LAKEHOUSE_SOURCE_ID = '__lakehouse__'

export type GrafanaEmbedMode = 'mock' | 'proxy' | 'direct'

function envValue(key: string, fallback = '') {
  const value = (import.meta.env as Record<string, string | undefined>)[key]
  return value?.trim() || fallback
}

function trimTrailingSlash(value: string) {
  return value.replace(/\/+$/, '')
}

export const grafanaSettings = {
  get baseUrl() {
    return trimTrailingSlash(envValue('VITE_GRAFANA_BASE_URL', DEFAULT_GRAFANA_BASE_URL))
  },
  get dashboardUid() {
    return envValue('VITE_GRAFANA_DASHBOARD_UID', DEFAULT_GRAFANA_DASHBOARD_UID)
  },
  get dashboardSlug() {
    return envValue('VITE_GRAFANA_DASHBOARD_SLUG', DEFAULT_GRAFANA_DASHBOARD_SLUG)
  },
  get dashboardTitle() {
    return envValue('VITE_GRAFANA_DASHBOARD_TITLE', DEFAULT_GRAFANA_DASHBOARD_TITLE)
  },
  get proxyPort() {
    return envValue('VITE_GRAFANA_PROXY_PORT', DEFAULT_GRAFANA_PROXY_PORT)
  }
}

export function isLakehouseEndpoint(sourceId?: string) {
  return !sourceId || sourceId === LAKEHOUSE_SOURCE_ID
}

/**
 * 按批次非 CDC 同步的数据任务（SQL 加工、Doris、数据加速、补数克隆）暂不接入实时看板。
 * 历史任务可能没有 jobType，用 syncMode 兜底判断 CDC。
 */
export function isStreamMonitoringJob(job: Pick<SyncJob, 'jobType' | 'syncMode' | 'cloneKind'>) {
  if (job.cloneKind === 'manual_backfill') {
    return false
  }
  if (job.jobType === 'acceleration') {
    return false
  }
  return job.jobType === 'cdc_yaml' || job.syncMode === 'cdc'
}

/**
 * 后端 CDC YAML 模板里 pipeline.name 取的是任务名，Prometheus 的 job_name
 * 默认也是它，所以优先用 name，runtimeName 只作为兜底。
 */
export function normalizeGrafanaJobName(value: string) {
  return value.trim().replace(/[^a-zA-Z0-9_]/g, '_')
}

export function defaultGrafanaJobName(job: Pick<SyncJob, 'runtimeName' | 'name' | 'id'>) {
  // Flink/Prometheus 的 job_name label 会把非字母数字下划线字符替换成下划线。
  return normalizeGrafanaJobName(job.name?.trim() || job.runtimeName?.trim() || job.id)
}

export function buildGrafanaDashboardRef(jobName: string): GrafanaDashboardRef {
  const params = new URLSearchParams({
    orgId: '1',
    from: DEFAULT_GRAFANA_FROM,
    to: DEFAULT_GRAFANA_TO,
    timezone: DEFAULT_GRAFANA_TIMEZONE,
    'var-job_name': jobName,
    refresh: DEFAULT_GRAFANA_REFRESH
  })
  const path = `/d/${grafanaSettings.dashboardUid}/${grafanaSettings.dashboardSlug}?${params.toString()}&kiosk`
  return {
    title: grafanaSettings.dashboardTitle,
    dashboardUid: grafanaSettings.dashboardUid,
    dashboardSlug: grafanaSettings.dashboardSlug,
    orgId: 1,
    jobName,
    from: DEFAULT_GRAFANA_FROM,
    to: DEFAULT_GRAFANA_TO,
    refresh: DEFAULT_GRAFANA_REFRESH,
    timezone: DEFAULT_GRAFANA_TIMEZONE,
    path,
    url: `${grafanaSettings.baseUrl}${path}`
  }
}

/** 默认跟随 Mock 开关：Mock 环境用内置看板，真实环境直连 Grafana */
export function resolveGrafanaEmbedMode(fallback: GrafanaEmbedMode): GrafanaEmbedMode {
  const configured = envValue('VITE_GRAFANA_EMBED_MODE').toLowerCase()
  if (configured === 'mock' || configured === 'proxy' || configured === 'direct') {
    return configured
  }
  return fallback
}

export function canUseGrafanaDevProxy() {
  if (typeof window === 'undefined') {
    return false
  }
  return ['localhost', '127.0.0.1'].includes(window.location.hostname)
}

/**
 * proxy 模式走 Vite 开发代理（补 Basic Auth 并去掉 X-Frame-Options），
 * direct 模式要求 Grafana 自己开启 allow_embedding 并允许匿名或同源登录访问。
 */
export function buildGrafanaEmbedUrl(dashboard: GrafanaDashboardRef, mode: GrafanaEmbedMode) {
  if (mode === 'direct') {
    return dashboard.url
  }
  if (mode === 'proxy') {
    if (!canUseGrafanaDevProxy()) {
      return ''
    }
    // 代理只监听 127.0.0.1，localhost 也统一走 IPv4，避免 ::1 连接失败
    const host = window.location.hostname === 'localhost' ? '127.0.0.1' : window.location.hostname
    return `${window.location.protocol}//${host}:${grafanaSettings.proxyPort}${dashboard.path}`
  }
  return ''
}

export function flinkDashboardPath(jobId: string) {
  return `/api/v1/jobs/${encodeURIComponent(jobId)}/dashboard/`
}

export function flinkJobDashboardPath(jobId: string, flinkJobId: string, running: boolean) {
  const phase = running ? 'running' : 'completed'
  return `${flinkDashboardPath(jobId)}#/job/${phase}/${encodeURIComponent(flinkJobId)}/overview`
}

const FLINK_STATE_LABELS: Record<FlinkJobState, string> = {
  INITIALIZING: '初始化中',
  CREATED: '已创建',
  RUNNING: '运行中',
  FAILING: '失败中',
  FAILED: '已失败',
  CANCELLING: '取消中',
  CANCELED: '已取消',
  FINISHED: '已完成',
  RESTARTING: '重启中',
  SUSPENDED: '已挂起',
  RECONCILING: '调和中'
}

export function flinkStateLabel(state?: FlinkJobState | null) {
  return state ? FLINK_STATE_LABELS[state] ?? state : '未知'
}

export function flinkStateTone(state?: FlinkJobState | null) {
  if (state === 'RUNNING') return 'success'
  if (state === 'FINISHED') return 'neutral'
  if (state === 'INITIALIZING' || state === 'CREATED' || state === 'RESTARTING' || state === 'RECONCILING') {
    return 'info'
  }
  if (state === 'FAILING' || state === 'FAILED') return 'danger'
  if (state === 'CANCELLING' || state === 'CANCELED' || state === 'SUSPENDED') return 'muted'
  return 'neutral'
}

export function jobTypeLabel(job: Pick<SyncJob, 'jobType' | 'syncMode' | 'cloneKind'>) {
  if (job.cloneKind === 'manual_backfill') return '补数任务'
  if (job.jobType === 'acceleration') return '数据加速任务'
  if (job.jobType === 'cdc_yaml') return 'CDC YAML 任务'
  if (job.jobType === 'doris_sync') return 'Doris 同步任务'
  return 'SQL 加工任务'
}

export function jobTypeTagColor(job: Pick<SyncJob, 'jobType' | 'syncMode' | 'cloneKind'>) {
  if (job.cloneKind === 'manual_backfill') return 'volcano'
  if (job.jobType === 'acceleration') return 'gold'
  if (job.jobType === 'doris_sync') return 'geekblue'
  if (job.jobType === 'cdc_yaml' || job.syncMode === 'cdc') return 'purple'
  return 'blue'
}

export function syncModeLabel(job: Pick<SyncJob, 'syncMode' | 'jobType' | 'cloneKind'>) {
  if (job.cloneKind === 'manual_backfill') return '补数'
  if (job.jobType === 'acceleration') return '常驻加速'
  if (job.jobType === 'doris_sync') return job.syncMode === 'incremental' ? '周期增量' : '全量一次'
  if (job.jobType === 'cdc_yaml' || job.syncMode === 'cdc') return 'CDC 实时'
  if (job.syncMode === 'incremental') return '增量'
  return '全量'
}

export function sourceTypeLabel(type?: string) {
  if (type === 'mysql') return 'MySQL'
  if (type === 'clickhouse') return 'ClickHouse'
  if (type === 'mongodb') return 'MongoDB'
  if (type === 'excel') return 'Excel'
  return '湖仓'
}

export function formatDateTime(value?: string | null) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return date.toLocaleString('zh-CN', { hour12: false })
}

export function formatDateShort(value?: string | null) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return `${date.getMonth() + 1}-${String(date.getDate()).padStart(2, '0')} ${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`
}

export function formatDurationSeconds(totalSeconds?: number | null) {
  if (totalSeconds == null || !Number.isFinite(totalSeconds) || totalSeconds <= 0) {
    return '-'
  }
  const seconds = Math.floor(totalSeconds)
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (days > 0) return `${days} 天 ${hours} 小时`
  if (hours > 0) return `${hours} 小时 ${minutes} 分`
  if (minutes > 0) return `${minutes} 分钟`
  return `${seconds} 秒`
}

export function formatDurationBetween(startedAt?: string | null, finishedAt?: string | null) {
  if (!startedAt) return '-'
  const start = new Date(startedAt).getTime()
  const end = finishedAt ? new Date(finishedAt).getTime() : Date.now()
  if (!Number.isFinite(start) || !Number.isFinite(end) || end < start) return '-'
  return formatDurationSeconds((end - start) / 1000)
}

export function formatSeconds(value?: number | null) {
  if (value == null || !Number.isFinite(value)) return 'No data'
  if (value < 0) return 'No data'
  if (value < 1) return `${Math.round(value * 1000)} ms`
  if (value < 60) return `${value.toFixed(2)} s`
  if (value < 3600) return `${(value / 60).toFixed(2)} min`
  return `${(value / 3600).toFixed(2)} h`
}

export function formatMilliseconds(value?: number | null) {
  if (value == null || !Number.isFinite(value)) return 'No data'
  if (value < 1000) return `${Math.round(value)} ms`
  return `${(value / 1000).toFixed(2)} s`
}

export function formatBytes(value?: number | null) {
  if (value == null || !Number.isFinite(value) || value < 0) return 'No data'
  if (value < 1024) return `${Math.round(value)} B`
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`
  if (value < 1024 * 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`
  return `${(value / 1024 / 1024 / 1024).toFixed(2)} GB`
}

export function formatCount(value?: number | null) {
  if (value == null || !Number.isFinite(value)) return '0'
  if (Math.abs(value) >= 1_000_000) return `${(value / 1_000_000).toFixed(1)} M`
  if (Math.abs(value) >= 10_000) return `${(value / 1000).toFixed(0)} K`
  return new Intl.NumberFormat('zh-CN').format(value)
}

export function formatPercent(value?: number | null, digits = 0) {
  if (value == null || !Number.isFinite(value)) return '0%'
  return `${value.toFixed(digits)}%`
}

export function formatShortId(value?: string | null, length = 12) {
  if (!value) return '-'
  if (value.length <= length) return value
  return `${value.slice(0, length)}…`
}

export function jobTargetPath(job: Pick<SyncJob, 'targetCatalog' | 'targetDatabase' | 'targetTable'>) {
  return [job.targetCatalog, job.targetDatabase, job.targetTable].filter(Boolean).join('.')
}

export function jobSourcePath(job: Pick<SyncJob, 'sourceCatalog' | 'sourceDatabase' | 'sourceTable'>) {
  return [job.sourceCatalog, job.sourceDatabase, job.sourceTable].filter(Boolean).join('.')
}
