<script lang="ts" setup>
import type {
  DAGEdge,
  DAGNode,
  DAGNodeRun,
  DAGRuntimeSnapshot,
  DAGRunStatus,
  DAGWorkflow,
  JobStatus,
  SyncJob,
} from '#/lakehouse-api';

import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { Page } from '@vben/common-ui';
import { Button, Card, Modal, Space, Tag, message } from 'ant-design-vue';
import LakehouseDetailToolbar from '#/components/LakehouseDetailToolbar.vue';

import { api } from '#/lakehouse-api';

const route = useRoute();
const router = useRouter();
const loading = ref(false);
const saving = ref(false);
const running = ref(false);
const cancelling = ref(false);
const error = ref('');
const dag = ref<DAGWorkflow | null>(null);
const editOpen = ref(false);
const taskLibraryOpen = ref(true);
const canvasRef = ref<HTMLDivElement>();
const canvasViewportRef = ref<HTMLDivElement>();
const libraryJobs = ref<SyncJob[]>([]);
const libraryLoading = ref(false);
const libraryFilter = ref('all');
const librarySearch = ref('');
const libraryPage = ref(1);
const libraryPageSize = 8;
const selectedJobIds = reactive(new Set<string>());
const dragOverCanvas = ref(false);
const pendingRemove = ref<null | { node: DAGNode; index: number; edges: DAGEdge[] }>(null);
const editForm = reactive({
  name: '',
  description: '',
  status: 'draft' as DAGWorkflow['status'],
  scheduleEnabled: false,
  cron: '',
});
const runtimeRunStatus = ref<DAGRunStatus | ''>('');
const runtimeNodeStatuses = ref<Record<string, string>>({});
const runtimeJobStatuses = ref<Record<string, JobStatus>>({});
const runtimeLoading = ref(false);
let runtimeTimer: number | null = null;
let runtimeRefreshPromise: Promise<void> | null = null;
let runtimeRequestVersion = 0;
let pointerTracking = false;
let copiedJobTimer: number | null = null;
let pendingRemoveTimer: number | null = null;
let nodeIdSeq = 0;

const nodeWidth = 230;
const nodeHeight = 132;
const arrowMarkerId = `lakehouse-dag-arrow-${Math.random().toString(36).slice(2, 10)}`;
const dragActivationDistance = 6;
const canvasPadding = 24;
const dragging = ref<null | {
  nodeId: string;
  offsetX: number;
  offsetY: number;
  startClientX: number;
  startClientY: number;
  active: boolean;
}>(null);
const connection = ref<null | { fromId: string; x: number; y: number }>(null);
const selectedNodeId = ref('');
const copiedJobId = ref('');
const geometryVersion = ref(0);
let geometryFrame: number | null = null;

const canEditGraph = computed(
  () => Boolean(dag.value) && !isDagRunning.value && !saving.value && !running.value && !cancelling.value,
);

// The legacy designer keeps node dragging available while a DAG run is in
// progress. Saving/structural edits remain blocked by canEditGraph and the
// backend, but moving a card is a local visual edit and must stay responsive.
const canDragGraph = computed(
  () => Boolean(dag.value) && !saving.value && !cancelling.value,
);

const canvasWidth = computed(() =>
  Math.max(
    900,
    ...((dag.value?.nodes ?? []).map((node) => node.x + nodeWidth + 100)),
    900,
  ),
);
const canvasHeight = computed(() =>
  Math.max(
    460,
    ...((dag.value?.nodes ?? []).map((node) => node.y + nodeHeight + 100)),
    460,
  ),
);
const dagNodes = computed(() => dag.value?.nodes ?? []);
const dagEdges = computed(() => dag.value?.edges ?? []);
const nodeMap = computed(
  () => new Map(dagNodes.value.map((node) => [node.id, node])),
);
const joinedJobIds = computed(
  () => new Set(dagNodes.value.map((node) => node.jobId)),
);
const joinedJobSignature = computed(() =>
  [...joinedJobIds.value].sort().join('|'),
);
const selectedNode = computed(() =>
  dagNodes.value.find((node) => node.id === selectedNodeId.value),
);
type LibraryJobState = 'available' | 'disabled' | 'joined';

function jobDisabledReason(job: SyncJob) {
  if (job.jobType === 'cdc_yaml') return '常驻 CDC，不可加入';
  if (job.schedule?.enabled) return '独立调度，不可加入';
  return '';
}

function jobTargetLabel(job: SyncJob) {
  const table = job.targetTable?.trim();
  if (!table) return job.id;
  const database = job.targetDatabase?.trim();
  return database ? `${database}.${table}` : table;
}

function libraryJobState(job: SyncJob): LibraryJobState {
  if (joinedJobIds.value.has(job.id)) return 'joined';
  if (jobDisabledReason(job)) return 'disabled';
  return 'available';
}

const libraryCounts = computed(() => {
  const counts = { all: libraryJobs.value.length, available: 0, joined: 0 };
  for (const job of libraryJobs.value) {
    const state = libraryJobState(job);
    if (state === 'available') counts.available += 1;
    else if (state === 'joined') counts.joined += 1;
  }
  return counts;
});
const libraryFilterOptions = computed(() => [
  { label: `全部 ${libraryCounts.value.all}`, value: 'all' },
  { label: `可添加 ${libraryCounts.value.available}`, value: 'available' },
  { label: `已加入 ${libraryCounts.value.joined}`, value: 'joined' },
]);
const libraryRows = computed(() => {
  const query = librarySearch.value.trim().toLowerCase();
  const rows = libraryJobs.value
    .map((job, index) => ({ index, job, state: libraryJobState(job) }))
    .filter((row) => {
      if (libraryFilter.value === 'available' && row.state !== 'available') return false;
      if (libraryFilter.value === 'joined' && row.state !== 'joined') return false;
      if (!query) return true;
      const fields = [
        row.job.id,
        row.job.name,
        row.job.targetTable,
        row.job.sourceTable,
        `${row.job.targetDatabase || ''}.${row.job.targetTable || ''}`,
      ];
      return fields.some((field) => (field || '').toLowerCase().includes(query));
    });
  if (libraryFilter.value === 'all') {
    const rank: Record<LibraryJobState, number> = { available: 0, joined: 1, disabled: 2 };
    rows.sort((left, right) => rank[left.state] - rank[right.state] || left.index - right.index);
  }
  return rows;
});
const libraryPageCount = computed(() =>
  Math.max(1, Math.ceil(libraryRows.value.length / libraryPageSize)),
);
const libraryPagedRows = computed(() => {
  const page = Math.min(libraryPage.value, libraryPageCount.value);
  const start = (page - 1) * libraryPageSize;
  return libraryRows.value.slice(start, start + libraryPageSize);
});
const librarySelectableIds = computed(() =>
  libraryRows.value.filter((row) => row.state === 'available').map((row) => row.job.id),
);
const filteredSelectedCount = computed(
  () => librarySelectableIds.value.filter((id) => selectedJobIds.has(id)).length,
);
const selectAllChecked = computed(
  () =>
    librarySelectableIds.value.length > 0 &&
    filteredSelectedCount.value === librarySelectableIds.value.length,
);
const selectAllIndeterminate = computed(
  () => filteredSelectedCount.value > 0 && !selectAllChecked.value,
);
const libraryEmptyText = computed(() => {
  if (librarySearch.value.trim()) return '没有匹配的任务';
  if (libraryFilter.value === 'available') return '暂无可添加任务';
  if (libraryFilter.value === 'joined') return '还没有已加入的任务';
  return '暂无任务';
});
const isDagRunning = computed(() => {
  const status = runtimeRunStatus.value || dag.value?.lastRun?.status;
  return status === 'running' || status === 'pending';
});
const runButtonLabel = computed(() => {
  if (isDagRunning.value) return selectedNode.value ? '重跑当前节点' : '重新运行 DAG';
  return selectedNode.value ? '从当前节点运行' : '运行一次';
});
const runButtonTitle = computed(() => {
  if (dag.value?.status !== 'active') return '只有启用状态的 DAG 才能运行';
  if (isDagRunning.value && selectedNode.value) {
    return '当前 DAG 正在运行，将从选中节点重新推进后续链路';
  }
  if (isDagRunning.value) return '当前 DAG 正在运行，将重新推进整条链路';
  if (selectedNode.value) return '从当前节点开始运行，并等待多上游汇聚依赖满足';
  return '立即触发一次整条 DAG';
});
const effectiveRunStatus = computed(
  () => runtimeRunStatus.value || dag.value?.lastRun?.status || '',
);
const runtimeSummary = computed(() => {
  if (!isDagRunning.value) return '';
  const statuses = dagNodes.value.map((node) => nodeRunStatus(node));
  const total = dagNodes.value.length;
  const completed = statuses.filter((status) =>
    ['success', 'failed', 'canceled', 'skipped', 'bypassed'].includes(status),
  ).length;
  const progress = `${completed}/${total} 个节点已完成`;
  const runningNodes = dagNodes.value.filter((node) =>
    ['running', 'deploying'].includes(nodeRunStatus(node)),
  );
  return runningNodes.length
    ? `当前节点：${runningNodes.map(nodeTitle).join('、')} · ${progress}`
    : progress;
});

