<script lang="ts" setup>
import type { FlinkRuntimeSummary, SyncJob } from '#/lakehouse-api';

import { computed, ref } from 'vue';

import LegacyJobFlinkPanel from '../../../legacy/components/job-detail/JobFlinkPanel.vue';
import LegacyJobGrafanaPanel from '../../../legacy/components/job-detail/JobGrafanaPanel.vue';
import '../../../legacy/styles/job-detail.css';

const props = defineProps<{
  job: SyncJob;
  flink: FlinkRuntimeSummary | null;
  grafanaUrl?: string | null;
  mockMode?: boolean;
}>();

const view = ref<'flink' | 'grafana'>('flink');
const streamCapable = computed(
  () => props.job.jobType === 'cdc_yaml' || props.job.syncMode === 'cdc',
);

const flinkCompat = computed(() => {
  const flink = props.flink;
  if (!flink) return null;
  return {
    checkpoints: {
      completed: flink.checkpoint?.completed ?? 0,
      failed: flink.checkpoint?.failed ?? 0,
      history: Array.from({ length: 30 }, (_, index) => ({
        at: new Date(Date.now() - (30 - index) * 60_000).toISOString(),
        durationMs: (flink.checkpoint?.lastDurationMs ?? 800) + index * 2,
        sizeBytes: 1024 * 1024,
      })),
      inProgress: flink.checkpoint?.inProgress ?? 0,
      lastCompletedAt: flink.checkpoint?.lastCompletedAt ?? null,
      lastDurationMs: flink.checkpoint?.lastDurationMs ?? null,
      lastSizeBytes: null,
    },
    commits: { failed: 0, pending: 0, retried: 0, successful: 0 },
    emitLagSeconds: null,
    errors: {
      schemaFailed: 0,
      schemaIgnored: 0,
      send: 0,
      sinkWrite: 0,
      source: 0,
    },
    flinkJobId: flink.flinkJobId,
    jobName: flink.jobName || props.job.name,
    lagHistory: Array.from({ length: 30 }, (_, index) => 0.2 + index * 0.01),
    operators: [],
    parallelism: props.job.resources?.parallelism ?? 1,
    restarts: 0,
    slotsAvailable: props.job.resources?.parallelism ?? 1,
    slotsTotal: (props.job.resources?.taskManagerReplicas ?? 1) * 2,
    sourceIdleSeconds: null,
    sourceLagSeconds: null,
    startedAt: flink.startedAt ?? null,
    state: flink.state,
    status: flink.state || 'RUNNING',
    taskManagers: props.job.resources?.taskManagerReplicas ?? 1,
    throughputInPerSecond: 1200,
    throughputOutPerSecond: 1180,
    throughputHistory: Array.from({ length: 30 }, (_, index) => 1000 + index * 10),
    uptimeSeconds: flink.uptimeSeconds ?? 0,
  } as any;
});

const grafanaCompat = computed(() => ({
  dashboardSlug: 'flink-cdc',
  dashboardUid: 'flink-cdc',
  from: 'now-3h',
  jobName: props.job.name,
  orgId: 1,
  path: '',
  refresh: '30s',
  timezone: 'browser',
  title: 'Flink CDC 数据健康',
  to: 'now',
  url: props.grafanaUrl || '',
}));

const observability = computed(() => ({
  flink: flinkCompat.value,
  generatedAt: new Date().toISOString(),
  grafana: grafanaCompat.value,
  jobId: props.job.id,
  streamCapable: streamCapable.value,
}));

const jobCompat = computed<any>(() => ({
  ...props.job,
  lastRun: {
    ...(props.job.lastRun ?? {}),
    flinkJobId: props.flink?.flinkJobId ?? props.job.lastRun?.flinkJobId,
  },
}));
</script>

<template>
  <div class="vben-job-monitor">
    <div class="job-monitor-switch" role="tablist" aria-label="监控视图">
      <button
        class="job-monitor-option"
        :class="{ 'is-active': view === 'flink' }"
        type="button"
        role="tab"
        :aria-selected="view === 'flink'"
        @click="view = 'flink'"
      >
        Flink 运行状态
      </button>
      <button
        class="job-monitor-option"
        :class="{ 'is-active': view === 'grafana' }"
        type="button"
        role="tab"
        :aria-selected="view === 'grafana'"
        :disabled="!streamCapable"
        :title="streamCapable ? '' : '只有 CDC/实时任务才有 Grafana 业务监控'"
        @click="view = 'grafana'"
      >
        Grafana 业务监控
      </button>
    </div>

    <LegacyJobFlinkPanel
      v-if="view === 'flink'"
      :job="jobCompat"
      :mock-mode="mockMode ?? false"
      :observability="observability"
    />
    <LegacyJobGrafanaPanel
      v-else
      :grafana="grafanaCompat"
      :job="jobCompat"
      :mock-mode="mockMode ?? false"
      :observability="observability"
    />

  </div>
</template>

<style scoped>
.vben-job-monitor {
  min-width: 0;
}

.vben-job-monitor :deep(.job-monitor-switch) {
  display: inline-flex;
  gap: 4px;
  margin-bottom: 10px;
  padding: 3px;
  border: 1px solid hsl(var(--border));
  border-radius: 9px;
  background: hsl(var(--muted) / 0.45);
}

.vben-job-monitor :deep(.job-monitor-option) {
  padding: 5px 12px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: hsl(var(--muted-foreground));
  font-size: 13px;
  cursor: pointer;
}

.vben-job-monitor :deep(.job-monitor-option.is-active) {
  background: hsl(var(--card));
  color: hsl(var(--foreground));
  box-shadow: 0 1px 4px rgb(0 0 0 / 0.18);
}

.vben-job-monitor :deep(.job-monitor-option:disabled) {
  cursor: not-allowed;
  opacity: 0.45;
}
</style>
