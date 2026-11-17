// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import type { SyncJob } from '../types/domain'
import type {
  FlinkCheckpointPoint,
  FlinkJobState,
  FlinkJobSummary,
  FlinkOperatorSummary,
  JobObservability
} from '../types/job-observability'
import { buildGrafanaDashboardRef, isStreamMonitoringJob } from '../utils/jobObservability'

interface MockFlinkProfile {
  grafanaJobName: string
  flinkJobId: string
  sourceLagSeconds: number
  emitLagSeconds: number
  sourceIdleSeconds: number
  throughputInPerSecond: number
  checkpointDurationMs: number
  checkpointsCompleted: number
  commitsSuccessful: number
  restarts: number
  startedHoursAgo: number
  taskManagers: number
  slotsTotal: number
  slotsAvailable: number
  checkpointSizeBytes: number
  hasLagSpike?: boolean
  commitRetried?: number
}

const MOCK_FLINK_PROFILES: Record<string, MockFlinkProfile> = {
  'job-growth-orders-cdc': {
    grafanaJobName: 'mysql_autoops_sync_business_server_cdc',
    flinkJobId: '0aeb3003dd7273e38957a9f61deef914',
    sourceLagSeconds: 0.562,
    emitLagSeconds: 0.572,
    sourceIdleSeconds: 0.043,
    throughputInPerSecond: 102,
    checkpointDurationMs: 121,
    checkpointsCompleted: 29000,
    commitsSuccessful: 26000,
    restarts: 0,
    startedHoursAgo: 6.4,
    taskManagers: 2,
    slotsTotal: 4,
    slotsAvailable: 1,
    checkpointSizeBytes: 6.4 * 1024 * 1024,
    hasLagSpike: true
  },
  'job-retail-trade-cdc': {
    grafanaJobName: 'ods_mysql_sample_sync_servers_cdc',
    flinkJobId: '9b2e3419c7fc2a703f3d2435adff3709',
    sourceLagSeconds: 0.445,
    emitLagSeconds: 0.512,
    sourceIdleSeconds: 0.062,
    throughputInPerSecond: 337,
    checkpointDurationMs: 68,
    checkpointsCompleted: 18420,
    commitsSuccessful: 15200,
    restarts: 1,
    startedHoursAgo: 12.7,
    taskManagers: 2,
    slotsTotal: 4,
    slotsAvailable: 2,
    checkpointSizeBytes: 9.8 * 1024 * 1024,
    commitRetried: 2
  }
}

const OPERATOR_TEMPLATES: Array<{ name: string; inRatio: number; outRatio: number; busy: number; backpressure: number }> = [
  { name: 'Source: mysql_cdc', inRatio: 1, outRatio: 1, busy: 18, backpressure: 0 },
  { name: 'Transform: field_mapping', inRatio: 1, outRatio: 1, busy: 12, backpressure: 1.4 },
  { name: 'Sink_Writer: iceberg_sink', inRatio: 1, outRatio: 0.998, busy: 7, backpressure: 2.6 },
  { name: 'Sink_Committer: iceberg_sink', inRatio: 0.12, outRatio: 0.12, busy: 3, backpressure: 0 }
]

function hashString(value: string) {
  let hash = 2166136261
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index)
    hash = Math.imul(hash, 16777619)
  }
  return hash >>> 0
}

function createRandom(seed: number) {
  let state = seed || 1
  return () => {
    state = (state + 0x6d2b79f5) >>> 0
    let value = state
    value = Math.imul(value ^ (value >>> 15), value | 1)
    value ^= value + Math.imul(value ^ (value >>> 7), value | 61)
    return ((value ^ (value >>> 14)) >>> 0) / 4294967296
  }
}

function hashHex(value: string) {
  const random = createRandom(hashString(value))
  return Array.from({ length: 32 }, () => Math.floor(random() * 16).toString(16)).join('')
}

function buildProfile(job: SyncJob): MockFlinkProfile {
  const known = MOCK_FLINK_PROFILES[job.id]
  if (known) {
    return known
  }
  const random = createRandom(hashString(job.id))
  return {
    grafanaJobName: job.name || job.runtimeName || job.id,
    flinkJobId: job.lastRun?.flinkJobId?.trim() || hashHex(job.id),
    sourceLagSeconds: Number((0.18 + random() * 1.6).toFixed(3)),
    emitLagSeconds: Number((0.2 + random() * 1.7).toFixed(3)),
    sourceIdleSeconds: Number((random() * 0.2).toFixed(3)),
    throughputInPerSecond: Math.round(40 + random() * 420),
    checkpointDurationMs: Math.round(40 + random() * 180),
    checkpointsCompleted: Math.round(1200 + random() * 9000),
    commitsSuccessful: Math.round(800 + random() * 8000),
    restarts: Math.floor(random() * 2),
    startedHoursAgo: Number((1 + random() * 20).toFixed(1)),
    taskManagers: job.resources.taskManagerReplicas || 2,
    slotsTotal: (job.resources.taskManagerReplicas || 2) * 2,
    slotsAvailable: 1,
    checkpointSizeBytes: Math.round((2 + random() * 9) * 1024 * 1024),
    hasLagSpike: false
  }
}

function buildSeries(seed: string, count: number, base: number, amplitude: number, options: { spikeIndex?: number; spikeMultiplier?: number } = {}) {
  const random = createRandom(hashString(seed))
  return Array.from({ length: count }, (_, index) => {
    const wave = Math.sin(index / 3.4) * amplitude * 0.45
    const noise = (random() - 0.5) * amplitude
    const value = Math.max(base * 0.08, base + wave + noise)
    if (options.spikeIndex === index && options.spikeMultiplier) {
      return Number((value * options.spikeMultiplier).toFixed(3))
    }
    return Number(value.toFixed(3))
  })
}