function normalizeDagGraph(workflow: DAGWorkflow): DAGWorkflow {
  const seenNodeIds = new Set<string>();
  const nodes = (workflow.nodes ?? [])
    .map((node, index) => ({
      ...node,
      dagId: node.dagId || workflow.id,
      x: Number.isFinite(Number(node.x))
        ? Math.max(0, Number(node.x))
        : 60 + (index % 3) * 300,
      y: Number.isFinite(Number(node.y))
        ? Math.max(0, Number(node.y))
        : 80 + Math.floor(index / 3) * 170,
    }))
    .filter((node) => {
      const id = String(node.id ?? '').trim();
      if (!id || seenNodeIds.has(id)) return false;
      seenNodeIds.add(id);
      return true;
    });
  const nodeIds = new Set(nodes.map((node) => node.id));
  const nodeIdByJobId = new Map(nodes.map((node) => [node.jobId, node.id]));
  const resolveNodeId = (id: string) =>
    nodeIds.has(id) ? id : (nodeIdByJobId.get(id) ?? id);
  const seenEdgeKeys = new Set<string>();
  const edges = (workflow.edges ?? [])
    .map((edge, index) => {
      const upstreamNodeId = resolveNodeId(edge.upstreamNodeId);
      const downstreamNodeId = resolveNodeId(edge.downstreamNodeId);
      return {
        ...edge,
        dagId: edge.dagId || workflow.id,
        id: edge.id || `${workflow.id}-edge-${index + 1}`,
        downstreamNodeId,
        upstreamNodeId,
      };
    })
    .filter((edge) => {
      const key = `${edge.upstreamNodeId}->${edge.downstreamNodeId}`;
      if (
        edge.upstreamNodeId === edge.downstreamNodeId ||
        !nodeIds.has(edge.upstreamNodeId) ||
        !nodeIds.has(edge.downstreamNodeId) ||
        seenEdgeKeys.has(key)
      ) {
        return false;
      }
      seenEdgeKeys.add(key);
      return true;
    });
  return { ...workflow, nodes, edges };
}

function nodeTitle(node: DAGNode) {
  return node.job?.name || node.jobId;
}

function nodeTarget(node: DAGNode) {
  const job = node.job;
  return job
    ? `${job.targetDatabase || '-'}.${job.targetTable || '-'}`
    : '任务详情未展开';
}

function nodeJobStatus(node: DAGNode): JobStatus | undefined {
  return runtimeJobStatuses.value[node.id] ?? node.job?.status;
}

function jobStatusLabel(status?: JobStatus) {
  return status === 'published'
    ? '已发布'
    : status === 'paused'
      ? '已暂停'
      : status === 'draft'
        ? '草稿'
        : '任务缺失';
}

function jobStatusColor(status?: JobStatus) {
  return status === 'published'
    ? 'green'
    : status === 'paused'
      ? 'orange'
      : status === 'draft'
        ? 'default'
        : 'red';
}

function nodeRunStatus(node: DAGNode) {
  const refreshedStatus = runtimeNodeStatuses.value[node.id];
  if (refreshedStatus) return refreshedStatus;
  const storedNodeRun = dag.value?.lastNodeRuns?.find(
    (run) => run.dagNodeId === node.id,
  );
  const latestRun = node.job?.lastRun;
  if (storedNodeRun?.status && storedNodeRun.status !== 'running') {
    return storedNodeRun.status;
  }
  if (
    storedNodeRun?.status === 'running' &&
    shouldReflectLatestJobRun(storedNodeRun, latestRun)
  ) {
    return latestRun?.status ?? storedNodeRun.status;
  }
  if (!storedNodeRun && latestRun?.status) return latestRun.status;
  if (storedNodeRun?.jobRunId && latestRun?.id === storedNodeRun.jobRunId) {
    return latestRun.status;
  }
  if (node.job?.status === 'paused' || node.job?.status === 'draft') {
    return node.job.status;
  }
  return storedNodeRun?.status || runtimeJobStatuses.value[node.id] || 'idle';
}

function shouldReflectLatestJobRun(
  nodeRun: DAGNodeRun,
  latest?: SyncJob['lastRun'],
) {
  if (!latest) return false;
  if (!['failed', 'canceled', 'offline'].includes(latest.status)) return false;
  if (nodeRun.jobRunId && latest.id === nodeRun.jobRunId) return true;
  const baseline = Date.parse(nodeRun.startedAt ?? '');
  const triggeredAt = Date.parse(latest.triggeredAt ?? '');
  if (Number.isNaN(baseline) || Number.isNaN(triggeredAt)) return true;
  return triggeredAt + 2 * 60 * 1000 >= baseline;
}

function runStatusLabel(status?: string) {
  return (
    {
      pending: '等待中',
      running: '运行中',
      success: '成功',
      failed: '失败',
      canceled: '已取消',
      skipped: '已跳过',
      bypassed: '未参与',
      deploying: '发布中',
      offline: '已停止',
      paused: '已暂停',
      draft: '草稿',
      idle: '未运行',
    }[status ?? ''] ?? status ?? '未运行'
  );
}

function runStatusColor(status?: string) {
  return (
    {
      pending: 'blue',
      running: 'processing',
      success: 'green',
      failed: 'red',
      canceled: 'default',
      skipped: 'default',
      bypassed: 'default',
      deploying: 'blue',
      offline: 'default',
      paused: 'orange',
      draft: 'default',
      idle: 'default',
    }[status ?? ''] ?? 'default'
  );
}

function selectNode(node: DAGNode) {
  selectedNodeId.value = node.id;
}

function clearSelection() {
  selectedNodeId.value = '';
  connection.value = null;
}

function handleCanvasClick(event: MouseEvent) {
  const target = event.target instanceof Element ? event.target : null;
  if (target?.closest('[data-dag-node], button, a')) return;
  clearSelection();
}

function removeNode(nodeId: string) {
  if (!dag.value || !canEditGraph.value) return;
  const nodes = dag.value.nodes ?? [];
  const index = nodes.findIndex((node) => node.id === nodeId);
  if (index < 0) return;
  const node = nodes[index];
  if (!node) return;
  const removedEdges = (dag.value.edges ?? [])
    .filter(
      (edge) => edge.upstreamNodeId === nodeId || edge.downstreamNodeId === nodeId,
    )
    .map((edge) => ({ ...edge }));
  dag.value.nodes = nodes.filter((item) => item.id !== nodeId);
  dag.value.edges = (dag.value.edges ?? []).filter(
    (edge) => edge.upstreamNodeId !== nodeId && edge.downstreamNodeId !== nodeId,
  );
  if (selectedNodeId.value === nodeId) selectedNodeId.value = '';
  if (dragging.value?.nodeId === nodeId) dragging.value = null;
  scheduleGeometryRefresh();
  clearPendingRemove();
  pendingRemove.value = { edges: removedEdges, index, node: { ...node } };
  pendingRemoveTimer = window.setTimeout(() => {
    if (pendingRemove.value?.node.id === nodeId) {
      pendingRemove.value = null;
      pendingRemoveTimer = null;
    }
  }, 8000);
}

function clearPendingRemove() {
  if (pendingRemoveTimer !== null) {
    window.clearTimeout(pendingRemoveTimer);
    pendingRemoveTimer = null;
  }
  pendingRemove.value = null;
}

function undoRemoveNode() {
  const snapshot = pendingRemove.value;
  if (!snapshot || !dag.value || !canEditGraph.value) return;
  clearPendingRemove();
  const nodes = [...(dag.value.nodes ?? [])];
  if (
    nodes.some(
      (node) =>
        node.id === snapshot.node.id || node.jobId === snapshot.node.jobId,
    )
  ) {
    return;
  }
  nodes.splice(Math.min(Math.max(snapshot.index, 0), nodes.length), 0, snapshot.node);
  dag.value.nodes = nodes;
  const nodeIds = new Set(nodes.map((node) => node.id));
  const existingEdges = dag.value.edges ?? [];
  const restoredEdges = snapshot.edges.filter(
    (edge) =>
      nodeIds.has(edge.upstreamNodeId) &&
      nodeIds.has(edge.downstreamNodeId) &&
      !existingEdges.some(
        (item) =>
          item.id === edge.id ||
          (item.upstreamNodeId === edge.upstreamNodeId &&
            item.downstreamNodeId === edge.downstreamNodeId),
      ),
  );
  if (restoredEdges.length) {
    dag.value.edges = [...existingEdges, ...restoredEdges];
  }
  scheduleGeometryRefresh();
  void nextTick(() => revealNode(snapshot.node.id));
  message.success('已撤销移除');
}

