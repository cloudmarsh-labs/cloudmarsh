<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>{{ dag?.name ?? 'DAG 设计' }}</h3>
        <p class="muted">在画布中添加同步任务节点并连线，保存后由 DAG 总调度统一编排。</p>
        <p v-if="dag && dag.status !== 'active'" class="muted">当前 DAG 为 {{ dag.status }} 状态，定时调度和手动运行都会保持关闭。</p>
      </div>
      <div class="button-row">
        <UiButton variant="ghost" label="返回列表" @click="goBack" />
        <UiButton
          variant="ghost"
          label="运行一次"
          loading-text="启动中..."
          :disabled="runningOnce || saving || !nodes.length || dag?.status !== 'active'"
          :loading="runningOnce"
          :title="dag?.status === 'active' ? '立即触发一次 DAG' : '只有启用状态的 DAG 才能运行'"
          @click="runOnce"
        />
        <UiButton
          variant="primary"
          label="保存编排"
          loading-text="保存中..."
          :disabled="saving"
          :loading="saving"
          @click="saveGraph"
        />
      </div>
    </div>

    <div v-if="message" class="notice-banner" :class="message.type">
      {{ message.text }}
    </div>

    <div class="dag-designer-layout">
      <aside class="dag-palette panel-shell">
        <div class="dag-palette-head">
          <div>
            <strong>同步任务</strong>
            <p class="muted">加入 DAG 前请关闭任务自身调度。</p>
          </div>
          <UiButton variant="ghost" size="small" label="刷新" @click="loadData" />
        </div>

        <label class="dag-task-search">
          <span>⌕</span>
          <input v-model="taskSearch" type="text" placeholder="搜索任务 / 目标表" />
        </label>

        <div class="dag-task-list">
          <article
            v-for="job in filteredJobs"
            :key="job.id"
            class="dag-task-card"
            :class="{ added: isJobAdded(job.id), conflict: job.schedule.enabled }"
          >
            <div>
              <strong>{{ job.name }}</strong>
              <p>{{ job.targetDatabase }}.{{ job.targetTable }}</p>
            </div>
            <div class="dag-task-meta">
              <span class="badge status-badge" :class="job.status">{{ job.status }}</span>
              <span v-if="job.schedule.enabled" class="dag-warning-tag">有调度</span>
            </div>
            <UiButton
              variant="ghost"
              size="small"
              :disabled="isJobAdded(job.id) || isJobScheduled(job)"
              :label="isJobAdded(job.id) ? '已添加' : isJobScheduled(job) ? '先关调度' : '添加'"
              @click="addNode(job.id)"
            />
          </article>
        </div>
      </aside>

      <section class="dag-workspace panel-shell">
        <div class="dag-workspace-head">
          <div>
            <strong>编排画布</strong>
            <p class="muted">
              {{ nodes.length }} 个节点 · {{ edges.length }} 条依赖
              <template v-if="connectionDraft"> · 正在拖拽连线</template>
            </p>
          </div>
          <UiButton
            v-if="connectionDraft"
            variant="ghost"
            size="small"
            label="取消连线"
            @click="cancelConnection"
          />
        </div>

        <div class="dag-canvas">
          <div class="dag-canvas-spacer" :style="{ width: `${canvasWidth}px`, height: `${canvasHeight}px` }"></div>
          <svg
            class="dag-lines"
            :style="{ width: `${canvasWidth}px`, height: `${canvasHeight}px` }"
            :viewBox="`0 0 ${canvasWidth} ${canvasHeight}`"
            preserveAspectRatio="none"
          >
            <defs>
              <marker id="dag-arrow" markerWidth="10" markerHeight="10" refX="8" refY="3" orient="auto" markerUnits="strokeWidth">
                <path d="M0,0 L0,6 L9,3 z" fill="#0e7490" />
              </marker>
            </defs>
            <path
              v-for="edge in renderedEdges"
              :key="edge.id"
              class="dag-edge-line"
              :d="edge.path"
              marker-end="url(#dag-arrow)"
            />
            <path
              v-if="connectionPreviewPath"
              class="dag-edge-line dag-edge-preview"
              :d="connectionPreviewPath"
              marker-end="url(#dag-arrow)"
            />
          </svg>

          <article
            v-for="node in nodes"
            :key="node.id"
            class="dag-node-card"
            :data-node-id="node.id"
            :style="{ left: `${node.x}px`, top: `${node.y}px` }"
            @pointerdown="startDrag($event, node.id)"
          >
            <span
              class="dag-node-port input"
              title="下游输入点"
              aria-hidden="true"
            ></span>
            <button
              class="dag-node-port output"
              type="button"
              title="按住拖拽到另一个节点"
              aria-label="上游连接点"
              @pointerdown.stop.prevent="startConnection($event, node.id)"
            ></button>
            <header>
              <strong>{{ jobById(node.jobId)?.name ?? '未知任务' }}</strong>
              <button class="dag-node-remove" type="button" @click="removeNode(node.id)">×</button>
            </header>
            <p class="dag-node-target">{{ jobTargetPath(node.jobId) }}</p>
            <div class="dag-node-badges">
              <span class="badge status-badge" :class="jobById(node.jobId)?.status ?? 'draft'">
                {{ jobById(node.jobId)?.status ?? 'missing' }}
              </span>
              <span v-if="jobById(node.jobId)?.schedule.enabled" class="dag-warning-tag">需关闭调度</span>
            </div>
            <div class="dag-node-actions">
              <span class="dag-node-hint">拖右侧圆点到另一个节点建立依赖</span>
              <span class="dag-node-run-pill" :class="nodeRunClass(node)">
                {{ nodeRunLabel(node) }}
              </span>
            </div>
          </article>

          <div class="dag-edge-tools">
            <button
              v-for="edge in renderedEdges"
              :key="edge.id"
              class="dag-edge-delete"
              type="button"
              title="删除这条依赖"
              :style="{ left: `${edge.deleteX}px`, top: `${edge.deleteY}px` }"
              @click="removeEdge(edge.id)"
            >
              ×
            </button>
          </div>

          <div v-if="!nodes.length" class="dag-empty">
            <strong>从左侧添加同步任务</strong>
            <p>添加后拖拽节点右侧圆点到下游任务，即可建立上下游依赖。</p>
          </div>
        </div>
      </section>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { api } from '../api/client'
