<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { Page } from '@vben/common-ui';

import { streamJobRuntimeLogAnalysis } from '#/api/lakehouse-stream';
import { authState } from '#/auth';

import LegacyJobInfoPanel from '../../../legacy/components/job-detail/JobInfoPanel.vue';
import AntJobRunEvents from '../../../legacy/components/AntJobRunEvents.vue';
import JobErrorSummary from './components/JobErrorSummary.vue';
import JobConfigPanel from './job-config-panel.vue';
import JobMonitorLegacy from './job-monitor-legacy.vue';
import { aiEnabled } from '#/platform-features';

import LineageFlowCanvas from '../../../legacy/components/LineageFlowCanvas.vue';
import '../../../legacy/styles/lineage-map.css';
import { Button, Card, Descriptions, Modal, Space, Table, Tag, message } from 'ant-design-vue';
import LakehouseDetailToolbar from '#/components/LakehouseDetailToolbar.vue';
import { resourceFormValuesForEdit } from './utils/jobResourceDefaults';
import {
  formatRunDuration,
  isLiveRun,
  jobRuntimeTag,
  jobStatusTagColor,
  jobVersionTagText,
  latestReleaseVersion,
  releasePublisherName,
  releaseStatusColor,
  releaseStatusLabel,
} from './utils/jobDetail';

import {
  api,
  type ArtifactPreview,
  type FlinkRuntimeSummary,
  type JobRelease,
  type JobRun,
  type JobRunStatus,
  type LineageEdge,
  type LineageNode,
  type RuntimeLogSnapshot,
  type SyncJob,
} from '#/lakehouse-api';

const route = useRoute();
const router = useRouter();
const loading = ref(false);
const releaseLoading = ref(false);
const runtimeDeleting = ref(false);
let loadSeq = 0;
const monitorLoading = ref(false);
const error = ref('');
type JobDetailTab = 'info' | 'runs' | 'monitor' | 'lineage' | 'logs' | 'releases';
const activeKey = ref<JobDetailTab>('info');
const configOpen = ref(false);
const job = ref<SyncJob | null>(null);
const runs = ref<JobRun[]>([]);
const runDurationNow = ref(Date.now());
let runDurationTimer: number | undefined;
const releases = ref<JobRelease[]>([]);
const releasesLoading = ref(false);
const releaseActionId = ref('');
let releaseSeq = 0;
let releaseRequestJobId = '';
let releasesLoadedJobId = '';
let releaseRequestPromise: Promise<void> | null = null;
const releaseColumns = [
  { title: '版本', key: 'version', width: 100 },
  { title: '发布人', key: 'createdBy', width: 170 },
  { title: '发布时间', key: 'createdAt', width: 190 },
  { title: '当前状态', key: 'status', width: 120 },
  { title: '操作', key: 'actions', width: 160, fixed: 'right' as const },
];
const jobSources = ref<any[]>([]);
const flink = ref<FlinkRuntimeSummary | null>(null);
const logsLoading = ref(false);
const logsCopied = ref(false);
let detailActive = true;
let logsTimer: number | undefined;
let runtimeLogsController: AbortController | undefined;
const runtimeLogsUnavailable = ref(false);
let copiedTimer: number | undefined;
const runtimeLogRef = ref<HTMLElement | null>(null);
const runtimeLogFollowTail = ref(true);
const RUNTIME_LOG_TAIL_THRESHOLD_PX = 48;
const LOGS_REFRESH_INTERVAL_MS = 10_000;
const logAiOpen = ref(false);
const logAiLoading = ref(false);
const logAiError = ref('');
const logAiResult = ref('');
let logAiController: AbortController | null = null;
const runtimeLogs = ref<RuntimeLogSnapshot | null>(null);
const lineageLoading = ref(false);
const lineageError = ref('');
const lineageFullMap = ref<{ nodes: LineageNode[]; edges: LineageEdge[] } | null>(null);
const lineageEdges = ref<LineageEdge[]>([]);
const lineageNodes = ref<LineageNode[]>([]);
const lineageFlowEnabled = ref(true);
const lineageDetailHidden = ref(false);
const lineageDetailDeactivated = ref(false);
type LineageInspection =
  | { type: 'node'; id: string; node: LineageNode }
  | { type: 'edge'; id: string; edge: LineageEdge };
const lineageInspection = ref<LineageInspection | null>(null);

const artifact = ref<ArtifactPreview | null>(null);
const isLocalMock = import.meta.env.DEV && (import.meta.env.VITE_LAKEHOUSE_MOCK === 'true' || new URLSearchParams(window.location.search).get('mock') === '1');

const runColumns = [
  { title: '状态', key: 'status', width: 110 },
  { title: '触发时间', key: 'triggeredAt', width: 160 },
  { title: '运行时长', key: 'duration', width: 110 },
  { title: '开始时间', key: 'startedAt', width: 160 },
  { title: '结束时间', key: 'finishedAt', width: 160 },
  { title: 'Flink Job ID', key: 'flinkJobId', width: 190 },
  { title: 'K8s Job', key: 'kubernetesJobName', width: 170 },
  { title: '错误摘要', key: 'errorSummary', width: 180, fixed: 'right' as const },
];

const currentReleaseVersion = computed(() => latestReleaseVersion(releases.value));
const runtimeTag = computed(() => jobRuntimeTag(job.value));
const versionTagText = computed(() =>
  jobVersionTagText(job.value?.status, currentReleaseVersion.value),
);

function releasePublisher(record: JobRelease) {
  return releasePublisherName(record.createdBy, authState.user);
}

function releaseStatus(record: JobRelease) {
  return releaseStatusLabel(record, currentReleaseVersion.value, job.value?.status);
}

function releaseStatusColorFor(record: JobRelease) {
  return releaseStatusColor(record, currentReleaseVersion.value, job.value?.status);
}

function clearConfigQuery() {
  if (!route.query.panel) return;
  const query = { ...route.query };
  delete query.panel;
  void router.replace({ query });
}

function openConfig() {
  if (!job.value) return;
  configOpen.value = true;
}

function closeConfig() {
  configOpen.value = false;
  clearConfigQuery();
}