async function copyJobId(jobId: string) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(jobId);
    } else {
      const textarea = document.createElement('textarea');
      textarea.value = jobId;
      textarea.setAttribute('readonly', 'true');
      textarea.style.position = 'fixed';
      textarea.style.left = '-9999px';
      document.body.appendChild(textarea);
      textarea.select();
      if (!document.execCommand('copy')) throw new Error('copy rejected');
      document.body.removeChild(textarea);
    }
    copiedJobId.value = jobId;
    if (copiedJobTimer !== null) window.clearTimeout(copiedJobTimer);
    copiedJobTimer = window.setTimeout(() => {
      if (copiedJobId.value === jobId) copiedJobId.value = '';
    }, 1400);
    message.success('Job ID 已复制');
  } catch {
    message.error('复制失败，请检查浏览器剪贴板权限');
  }
}

function openJobDetail(node: DAGNode) {
  void router.push(`/lakehouse/jobs/${encodeURIComponent(node.jobId)}`);
}

function nodeElement(nodeId: string) {
  const elements = canvasRef.value?.querySelectorAll<HTMLElement>('[data-dag-node]');
  if (!elements) return null;
  return Array.from(elements).find((element) => element.dataset.dagNode === nodeId) ?? null;
}

function canvasRelativePoint(rect: DOMRect) {
  const canvas = canvasRef.value;
  const viewport = canvasViewportRef.value;
  if (!canvas || !viewport) return null;
  const canvasRect = canvas.getBoundingClientRect();
  return {
    // canvasRef is the large content surface inside the scrolling viewport;
    // its bounding rect already moves with scrollLeft/scrollTop. Adding the
    // viewport offsets here would count scrolling twice and bend every edge.
    x: rect.left - canvasRect.left + rect.width / 2,
    y: rect.top - canvasRect.top + rect.height / 2,
  };
}

function portPoint(nodeId: string, port: 'input' | 'output') {
  const node = nodeElement(nodeId);
  const element = node?.querySelector<HTMLElement>(`[data-dag-port="${port}"]`);
  return element ? canvasRelativePoint(element.getBoundingClientRect()) : null;
}

function fallbackPortPoint(node: DAGNode, port: 'input' | 'output') {
  return {
    x: port === 'output' ? node.x + nodeWidth : node.x,
    y: node.y + nodeHeight / 2,
  };
}

function edgePath(edge: DAGEdge) {
  void geometryVersion.value;
  const source = nodeMap.value.get(edge.upstreamNodeId);
  const target = nodeMap.value.get(edge.downstreamNodeId);
  if (!source || !target) return '';
  const start = portPoint(source.id, 'output') ?? fallbackPortPoint(source, 'output');
  const end = portPoint(target.id, 'input') ?? fallbackPortPoint(target, 'input');
  const bend = Math.max(60, Math.abs(end.x - start.x) / 2);
  return `M ${start.x} ${start.y} C ${start.x + bend} ${start.y}, ${end.x - bend} ${end.y}, ${end.x} ${end.y}`;
}

function connectionPath() {
  if (!connection.value) return '';
  const source = nodeMap.value.get(connection.value.fromId);
  if (!source) return '';
  const start = portPoint(source.id, 'output') ?? fallbackPortPoint(source, 'output');
  const end = { x: connection.value.x, y: connection.value.y };
  const bend = Math.max(60, Math.abs(end.x - start.x) / 2);
  return `M ${start.x} ${start.y} C ${start.x + bend} ${start.y}, ${end.x - bend} ${end.y}, ${end.x} ${end.y}`;
}

function edgeMidpoint(edge: DAGEdge) {
  const source = nodeMap.value.get(edge.upstreamNodeId);
  const target = nodeMap.value.get(edge.downstreamNodeId);
  if (!source || !target) return { x: 0, y: 0 };
  const start = portPoint(source.id, 'output') ?? fallbackPortPoint(source, 'output');
  const end = portPoint(target.id, 'input') ?? fallbackPortPoint(target, 'input');
  const bend = Math.max(60, Math.abs(end.x - start.x) / 2);
  // Cubic Bézier midpoint (t = 0.5), matching the rendered dependency line.
  return {
    x: 0.125 * start.x + 0.375 * (start.x + bend) + 0.375 * (end.x - bend) + 0.125 * end.x,
    y: 0.125 * start.y + 0.375 * start.y + 0.375 * end.y + 0.125 * end.y,
  };
}

function canvasPoint(event: { clientX: number; clientY: number }) {
  const el = canvasRef.value;
  const viewport = canvasViewportRef.value;
  if (!el || !viewport) return { x: 0, y: 0 };
  const rect = el.getBoundingClientRect();
  return {
    // Use the content surface's rect for the same reason as
    // canvasRelativePoint: the outer viewport owns scrolling, but the inner
    // surface's rect already reflects it.
    x: event.clientX - rect.left,
    y: event.clientY - rect.top,
  };
}

function startNodeDrag(event: PointerEvent, node: DAGNode) {
  if (event.button !== 0 || !canDragGraph.value) return;
  const target = event.target instanceof Element ? event.target : null;
  if (target?.closest('button, a, [data-dag-port]')) return;
  event.preventDefault();
  const point = canvasPoint(event);
  dragging.value = {
    nodeId: node.id,
    offsetX: point.x - node.x,
    offsetY: point.y - node.y,
    startClientX: event.clientX,
    startClientY: event.clientY,
    active: false,
  };
  selectedNodeId.value = node.id;
  startPointerTracking();
}

function startConnection(event: PointerEvent, node: DAGNode) {
  if (!canEditGraph.value) return;
  event.preventDefault();
  event.stopPropagation();
  const start = portPoint(node.id, 'output') ?? fallbackPortPoint(node, 'output');
  connection.value = {
    fromId: node.id,
    x: start.x,
    y: start.y,
  };
  startPointerTracking();
}

function startPointerTracking() {
  if (pointerTracking) return;
  pointerTracking = true;
  window.addEventListener('pointermove', handleCanvasMove);
  window.addEventListener('pointerup', handleCanvasUp, { once: true });
  window.addEventListener('pointercancel', handleCanvasUp, { once: true });
}

function stopPointerTracking() {
  if (!pointerTracking) return;
  pointerTracking = false;
  window.removeEventListener('pointermove', handleCanvasMove);
  window.removeEventListener('pointerup', handleCanvasUp);
  window.removeEventListener('pointercancel', handleCanvasUp);
}

function handleCanvasMove(event: PointerEvent) {
  const point = canvasPoint(event);
  if (dragging.value) {
    const current = dragging.value;
    const movedEnough = Math.hypot(
      event.clientX - current.startClientX,
      event.clientY - current.startClientY,
    ) >= dragActivationDistance;
    if (!current.active && !movedEnough) {
      if (connection.value) {
        connection.value.x = point.x;
        connection.value.y = point.y;
      }
      return;
    }
    if (!current.active) dragging.value = { ...current, active: true };
    const node = dag.value?.nodes?.find(
      (item) => item.id === current.nodeId,
    );
    if (node) {
      autoScrollCanvas(event);
      const scrolledPoint = canvasPoint(event);
      const rawX = scrolledPoint.x - current.offsetX;
      const rawY = scrolledPoint.y - current.offsetY;
      // Let the computed canvas grow with the node, matching the legacy
      // designer's edge expansion while dragging through a scrolled viewport.
      node.x = Math.max(canvasPadding, Math.round(rawX));
      node.y = Math.max(canvasPadding, Math.round(rawY));
      scheduleGeometryRefresh();
    }
  }
  if (connection.value) {
    const currentPoint = canvasPoint(event);
    connection.value.x = currentPoint.x;
    connection.value.y = currentPoint.y;
  }
}

function autoScrollCanvas(event: PointerEvent) {
  const canvas = canvasViewportRef.value;
  if (!canvas) return;
  const rect = canvas.getBoundingClientRect();
  const edgeSize = 56;
  const step = 22;
  if (event.clientX > rect.right - edgeSize) canvas.scrollLeft += step;
  else if (event.clientX < rect.left + edgeSize) canvas.scrollLeft -= step;
  if (event.clientY > rect.bottom - edgeSize) canvas.scrollTop += step;
  else if (event.clientY < rect.top + edgeSize) canvas.scrollTop -= step;
}