import UiButton from '../components/UiButton.vue'
import type { DAGEdge, DAGNode, DAGNodeRun, DAGWorkflow, SyncJob } from '../types/domain'

interface CanvasNode {
  id: string
  jobId: string
  x: number
  y: number
}

interface CanvasEdge {
  id: string
  upstreamNodeId: string
  downstreamNodeId: string
}

const route = useRoute()
const router = useRouter()
const dag = ref<DAGWorkflow | null>(null)
const jobs = ref<SyncJob[]>([])
const nodes = ref<CanvasNode[]>([])
const edges = ref<CanvasEdge[]>([])
const taskSearch = ref('')
const saving = ref(false)
const runningOnce = ref(false)
const message = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const dragging = ref<{
  nodeId: string
  pointerId: number
  offsetX: number
  offsetY: number
} | null>(null)
const connectionDraft = ref<{
  sourceNodeId: string
  pointerId: number
  startX: number
  startY: number
  endX: number
  endY: number
} | null>(null)

const defaultCanvasWidth = 1120
const defaultCanvasHeight = 720
const canvasWidth = ref(defaultCanvasWidth)
const canvasHeight = ref(defaultCanvasHeight)
const nodeWidth = 230
const nodeHeight = 132
const canvasPadding = 24
const geometryVersion = ref(0)

const filteredJobs = computed(() => {
  const keyword = taskSearch.value.trim().toLowerCase()
  const list = jobs.value
  if (!keyword) return list
  return list.filter((job) =>
    [job.id, job.name, job.targetDatabase, job.targetTable, `${job.targetDatabase}.${job.targetTable}`]
      .some((item) => item.toLowerCase().includes(keyword))
  )
})

const renderedEdges = computed(() => {
  void geometryVersion.value
  return edges.value
    .map((edge) => {
      const upstream = nodes.value.find((node) => node.id === edge.upstreamNodeId)
      const downstream = nodes.value.find((node) => node.id === edge.downstreamNodeId)
      if (!upstream || !downstream) return null
      const start = outputPortPoint(upstream.id) ?? fallbackOutputPoint(upstream)
      const end = inputPoint(downstream.id) ?? fallbackInputPoint(downstream)
      const startX = start.x
      const startY = start.y
      const endX = end.x
      const endY = end.y
      const mid = Math.max(60, Math.abs(endX - startX) / 2)
      return {
        id: edge.id,
        path: `M ${startX} ${startY} C ${startX + mid} ${startY}, ${endX - mid} ${endY}, ${endX} ${endY}`,
        deleteX: (startX + endX) / 2 - 11,
        deleteY: (startY + endY) / 2 - 11
      }
    })
    .filter((edge): edge is { id: string; path: string; deleteX: number; deleteY: number } => Boolean(edge))
})