async function handleConfigSaved(updated: SyncJob) {
  // Keep the configuration drawer open after saving so the generated
  // artifacts below the form update immediately, matching the legacy detail
  // page's edit flow.
  job.value = updated;
  // Refresh dependent data in the background; do not re-trigger the Page skeleton.
  try {
    const runResult = await api.getJobRuns(updated.id);
    runs.value = runResult.recentRuns ?? [];
    artifact.value = await api.previewJob(updated.id).catch(() => artifact.value);
    if (artifact.value) {
      job.value = {
        ...job.value,
        resources: resourceFormValuesForEdit(updated.resources),
      };
    }
    jobSources.value = await api.getUsableSources().catch(() => jobSources.value);
  } catch {
    // Keep the saved job visible even if the background refresh fails.
  }
}

async function handleConfigSyncFailed(updated: SyncJob) {
  // The task update is persisted even when the follow-up CronJob sync fails.
  // Keep the drawer open, refresh the detail state, and let the user correct
  // the schedule just like the legacy detail page.
  job.value = updated;
  try {
    const runResult = await api.getJobRuns(updated.id);
    runs.value = runResult.recentRuns ?? [];
    artifact.value = await api.previewJob(updated.id).catch(() => artifact.value);
    if (artifact.value) {
      job.value = {
        ...job.value,
        resources: resourceFormValuesForEdit(updated.resources),
      };
    }
  } catch {
    // Preserve the just-saved task values if a best-effort refresh is down.
  }
}

async function loadJob() {
  const id = String(route.params.id ?? '');
  if (!id) return;
  const seq = ++loadSeq;
  loading.value = true;
  error.value = '';
  runs.value = [];
  artifact.value = null;
  jobSources.value = [];
  try {
    const loadedJob = await api.getJob(id);
    if (seq !== loadSeq) return;
    void loadReleasesForJob(id, { force: true, silent: true });
    const runResult = await api.getJobRuns(id);
    if (seq !== loadSeq) return;
    runs.value = runResult.recentRuns ?? [];
    if (!artifact.value) {
      artifact.value = await api.previewJob(id).catch(() => null);
    }
    job.value = {
      ...loadedJob,
      resources: resourceFormValuesForEdit(loadedJob.resources),
    };
    jobSources.value = await api.getUsableSources().catch(() => []);
    // A direct list -> logs navigation activates the tab before the task
    // request resolves. Retry the tab's data load once the task is ready.
    activateDetailTab(activeKey.value);
  } catch (cause) {
    if (seq !== loadSeq) return;
    error.value = cause instanceof Error ? cause.message : '任务详情加载失败';
    message.error(error.value);
  } finally {
    if (seq === loadSeq) loading.value = false;
  }
}

async function loadMonitor() {
  if (!job.value) return;
  const isBatch = job.value.jobType !== 'cdc_yaml' && job.value.syncMode !== 'cdc';
  const terminalRun = new Set<JobRunStatus>(['success', 'failed', 'canceled', 'offline']);
  // Batch Flink resources are intentionally destroyed after a terminal run.
  // Keep the monitor tab available, but do not ask for a live dashboard that
  // cannot exist anymore.
  if (isBatch && terminalRun.has(job.value.lastRun?.status as JobRunStatus)) {
    flink.value = null;
    return;
  }
  monitorLoading.value = true;
  try {
    flink.value = await api.getJobFlinkSummary(job.value.id);
  } catch (cause) {
    if (!(isBatch && terminalRun.has(job.value.lastRun?.status as JobRunStatus))) {
      message.error(cause instanceof Error ? cause.message : 'Flink 状态加载失败');
    }
  } finally {
    monitorLoading.value = false;
  }
}

function handleRuntimeLogScroll() {
  const preview = runtimeLogRef.value;
  if (!preview) return;
  runtimeLogFollowTail.value = preview.scrollHeight - preview.scrollTop - preview.clientHeight <= RUNTIME_LOG_TAIL_THRESHOLD_PX;
}

async function restoreRuntimeLogScroll(followTail: boolean, preservedScrollTop: number) {
  await nextTick();
  const preview = runtimeLogRef.value;
  if (!preview) return;
  preview.scrollTop = followTail ? preview.scrollHeight : Math.min(preservedScrollTop, preview.scrollHeight);
}

async function loadRuntimeLogs(silent = false) {
  const id = job.value?.id;
  if (!id || !isRuntimeLogsActive() || runtimeLogsController) return;
  const controller = new AbortController();
  runtimeLogsController = controller;
  const followTail = runtimeLogFollowTail.value;
  const preservedScrollTop = runtimeLogRef.value?.scrollTop ?? 0;
  if (!silent) logsLoading.value = true;
  try {
    const snapshot = await api.getJobRuntimeLogs(id, controller.signal);
    if (controller.signal.aborted || job.value?.id !== id) return;
    if (!snapshot) {
      runtimeLogsUnavailable.value = true;
      runtimeLogs.value = null;
      stopLogsRefresh();
      return;
    }
    runtimeLogs.value = snapshot;
    await restoreRuntimeLogScroll(followTail, preservedScrollTop);
  } catch (cause) {
    if (!controller.signal.aborted && !silent) {
      message.error(
        cause instanceof Error && cause.message
          ? cause.message
          : '运行日志加载失败',
      );
    }
  } finally {
    if (runtimeLogsController === controller) {
      runtimeLogsController = undefined;
      logsLoading.value = false;
    }
  }
}

function startLogsRefresh() {
  if (logsTimer || !isRuntimeLogsActive()) return;
  logsTimer = window.setInterval(() => {
    void loadRuntimeLogs(true);
  }, LOGS_REFRESH_INTERVAL_MS);
}

function stopLogsRefresh() {
  if (logsTimer) window.clearInterval(logsTimer);
  logsTimer = undefined;
}

function pauseRuntimeLogs(cancel = true) {
  stopLogsRefresh();
  if (cancel) {
    runtimeLogsController?.abort();
    runtimeLogsController = undefined;
    logsLoading.value = false;
  }
}

