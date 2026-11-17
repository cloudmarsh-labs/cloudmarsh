<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <a-button class="dag-designer-back" @click="goBack">
        <template #icon><ArrowLeftOutlined /></template>
        返回列表
      </a-button>
      <div>
        <h3>{{ dag?.name ?? 'DAG 设计' }}</h3>
        <p class="muted">在画布中添加同步任务节点并连线，保存后由 DAG 总调度统一编排。</p>
        <p v-if="dag && dag.status !== 'active'" class="muted">当前 DAG 为 {{ dag.status }} 状态，定时调度和手动运行都会保持关闭。</p>
      </div>
      <a-space wrap class="dag-designer-actions">
        <a-button
          :disabled="runningOnce || saving || !nodes.length || dag?.status !== 'active'"
          :loading="runningOnce"
          :title="runButtonTitle"
          @click="runOnce"
        >
          <template #icon><PlayCircleOutlined /></template>
          {{ runButtonLabel }}
        </a-button>
        <a-button
          type="primary"
          :loading="saving"
          @click="saveGraph"
        >
          <template #icon><SaveOutlined /></template>
          保存编排
        </a-button>
      </a-space>
    </div>

    <ToastStack :items="toasts" @dismiss="dismissToast" />

    <div class="dag-designer-layout">
      <DagJobPalette
        v-model:query="taskSearch"
        :jobs="paletteJobs"
        :loading="paletteLoading"
        :page="jobPage"
        :page-size="jobPageSize"
        :total="jobTotal"
        :added-job-ids="addedJobIds"
        @refresh="loadJobPalette(1)"
        @previous="loadJobPalette(jobPage - 1)"
        @next="loadJobPalette(jobPage + 1)"
        @add="addNode"
      />

      <section class="dag-workspace panel-shell">
        <div class="dag-workspace-head">
          <div>
            <strong>编排画布</strong>
            <p class="muted">
              {{ nodes.length }} 个节点 · {{ edges.length }} 条依赖
              <template v-if="connectionDraft"> · 正在拖拽连线</template>
            </p>
            <p v-if="selectedNode" class="muted">当前起点：{{ jobById(selectedNode.jobId)?.name ?? selectedNode.jobId }}</p>
          </div>
          <a-button
            v-if="connectionDraft"
            size="small"
            @click="cancelConnection"
          >
            取消连线
          </a-button>
        </div>

        <div class="dag-canvas">
          <div class="dag-canvas-spacer" :style="{ width: `${canvasWidth}px`, height: `${canvasHeight}px` }" @pointerdown="clearSelection"></div>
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
            :class="{ 'is-selected': selectedNodeId === node.id }"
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
              <strong :title="jobById(node.jobId)?.name ?? '未知任务'">{{ jobById(node.jobId)?.name ?? '未知任务' }}</strong>
              <a-button
                class="dag-node-remove"
                type="text"
                danger
                shape="circle"
                size="small"
                @click="removeNode(node.id)"
              >
                <template #icon><CloseOutlined /></template>
              </a-button>
            </header>
            <div class="dag-node-id-row">
              <p class="dag-node-id" :title="node.jobId">{{ node.jobId }}</p>
              <a-button
                class="dag-node-copy"
                :class="{ copied: copiedJobId === node.jobId }"
                type="text"
                shape="circle"
                size="small"
                :title="copiedJobId === node.jobId ? '已复制' : `复制 Job ID：${node.jobId}`"
                aria-label="复制 Job ID"
                @click.stop="copyJobId(node.jobId)"
              >
                <template #icon>
                  <CheckOutlined v-if="copiedJobId === node.jobId" />
                  <CopyOutlined v-else />
                </template>
              </a-button>
            </div>
            <p class="dag-node-target" :title="jobTargetPath(node.jobId)">{{ jobTargetPath(node.jobId) }}</p>
            <div class="dag-node-badges">
              <a-tag :color="jobStatusColor(nodeJobStatus(node))">
                {{ jobStatusLabel(nodeJobStatus(node)) }}
              </a-tag>
              <a-tag v-if="jobById(node.jobId)?.schedule.enabled" color="orange">需关闭调度</a-tag>
            </div>
            <div class="dag-node-actions">
              <span class="dag-node-hint">拖右侧圆点到另一个节点建立依赖</span>
              <span class="dag-node-run-pill" :class="nodeRunClass(node)">
                {{ nodeRunLabel(node) }}
              </span>
            </div>
          </article>

          <div class="dag-edge-tools">
            <a-button
              v-for="edge in renderedEdges"
              :key="edge.id"
              class="dag-edge-delete"
              type="text"
              danger
              shape="circle"
              size="small"
              title="删除这条依赖"
              :style="{ transform: `translate3d(${edge.deleteX}px, ${edge.deleteY}px, 0)` }"
              @click="removeEdge(edge.id)"
            >
              <template #icon><CloseOutlined /></template>
            </a-button>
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
// @ts-nocheck -- 生产版本原样复用的血缘/DAG 页面。
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeftOutlined, CheckOutlined, CloseOutlined, CopyOutlined, PlayCircleOutlined, SaveOutlined } from '@ant-design/icons-vue'