const connectionPreviewPath = computed(() => {
  const draft = connectionDraft.value
  if (!draft) return ''
  const mid = Math.max(60, Math.abs(draft.endX - draft.startX) / 2)
  return `M ${draft.startX} ${draft.startY} C ${draft.startX + mid} ${draft.startY}, ${draft.endX - mid} ${draft.endY}, ${draft.endX} ${draft.endY}`
})

function dagId() {
  return String(route.params.dagId ?? '')
}

function localID(prefix: string) {
  return `${prefix}-${Date.now()}-${Math.random().toString(16).slice(2, 8)}`
}

function jobById(id: string) {
  return jobs.value.find((job) => job.id === id)
}

function jobTargetPath(jobId: string) {
  const job = jobById(jobId)
  return job ? `${job.targetDatabase}.${job.targetTable}` : '-'
}

function isJobAdded(jobId: string) {
  return nodes.value.some((node) => node.jobId === jobId)
}

function isJobScheduled(job: SyncJob) {
  return Boolean(job.schedule?.enabled)
}

function addNode(jobId: string) {
  if (isJobAdded(jobId)) return
  const job = jobById(jobId)
  if (job && isJobScheduled(job)) {
    message.value = { type: 'error', text: `任务“${job.name}”已启用独立调度，加入 DAG 前请先关闭调度。` }
    return
  }
  const index = nodes.value.length
  nodes.value = [
    ...nodes.value,
    {
      id: localID('dnode'),
      jobId,
      x: 72 + (index % 3) * 300,
      y: 86 + Math.floor(index / 3) * 190
    }
  ]
  ensureCanvasCoversNodes()
}

function removeNode(nodeId: string) {
  nodes.value = nodes.value.filter((node) => node.id !== nodeId)
  edges.value = edges.value.filter((edge) => edge.upstreamNodeId !== nodeId && edge.downstreamNodeId !== nodeId)
}

function connectNodes(sourceNodeId: string, targetNodeId: string) {
  if (!sourceNodeId || sourceNodeId === targetNodeId) return
  const exists = edges.value.some(
    (edge) => edge.upstreamNodeId === sourceNodeId && edge.downstreamNodeId === targetNodeId
  )
  if (exists) return
  if (wouldCreateCycle(sourceNodeId, targetNodeId)) {
    message.value = { type: 'error', text: '这条连线会形成环形依赖，DAG 不能保存成闭环。' }
    return
  }
  edges.value = [
    ...edges.value,
    {
      id: localID('dedge'),
      upstreamNodeId: sourceNodeId,
      downstreamNodeId: targetNodeId
    }
  ]
}

function wouldCreateCycle(sourceNodeId: string, targetNodeId: string) {
  const graph = new Map<string, string[]>()
  for (const node of nodes.value) {
    graph.set(node.id, [])
  }
  for (const edge of edges.value) {
    graph.get(edge.upstreamNodeId)?.push(edge.downstreamNodeId)
  }
  graph.get(sourceNodeId)?.push(targetNodeId)

  const stack = [targetNodeId]
  const seen = new Set<string>()
  while (stack.length) {
    const current = stack.pop()
    if (!current || seen.has(current)) continue
    if (current === sourceNodeId) return true
    seen.add(current)
    stack.push(...(graph.get(current) ?? []))
  }
  return false
}

function cancelConnection() {
  connectionDraft.value = null
}

function refreshGeometry() {
  ensureCanvasCoversNodes()
  geometryVersion.value += 1
}

function canvasElement() {
  return document.querySelector<HTMLElement>('.dag-canvas')
}

function canvasRelativePoint(rect: DOMRect) {
  const canvas = canvasElement()
  if (!canvas) return null
  const canvasRect = canvas.getBoundingClientRect()
  return {
    x: rect.left - canvasRect.left + canvas.scrollLeft + rect.width / 2,
    y: rect.top - canvasRect.top + canvas.scrollTop + rect.height / 2
  }
}