function isRuntimeLogsActive() {
  return (
    detailActive &&
    activeKey.value === 'logs' &&
    document.visibilityState === 'visible' &&
    route.name === 'LakehouseJobDetail' &&
    String(route.params.id ?? '') === job.value?.id &&
    !runtimeLogsUnavailable.value
  );
}

function resumeRuntimeLogs() {
  if (!isRuntimeLogsActive() || logsTimer) return;
  startLogsRefresh();
  void loadRuntimeLogs(true);
}

function handleVisibilityChange() {
  if (document.visibilityState === 'visible') resumeRuntimeLogs();
  else pauseRuntimeLogs();
}

async function copyRuntimeLogs() {
  const content = runtimeLogs.value?.content ?? '';
  if (!content) return;
  try {
    await navigator.clipboard.writeText(content);
    logsCopied.value = true;
    if (copiedTimer) window.clearTimeout(copiedTimer);
    copiedTimer = window.setTimeout(() => {
      logsCopied.value = false;
      copiedTimer = undefined;
    }, 1400);
    message.success('日志已复制');
  } catch {
    message.error('复制失败，请检查浏览器剪贴板权限');
  }
}

async function analyzeLogs() {
  if (!job.value) return;
  logAiController?.abort();
  const controller = new AbortController();
  logAiController = controller;
  logAiOpen.value = true;
  logAiLoading.value = true;
  logAiError.value = '';
  logAiResult.value = '';
  try {
    const summary = await streamJobRuntimeLogAnalysis(
      job.value.id,
      {},
      {
        onChunk: (chunk) => {
          logAiResult.value += chunk;
        },
        signal: controller.signal,
      },
    );
    logAiResult.value = summary;
  } catch (cause) {
    if (controller.signal.aborted) return;
    logAiError.value = cause instanceof Error ? cause.message : '日志 AI 分析失败';
  } finally {
    if (logAiController === controller) {
      logAiController = null;
      logAiLoading.value = false;
    }
  }
}

function closeLogAi() {
  logAiController?.abort();
  logAiController = null;
  logAiLoading.value = false;
  logAiOpen.value = false;
}

async function loadLineage() {
  if (!job.value) return;
  lineageLoading.value = true;
  lineageError.value = '';
  lineageInspection.value = null;
  try {
    const map = await api.getLineageMap({ mode: 'full', scope: 'current', depth: 2 });
    lineageFullMap.value = map;
    rebuildLineageMap();
  } catch (cause) {
    lineageError.value = cause instanceof Error ? cause.message : '血缘加载失败';
    lineageFullMap.value = null;
    lineageEdges.value = [];
    lineageNodes.value = [];
  } finally {
    lineageLoading.value = false;
  }
}

const taskLineageEdges = computed(() =>
  (lineageFullMap.value?.edges ?? []).filter((edge) => edge.jobId === job.value?.id),
);

const taskLineageSourceIds = computed(
  () => new Set(taskLineageEdges.value.map((edge) => edge.source)),
);

const taskLineageTargetIds = computed(
  () => new Set(taskLineageEdges.value.map((edge) => edge.target)),
);

const upstreamLineageEdges = computed(() =>
  uniqueLineageEdges(
    (lineageFullMap.value?.edges ?? []).filter(
      (edge) => edge.jobId !== job.value?.id && taskLineageSourceIds.value.has(edge.target),
    ),
  ),
);

const downstreamLineageEdges = computed(() =>
  uniqueLineageEdges(
    (lineageFullMap.value?.edges ?? []).filter(
      (edge) => edge.jobId !== job.value?.id && taskLineageTargetIds.value.has(edge.source),
    ),
  ),
);

function uniqueLineageEdges(edges: LineageEdge[]) {
  const seen = new Set<string>();
  return edges.filter((edge) => {
    if (seen.has(edge.id)) return false;
    seen.add(edge.id);
    return true;
  });
}

function rebuildLineageMap() {
  const map = lineageFullMap.value;
  if (!map || !taskLineageEdges.value.length) {
    lineageEdges.value = [];
    lineageNodes.value = [];
    return;
  }

  const focusedEdges = uniqueLineageEdges([
    ...taskLineageEdges.value,
    ...upstreamLineageEdges.value,
    ...downstreamLineageEdges.value,
  ]);
  const nodeIds = new Set<string>();
  for (const edge of focusedEdges) {
    nodeIds.add(edge.source);
    nodeIds.add(edge.target);
  }

  // Keep the detail view aligned with the legacy lakehouse behavior: the
  // current task plus its direct upstream and downstream task links only.
  const edgeIds = new Set(focusedEdges.map((edge) => edge.id));

  lineageEdges.value = map.edges.filter((edge) => edgeIds.has(edge.id));
  lineageNodes.value = map.nodes.filter((node) => nodeIds.has(node.id));
}

const lineageGraphMap = computed(() => ({
  edges: lineageEdges.value,
  nodes: lineageNodes.value,
  stats: {
    edgeCount: lineageEdges.value.length,
    failedEdgeCount: lineageEdges.value.filter((edge) => edge.status === 'failed').length,
    impactedEdgeCount: lineageEdges.value.filter((edge) => edge.status === 'impacted').length,
    nodeCount: lineageNodes.value.length,
    tenantCount: new Set(lineageEdges.value.map((edge) => edge.tenantId).filter(Boolean)).size,
  },
}));

const lineageFlowActive = computed(
  () =>
    lineageFlowEnabled.value &&
    activeKey.value === 'lineage' &&
    !lineageDetailHidden.value &&
    !lineageDetailDeactivated.value,
);

function handleLegacyLineageInspect(payload: LineageInspection | null) {
  lineageInspection.value = payload;
}

const lineageStats = computed(() => ({
  failed: lineageEdges.value.filter((edge) => edge.status === 'failed').length,
  sources: new Set(lineageEdges.value.map((edge) => edge.source)).size,
  targets: new Set(lineageEdges.value.map((edge) => edge.target)).size,
}));

function nodeName(id: string) {
  return lineageFullMap.value?.nodes.find((node) => node.id === id)?.fullName ?? id;
}