import { api } from '../api/client'
import DagJobPalette from '../components/DagJobPalette.vue'
import ToastStack from '../components/ToastStack.vue'
import type {
  DAGEdge,
  DAGNode,
  DAGNodeRun,
  DAGRunStatus,
  DAGRuntimeSnapshot,
  JobRunStatus,
  JobStatus,
  DAGWorkflow,
  SyncJob
} from '../types/domain'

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

type NodeTaskStatus = JobRunStatus | JobStatus | DAGNodeRun['status'] | 'idle'

const route = useRoute()
const router = useRouter()
const dag = ref<DAGWorkflow | null>(null)
const jobs = ref<SyncJob[]>([])
const paletteJobs = ref<SyncJob[]>([])
const nodes = ref<CanvasNode[]>([])
const edges = ref<CanvasEdge[]>([])
const taskSearch = ref('')
const paletteLoading = ref(false)
const jobPage = ref(1)
const jobPageSize = ref(20)
const jobTotal = ref(0)
const saving = ref(false)
const runningOnce = ref(false)
const selectedNodeId = ref('')
const copiedJobId = ref('')
const runtimeDAGRunStatus = ref<DAGRunStatus | ''>('')
const runtimeNodeStatuses = ref<Record<string, NodeTaskStatus>>({})
const runtimeJobStatuses = ref<Record<string, JobStatus>>({})
const toasts = ref<Array<{ id: string; type: 'success' | 'error' | 'info'; title: string; text: string }>>([])
const dragging = ref<{
  nodeId: string
  pointerId: number
  offsetX: number
  offsetY: number
  startClientX: number
  startClientY: number
  active: boolean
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
// Keep the canvas geometry stable while giving long task names enough room to
// wrap without colliding with the target, badges, or runtime status.
const nodeWidth = 280
const nodeHeight = 168
const canvasPadding = 24
const dragActivationDistance = 6
const geometryVersion = ref(0)
let taskSearchTimer: ReturnType<typeof setTimeout> | null = null
let copiedJobTimer: ReturnType<typeof setTimeout> | null = null
let dagRuntimeRefreshTimer: number | null = null
let dagRuntimeRefreshing = false

const DAG_RUNTIME_REFRESH_INTERVAL_MS = 10_000

const addedJobIds = computed(() => nodes.value.map((node) => node.jobId))
const selectedNode = computed(() => nodes.value.find((node) => node.id === selectedNodeId.value))
const isDAGRunning = computed(() => (runtimeDAGRunStatus.value || dag.value?.lastRun?.status) === 'running')
const runButtonLabel = computed(() => {
  if (isDAGRunning.value) return selectedNode.value ? '重跑当前节点' : '重新运行'
  return selectedNode.value ? '从当前节点运行' : '运行一次'
})
const runButtonTitle = computed(() => {
  if (dag.value?.status !== 'active') return '只有启用状态的 DAG 才能运行'
  const node = selectedNode.value
  if (isDAGRunning.value && node) return '当前 DAG 正在运行，将从选中节点重新推进后续链路'
  if (isDAGRunning.value) return '当前 DAG 正在运行，将重新推进整条链路'
  if (!node) return '立即触发一次 DAG'
  return `从当前节点开始运行，并自动补齐后续链路所需的上游分支`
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

function mergeJobs(nextJobs: SyncJob[]) {
  const byID = new Map(jobs.value.map((job) => [job.id, job]))
  for (const job of nextJobs) {
    byID.set(job.id, job)
  }
  jobs.value = Array.from(byID.values())
}

function mergeNodeJobs(nextNodes: DAGNode[]) {
  mergeJobs(nextNodes.map((node) => node.job).filter((job): job is SyncJob => Boolean(job)))
}

function jobById(id: string) {
  return jobs.value.find((job) => job.id === id)
}

function nodeJobStatus(node: CanvasNode) {
  return runtimeJobStatuses.value[node.id] ?? jobById(node.jobId)?.status
}

function jobTargetPath(jobId: string) {
  const job = jobById(jobId)
  return job ? `${job.targetDatabase}.${job.targetTable}` : '-'
}

function jobStatusLabel(status?: JobStatus) {
  if (status === 'published') return '已发布'
  if (status === 'paused') return '已暂停'
  if (status === 'draft') return '草稿'
  return '缺失'
}

function jobStatusColor(status?: JobStatus) {
  if (status === 'published') return 'green'
  if (status === 'paused') return 'orange'
  if (status === 'draft') return 'default'
  return 'red'
}

function isJobAdded(jobId: string) {
  return nodes.value.some((node) => node.jobId === jobId)
}

function isJobScheduled(job: SyncJob) {
  return Boolean(job.schedule?.enabled)
}

async function loadJobPalette(page = jobPage.value) {
  paletteLoading.value = true
  try {
    const result = await api.listJobsPage(page, jobPageSize.value, {
      query: taskSearch.value
    })
    paletteJobs.value = result.items
    mergeJobs(result.items)
    jobPage.value = result.page
    jobPageSize.value = result.pageSize
    jobTotal.value = result.total
  } catch (error) {
    showError(error)
  } finally {
    paletteLoading.value = false
  }
}

async function ensureNodeJobs(nextNodes: DAGNode[]) {
  const missingJobIds = Array.from(new Set(nextNodes.map((node) => node.jobId))).filter((jobId) => !jobById(jobId))
  if (!missingJobIds.length) return
  const loadedJobs = await Promise.all(missingJobIds.map((jobId) => api.getJob(jobId)))
  mergeJobs(loadedJobs)
}

function addNode(jobId: string) {
  if (isJobAdded(jobId)) return
  const job = jobById(jobId)
  if (job && isJobScheduled(job)) {
    pushToast('error', '任务无法加入', `任务“${job.name}”已启用独立调度，加入 DAG 前请先关闭调度。`)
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
  if (selectedNodeId.value === nodeId) {
    selectedNodeId.value = ''
  }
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
    pushToast('error', '连线失败', '这条连线会形成环形依赖，DAG 不能保存成闭环。')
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

function clearSelection() {
  selectedNodeId.value = ''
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

function nodeTaskStatus(node: CanvasNode): NodeTaskStatus {
  const refreshedStatus = runtimeNodeStatuses.value[node.id]
  if (refreshedStatus) return refreshedStatus
  const job = jobById(node.jobId)
  const run = nodeRun(node)
  const latestRun = job?.lastRun
  if (run?.status && run.status !== 'running') return run.status
  if (run?.status === 'running' && shouldReflectLatestFailedJobRun(run, latestRun)) return latestRun?.status ?? run.status
  if (!run && latestRun?.status) return latestRun.status
  if (run?.jobRunId && latestRun?.id === run.jobRunId) return latestRun.status
  if (job?.status === 'paused') return 'paused'
  if (job?.status === 'draft') return 'draft'
  return run?.status ?? 'idle'
}

function shouldReflectLatestFailedJobRun(run: DAGNodeRun, latest?: SyncJob['lastRun']) {
  if (!latest) return false
  if (latest.status !== 'failed' && latest.status !== 'canceled' && latest.status !== 'offline') return false
  if (run.jobRunId && latest.id === run.jobRunId) return true
  const baseline = Date.parse(run.startedAt || run.createdAt || '')
  const triggeredAt = Date.parse(latest.triggeredAt || '')
  if (Number.isNaN(baseline) || Number.isNaN(triggeredAt)) return true
  return triggeredAt + 2 * 60 * 1000 >= baseline
}

function nodeRunLabel(node: CanvasNode) {
  const status = nodeTaskStatus(node)
  if (status === 'deploying') return '发布中'
  if (status === 'pending') return '等待中'
  if (status === 'running') return '运行中'
  if (status === 'success') return '成功'
  if (status === 'bypassed') return '未参与'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  if (status === 'offline') return '已下线'
  if (status === 'paused') return '已暂停'
  if (status === 'draft') return '草稿'
  if (status === 'skipped') return '已跳过'
  return '未运行'
}

function nodeRunClass(node: CanvasNode) {
  return `dag-node-run-${nodeTaskStatus(node)}`
}

async function copyJobId(jobId: string) {
  try {
    await writeClipboardText(jobId)
    copiedJobId.value = jobId
    if (copiedJobTimer) {
      clearTimeout(copiedJobTimer)
    }
    copiedJobTimer = setTimeout(() => {
      if (copiedJobId.value === jobId) {
        copiedJobId.value = ''
      }
    }, 1400)
  } catch {
    pushToast('error', '复制失败', '请检查浏览器剪贴板权限。')
  }
}

async function writeClipboardText(value: string) {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(value)
    return
  }
  const textarea = document.createElement('textarea')
  textarea.value = value
  textarea.setAttribute('readonly', 'true')
  textarea.style.position = 'fixed'
  textarea.style.left = '-9999px'
  textarea.style.top = '0'
  document.body.appendChild(textarea)
  textarea.select()
  try {
    if (!document.execCommand('copy')) {
      throw new Error('copy rejected')
    }
  } finally {
    document.body.removeChild(textarea)
  }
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
  selectedNodeId.value = nodeId
  const canvas = (event.currentTarget as HTMLElement).parentElement
  if (!canvas) return
  event.preventDefault()
  const rect = canvas.getBoundingClientRect()
  dragging.value = {
    nodeId,
    pointerId: event.pointerId,
    offsetX: event.clientX - rect.left + canvas.scrollLeft - node.x,
    offsetY: event.clientY - rect.top + canvas.scrollTop - node.y,
    startClientX: event.clientX,
    startClientY: event.clientY,
    active: false
  }
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
  window.addEventListener('pointermove', handleDrag)
  window.addEventListener('pointerup', stopDrag, { once: true })
  window.addEventListener('pointercancel', stopDrag, { once: true })
}

function handleDrag(event: PointerEvent) {
  const current = dragging.value
  if (!current || event.pointerId !== current.pointerId) return
  const deltaX = event.clientX - current.startClientX
  const deltaY = event.clientY - current.startClientY
  const movedEnough = Math.hypot(deltaX, deltaY) >= dragActivationDistance
  if (!current.active && !movedEnough) return
  if (!current.active) {
    dragging.value = {
      ...current,
      active: true
    }
  }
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
  mergeNodeJobs(workflow.nodes ?? [])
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
  if (!nodes.value.some((node) => node.id === selectedNodeId.value)) {
    selectedNodeId.value = ''
  }
  void nextTick(refreshGeometry)
}

async function loadData() {
  try {
    const nextDAG = await api.getDAG(dagId())
    dag.value = nextDAG
    runtimeDAGRunStatus.value = nextDAG.lastRun?.status ?? ''
    runtimeNodeStatuses.value = {}
    runtimeJobStatuses.value = {}
    syncGraph(nextDAG)
    await loadJobPalette(1)
    await ensureNodeJobs(nextDAG.nodes ?? [])
  } catch (error) {
    showError(error)
  }
}

async function refreshDAGRuntime() {
  if (!dag.value || dagRuntimeRefreshing || document.hidden || saving.value || runningOnce.value) return
  dagRuntimeRefreshing = true
  try {
    const runtime = await api.getDAGRuntime(dagId())
    if (runtime.dagId !== dagId() || !dag.value) return
    applyDAGRuntime(runtime)
  } catch {
    // Keep the last known card status when a silent refresh fails.
  } finally {
    dagRuntimeRefreshing = false
  }
}

function applyDAGRuntime(runtime: DAGRuntimeSnapshot) {
  if (dag.value) {
    dag.value = { ...dag.value, status: runtime.dagStatus }
  }
  runtimeDAGRunStatus.value = runtime.runStatus ?? ''
  runtimeNodeStatuses.value = Object.fromEntries(
    runtime.nodes.map((node) => [node.dagNodeId, node.runStatus])
  )
  const jobStatuses: Record<string, JobStatus> = {}
  for (const node of runtime.nodes) {
    if (node.jobStatus) jobStatuses[node.dagNodeId] = node.jobStatus
  }
  runtimeJobStatuses.value = jobStatuses
}

function startDAGRuntimeRefresh() {
  stopDAGRuntimeRefresh()
  dagRuntimeRefreshTimer = window.setInterval(() => {
    void refreshDAGRuntime()
  }, DAG_RUNTIME_REFRESH_INTERVAL_MS)
  document.addEventListener('visibilitychange', handleDAGRuntimeVisibilityChange)
}

function stopDAGRuntimeRefresh() {
  if (dagRuntimeRefreshTimer !== null) {
    window.clearInterval(dagRuntimeRefreshTimer)
    dagRuntimeRefreshTimer = null
  }
  document.removeEventListener('visibilitychange', handleDAGRuntimeVisibilityChange)
}

function handleDAGRuntimeVisibilityChange() {
  if (!document.hidden) void refreshDAGRuntime()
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
    mergeNodeJobs(saved.nodes ?? [])
    pushToast('success', '编排已保存', 'DAG 编排已保存。')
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
    pushToast('error', '无法运行 DAG', 'DAG 只有启用状态才允许运行；草稿和暂停状态不会被调度，也不能手动运行。')
    return
  }
  const node = selectedNode.value
  const restartRunningDAG = isDAGRunning.value
  runningOnce.value = true
  try {
    if (!restartRunningDAG) {
      const saved = await saveGraph()
      if (!saved) return
    }
    const run = await api.runDAGOnce(dagId(), node ? { startNodeId: node.id } : undefined)
    pushToast('success', restartRunningDAG ? (node ? '已重跑当前节点' : '已重新运行 DAG') : node ? '已从当前节点开始运行' : 'DAG 已开始运行', run.runKey)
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
  pushToast('error', '请求失败', error instanceof Error ? error.message : '请求失败')
}

function pushToast(type: 'success' | 'error' | 'info', title: string, text: string) {
  const id = `${Date.now()}-${Math.random().toString(16).slice(2, 8)}`
  toasts.value = [...toasts.value, { id, type, title, text }]
  window.setTimeout(() => dismissToast(id), 3200)
}

function dismissToast(id: string) {
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

watch(taskSearch, () => {
  if (taskSearchTimer) {
    clearTimeout(taskSearchTimer)
  }
  taskSearchTimer = setTimeout(() => {
    void loadJobPalette(1)
  }, 300)
})

onMounted(async () => {
  await loadData()
  startDAGRuntimeRefresh()
})

if (typeof window !== 'undefined') {
  window.addEventListener('resize', refreshGeometry)
}

onBeforeUnmount(() => {
  if (taskSearchTimer) {
    clearTimeout(taskSearchTimer)
  }
  if (copiedJobTimer) {
    clearTimeout(copiedJobTimer)
  }
  stopDAGRuntimeRefresh()
  if (typeof window !== 'undefined') {
    window.removeEventListener('resize', refreshGeometry)
  }
})
</script>

<style scoped>
.dag-designer-layout {
  display: grid;
  grid-template-columns: minmax(320px, 380px) minmax(0, 1fr);
  gap: 1rem;
}

.dag-designer-actions {
  justify-content: flex-end;
}

.dag-workspace {
  min-width: 0;
  overflow: hidden;
  padding: 1rem;
  border: 1px solid rgba(148, 163, 184, 0.18);
  border-radius: 8px;
  background: #fff;
  box-shadow: 0 18px 48px rgba(15, 23, 42, 0.08);
}

.dag-workspace-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 0.9rem;
}

.dag-node-badges,
.dag-node-actions {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  flex-wrap: wrap;
}

.dag-node-badges :deep(.ant-tag) {
  width: fit-content;
  margin-inline-end: 0;
}

.dag-canvas {
  position: relative;
  max-width: 100%;
  min-height: 720px;
  overflow: auto;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background:
    linear-gradient(#f8fafc 23px, transparent 24px),
    linear-gradient(90deg, #f8fafc 23px, transparent 24px),
    #fff;
  background-size: 24px 24px;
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
  width: 280px;
  min-height: 168px;
  padding: 0.85rem;
  box-sizing: border-box;
  border: 1px solid #dbeafe;
  border-radius: 8px;
  background: #fff;
  box-shadow: 0 12px 26px rgba(15, 23, 42, 0.1);
  cursor: grab;
  touch-action: none;
  user-select: none;
  transition:
    border-color 160ms ease,
    box-shadow 160ms ease;
}

.dag-node-card:active {
  cursor: grabbing;
}

.dag-node-card:hover {
  border-color: rgba(59, 130, 246, 0.32);
  box-shadow: 0 16px 34px rgba(15, 23, 42, 0.14);
}

.dag-node-card.is-selected {
  border-color: rgba(14, 116, 144, 0.82);
  box-shadow:
    0 0 0 3px rgba(14, 116, 144, 0.16),
    0 18px 36px rgba(15, 23, 42, 0.16);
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
  white-space: normal;
  overflow-wrap: anywhere;
  word-break: break-word;
  line-height: 1.4;
}

.dag-node-remove {
  flex: 0 0 auto;
  width: 24px;
  height: 24px;
}

.dag-node-id-row,
.dag-node-id,
.dag-node-target {
  max-width: 100%;
}

.dag-node-id-row {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  margin: 0.42rem 0 0.24rem;
}

.dag-node-id,
.dag-node-target {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dag-node-id {
  flex: 1 1 auto;
  min-width: 0;
  margin: 0;
  color: #64748b;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 0.72rem;
}

.dag-node-copy {
  flex: 0 0 auto;
  width: 24px;
  height: 24px;
  color: #64748b;
}

.dag-node-copy:hover {
  color: #0f766e;
  background: #ecfdf5;
}

.dag-node-copy.copied {
  color: #047857;
  background: #d1fae5;
}

.dag-node-target {
  margin: 0 0 0.48rem;
  color: #475569;
  font-family: "IBM Plex Mono", "SFMono-Regular", monospace;
  font-size: 0.78rem;
}

.dag-node-hint {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  color: #64748b;
  font-size: 0.76rem;
  text-overflow: ellipsis;
  white-space: nowrap;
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

.dag-node-run-deploying {
  border-color: rgba(14, 165, 233, 0.2);
  background: rgba(14, 165, 233, 0.12);
  color: #0369a1;
}

.dag-node-run-success {
  border-color: rgba(16, 185, 129, 0.22);
  background: rgba(16, 185, 129, 0.14);
  color: #047857;
}

.dag-node-run-failed,
.dag-node-run-canceled,
.dag-node-run-offline,
.dag-node-run-paused {
  border-color: rgba(239, 68, 68, 0.2);
  background: rgba(239, 68, 68, 0.12);
  color: #b91c1c;
}

.dag-node-run-pending {
  border-color: rgba(245, 158, 11, 0.24);
  background: rgba(245, 158, 11, 0.14);
  color: #b45309;
}

.dag-node-run-skipped,
.dag-node-run-bypassed,
.dag-node-run-idle,
.dag-node-run-draft {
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
  top: 0;
  left: 0;
  z-index: 3;
  width: 1.45rem;
  height: 1.45rem;
  padding: 0;
  border: 1px solid rgba(14, 116, 144, 0.2);
  background: rgba(255, 255, 255, 0.92);
  box-shadow: 0 10px 24px rgba(15, 23, 42, 0.1);
  pointer-events: auto;
  transition:
    background-color 120ms ease,
    border-color 120ms ease,
    box-shadow 120ms ease,
    color 120ms ease;
  will-change: transform;
}

.dag-edge-delete:hover {
  background: #ecfeff !important;
}

.dag-empty {
  position: absolute;
  top: 50%;
  left: 50%;
  width: min(380px, 80%);
  transform: translate(-50%, -50%);
  padding: 1.3rem;
  border: 1px dashed rgba(14, 116, 144, 0.35);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.88);
  text-align: center;
  color: #475569;
}

@media (max-width: 980px) {
  .dag-designer-layout {
    grid-template-columns: 1fr;
  }
}
</style>