function nodeCard(nodeId: string) {
  return document.querySelector<HTMLElement>(`.dag-node-card[data-node-id="${nodeId}"]`)
}

function outputPortPoint(nodeId: string) {
  const port = nodeCard(nodeId)?.querySelector<HTMLElement>('.dag-node-port.output')
  if (!port) return null
  return canvasRelativePoint(port.getBoundingClientRect())
}

function inputPoint(nodeId: string) {
  const port = nodeCard(nodeId)?.querySelector<HTMLElement>('.dag-node-port.input')
  if (!port) return null
  return canvasRelativePoint(port.getBoundingClientRect())
}

function fallbackOutputPoint(node: CanvasNode) {
  return {
    x: node.x + nodeWidth,
    y: node.y + nodeHeight / 2
  }
}

function fallbackInputPoint(node: CanvasNode) {
  return {
    x: node.x,
    y: node.y + nodeHeight / 2
  }
}

function nodeRun(node: CanvasNode): DAGNodeRun | undefined {
  return dag.value?.lastNodeRuns?.find((run) => run.dagNodeId === node.id)
}

function nodeRunLabel(node: CanvasNode) {
  const status = nodeRun(node)?.status
  if (status === 'pending') return '等待中'
  if (status === 'running') return '运行中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'skipped') return '已跳过'
  return '未运行'
}

function nodeRunClass(node: CanvasNode) {
  return `dag-node-run-${nodeRun(node)?.status ?? 'idle'}`
}

function canvasPoint(event: PointerEvent) {
  const canvas = canvasElement()
  if (!canvas) return { x: 0, y: 0 }
  const rect = canvas.getBoundingClientRect()
  return {
    x: event.clientX - rect.left + canvas.scrollLeft,
    y: event.clientY - rect.top + canvas.scrollTop
  }
}

function startConnection(event: PointerEvent, sourceNodeId: string) {
  const node = nodes.value.find((item) => item.id === sourceNodeId)
  if (!node) return
  const start = outputPortPoint(sourceNodeId) ?? fallbackOutputPoint(node)
  connectionDraft.value = {
    sourceNodeId,
    pointerId: event.pointerId,
    startX: start.x,
    startY: start.y,
    endX: start.x,
    endY: start.y
  }
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
  window.addEventListener('pointermove', handleConnectionMove)
  window.addEventListener('pointerup', finishConnection, { once: true })
  window.addEventListener('pointercancel', cancelDraggedConnection, { once: true })
}

function handleConnectionMove(event: PointerEvent) {
  const draft = connectionDraft.value
  if (!draft || event.pointerId !== draft.pointerId) return
  const point = canvasPoint(event)
  connectionDraft.value = {
    ...draft,
    endX: point.x,
    endY: point.y
  }
}

function finishConnection(event: PointerEvent) {
  const draft = connectionDraft.value
  if (!draft || event.pointerId !== draft.pointerId) {
    cancelDraggedConnection()
    return
  }
  const target = document.elementFromPoint(event.clientX, event.clientY) as HTMLElement | null
  const targetCard = target?.closest<HTMLElement>('.dag-node-card')
  const targetNodeId = targetCard?.dataset.nodeId ?? ''
  if (targetNodeId && targetNodeId !== draft.sourceNodeId) {
    connectNodes(draft.sourceNodeId, targetNodeId)
  }
  cancelDraggedConnection()
}

function cancelDraggedConnection() {
  connectionDraft.value = null
  window.removeEventListener('pointermove', handleConnectionMove)
  window.removeEventListener('pointerup', finishConnection)
  window.removeEventListener('pointercancel', cancelDraggedConnection)
}

function removeEdge(edgeId: string) {
  edges.value = edges.value.filter((edge) => edge.id !== edgeId)
}

function startDrag(event: PointerEvent, nodeId: string) {
  const target = event.target as HTMLElement | null
  if (target?.closest('button') || target?.closest('.dag-node-port')) return
  const node = nodes.value.find((item) => item.id === nodeId)
  if (!node) return
  const canvas = (event.currentTarget as HTMLElement).parentElement
  if (!canvas) return
  const rect = canvas.getBoundingClientRect()
  dragging.value = {
    nodeId,
    pointerId: event.pointerId,
    offsetX: event.clientX - rect.left + canvas.scrollLeft - node.x,
    offsetY: event.clientY - rect.top + canvas.scrollTop - node.y
  }
  ensureCanvasContainsPoint(node.x + nodeWidth + canvasPadding, node.y + nodeHeight + canvasPadding)
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
  window.addEventListener('pointermove', handleDrag)
  window.addEventListener('pointerup', stopDrag, { once: true })
  window.addEventListener('pointercancel', stopDrag, { once: true })
}