function edgeStatusLabel(status?: string) {
  return { normal: '正常', failed: '失败', impacted: '受影响' }[status ?? ''] ?? status ?? '-';
}

function edgeStatusColor(status?: string) {
  return { normal: 'green', failed: 'red', impacted: 'orange' }[status ?? ''] ?? 'default';
}

const lineageInspectionIncoming = computed(() => {
  if (lineageInspection.value?.type !== 'node') return [];
  return (lineageFullMap.value?.edges ?? []).filter(
    (edge) => edge.target === lineageInspection.value?.id,
  );
});

const lineageInspectionOutgoing = computed(() => {
  if (lineageInspection.value?.type !== 'node') return [];
  return (lineageFullMap.value?.edges ?? []).filter(
    (edge) => edge.source === lineageInspection.value?.id,
  );
});

function inspectLineageEdge(edge: LineageEdge) {
  lineageInspection.value = { type: 'edge', id: edge.id, edge };
}

async function refreshStatus() {
  if (loading.value) return;
  await loadJob();
}

async function releaseJob() {
  if (!job.value) return;
  const jobId = job.value.id;
  releaseLoading.value = true;
  try {
    await api.releaseJob(jobId, job.value.updatedAt);
    message.success('任务发布已提交');
    await loadJob();
    if (job.value?.id === jobId && String(route.params.id ?? '') === jobId) {
      await loadReleasesForJob(jobId, { silent: true });
    }
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '任务发布失败');
  } finally {
    releaseLoading.value = false;
  }
}

function confirmRelease() {
  if (!job.value) return;
  const isNewVersion = job.value.status === 'published';
  Modal.confirm({
    title: isNewVersion ? '发布新版本' : '发布到 Kubernetes',
    content: isNewVersion
      ? `确认将任务“${job.value.name}”发布为新版本吗？平台会基于当前已保存的产物异步更新 FlinkDeployment / CronJob，历史版本会保留。`
      : `确认将任务“${job.value.name}”发布到 Kubernetes 吗？平台会基于当前已保存的产物异步提交 FlinkDeployment / CronJob。`,
    okText: '确认发布',
    cancelText: '取消',
    onOk: releaseJob,
  });
}

async function offlineJob() {
  if (!job.value) return;
  runtimeDeleting.value = true;
  try {
    await api.deleteJobRuntime(job.value.id);
    message.success('任务已停止，运行资源已清理');
    await loadJob();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '任务停止失败');
  } finally {
    runtimeDeleting.value = false;
  }
}

function confirmOffline() {
  if (!job.value) return;
  Modal.confirm({
    title: '停止任务',
    content: `确认停止任务“${job.value.name}”并清理 Kubernetes 运行资源吗？任务配置、历史版本和运行记录会保留。`,
    okText: '确认停止',
    cancelText: '取消',
    onOk: offlineJob,
  });
}

function goBackToJobs() {
  void router.push('/lakehouse/jobs');
}

function sourcePath() {
  if (!job.value) return '-';
  const path = [job.value.sourceCatalog, job.value.sourceDatabase, job.value.sourceTable]
    .filter(Boolean)
    .join('.');
  return path || job.value.sourceTableId || '-';
}

function resetReleaseState() {
  releaseSeq += 1;
  releaseRequestJobId = '';
  releasesLoadedJobId = '';
  releaseRequestPromise = null;
  releases.value = [];
  releasesLoading.value = false;
  releaseActionId.value = '';
}

function loadReleasesForJob(
  jobId: string,
  options: { force?: boolean; silent?: boolean } = {},
): Promise<void> {
  if (!jobId || String(route.params.id ?? '') !== jobId) return Promise.resolve();
  if (!options.force && releasesLoadedJobId === jobId && !releasesLoading.value) {
    return Promise.resolve();
  }
  if (
    !options.force &&
    releasesLoading.value &&
    releaseRequestJobId === jobId &&
    releaseRequestPromise
  ) {
    return releaseRequestPromise;
  }
  const seq = ++releaseSeq;
  releaseRequestJobId = jobId;
  releasesLoading.value = true;
  const request = (async () => {
    try {
      const list = await api.listJobReleases(jobId);
      if (seq !== releaseSeq || String(route.params.id ?? '') !== jobId) return;
      releases.value = Array.isArray(list) ? list : [];
      releasesLoadedJobId = jobId;
    } catch (cause) {
      if (seq !== releaseSeq || String(route.params.id ?? '') !== jobId) return;
      if (!options.silent) {
        message.error(cause instanceof Error ? cause.message : '历史版本加载失败');
      }
    } finally {
      if (seq === releaseSeq) {
        releasesLoading.value = false;
        releaseRequestJobId = '';
        releaseRequestPromise = null;
      }
    }
  })();
  releaseRequestPromise = request;
  return request;
}

function loadReleases() {
  if (!job.value) return Promise.resolve();
  return loadReleasesForJob(job.value.id, { force: true });
}

async function rollbackRelease(release: JobRelease) {
  if (!job.value) return;
  const jobId = job.value.id;
  releaseActionId.value = release.id;
  try {
    await api.rollbackJobRelease(jobId, release.id);
    message.success(`已回滚到 v${release.version}`);
    await loadJob();
    if (String(route.params.id ?? '') === jobId) {
      await loadReleasesForJob(jobId, { silent: true });
    }
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '版本回滚失败');
  } finally {
    releaseActionId.value = '';
  }
}

function confirmDeleteRelease(release: JobRelease) {
  if (!job.value) return;
  const jobId = job.value.id;
  Modal.confirm({
    title: '删除历史版本',
    content: `确认删除历史版本 v${release.version} 吗？删除后将无法再回滚到这个版本。`,
    okText: '确认删除',
    okType: 'danger',
    cancelText: '返回',
    async onOk() {
      releaseActionId.value = release.id;
      try {
        await api.deleteJobRelease(jobId, release.id);
        message.success('历史版本已删除');
        await loadReleasesForJob(jobId, { force: true });
      } finally {
        releaseActionId.value = '';
      }
    },
  });
}

async function loadRuns() {
  if (!job.value) return;
  try {
    const runResult = await api.getJobRuns(job.value.id);
    runs.value = runResult.recentRuns ?? [];
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '运行记录加载失败');
  }
}