function addEdge(fromId: string, toId: string) {
  if (!dag.value || !canEditGraph.value || fromId === toId) return;
  const exists = (dag.value.edges ?? []).some(
    (edge) => edge.upstreamNodeId === fromId && edge.downstreamNodeId === toId,
  );
  if (exists) return;
  if (wouldCreateCycle(fromId, toId)) {
    message.error('这条连线会形成环形依赖，DAG 不能保存成闭环');
    return;
  }
  const edge: DAGEdge = {
    dagId: dag.value.id,
    downstreamNodeId: toId,
    id: `edge-${Date.now()}`,
    upstreamNodeId: fromId,
  };
  dag.value.edges = [...(dag.value.edges ?? []), edge];
  scheduleGeometryRefresh();
  message.success('已建立上下游依赖');
}

function wouldCreateCycle(sourceNodeId: string, targetNodeId: string) {
  if (!dag.value) return false;
  const graph = new Map<string, string[]>();
  for (const node of dag.value.nodes ?? []) graph.set(node.id, []);
  for (const edge of dag.value.edges ?? []) {
    graph.get(edge.upstreamNodeId)?.push(edge.downstreamNodeId);
  }
  graph.get(sourceNodeId)?.push(targetNodeId);
  const stack = [targetNodeId];
  const visited = new Set<string>();
  while (stack.length) {
    const current = stack.pop();
    if (!current || visited.has(current)) continue;
    if (current === sourceNodeId) return true;
    visited.add(current);
    stack.push(...(graph.get(current) ?? []));
  }
  return false;
}

function handleCanvasUp(event?: PointerEvent) {
  if (connection.value && event?.type === 'pointerup') {
    const target = document.elementFromPoint(event.clientX, event.clientY)?.closest<HTMLElement>('[data-dag-node]');
    const targetId = target?.dataset.dagNode;
    if (targetId) addEdge(connection.value.fromId, targetId);
  }
  dragging.value = null;
  connection.value = null;
  stopPointerTracking();
}

function removeEdge(edge: DAGEdge) {
  if (!dag.value || !canEditGraph.value) return;
  dag.value.edges = (dag.value.edges ?? []).filter((item) => item.id !== edge.id);
  scheduleGeometryRefresh();
}

function scheduleGeometryRefresh() {
  if (geometryFrame !== null) window.cancelAnimationFrame(geometryFrame);
  geometryFrame = window.requestAnimationFrame(() => {
    geometryFrame = null;
    geometryVersion.value += 1;
  });
}

async function loadDag() {
  const id = String(route.params.dagId ?? route.params.id ?? '');
  if (!id) return;
  loading.value = true;
  try {
    dag.value = normalizeDagGraph(await api.getDAG(id));
    clearPendingRemove();
    runtimeRunStatus.value = dag.value.lastRun?.status ?? '';
    runtimeNodeStatuses.value = {};
    runtimeJobStatuses.value = {};
    await nextTick();
    scheduleGeometryRefresh();
    await refreshDagRuntime();
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'DAG 详情加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function applyDagRuntime(runtime: DAGRuntimeSnapshot) {
  if (!dag.value || runtime.dagId !== dag.value.id) return;
  dag.value = { ...dag.value, status: runtime.dagStatus };
  dag.value.lastNodeRuns = runtime.nodes.map((node) => ({
    dagNodeId: node.dagNodeId,
    jobId: node.jobId,
    status: node.runStatus,
  }));
  runtimeRunStatus.value = runtime.runStatus ?? '';
  runtimeNodeStatuses.value = Object.fromEntries(
    runtime.nodes.map((node) => [node.dagNodeId, node.runStatus]),
  );
  runtimeJobStatuses.value = Object.fromEntries(
    runtime.nodes
      .filter((node): node is typeof node & { jobStatus: JobStatus } => Boolean(node.jobStatus))
      .map((node) => [node.dagNodeId, node.jobStatus]),
  );
}

async function refreshDagRuntime(force = false) {
  if (!dag.value || saving.value || running.value) return;
  if (runtimeRefreshPromise && !force) return runtimeRefreshPromise;
  const requestVersion = ++runtimeRequestVersion;
  runtimeLoading.value = true;
  const dagId = dag.value.id;
  const request = api.getDAGRuntime(dagId)
    .then((runtime) => {
      // A forced refresh is used after cancelling a run. Responses from a
      // poll that started before the cancellation must never overwrite the
      // terminal snapshot returned after the DELETE request.
      if (requestVersion === runtimeRequestVersion) applyDagRuntime(runtime);
    })
    .catch(() => {
      // Runtime polling is best effort; keep the last visible card state.
    })
    .finally(() => {
      if (requestVersion === runtimeRequestVersion) {
        runtimeRefreshPromise = null;
        runtimeLoading.value = false;
      }
    });
  runtimeRefreshPromise = request;
  return request;
}

function startRuntimePolling() {
  stopRuntimePolling();
  runtimeTimer = window.setInterval(() => {
    if (!document.hidden) void refreshDagRuntime();
  }, 10_000);
  document.addEventListener('visibilitychange', handleRuntimeVisibilityChange);
}

function stopRuntimePolling() {
  if (runtimeTimer !== null) {
    window.clearInterval(runtimeTimer);
    runtimeTimer = null;
  }
  document.removeEventListener('visibilitychange', handleRuntimeVisibilityChange);
}

function handleRuntimeVisibilityChange() {
  if (!document.hidden) void refreshDagRuntime();
}

async function saveLayout(options: { allowDuringRun?: boolean } = {}) {
  const blockedByRun = running.value && !options.allowDuringRun;
  if (!dag.value || isDagRunning.value || saving.value || cancelling.value || blockedByRun) {
    if (isDagRunning.value) message.warning('DAG 运行中，请结束本次运行后再保存编排');
    return false;
  }
  saving.value = true;
  try {
    dag.value = normalizeDagGraph(await api.saveDAGGraph(dag.value.id, {
      edges: (dag.value.edges ?? []).map((edge) => ({
        id: edge.id,
        downstreamNodeId: edge.downstreamNodeId,
        upstreamNodeId: edge.upstreamNodeId,
      })),
      nodes: (dag.value.nodes ?? []).map((node) => ({
        id: node.id,
        jobId: node.jobId,
        x: node.x,
        y: node.y,
      })),
    }));
    clearPendingRemove();
    message.success('DAG 编排已保存');
    return true;
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : 'DAG 编排保存失败');
    return false;
  } finally {
    saving.value = false;
  }
}

function openEdit() {
  if (!dag.value) return;
  Object.assign(editForm, {
    name: dag.value.name,
    description: dag.value.description,
    status: dag.value.status,
    scheduleEnabled: dag.value.schedule?.enabled ?? false,
    cron: dag.value.schedule?.cron ?? '',
  });
  editOpen.value = true;
}

async function saveEdit() {
  if (!dag.value || !editForm.name.trim()) return;
  saving.value = true;
  try {
    dag.value = await api.updateDAG(dag.value.id, {
      description: editForm.description.trim(),
      name: editForm.name.trim(),
      schedule: {
        cron: editForm.scheduleEnabled ? editForm.cron.trim() : '',
        enabled: editForm.scheduleEnabled,
      },
      status: editForm.status,
    });
    editOpen.value = false;
    message.success('DAG 配置已保存');
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : 'DAG 配置保存失败');
  } finally {
    saving.value = false;
  }
}

async function runOnce(startNodeId?: string) {
  if (!dag.value) return;
  if (dag.value.status !== 'active') {
    message.warning('只有启用状态的 DAG 才能运行');
    return;
  }
  const validationError = validateRunnableDag();
  if (validationError) {
    message.warning(validationError);
    return;
  }
  const wasRunning = isDagRunning.value;
  const startNode = startNodeId
    ? dagNodes.value.find((node) => node.id === startNodeId)
    : undefined;
  if (startNodeId && !startNode) {
    message.warning('指定的 DAG 起跑节点不存在');
    return;
  }
  running.value = true;
  try {
    if (!wasRunning) {
      const saved = await saveLayout({ allowDuringRun: true });
      if (!saved) return;
    }
    const run = await api.runDAGOnce(
      dag.value.id,
      startNodeId ? { startNodeId } : undefined,
    );
    message.success(
      startNode
        ? wasRunning
          ? `已从“${nodeTitle(startNode)}”重新推进`
          : `已从“${nodeTitle(startNode)}”开始运行`
        : wasRunning
          ? '已重新运行 DAG'
          : 'DAG 已提交运行',
    );
    runtimeRunStatus.value = run.status;
    await refreshDagRuntime();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : 'DAG 运行失败');
  } finally {
    running.value = false;
    await refreshDagRuntime();
  }
}