function handleDrag(event: PointerEvent) {
  const current = dragging.value
  if (!current || event.pointerId !== current.pointerId) return
  const card = document.querySelector<HTMLElement>(`.dag-node-card[data-node-id="${current.nodeId}"]`)
  const canvas = card?.parentElement ?? document.querySelector<HTMLElement>('.dag-canvas')
  if (!canvas) return
  autoScrollCanvas(canvas, event)
  const rect = canvas.getBoundingClientRect()
  const rawX = event.clientX - rect.left + canvas.scrollLeft - current.offsetX
  const rawY = event.clientY - rect.top + canvas.scrollTop - current.offsetY
  ensureCanvasContainsPoint(rawX + nodeWidth + canvasPadding, rawY + nodeHeight + canvasPadding)
  const maxX = canvasWidth.value - nodeWidth - canvasPadding
  const maxY = canvasHeight.value - nodeHeight - canvasPadding
  nodes.value = nodes.value.map((node) =>
    node.id === current.nodeId
      ? {
          ...node,
          x: Math.min(Math.max(canvasPadding, Math.round(rawX)), maxX),
          y: Math.min(Math.max(canvasPadding, Math.round(rawY)), maxY)
        }
      : node
  )
  refreshGeometry()
}

function autoScrollCanvas(canvas: HTMLElement, event: PointerEvent) {
  const rect = canvas.getBoundingClientRect()
  const edgeSize = 56
  const step = 22
  if (event.clientX > rect.right - edgeSize) {
    ensureCanvasContainsPoint(canvas.scrollLeft + canvas.clientWidth + step + nodeWidth, canvas.scrollTop + canvas.clientHeight)
    canvas.scrollLeft += step
  } else if (event.clientX < rect.left + edgeSize) {
    canvas.scrollLeft -= step
  }
  if (event.clientY > rect.bottom - edgeSize) {
    ensureCanvasContainsPoint(canvas.scrollLeft + canvas.clientWidth, canvas.scrollTop + canvas.clientHeight + step + nodeHeight)
    canvas.scrollTop += step
  } else if (event.clientY < rect.top + edgeSize) {
    canvas.scrollTop -= step
  }
}

function ensureCanvasContainsPoint(x: number, y: number) {
  const nextWidth = Math.max(defaultCanvasWidth, Math.ceil(x + canvasPadding))
  const nextHeight = Math.max(defaultCanvasHeight, Math.ceil(y + canvasPadding))
  if (nextWidth !== canvasWidth.value) {
    canvasWidth.value = nextWidth
  }
  if (nextHeight !== canvasHeight.value) {
    canvasHeight.value = nextHeight
  }
}

function ensureCanvasCoversNodes() {
  let maxX = defaultCanvasWidth
  let maxY = defaultCanvasHeight
  for (const node of nodes.value) {
    maxX = Math.max(maxX, node.x + nodeWidth + canvasPadding * 2)
    maxY = Math.max(maxY, node.y + nodeHeight + canvasPadding * 2)
  }
  canvasWidth.value = Math.ceil(maxX)
  canvasHeight.value = Math.ceil(maxY)
}

function stopDrag() {
  dragging.value = null
  window.removeEventListener('pointermove', handleDrag)
  window.removeEventListener('pointercancel', stopDrag)
}

function syncGraph(workflow: DAGWorkflow) {
  nodes.value = (workflow.nodes ?? []).map((node: DAGNode) => ({
    id: node.id,
    jobId: node.jobId,
    x: node.x,
    y: node.y
  }))
  edges.value = (workflow.edges ?? []).map((edge: DAGEdge) => ({
    id: edge.id,
    upstreamNodeId: edge.upstreamNodeId,
    downstreamNodeId: edge.downstreamNodeId
  }))
  void nextTick(refreshGeometry)
}

async function loadData() {
  try {
    const [nextDAG, nextJobs] = await Promise.all([api.getDAG(dagId()), api.listJobs()])
    dag.value = nextDAG
    jobs.value = nextJobs
    syncGraph(nextDAG)
  } catch (error) {
    showError(error)
  }
}