function targetPath() {
  if (!job.value) return '-';
  const path = [job.value.targetCatalog, job.value.targetDatabase, job.value.targetTable]
    .filter(Boolean)
    .join('.');
  return path || `${job.value.targetDatabase || '-'}.${job.value.targetTable || '-'}`;
}

function targetSourceLabel() {
  if (!job.value) return '-';
  if (job.value.targetSourceId === '__lakehouse__' || job.value.targetSourceId === 'lakehouse') {
    return '湖仓';
  }
  const source = jobSources.value.find((item) => item.id === job.value?.targetSourceId);
  return source?.name || source?.type || job.value.targetSourceId || '外部目标';
}

function modeLabel() {
  if (!job.value) return '-';
  if (job.value.cloneKind === 'manual_backfill') return '补数';
  if (job.value.jobType === 'acceleration') return '数据加速';
  if (job.value.jobType === 'cdc_yaml') return 'CDC YAML';
  return { overwrite: '全量覆盖', incremental: '增量同步', cdc: 'CDC 实时' }[job.value.syncMode] ?? job.value.syncMode;
}

function statusLabel() {
  return job.value ? { published: '已发布', paused: '已暂停', draft: '草稿' }[job.value.status] ?? job.value.status : '-';
}

function runLabel(status?: JobRunStatus) {
  return status ? { deploying: '发布中', running: '运行中', success: '成功', failed: '失败', canceled: '已取消', offline: '已下线' }[status] ?? status : '暂无记录';
}

function runColor(status?: JobRunStatus) {
  const colors: Record<string, string> = { deploying: 'blue', running: 'processing', success: 'green', failed: 'red', canceled: 'default', offline: 'default' };
  return colors[status ?? ''] ?? 'default';
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-';
}

function runDurationText(record: {
  finishedAt?: string;
  id?: string;
  startedAt?: string;
  status?: string;
}) {
  return formatRunDuration(record, {
    live: isLiveRun(record, job.value),
    now: runDurationNow.value,
  });
}

const hasLiveRunningRun = computed(() => {
  const target = job.value;
  if (!target || target.status !== 'published') return false;
  return runs.value.some((run) => isLiveRun(run, target));
});

function stopRunDurationTicker() {
  if (runDurationTimer !== undefined) {
    window.clearInterval(runDurationTimer);
    runDurationTimer = undefined;
  }
}

function syncRunDurationTicker() {
  if (activeKey.value !== 'runs' || !hasLiveRunningRun.value) {
    stopRunDurationTicker();
    return;
  }
  if (runDurationTimer === undefined) {
    runDurationNow.value = Date.now();
    runDurationTimer = window.setInterval(() => {
      runDurationNow.value = Date.now();
    }, 1000);
  }
}

watch([activeKey, hasLiveRunningRun], syncRunDurationTicker, { immediate: true });

function normalizeDetailTab(value: unknown): JobDetailTab {
  if (value === 'runs' || value === 'monitor' || value === 'lineage' || value === 'logs' || value === 'releases') {
    return value;
  }
  return 'info';
}

function routeDetailTab(): JobDetailTab {
  if (route.path.endsWith('/runs')) return 'runs';
  return normalizeDetailTab(route.query.tab);
}

function replaceDetailTabQuery(nextKey: JobDetailTab) {
  // Vben's tab container keys content by fullPath. Updating the router query
  // for every local tab click therefore remounts this detail page. Keep the
  // selected tab in component state and only mirror it into the address bar.
  // A direct URL such as ?tab=runs still works through routeDetailTab().
  const url = new URL(window.location.href);
  if (nextKey === 'info') url.searchParams.delete('tab');
  else url.searchParams.set('tab', nextKey);
  window.history.replaceState(window.history.state, '', `${url.pathname}${url.search}${url.hash}`);
}

function activateDetailTab(nextKey: JobDetailTab) {
  activeKey.value = nextKey;
  if (nextKey === 'monitor' && !flink.value && !monitorLoading.value) void loadMonitor();
  if (nextKey === 'lineage' && !lineageEdges.value.length && !lineageLoading.value) void loadLineage();
  if (nextKey === 'logs') {
    if (!runtimeLogs.value) void loadRuntimeLogs();
    startLogsRefresh();
  } else {
    pauseRuntimeLogs();
  }
  if (nextKey === 'releases' && !releases.value.length && !releasesLoading.value) {
    void loadReleases();
  }
}

function handleTabChange(key: string) {
  const nextKey = normalizeDetailTab(key);
  activateDetailTab(nextKey);
  replaceDetailTabQuery(nextKey);
}

function browserDetailTab(): JobDetailTab {
  const url = new URL(window.location.href);
  if (url.pathname.endsWith('/runs')) return 'runs';
  return normalizeDetailTab(url.searchParams.get('tab'));
}

function handleBrowserHistoryChange() {
  const nextKey = browserDetailTab();
  if (activeKey.value !== nextKey) activateDetailTab(nextKey);
}

function handleDetailVisibilityChange() {
  lineageDetailHidden.value = document.visibilityState === 'hidden';
}

onMounted(() => {
  window.addEventListener('popstate', handleBrowserHistoryChange);
  handleDetailVisibilityChange();
  document.addEventListener('visibilitychange', handleDetailVisibilityChange);
  document.addEventListener('visibilitychange', handleVisibilityChange);
});

onActivated(() => {
  lineageDetailDeactivated.value = false;
  detailActive = true;
  resumeRuntimeLogs();
  syncRunDurationTicker();
});

onDeactivated(() => {
  lineageDetailDeactivated.value = true;
  detailActive = false;
  pauseRuntimeLogs();
  stopRunDurationTicker();
});

onBeforeUnmount(() => {
  detailActive = false;
  window.removeEventListener('popstate', handleBrowserHistoryChange);
  document.removeEventListener('visibilitychange', handleVisibilityChange);
  document.removeEventListener('visibilitychange', handleDetailVisibilityChange);
  pauseRuntimeLogs(false);
  stopRunDurationTicker();
  releaseSeq += 1;
  if (copiedTimer) window.clearTimeout(copiedTimer);
});