function validateRunnableDag() {
  if (!dag.value || !dagNodes.value.length) return 'DAG 至少需要一个同步任务节点才能运行';
  for (const node of dagNodes.value) {
    const job = node.job;
    if (!job) return `DAG 节点“${node.jobId}”引用的同步任务不存在`;
    if (job.jobType === 'cdc_yaml') {
      return `任务“${job.name}”为常驻 CDC 任务，暂不支持通过 DAG 运行`;
    }
    if (job.schedule?.enabled) {
      return `任务“${job.name}”已启用独立调度，运行 DAG 前请先关闭该任务调度`;
    }
  }
  if (hasCycle()) return 'DAG 存在环形依赖，请先调整连线';
  return '';
}

function hasCycle() {
  if (!dag.value) return false;
  const graph = new Map<string, string[]>();
  for (const node of dag.value.nodes ?? []) graph.set(node.id, []);
  for (const edge of dag.value.edges ?? []) {
    graph.get(edge.upstreamNodeId)?.push(edge.downstreamNodeId);
  }
  const visiting = new Set<string>();
  const visited = new Set<string>();
  const visit = (nodeId: string): boolean => {
    if (visiting.has(nodeId)) return true;
    if (visited.has(nodeId)) return false;
    visiting.add(nodeId);
    for (const downstream of graph.get(nodeId) ?? []) {
      if (visit(downstream)) return true;
    }
    visiting.delete(nodeId);
    visited.add(nodeId);
    return false;
  };
  return [...graph.keys()].some((nodeId) => visit(nodeId));
}

function cancelDagRun() {
  if (!dag.value || !isDagRunning.value || cancelling.value) return;
  const activeNodes = dagNodes.value.filter((node) =>
    ['running', 'deploying'].includes(nodeRunStatus(node)),
  );
  const pendingNodes = dagNodes.value.filter((node) => nodeRunStatus(node) === 'pending');
  // DeleteRuntime tears down one task's Kubernetes resources and then tells
  // the DAG service to fail the active run and skip pending descendants. All
  // currently active branches need a cleanup call; pending nodes do not have a
  // runtime resource yet and should not all be paused one by one.
  const cleanupNodes = activeNodes.length
    ? activeNodes
    : pendingNodes.length
      ? pendingNodes.slice(0, 1)
      : dagNodes.value.slice(0, 1);
  if (!cleanupNodes.length) {
    message.warning('当前 DAG 没有可清理的任务节点');
    return;
  }
  Modal.confirm({
    title: '取消 DAG 运行',
    content: `确认取消 DAG“${dag.value.name}”当前运行吗？将清理当前 DAG 参与节点的运行资源。`,
    okText: '确认取消',
    okType: 'danger',
    cancelText: '暂不取消',
    async onOk() {
      cancelling.value = true;
      runtimeRequestVersion += 1;
      try {
        const ordered = [...cleanupNodes].sort((left, right) => {
          const leftActive = ['running', 'deploying'].includes(nodeRunStatus(left));
          const rightActive = ['running', 'deploying'].includes(nodeRunStatus(right));
          return Number(rightActive) - Number(leftActive);
        });
        let lastError: unknown;
        let cleanedCount = 0;
        for (const node of ordered) {
          try {
            await api.deleteJobRuntime(node.jobId);
            cleanedCount += 1;
          } catch (cause) {
            // The runtime endpoint also closes the enclosing DAG run. When a
            // DAG has multiple active branches, the first cleanup can finish
            // the run and a later branch may legitimately report that its
            // resource is already gone. One successful cleanup is enough to
            // cancel the run; only surface an error when every cleanup failed.
            lastError = cause;
          }
        }
        if (!cleanedCount && lastError) throw lastError;
        // The existing backend cleanup endpoint terminates the active task,
        // marks the DAG run failed, and skips pending descendants. Read that
        // authoritative snapshot back instead of reconstructing statuses in
        // the browser. The forced request also supersedes any poll that was
        // already in flight when the confirmation was accepted.
        await refreshDagRuntime(true);
        message.success('DAG 运行已取消');
      } catch (cause) {
        message.error(cause instanceof Error ? cause.message : 'DAG 取消失败');
      } finally {
        cancelling.value = false;
      }
    },
  });
}

function runFromNode(node: DAGNode) {
  selectedNodeId.value = node.id;
  // Pass the card id directly. The old designer does this as well; relying
  // only on the ref update can race with the request when the click starts a
  // run immediately after selecting a card.
  void runOnce(node.id);
}

async function loadLibraryJobs() {
  if (libraryLoading.value) return;
  libraryLoading.value = true;
  try {
    const jobs: SyncJob[] = [];
    const pageSize = 100;
    let page = 1;
    while (true) {
      const result = await api.getJobsPage(page, pageSize);
      const items = result.items ?? [];
      jobs.push(...items);
      const total = Number(result.total ?? jobs.length);
      if (
        !items.length ||
        items.length < pageSize ||
        (total > 0 && jobs.length >= total) ||
        page >= Math.ceil(total / pageSize)
      ) {
        break;
      }
      page += 1;
    }
    libraryJobs.value = jobs;
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '任务列表加载失败');
  } finally {
    libraryLoading.value = false;
  }
}

async function refreshAll() {
  await Promise.all([loadDag(), loadLibraryJobs()]);
}

function clearSelectedJobs() {
  selectedJobIds.clear();
}

function toggleJobSelection(jobId: string, checked: boolean) {
  const job = libraryJobs.value.find((item) => item.id === jobId);
  if (!job || libraryJobState(job) !== 'available') return;
  if (checked) selectedJobIds.add(jobId);
  else selectedJobIds.delete(jobId);
}

function onJobCheck(jobId: string, event: { target?: { checked?: boolean } }) {
  toggleJobSelection(jobId, Boolean(event?.target?.checked));
}

function handleSelectAllChange(event: { target?: { checked?: boolean } }) {
  const checked = Boolean(event?.target?.checked);
  for (const id of librarySelectableIds.value) {
    if (checked) selectedJobIds.add(id);
    else selectedJobIds.delete(id);
  }
}

function handleLibraryPageChange(page: number) {
  libraryPage.value = page;
}

function onLibraryCardClick(row: { job: SyncJob; state: LibraryJobState }) {
  if (row.state === 'available') {
    if (!canEditGraph.value) return;
    toggleJobSelection(row.job.id, !selectedJobIds.has(row.job.id));
  } else if (row.state === 'joined') {
    locateJob(row.job.id);
  }
}

function onLibraryDragStart(event: DragEvent, job: SyncJob) {
  if (
    !canEditGraph.value ||
    libraryJobState(job) !== 'available' ||
    !event.dataTransfer
  ) {
    event.preventDefault();
    return;
  }
  event.dataTransfer.effectAllowed = 'copy';
  event.dataTransfer.setData('application/x-dag-job', job.id);
  event.dataTransfer.setData('text/plain', job.id);
}

function onLibraryDragEnd() {
  dragOverCanvas.value = false;
}

function handleCanvasDragOver(event: DragEvent) {
  if (!canEditGraph.value) return;
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy';
  dragOverCanvas.value = true;
}

function handleCanvasDragLeave(event: DragEvent) {
  const current = event.currentTarget as Node | null;
  const related = event.relatedTarget as Node | null;
  if (!current || !related || !current.contains(related)) {
    dragOverCanvas.value = false;
  }
}

function handleCanvasDrop(event: DragEvent) {
  dragOverCanvas.value = false;
  if (!canEditGraph.value) return;
  const jobId =
    event.dataTransfer?.getData('application/x-dag-job') ||
    event.dataTransfer?.getData('text/plain') ||
    '';
  if (!jobId) return;
  const point = canvasPoint(event);
  addLibraryJobs([jobId], {
    position: {
      x: Math.max(canvasPadding, Math.round(point.x - nodeWidth / 2)),
      y: Math.max(canvasPadding, Math.round(point.y - nodeHeight / 2)),
    },
  });
}

function addSelectedJobs() {
  if (!selectedJobIds.size) return;
  addLibraryJobs(Array.from(selectedJobIds), { clearSelection: true });
}

function nextNodeId() {
  const dagId = dag.value?.id ?? 'dag';
  let id = '';
  do {
    nodeIdSeq += 1;
    id = `${dagId}-node-${Date.now().toString(36)}-${nodeIdSeq}`;
  } while ((dag.value?.nodes ?? []).some((node) => node.id === id));
  return id;
}

function positionBlocked(x: number, y: number, pad: number, nodes: DAGNode[]) {
  return nodes.some(
    (node) =>
      x < node.x + nodeWidth + pad &&
      x + nodeWidth + pad > node.x &&
      y < node.y + nodeHeight + pad &&
      y + nodeHeight + pad > node.y,
  );
}