async function saveGraph() {
  saving.value = true
  try {
    const saved = await api.saveDAGGraph(dagId(), {
      nodes: nodes.value,
      edges: edges.value
    })
    dag.value = saved
    syncGraph(saved)
    message.value = { type: 'success', text: 'DAG 编排已保存。' }
    return true
  } catch (error) {
    showError(error)
    return false
  } finally {
    saving.value = false
  }
}

async function runOnce() {
  if (dag.value?.status !== 'active') {
    message.value = { type: 'error', text: 'DAG 只有启用状态才允许运行；草稿和暂停状态不会被调度，也不能手动运行。' }
    return
  }
  runningOnce.value = true
  try {
    const saved = await saveGraph()
    if (!saved) return
    const run = await api.runDAGOnce(dagId())
    message.value = { type: 'success', text: `DAG 已开始运行：${run.runKey}` }
    await loadData()
  } catch (error) {
    showError(error)
  } finally {
    runningOnce.value = false
  }
}

function goBack() {
  void router.push('/dags')
}

function showError(error: unknown) {
  message.value = {
    type: 'error',
    text: error instanceof Error ? error.message : '请求失败'
  }
}

onMounted(loadData)

if (typeof window !== 'undefined') {
  window.addEventListener('resize', refreshGeometry)
}

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('resize', refreshGeometry)
  }
})
</script>

<style scoped>
.dag-designer-layout {
  display: grid;
  grid-template-columns: minmax(260px, 320px) minmax(0, 1fr);
  gap: 1rem;
}

.dag-palette,
.dag-workspace {
  padding: 1rem;
}

.dag-palette-head,
.dag-workspace-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 0.9rem;
}

.dag-task-search {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin-bottom: 0.85rem;
  padding: 0.6rem 0.75rem;
  border: 1px solid rgba(148, 163, 184, 0.2);
  border-radius: 16px;
  background: #f8fafc;
}

.dag-task-search input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: transparent;
}

.dag-task-list {
  display: grid;
  gap: 0.72rem;
  max-height: 670px;
  overflow: auto;
}

.dag-task-card {
  display: grid;
  gap: 0.62rem;
  padding: 0.85rem;
  border: 1px solid rgba(148, 163, 184, 0.2);
  border-radius: 18px;
  background: rgba(255, 255, 255, 0.82);
}

.dag-task-card.added {
  background: #f8fafc;
  opacity: 0.74;
}

.dag-task-card.conflict {
  border-color: rgba(217, 119, 6, 0.35);
}

.dag-task-card p {
  margin: 0.32rem 0 0;
  color: #64748b;
  font-size: 0.82rem;
  word-break: break-word;
}

.dag-task-meta,
.dag-node-badges,
.dag-node-actions {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  flex-wrap: wrap;
}

.dag-warning-tag {
  display: inline-flex;
  align-items: center;
  padding: 0.24rem 0.52rem;
  border-radius: 999px;
  background: #fffbeb;
  color: #b45309;
  font-size: 0.76rem;
  font-weight: 700;
}

.dag-canvas {
  position: relative;
  min-height: 720px;
  overflow: auto;
  border-radius: 24px;
  background:
    radial-gradient(circle at 1px 1px, rgba(14, 116, 144, 0.16) 1px, transparent 0),
    linear-gradient(135deg, rgba(236, 254, 255, 0.72), rgba(255, 247, 237, 0.72));
  background-size: 24px 24px, 100% 100%;
}

.dag-canvas-spacer {
  position: relative;
  z-index: 0;
  pointer-events: none;
}

.dag-lines {
  position: absolute;
  inset: 0;
  z-index: 1;
  pointer-events: none;
}

.dag-edge-line {
  fill: none;
  stroke: #0e7490;
  stroke-width: 2.4;
  stroke-linecap: round;
}

.dag-edge-preview {
  stroke: #f97316;
  stroke-dasharray: 8 6;
}

.dag-node-card {
  position: absolute;
  z-index: 2;
  width: 230px;
  min-height: 132px;
  padding: 0.85rem;
  box-sizing: border-box;
  border: 1px solid rgba(14, 116, 144, 0.2);
  border-radius: 20px;
  background: rgba(255, 255, 255, 0.94);
  box-shadow: 0 18px 40px rgba(15, 23, 42, 0.12);
  cursor: grab;
  touch-action: none;
  user-select: none;
}