function buildCheckpointHistory(seed: string, durationMs: number, sizeBytes: number): FlinkCheckpointPoint[] {
  const random = createRandom(hashString(`${seed}-checkpoint`))
  const now = Date.now()
  return Array.from({ length: 12 }, (_, index) => {
    const ratio = 0.82 + random() * 0.36 + (index === 5 ? 0.65 : 0)
    return {
      at: new Date(now - (11 - index) * 60_000).toISOString(),
      durationMs: Math.round(durationMs * ratio),
      sizeBytes: Math.round(sizeBytes * (0.92 + random() * 0.16))
    }
  })
}

function buildOperators(profile: MockFlinkProfile, parallelism: number): FlinkOperatorSummary[] {
  return OPERATOR_TEMPLATES.map((operator) => ({
    name: operator.name,
    parallelism,
    recordsIn: Math.round(profile.throughputInPerSecond * operator.inRatio),
    recordsOut: Math.round(profile.throughputInPerSecond * operator.outRatio),
    busyPercent: operator.busy,
    backpressurePercent: operator.backpressure
  }))
}

function resolveFlinkStatus(job: SyncJob): FlinkJobState {
  if (job.status === 'draft') return 'CREATED'
  if (job.status === 'paused') return 'CANCELED'
  const status = job.lastRun?.status
  if (status === 'failed') return 'FAILED'
  if (status === 'success') return 'FINISHED'
  if (status === 'canceled' || status === 'offline') return 'CANCELED'
  if (status === 'deploying') return 'INITIALIZING'
  return 'RUNNING'
}

function buildFlinkSummary(job: SyncJob, profile: MockFlinkProfile): FlinkJobSummary {
  const status = resolveFlinkStatus(job)
  const streaming = job.jobType === 'cdc_yaml' || job.syncMode === 'cdc'
  const runStartedAt = job.lastRun?.startedAt || job.lastRun?.triggeredAt
  const startedAt = streaming || !runStartedAt
    ? new Date(Date.now() - profile.startedHoursAgo * 3600_000).toISOString()
    : runStartedAt
  const runFinishedAt = job.lastRun?.finishedAt ? new Date(job.lastRun.finishedAt).getTime() : null
  const startedMs = new Date(startedAt).getTime()
  const uptimeSeconds = runFinishedAt && runFinishedAt > startedMs
    ? Math.round((runFinishedAt - startedMs) / 1000)
    : Math.max(60, Math.round((Date.now() - startedMs) / 1000))
  const parallelism = job.resources.parallelism || 2
  const lagHistory = buildSeries(`${job.id}-lag`, 36, profile.sourceLagSeconds, profile.sourceLagSeconds * 0.35, {
    spikeIndex: profile.hasLagSpike ? 9 : undefined,
    spikeMultiplier: 460
  })
  const emitHistory = buildSeries(`${job.id}-emit`, 36, profile.emitLagSeconds, profile.emitLagSeconds * 0.3)
  const throughputHistory = buildSeries(`${job.id}-throughput`, 36, profile.throughputInPerSecond, profile.throughputInPerSecond * 0.22)
  const checkpointHistory = buildCheckpointHistory(job.id, profile.checkpointDurationMs, profile.checkpointSizeBytes)
  const lastCheckpoint = checkpointHistory[checkpointHistory.length - 1]

  return {
    flinkJobId: profile.flinkJobId,
    jobName: profile.grafanaJobName,
    status,
    startedAt,
    uptimeSeconds,
    parallelism,
    taskManagers: profile.taskManagers,
    slotsTotal: profile.slotsTotal,
    slotsAvailable: profile.slotsAvailable,
    throughputInPerSecond: profile.throughputInPerSecond,
    throughputOutPerSecond: Math.round(profile.throughputInPerSecond * 0.997),
    sourceLagSeconds: status === 'RUNNING' ? lagHistory[lagHistory.length - 1] : null,
    emitLagSeconds: status === 'RUNNING' ? emitHistory[emitHistory.length - 1] : null,
    sourceIdleSeconds: profile.sourceIdleSeconds,
    restarts: profile.restarts,
    checkpoints: {
      completed: profile.checkpointsCompleted,
      failed: 0,
      inProgress: 0,
      lastDurationMs: lastCheckpoint.durationMs,
      lastSizeBytes: lastCheckpoint.sizeBytes,
      lastCompletedAt: lastCheckpoint.at,
      history: checkpointHistory
    },
    commits: {
      pending: 0,
      successful: profile.commitsSuccessful,
      failed: 0,
      retried: profile.commitRetried ?? 0
    },
    errors: {
      source: 0,
      sinkWrite: 0,
      send: 0,
      schemaFailed: 0,
      schemaIgnored: 0
    },
    lagHistory,
    throughputHistory,
    operators: buildOperators(profile, parallelism)
  }
}

export function buildMockJobObservability(job: SyncJob): JobObservability {
  const generatedAt = new Date().toISOString()
  // 同步状态（Flink Dashboard）所有任务都支持；任务监控（Grafana）只对 CDC 实时任务开放
  const grafanaCapable = isStreamMonitoringJob(job)
  const profile = buildProfile(job)

  if (job.status !== 'published') {
    return {
      jobId: job.id,
      streamCapable: grafanaCapable,
      flink: null,
      grafana: null,
      generatedAt
    }
  }

  return {
    jobId: job.id,
    streamCapable: grafanaCapable,
    flink: buildFlinkSummary(job, profile),
    grafana: grafanaCapable ? buildGrafanaDashboardRef(profile.grafanaJobName) : null,
    generatedAt
  }
}