function viewportCenterPoint() {
  const viewport = canvasViewportRef.value;
  const canvas = canvasRef.value;
  if (!viewport || !canvas) {
    return { x: canvasPadding + 60, y: canvasPadding + 60 };
  }
  const viewportRect = viewport.getBoundingClientRect();
  const canvasRect = canvas.getBoundingClientRect();
  return {
    x: viewportRect.left + viewportRect.width / 2 - canvasRect.left - nodeWidth / 2,
    y: viewportRect.top + viewportRect.height / 2 - canvasRect.top - nodeHeight / 2,
  };
}

function findFreeSpot(preferred: { x: number; y: number }, nodes: DAGNode[]) {
  let maxX = 900;
  let maxY = 460;
  for (const node of nodes) {
    maxX = Math.max(maxX, node.x + nodeWidth + 600);
    maxY = Math.max(maxY, node.y + nodeHeight + 500);
  }
  maxX = Math.min(maxX, 3600);
  maxY = Math.min(maxY, 2600);
  const stepX = nodeWidth + 28;
  const stepY = nodeHeight + 28;
  const candidates: Array<{ x: number; y: number }> = [];
  for (let y = canvasPadding; y <= maxY; y += stepY) {
    for (let x = canvasPadding; x <= maxX; x += stepX) {
      candidates.push({ x, y });
    }
  }
  const px = Math.min(Math.max(preferred.x, canvasPadding), maxX);
  const py = Math.min(Math.max(preferred.y, canvasPadding), maxY);
  const distance = (spot: { x: number; y: number }) => {
    const dx = spot.x - px;
    const dy = (spot.y - py) * 1.1;
    return dx * dx + dy * dy;
  };
  candidates.sort((left, right) => distance(left) - distance(right));
  for (const spot of candidates) {
    if (!positionBlocked(spot.x, spot.y, 16, nodes)) return spot;
  }
  let fallbackY = canvasPadding;
  for (const node of nodes) {
    fallbackY = Math.max(fallbackY, node.y + nodeHeight + 40);
  }
  return { x: canvasPadding, y: fallbackY };
}

function revealNode(nodeId: string) {
  const viewport = canvasViewportRef.value;
  const element = nodeElement(nodeId);
  if (!viewport || !element) return;
  const viewportRect = viewport.getBoundingClientRect();
  const nodeRect = element.getBoundingClientRect();
  const margin = 24;
  if (nodeRect.left < viewportRect.left + margin) {
    viewport.scrollLeft -= viewportRect.left + margin - nodeRect.left;
  } else if (nodeRect.right > viewportRect.right - margin) {
    viewport.scrollLeft += nodeRect.right - (viewportRect.right - margin);
  }
  if (nodeRect.top < viewportRect.top + margin) {
    viewport.scrollTop -= viewportRect.top + margin - nodeRect.top;
  } else if (nodeRect.bottom > viewportRect.bottom - margin) {
    viewport.scrollTop += nodeRect.bottom - (viewportRect.bottom - margin);
  }
  scheduleGeometryRefresh();
}

function locateJob(jobId: string) {
  const node = dagNodes.value.find((item) => item.jobId === jobId);
  if (!node) return;
  selectedNodeId.value = node.id;
  scheduleGeometryRefresh();
  void nextTick(() => revealNode(node.id));
}

function addLibraryJobs(
  jobIds: string[],
  options: { clearSelection?: boolean; position?: { x: number; y: number } } = {},
) {
  if (!dag.value || !canEditGraph.value) return;
  const seen = new Set<string>();
  const candidates: SyncJob[] = [];
  for (const jobId of jobIds) {
    if (seen.has(jobId) || joinedJobIds.value.has(jobId)) continue;
    const job = libraryJobs.value.find((item) => item.id === jobId);
    if (!job || jobDisabledReason(job)) continue;
    seen.add(jobId);
    candidates.push(job);
  }
  if (!candidates.length) return;
  clearPendingRemove();
  const nodes = [...(dag.value.nodes ?? [])];
  const added: DAGNode[] = [];
  const preferred = options.position ?? viewportCenterPoint();
  for (const job of candidates) {
    const explicit =
      added.length === 0 &&
      options.position &&
      !positionBlocked(options.position.x, options.position.y, 16, nodes)
        ? options.position
        : null;
    const spot = explicit ?? findFreeSpot(preferred, nodes);
    const node: DAGNode = {
      dagId: dag.value.id,
      id: nextNodeId(),
      job,
      jobId: job.id,
      x: Math.max(canvasPadding, Math.round(spot.x)),
      y: Math.max(canvasPadding, Math.round(spot.y)),
    };
    nodes.push(node);
    added.push(node);
    selectedJobIds.delete(job.id);
  }
  dag.value.nodes = nodes;
  if (options.clearSelection) selectedJobIds.clear();
  scheduleGeometryRefresh();
  void nextTick(() => {
    for (const node of added) revealNode(node.id);
  });
  const first = added[0];
  message.success(
    added.length === 1 && first
      ? `已加入「${nodeTitle(first)}」`
      : `已加入 ${added.length} 个任务`,
  );
}

function pruneSelectedJobs() {
  const available = new Set(
    libraryJobs.value
      .filter((job) => libraryJobState(job) === 'available')
      .map((job) => job.id),
  );
  for (const jobId of Array.from(selectedJobIds)) {
    if (!available.has(jobId)) selectedJobIds.delete(jobId);
  }
}

function dagStatusColor(value?: string) {
  return { active: 'green', draft: 'default', paused: 'orange' }[value ?? ''] ?? 'default';
}

function statusLabel() {
  return dag.value
    ? ({ active: '启用', draft: '草稿', paused: '暂停' }[dag.value.status] ??
        dag.value.status)
    : '-';
}

watch(dagNodes, () => scheduleGeometryRefresh(), { deep: true });
watch([libraryFilter, librarySearch], () => {
  libraryPage.value = 1;
});
watch(libraryPageCount, (count) => {
  if (libraryPage.value > count) libraryPage.value = count;
});
watch(joinedJobSignature, pruneSelectedJobs, { immediate: true });
watch(libraryJobs, pruneSelectedJobs);

onMounted(async () => {
  void loadLibraryJobs();
  await loadDag();
  startRuntimePolling();
});

onBeforeUnmount(() => {
  if (geometryFrame !== null) window.cancelAnimationFrame(geometryFrame);
  stopRuntimePolling();
  stopPointerTracking();
  if (copiedJobTimer !== null) window.clearTimeout(copiedJobTimer);
  clearPendingRemove();
});
</script>