watch(
  () => route.params.id,
  (id) => {
    pauseRuntimeLogs();
    stopRunDurationTicker();
    resetReleaseState();
    job.value = null;
    if (!id) return;
    activeKey.value = routeDetailTab();
    flink.value = null;
    runtimeLogs.value = null;
    runtimeLogsUnavailable.value = false;
    runtimeLogFollowTail.value = true;
    lineageFullMap.value = null;
    lineageEdges.value = [];
    lineageNodes.value = [];
    lineageInspection.value = null;
    void loadJob();
  },
  { immediate: true },
);

watch(
  () => [route.path, route.query.tab],
  () => {
    const nextKey = routeDetailTab();
    if (activeKey.value !== nextKey) activateDetailTab(nextKey);
  },
);

watch(
  () => route.query.panel,
  (panel) => {
    configOpen.value = panel === 'config';
  },
  { immediate: true },
);
</script>

<template>
  <Page :loading="loading">
    <LakehouseDetailToolbar
      back-label="返回列表"
      title="任务详情"
      @back="goBackToJobs"
    >
      <Space wrap :size="8">
        <Button
          class="job-detail-action-btn"
          :loading="loading"
          @click="refreshStatus"
        >
          刷新状态
        </Button>
        <Button
          v-if="job"
          class="job-detail-action-btn"
          @click="openConfig"
        >
          编辑配置
        </Button>
        <Button
          v-if="job"
          class="job-detail-action-btn"
          :loading="releaseLoading"
          type="primary"
          @click="confirmRelease"
        >
          发布任务
        </Button>
        <Button
          v-if="job && job.status === 'published'"
          class="job-detail-action-btn"
          :loading="runtimeDeleting"
          @click="confirmOffline"
        >
          停止任务
        </Button>
      </Space>
    </LakehouseDetailToolbar>
    <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />

    <template v-if="job">
      <Card :bordered="false" class="mb-4"><template #title><span class="job-detail-title"><span class="job-detail-title-name">{{ job.name }}</span><Tag class="job-detail-title-tag" :color="runtimeTag.color">{{ runtimeTag.label }}</Tag><Tag class="job-detail-title-tag" :color="jobStatusTagColor(job.status)">{{ versionTagText }}</Tag></span></template><template #extra><Tag color="blue">{{ job.id }}</Tag></template><Descriptions :column="{ xs: 1, sm: 2, lg: 3 }" bordered size="small"><Descriptions.Item label="来源表">{{ sourcePath() }}</Descriptions.Item>
          <Descriptions.Item label="目标表">{{ targetPath() }}</Descriptions.Item><Descriptions.Item label="同步模式">{{ modeLabel() }}</Descriptions.Item><Descriptions.Item label="任务状态">{{ statusLabel() }}</Descriptions.Item><Descriptions.Item label="目标源">{{ targetSourceLabel() }}</Descriptions.Item><Descriptions.Item label="调度">{{ job.schedule?.enabled ? job.schedule.cron : '单次执行' }}</Descriptions.Item></Descriptions></Card>

      <a-tabs :active-key="activeKey" @change="handleTabChange">
        <a-tab-pane key="info" tab="基本信息">
          <Card :bordered="false">
            <LegacyJobInfoPanel
              :artifact="(artifact as any)"
              artifact-error=""
              :job="(job as any)"
              :runs="null"
              :sources="jobSources"
            />
          </Card>
        </a-tab-pane>
        <a-tab-pane key="runs" tab="运行记录">
          <Card :bordered="false">
            <template #extra><Button size="small" @click="loadRuns">刷新</Button></template>
            <Table
              :columns="runColumns"
              :data-source="runs"
              :default-expanded-row-keys="[]"
              :pagination="false"
              :scroll="{ x: 1280 }"
              row-key="id"
              size="small"
              table-layout="fixed"
            >
              <template #expandedRowRender="{ record }">
                <AntJobRunEvents :events="(record.events ?? []) as any" />
              </template>
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'status'"><Tag :color="runColor(record.status)">{{ runLabel(record.status) }}</Tag></template>
                <template v-else-if="column.key === 'triggeredAt'"><span class="text-xs">{{ formatDate(record.triggeredAt) }}</span></template>
                <template v-else-if="column.key === 'duration'"><span class="text-xs">{{ runDurationText(record) }}</span></template>
                <template v-else-if="column.key === 'startedAt'"><span class="text-xs">{{ formatDate(record.startedAt) }}</span></template>
                <template v-else-if="column.key === 'finishedAt'"><span class="text-xs">{{ formatDate(record.finishedAt) }}</span></template>
                <template v-else-if="column.key === 'flinkJobId'"><span class="font-mono text-xs" :title="record.flinkJobId || '-'">{{ record.flinkJobId || '-' }}</span></template>
                <template v-else-if="column.key === 'kubernetesJobName'"><span class="font-mono text-xs" :title="record.kubernetesJobName || '-'">{{ record.kubernetesJobName || '-' }}</span></template>
                <template v-else-if="column.key === 'errorSummary'"><JobErrorSummary :value="record.errorSummary" /></template>
              </template>
            </Table>
            <a-empty v-if="!runs.length" description="暂无执行记录" />
          </Card>
        </a-tab-pane>
        <a-tab-pane key="monitor" tab="运行监控">
          <JobMonitorLegacy
            v-if="job"
            :flink="flink"
            :job="job"
            :mock-mode="isLocalMock"
          />
        </a-tab-pane>
        <a-tab-pane key="lineage" tab="血缘">
          <Card :bordered="false" title="任务血缘">
            <template #extra>
              <Space>
                <Button :loading="lineageLoading" @click="loadLineage">刷新</Button>
                <label class="lineage-flow-toggle" title="切换链路流动动效">
                  <a-switch v-model:checked="lineageFlowEnabled" size="small" />
                  <span>动效</span>
                </label>
              </Space>
            </template>
            <a-alert v-if="lineageError" :message="lineageError" class="mb-4" show-icon type="error" />
            <a-spin :spinning="lineageLoading">
              <template v-if="lineageEdges.length">
                <div class="mb-4 grid grid-cols-2 gap-4 md:grid-cols-4">
                  <div class="rounded-lg border border-border/70 p-3"><div class="text-muted-foreground text-xs">上游任务</div><div class="mt-1 text-xl font-semibold">{{ upstreamLineageEdges.length }}</div></div>
                  <div class="rounded-lg border border-border/70 p-3"><div class="text-muted-foreground text-xs">下游任务</div><div class="mt-1 text-xl font-semibold">{{ downstreamLineageEdges.length }}</div></div>
                  <div class="rounded-lg border border-border/70 p-3"><div class="text-muted-foreground text-xs">依赖链路</div><div class="mt-1 text-xl font-semibold">{{ lineageEdges.length }}</div></div>
                  <div class="rounded-lg border border-border/70 p-3"><div class="text-muted-foreground text-xs">失败链路</div><div class="mt-1 text-xl font-semibold text-red-500">{{ lineageStats.failed }}</div></div>
                </div>
                <div class="h-[520px] overflow-hidden rounded-lg border border-border bg-card p-2">
                  <LineageFlowCanvas
                    :map="lineageGraphMap"
                    :flow-enabled="lineageFlowActive"
                    :top-inset="0"
                    @inspect="handleLegacyLineageInspect"
                  />
                </div>
                <div v-if="upstreamLineageEdges.length || downstreamLineageEdges.length" class="mt-4 grid gap-4 md:grid-cols-2">
                  <section v-if="upstreamLineageEdges.length" class="rounded-lg border border-border/70 p-3">
                    <div class="mb-2 text-xs font-medium text-muted-foreground">上游任务</div>
                    <button v-for="edge in upstreamLineageEdges" :key="`up-${edge.id}`" class="flex w-full items-center justify-between gap-2 rounded-md px-2 py-2 text-left text-sm hover:bg-muted/60" type="button" @click="inspectLineageEdge(edge)">
                      <span class="min-w-0 truncate">{{ edge.jobName }}</span>
                      <Tag :color="edgeStatusColor(edge.status)">{{ edgeStatusLabel(edge.status) }}</Tag>
                    </button>
                  </section>
                  <section v-if="downstreamLineageEdges.length" class="rounded-lg border border-border/70 p-3">
                    <div class="mb-2 text-xs font-medium text-muted-foreground">下游任务</div>
                    <button v-for="edge in downstreamLineageEdges" :key="`down-${edge.id}`" class="flex w-full items-center justify-between gap-2 rounded-md px-2 py-2 text-left text-sm hover:bg-muted/60" type="button" @click="inspectLineageEdge(edge)">
                      <span class="min-w-0 truncate">{{ edge.jobName }}</span>
                      <Tag :color="edgeStatusColor(edge.status)">{{ edgeStatusLabel(edge.status) }}</Tag>
                    </button>
                  </section>
                </div>
              </template>
              <a-empty v-else description="暂无血缘记录" />
            </a-spin>
          </Card>
        </a-tab-pane>
        <a-tab-pane key="logs" tab="日志">
          <Card :bordered="false" title="运行日志">
            <template #extra>
              <Space v-if="!runtimeLogsUnavailable">
                <Button :disabled="!runtimeLogs?.content" @click="copyRuntimeLogs">{{ logsCopied ? '已复制' : '复制' }}</Button>
                <Button :loading="logsLoading" @click="loadRuntimeLogs()">刷新</Button>
              </Space>
            </template>
            <a-spin :spinning="logsLoading">
              <a-alert
                v-if="runtimeLogsUnavailable"
                message="任务已不存在，已停止刷新日志"
                show-icon
                type="warning"
              />
              <div v-else-if="runtimeLogs" class="relative">
                <div class="mb-2 text-xs text-muted-foreground">{{ runtimeLogs.podName }} · {{ runtimeLogs.container }} · {{ formatDate(runtimeLogs.collectedAt) }}</div>
                <pre ref="runtimeLogRef" class="max-h-[560px] overflow-auto rounded bg-slate-950 p-4 pr-28 text-xs leading-5 text-slate-100" @scroll="handleRuntimeLogScroll">{{ runtimeLogs.content || '暂无日志输出' }}</pre>
                <div class="absolute right-3 bottom-3 z-10">
                  <Button
                    v-if="aiEnabled"
                    class="shadow-lg"
                    :loading="logAiLoading"
                    type="primary"
                    @click="analyzeLogs"
                  >
                    {{ logAiLoading ? 'AI 分析中...' : 'AI 分析' }}
                  </Button>
                </div>
                <section
                  v-if="aiEnabled && logAiOpen"
                  class="absolute right-3 bottom-14 z-20 flex max-h-[420px] w-[min(560px,calc(100%-24px))] flex-col overflow-hidden rounded-xl border border-border bg-card shadow-2xl"
                >
                  <header class="flex items-center justify-between gap-2 border-b border-border px-4 py-2.5">
                    <strong class="text-sm">AI 分析</strong>
                    <Button size="small" type="link" @click="closeLogAi">收起</Button>
                  </header>
                  <div class="min-h-0 flex-1 overflow-auto p-4">
                    <a-alert v-if="logAiError" :message="logAiError" show-icon type="error" />
                    <pre v-else-if="logAiResult" class="whitespace-pre-wrap text-sm leading-6 text-foreground">{{ logAiResult }}</pre>
                    <div v-else class="py-6 text-center text-sm text-muted-foreground">分析生成中…</div>
                  </div>
                </section>
              </div>
              <a-empty v-else description="暂无日志输出" />
            </a-spin>
          </Card>
        </a-tab-pane>
        <a-tab-pane key="releases" tab="版本记录">
          <Card :bordered="false" title="历史版本">
            <template #extra>
              <Space>
                <Button :loading="releasesLoading" @click="loadReleases">刷新</Button>
              </Space>
            </template>
            <a-table
              :columns="releaseColumns"
              :data-source="releases"
              :loading="releasesLoading"
              :pagination="false"
              row-key="id"
              size="small"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'version'"><strong>v{{ record.version }}</strong></template>
                <template v-else-if="column.key === 'createdBy'"><span class="text-xs">{{ releasePublisher(record) }}</span></template>
                <template v-else-if="column.key === 'createdAt'"><span class="text-xs">{{ formatDate(record.createdAt) }}</span></template>
                <template v-else-if="column.key === 'status'"><Tag :color="releaseStatusColorFor(record)">{{ releaseStatus(record) }}</Tag></template>
                <template v-else-if="column.key === 'actions'">
                  <Space :size="0">
                    <Button
                      :disabled="Boolean(releaseActionId)"
                      :loading="releaseActionId === record.id"
                      size="small"
                      type="link"
                      @click="rollbackRelease(record)"
                    >
                      回滚
                    </Button>
                    <Button danger size="small" type="link" @click="confirmDeleteRelease(record)">删除</Button>
                  </Space>
                </template>
              </template>
            </a-table>
            <a-empty v-if="!releasesLoading && !releases.length" description="暂无发布版本" />
          </Card>
        </a-tab-pane>
      </a-tabs>
      <a-drawer
        :open="Boolean(lineageInspection)"
        :width="380"
        placement="right"
        root-class-name="lineage-inspection-drawer"
        title="血缘明细"
        @close="lineageInspection = null"
      >
        <div v-if="lineageInspection" class="lineage-inspection-content">
          <template v-if="lineageInspection.type === 'node'">
            <div class="lineage-inspection-name mb-3 break-words text-base font-semibold">{{ lineageInspection.node.fullName }}</div>
            <Space class="lineage-inspection-status" wrap>
              <Tag>{{ lineageInspection.node.kind === 'lakehouse' ? '湖仓表' : '外部表' }}</Tag>
              <Tag :color="lineageInspection.node.status === 'failed' ? 'red' : lineageInspection.node.status === 'impacted' ? 'orange' : 'green'">
                {{ lineageInspection.node.status === 'failed' ? '失败' : lineageInspection.node.status === 'impacted' ? '受影响' : '正常' }}
              </Tag>
            </Space>
            <Descriptions class="lineage-inspection-descriptions" :column="1" bordered size="small">
              <Descriptions.Item label="上游">{{ lineageInspection.node.upstream }}</Descriptions.Item>
              <Descriptions.Item label="下游">{{ lineageInspection.node.downstream }}</Descriptions.Item>
            </Descriptions>
            <section v-if="lineageInspectionIncoming.length" class="lineage-inspection-section mt-4">
              <div class="mb-2 text-xs font-medium text-muted-foreground">上游任务</div>
              <button v-for="edge in lineageInspectionIncoming" :key="`drawer-up-${edge.id}`" class="flex w-full items-center justify-between gap-2 rounded-md px-2 py-2 text-left text-sm hover:bg-muted/60" type="button" @click="inspectLineageEdge(edge)">
                <span class="min-w-0 truncate">{{ edge.jobName }}</span>
                <Tag :color="edgeStatusColor(edge.status)">{{ edgeStatusLabel(edge.status) }}</Tag>
              </button>
            </section>
            <section v-if="lineageInspectionOutgoing.length" class="lineage-inspection-section mt-4">
              <div class="mb-2 text-xs font-medium text-muted-foreground">下游任务</div>
              <button v-for="edge in lineageInspectionOutgoing" :key="`drawer-down-${edge.id}`" class="flex w-full items-center justify-between gap-2 rounded-md px-2 py-2 text-left text-sm hover:bg-muted/60" type="button" @click="inspectLineageEdge(edge)">
                <span class="min-w-0 truncate">{{ edge.jobName }}</span>
                <Tag :color="edgeStatusColor(edge.status)">{{ edgeStatusLabel(edge.status) }}</Tag>
              </button>
            </section>
          </template>
          <template v-else>
            <div class="lineage-inspection-name mb-3 break-words text-base font-semibold">{{ lineageInspection.edge.jobName || lineageInspection.edge.label }}</div>
            <Space class="lineage-inspection-status" wrap>
              <Tag :color="edgeStatusColor(lineageInspection.edge.status)">{{ edgeStatusLabel(lineageInspection.edge.status) }}</Tag>
              <Tag>{{ lineageInspection.edge.lineageType || '未知' }}</Tag>
            </Space>
            <Descriptions class="lineage-inspection-descriptions" :column="1" bordered size="small">
              <Descriptions.Item label="来源">{{ nodeName(lineageInspection.edge.source) }}</Descriptions.Item>
              <Descriptions.Item label="目标">{{ nodeName(lineageInspection.edge.target) }}</Descriptions.Item>
              <Descriptions.Item label="任务 ID">{{ lineageInspection.edge.jobId }}</Descriptions.Item>
            </Descriptions>
            <a-alert v-if="lineageInspection.edge.errorSummary" class="mt-4" :message="lineageInspection.edge.errorSummary" show-icon type="error" />
          </template>
        </div>
      </a-drawer>
    </template>
    <a-drawer
      v-model:open="configOpen"
      :footer="null"
      :width="1080"
      destroy-on-close
      title="配置任务与发布"
      @close="closeConfig"
    >
      <JobConfigPanel
        v-if="job"
        :job-id="job.id"
        @close="closeConfig"
        @saved="handleConfigSaved"
        @sync-failed="handleConfigSyncFailed"
      />
    </a-drawer>

    <Card v-if="!loading && !job" :bordered="false"><div class="py-12 text-center text-muted-foreground">任务不存在或无权访问。</div></Card>




  </Page>
</template>

<style scoped>
.job-detail-action-btn {
  height: 32px;
  font-size: 14px;
  font-weight: 400;
}

.job-detail-title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: 100%;
  min-width: 0;
  vertical-align: middle;
}

.job-detail-title-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.job-detail-title-tag {
  flex: none;
  margin: 0;
}

.lineage-flow-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 4px;
  color: hsl(var(--muted-foreground, 215 16% 47%));
  font-size: 12px;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  user-select: none;
}

.lineage-flow-toggle:hover {
  color: hsl(var(--foreground, 222 47% 11%));
}

.lineage-flow-toggle > span {
  line-height: 1;
}
</style>