.dag-node-card:active {
  cursor: grabbing;
}

.dag-node-port {
  position: absolute;
  top: 50%;
  z-index: 2;
  width: 1rem;
  height: 1rem;
  padding: 0;
  border: 2px solid #fff;
  border-radius: 999px;
  background: #0e7490;
  box-shadow: 0 8px 18px rgba(14, 116, 144, 0.24);
  transform: translateY(-50%);
  cursor: crosshair;
}

.dag-node-port.output {
  right: -0.5rem;
}

.dag-node-port.input {
  left: -0.5rem;
  background: #f97316;
  box-shadow: 0 8px 18px rgba(249, 115, 22, 0.22);
  pointer-events: none;
}

.dag-node-port:hover {
  transform: translateY(-50%) scale(1.18);
}

.dag-node-card.linking {
  border-color: rgba(2, 132, 199, 0.75);
  box-shadow: 0 18px 42px rgba(2, 132, 199, 0.2);
}

.dag-node-card.targetable {
  outline: 2px dashed rgba(14, 116, 144, 0.36);
  outline-offset: 4px;
}

.dag-node-card header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.6rem;
  min-width: 0;
}

.dag-node-card header strong {
  flex: 1 1 auto;
  min-width: 0;
  max-width: 100%;
  overflow-wrap: anywhere;
  word-break: break-word;
  line-height: 1.45;
}

.dag-node-remove {
  flex: 0 0 auto;
  border: 0;
  border-radius: 999px;
  width: 1.55rem;
  height: 1.55rem;
  background: #fee2e2;
  color: #be123c;
  cursor: pointer;
}

.dag-node-target {
  margin: 0.48rem 0;
  color: #475569;
  font-family: "IBM Plex Mono", "SFMono-Regular", monospace;
  font-size: 0.78rem;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.dag-node-hint {
  color: #64748b;
  font-size: 0.76rem;
}

.dag-node-run-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 1.85rem;
  padding: 0.34rem 0.68rem;
  border: 1px solid rgba(148, 163, 184, 0.22);
  border-radius: 999px;
  background: #f8fafc;
  color: #475569;
  font-size: 0.76rem;
  font-weight: 800;
  white-space: nowrap;
}

.dag-node-run-running {
  border-color: rgba(14, 165, 233, 0.2);
  background: rgba(14, 165, 233, 0.12);
  color: #0369a1;
}

.dag-node-run-success {
  border-color: rgba(16, 185, 129, 0.22);
  background: rgba(16, 185, 129, 0.14);
  color: #047857;
}

.dag-node-run-failed {
  border-color: rgba(239, 68, 68, 0.2);
  background: rgba(239, 68, 68, 0.12);
  color: #b91c1c;
}

.dag-node-run-pending {
  border-color: rgba(245, 158, 11, 0.24);
  background: rgba(245, 158, 11, 0.14);
  color: #b45309;
}

.dag-node-run-skipped {
  border-color: rgba(100, 116, 139, 0.24);
  background: rgba(100, 116, 139, 0.14);
  color: #475569;
}

.dag-edge-tools {
  position: absolute;
  inset: 0;
  pointer-events: none;
}

.dag-edge-delete {
  position: absolute;
  z-index: 3;
  border: 1px solid rgba(14, 116, 144, 0.2);
  border-radius: 999px;
  width: 1.45rem;
  height: 1.45rem;
  padding: 0;
  background: rgba(255, 255, 255, 0.88);
  color: #0f766e;
  box-shadow: 0 10px 24px rgba(15, 23, 42, 0.1);
  cursor: pointer;
  font-weight: 800;
  line-height: 1;
  pointer-events: auto;
}

.dag-edge-delete:hover {
  background: #ecfeff;
  color: #be123c;
}

.dag-empty {
  position: absolute;
  top: 50%;
  left: 50%;
  width: min(380px, 80%);
  transform: translate(-50%, -50%);
  padding: 1.3rem;
  border: 1px dashed rgba(14, 116, 144, 0.35);
  border-radius: 22px;
  background: rgba(255, 255, 255, 0.72);
  text-align: center;
  color: #475569;
}

@media (max-width: 980px) {
  .dag-designer-layout {
    grid-template-columns: 1fr;
  }
}
</style>