<template>
  <Page :loading="loading" auto-content-height content-class="dag-detail-content">
    <LakehouseDetailToolbar
      back-label="返回列表"
      title="DAG 编排"
      @back="router.push('/lakehouse/dags')"
    >
      <Space wrap>
        <Button v-if="dag" @click="openEdit">配置</Button>
        <Button v-if="dag" :disabled="!canEditGraph" :loading="saving" type="primary" @click="() => saveLayout()">
          保存编排
        </Button>
        <Button
          v-if="dag"
          :disabled="dag.status !== 'active' || !dagNodes.length || cancelling"
          :loading="running"
          :title="runButtonTitle"
          @click="() => runOnce(selectedNodeId || undefined)"
        >
          {{ runButtonLabel }}
        </Button>
        <Button
          v-if="dag && isDagRunning"
          danger
          :loading="cancelling"
          @click="cancelDagRun"
        >
          取消运行
        </Button>
        <Button :loading="loading" @click="refreshAll">刷新</Button>
      </Space>
    </LakehouseDetailToolbar>

    <a-alert v-if="error" class="mb-4" :message="error" show-icon type="error" />

    <template v-if="dag">
      <Card :bordered="false" class="dag-summary-card" size="small">
        <div class="flex flex-col gap-2">
          <div class="flex flex-wrap items-start justify-between gap-x-3 gap-y-1.5">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <span class="dag-summary-name text-base font-semibold leading-6 text-foreground">{{ dag.name }}</span>
              <Tag :color="dagStatusColor(dag.status)">{{ statusLabel() }}</Tag>
            </div>
            <Tag color="blue" class="dag-summary-id-tag font-mono" :title="dag.id">{{ dag.id }}</Tag>
          </div>
          <p class="dag-summary-desc m-0 text-sm leading-6 text-muted-foreground">{{ dag.description || '暂无描述' }}</p>
          <div class="flex min-w-0 flex-wrap items-center gap-x-5 gap-y-1.5 text-sm leading-6">
            <div class="flex min-w-0 items-center gap-1.5">
              <span class="shrink-0 text-muted-foreground">调度</span>
              <span class="dag-summary-wrap min-w-0 text-foreground">{{ dag.schedule?.enabled ? dag.schedule.cron : '未启用' }}</span>
            </div>
            <div class="flex min-w-0 items-center gap-1.5">
              <span class="shrink-0 text-muted-foreground">最近运行</span>
              <template v-if="effectiveRunStatus">
                <Tag :color="runStatusColor(effectiveRunStatus)">{{ runStatusLabel(effectiveRunStatus) }}</Tag>
                <span v-if="runtimeSummary" class="dag-summary-wrap min-w-0 text-muted-foreground">{{ runtimeSummary }}</span>
              </template>
              <span v-else class="text-muted-foreground">暂无运行记录</span>
            </div>
            <div class="flex items-center gap-1.5">
              <span class="text-muted-foreground">节点数</span>
              <span class="font-medium tabular-nums text-foreground">{{ dagNodes.length }}</span>
            </div>
            <div class="flex items-center gap-1.5">
              <span class="text-muted-foreground">依赖数</span>
              <span class="font-medium tabular-nums text-foreground">{{ dagEdges.length }}</span>
            </div>
          </div>
        </div>
      </Card>

      <div class="dag-workspace">
        <Card
          v-if="taskLibraryOpen"
          :bordered="false"
          class="dag-library-card"
          size="small"
        >
          <template #title>
            <span class="dag-library-title">任务库</span>
          </template>
          <template #extra>
            <Space size="small">
              <span v-if="libraryLoading" class="text-xs text-muted-foreground">加载中...</span>
              <Button size="small" type="text" @click="taskLibraryOpen = false">收起</Button>
            </Space>
          </template>
          <div class="dag-library-body">
            <a-input
              v-model:value="librarySearch"
              allow-clear
              placeholder="搜索任务名称 / ID / 表名"
            />
            <a-select v-model:value="libraryFilter" class="w-full">
              <a-select-option
                v-for="option in libraryFilterOptions"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </a-select-option>
            </a-select>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <a-checkbox
                :checked="selectAllChecked"
                :disabled="!canEditGraph || !librarySelectableIds.length"
                :indeterminate="selectAllIndeterminate"
                @change="handleSelectAllChange"
              >
                全选 ({{ filteredSelectedCount }}/{{ librarySelectableIds.length }})
              </a-checkbox>
              <Button
                size="small"
                :disabled="!selectedJobIds.size"
                @click="clearSelectedJobs"
              >
                清空
              </Button>
            </div>
            <div class="dag-library-list flex min-w-0 flex-col gap-2 pr-1">
              <div
                v-if="libraryLoading && !libraryJobs.length"
                class="py-6 text-center text-sm text-muted-foreground"
              >
                任务加载中...
              </div>
              <div
                v-else-if="!libraryPagedRows.length"
                class="py-8 text-center text-sm text-muted-foreground"
              >
                {{ libraryEmptyText }}
              </div>
              <template v-else>
                <div
                  v-for="row in libraryPagedRows"
                  :key="row.job.id"
                  class="dag-library-row rounded-lg border p-2 transition-colors"
                  :class="[
                    selectedJobIds.has(row.job.id) ? 'border-primary bg-primary/5' : 'border-border',
                    row.state === 'joined' || (row.state === 'available' && canEditGraph)
                      ? 'cursor-pointer hover:border-primary/60'
                      : 'cursor-not-allowed opacity-80',
                  ]"
                  :draggable="canEditGraph && row.state === 'available'"
                  :title="
                    row.state === 'available'
                      ? '点击选择，或拖拽到画布加入'
                      : row.state === 'joined'
                        ? '点击定位到画布节点'
                        : jobDisabledReason(row.job)
                  "
                  @click="onLibraryCardClick(row)"
                  @dragend="onLibraryDragEnd"
                  @dragstart="onLibraryDragStart($event, row.job)"
                >
                  <div class="flex min-w-0 items-center gap-2">
                    <span class="shrink-0" @click.stop>
                      <a-checkbox
                        :checked="selectedJobIds.has(row.job.id)"
                        :disabled="!canEditGraph || row.state !== 'available'"
                        @change="onJobCheck(row.job.id, $event)"
                      />
                    </span>
                    <div class="min-w-0 flex-1">
                      <div class="truncate text-sm font-medium text-foreground" :title="row.job.name || row.job.id">
                        {{ row.job.name || row.job.id }}
                      </div>
                      <div class="truncate text-xs text-muted-foreground" :title="jobTargetLabel(row.job)">
                        {{ jobTargetLabel(row.job) }}
                      </div>
                    </div>
                    <Tag v-if="row.state === 'joined'" class="shrink-0" color="green">已加入</Tag>
                    <Tag v-else-if="row.state === 'disabled'" class="shrink-0" color="default">
                      {{ jobDisabledReason(row.job) }}
                    </Tag>
                  </div>
                </div>
              </template>
            </div>
            <div v-if="libraryPageCount > 1" class="flex justify-center">
              <a-pagination
                :current="libraryPage"
                :page-size="libraryPageSize"
                :show-size-changer="false"
                :total="libraryRows.length"
                size="small"
                @change="handleLibraryPageChange"
              />
            </div>
            <div class="flex items-center justify-between gap-2 border-t border-border pt-3">
              <span class="text-xs text-muted-foreground">已选 {{ selectedJobIds.size }} 个任务</span>
              <Button
                :disabled="!selectedJobIds.size || !canEditGraph"
                :title="!canEditGraph ? 'DAG 运行中或保存中，暂不可调整结构' : ''"
                size="small"
                type="primary"
                @click="addSelectedJobs"
              >
                加入画布
              </Button>
            </div>
          </div>
        </Card>
        <Button
          v-else
          class="dag-library-toggle"
          size="small"
          @click="taskLibraryOpen = true"
        >
          展开任务库
        </Button>

        <Card
          :bordered="false"
          :body-style="{ minWidth: 0 }"
          class="dag-canvas-card"
          title="编排画布"
        >
          <template #extra>
            <Space size="small" wrap>
              <Tag v-if="selectedNode" color="blue">当前起点：{{ nodeTitle(selectedNode) }}</Tag>
              <span v-if="isDagRunning" class="text-xs text-muted-foreground">运行中，暂不可增删节点或连线</span>
            </Space>
          </template>
          <div
            v-if="pendingRemove"
            class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-muted/30 px-3 py-2 text-sm"
          >
            <span class="min-w-0 truncate">已移除节点「{{ nodeTitle(pendingRemove.node) }}」</span>
            <Space size="small">
              <Button
                size="small"
                :disabled="!canEditGraph"
                :title="!canEditGraph ? 'DAG 运行中或保存中，暂不可撤销结构变更' : ''"
                @click="undoRemoveNode"
              >
                撤销
              </Button>
              <Button size="small" type="text" @click="clearPendingRemove">关闭</Button>
            </Space>
          </div>
          <div
            ref="canvasViewportRef"
            class="dag-canvas-viewport relative min-w-0 overflow-auto rounded-lg border border-border bg-muted/20 p-4"
            :class="dragOverCanvas ? 'ring-2 ring-primary ring-offset-1' : ''"
            @dragleave="handleCanvasDragLeave"
            @dragover.prevent="handleCanvasDragOver"
            @drop.prevent="handleCanvasDrop"
            @scroll="scheduleGeometryRefresh"
          >
            <div
              ref="canvasRef"
              class="relative"
              :style="{ height: `${canvasHeight}px`, width: `${canvasWidth}px` }"
              @click="handleCanvasClick"
              @pointercancel="handleCanvasUp"
              @pointermove="handleCanvasMove"
              @pointerup="handleCanvasUp"
            >
              <svg
                class="pointer-events-none absolute inset-0"
                :height="canvasHeight"
                :viewBox="`0 0 ${canvasWidth} ${canvasHeight}`"
                :width="canvasWidth"
              >
                <defs>
                  <marker
                    :id="arrowMarkerId"
                    markerHeight="10"
                    markerUnits="userSpaceOnUse"
                    markerWidth="10"
                    orient="auto"
                    refX="9"
                    refY="4"
                  >
                    <path d="M0,0 L0,8 L10,4 z" fill="#38bdf8" />
                  </marker>
                </defs>
                <path
                  v-for="edge in dagEdges"
                  :key="edge.id"
                  :d="edgePath(edge)"
                  class="fill-none stroke-cyan-600/70"
                  :marker-end="`url(#${arrowMarkerId})`"
                  stroke-width="2"
                  stroke-linecap="round"
                />
                <path
                  v-if="connection"
                  :d="connectionPath()"
                  class="fill-none stroke-primary"
                  stroke-dasharray="6 4"
                  stroke-width="2"
                />
              </svg>

              <button
                v-for="edge in dagEdges"
                :key="`del-${edge.id}`"
                class="absolute z-10 flex h-5 w-5 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border border-red-400 bg-background text-xs text-red-500 hover:bg-red-500 hover:text-white disabled:cursor-not-allowed disabled:opacity-40"
                :disabled="!canEditGraph"
                :style="{
                  left: `${edgeMidpoint(edge).x}px`,
                  top: `${edgeMidpoint(edge).y}px`,
                }"
                :title="canEditGraph ? '删除这条依赖' : '运行中不可删除依赖'"
                type="button"
                @click.stop="removeEdge(edge)"
              >
                ×
              </button>

              <Card
                v-for="node in dagNodes"
                :key="node.id"
                class="absolute min-h-[132px] w-[230px] select-none overflow-visible shadow-sm"
                :class="[
                  selectedNodeId === node.id ? 'ring-2 ring-primary' : '',
                  canDragGraph ? 'cursor-grab active:cursor-grabbing' : 'cursor-default',
                ]"
                :data-dag-node="node.id"
                :style="{ left: `${node.x}px`, position: 'absolute', top: `${node.y}px` }"
                size="small"
                @click.stop="selectNode(node)"
                @pointerdown.stop="startNodeDrag($event, node)"
              >
                <span
                  class="absolute -left-2 top-1/2 h-4 w-4 -translate-y-1/2 rounded-full border-2 border-background bg-amber-500"
                  data-dag-port="input"
                  title="下游输入点"
                ></span>
                <div class="flex items-start justify-between gap-2">
                  <div class="min-w-0">
                    <button
                      class="block max-w-full truncate text-left font-medium text-primary hover:underline"
                      :title="`打开任务详情：${nodeTitle(node)}`"
                      type="button"
                      @click.stop="openJobDetail(node)"
                    >
                      {{ nodeTitle(node) }}
                    </button>
                    <div class="mt-1 flex min-w-0 items-center gap-1">
                      <div class="min-w-0 flex-1 truncate font-mono text-xs text-muted-foreground" :title="node.jobId">
                        {{ node.jobId }}
                      </div>
                      <button
                        class="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded text-xs text-muted-foreground hover:bg-muted hover:text-foreground"
                        :title="copiedJobId === node.jobId ? '已复制' : `复制 Job ID：${node.jobId}`"
                        type="button"
                        @click.stop="copyJobId(node.jobId)"
                      >
                        {{ copiedJobId === node.jobId ? '✓' : '⧉' }}
                      </button>
                    </div>
                  </div>
                  <div class="flex shrink-0 items-start gap-1">
                    <Tag :color="jobStatusColor(nodeJobStatus(node))">
                      {{ jobStatusLabel(nodeJobStatus(node)) }}
                    </Tag>
                    <button
                      class="inline-flex h-5 w-5 items-center justify-center rounded text-sm leading-none text-muted-foreground hover:bg-red-50 hover:text-red-500 disabled:cursor-not-allowed disabled:opacity-40"
                      :disabled="!canEditGraph"
                      :title="canEditGraph ? '从 DAG 中删除节点' : '运行中不可删除节点'"
                      type="button"
                      @click.stop="removeNode(node.id)"
                    >
                      ×
                    </button>
                  </div>
                </div>
                <div class="mt-2 truncate text-xs text-muted-foreground">{{ nodeTarget(node) }}</div>
                <div class="mt-2 text-xs text-muted-foreground">
                  上游 {{ dagEdges.filter((edge) => edge.downstreamNodeId === node.id).length }}
                  · 下游 {{ dagEdges.filter((edge) => edge.upstreamNodeId === node.id).length }}
                </div>
                <div class="mt-1 flex items-center justify-between gap-2">
                  <Tag :color="runStatusColor(nodeRunStatus(node))">
                    {{ runStatusLabel(nodeRunStatus(node)) }}
                  </Tag>
                  <a-button
                    v-if="dag.status === 'active'"
                    size="small"
                    type="link"
                    @click.stop="runFromNode(node)"
                  >
                    从此运行
                  </a-button>
                  <a-button
                    class="job-detail-link"
                    size="small"
                    type="link"
                    @click.stop="openJobDetail(node)"
                  >
                    任务详情
                  </a-button>
                </div>
                <button
                  class="absolute -right-2 top-1/2 h-4 w-4 -translate-y-1/2 rounded-full border-2 border-primary bg-background disabled:cursor-not-allowed disabled:opacity-40"
                  :class="canEditGraph ? 'cursor-crosshair' : ''"
                  :disabled="!canEditGraph"
                  data-dag-port="output"
                  :title="canEditGraph ? '拖拽到另一个节点建立依赖' : '运行中不可建立依赖'"
                  type="button"
                  @pointerdown.stop="startConnection($event, node)"
                ></button>
              </Card>

              <div
                v-if="!dagNodes.length"
                class="flex h-full items-center justify-center text-sm text-muted-foreground"
              >
                当前 DAG 还没有编排节点，从左侧任务库选择或拖拽任务加入。
              </div>
            </div>
          </div>
        </Card>
      </div>
    </template>
    <Card v-else-if="!loading" :bordered="false">
      <div class="py-12 text-center text-muted-foreground">DAG 不存在或无权访问。</div>
    </Card>

    <a-modal v-model:open="editOpen" :confirm-loading="saving" title="DAG 配置" @ok="saveEdit">
      <a-form layout="vertical">
        <a-form-item label="名称" required><a-input v-model:value="editForm.name" /></a-form-item>
        <a-form-item label="描述"><a-textarea v-model:value="editForm.description" :auto-size="{ minRows: 3, maxRows: 5 }" /></a-form-item>
        <a-form-item label="状态"><a-select v-model:value="editForm.status" class="w-full"><a-select-option value="draft">草稿</a-select-option><a-select-option value="active">启用</a-select-option><a-select-option value="paused">暂停</a-select-option></a-select></a-form-item>
        <a-form-item label="启用调度"><a-switch v-model:checked="editForm.scheduleEnabled" /></a-form-item>
        <a-form-item v-if="editForm.scheduleEnabled" label="Cron"><a-input v-model:value="editForm.cron" /></a-form-item>
      </a-form>
    </a-modal>
  </Page>
</template>

<style scoped>
:global(.dag-detail-content) {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding: 12px !important;
  overflow-x: hidden !important;
  overflow-y: auto !important;
}

:global(.dag-detail-content > *) {
  flex-shrink: 0;
}

.dag-summary-card {
  margin-bottom: 16px;
}

.dag-summary-card :deep(.ant-card-body) {
  padding: 16px 20px;
}

.dag-summary-card :deep(.ant-tag) {
  margin-inline-end: 0;
}

.dag-summary-name,
.dag-summary-id-tag,
.dag-summary-desc,
.dag-summary-wrap {
  min-width: 0;
  overflow-wrap: anywhere;
}

.dag-summary-name {
  max-width: 100%;
}

.dag-summary-id-tag {
  max-width: 100%;
  height: auto;
  line-height: 20px;
  text-align: start;
  white-space: normal;
}

.dag-workspace {
  display: flex;
  flex: 1 1 auto;
  align-items: stretch;
  gap: 16px;
  min-width: 0;
  min-height: 320px;
  overflow: hidden;
}

.dag-library-card {
  display: flex;
  flex: 0 0 320px;
  flex-direction: column;
  width: 320px;
  height: 100%;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}

.dag-library-card :deep(.ant-card-head),
.dag-canvas-card :deep(.ant-card-head) {
  flex: 0 0 auto;
}

.dag-library-card :deep(.ant-card-body) {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding: 10px 12px;
  overflow: hidden;
}

.dag-library-card :deep(.ant-card-body)::before,
.dag-library-card :deep(.ant-card-body)::after,
.dag-canvas-card :deep(.ant-card-body)::before,
.dag-canvas-card :deep(.ant-card-body)::after {
  display: none;
}

.dag-library-body {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  min-height: 0;
}

.dag-library-body > * {
  flex: 0 0 auto;
}

.dag-library-body > .dag-library-list {
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.dag-library-row :deep(.ant-tag) {
  margin-inline-end: 0;
}

.dag-library-toggle {
  flex: 0 0 auto;
  align-self: flex-start;
}

.dag-canvas-card {
  display: flex;
  flex: 1 1 0;
  flex-direction: column;
  height: 100%;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}

.dag-canvas-card :deep(.ant-card-body) {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}

.dag-canvas-card :deep(.ant-card-body) > * {
  flex: 0 0 auto;
}

.dag-canvas-card :deep(.ant-card-body) > .dag-canvas-viewport {
  flex: 1 1 auto;
  min-height: 0;
  overflow: auto;
}

@media (max-width: 1024px) {
  .dag-workspace {
    flex-direction: column;
    gap: 12px;
    min-height: 0;
    overflow-x: hidden;
    overflow-y: auto;
  }

  .dag-library-card {
    flex: 0 0 auto;
    width: 100%;
    height: auto;
    max-height: 48%;
    min-height: 250px;
  }

  .dag-canvas-card {
    flex: 1 1 0;
    width: 100%;
    height: auto;
    min-height: 260px;
  }
}
</style>
