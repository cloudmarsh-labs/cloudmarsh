<template>
  <div
    class="lineage-flow-canvas"
    :class="{ 'is-dragging': dragging, 'is-flow-paused': !flowRunning }"
  >
    <div v-if="isEmpty" class="lineage-empty-state">
      <strong>暂无血缘关系</strong>
      <span>创建任务后会自动根据源表和目标表生成依赖地图</span>
    </div>
    <div v-else ref="containerRef" class="lineage-flow-container">
      <svg
        ref="svgRef"
        class="lineage-flow-svg"
        :viewBox="`0 0 ${Math.max(viewport.width, 1)} ${Math.max(viewport.height, 1)}`"
        preserveAspectRatio="xMidYMid meet"
        @wheel.prevent="handleWheel"
        @pointerdown="handlePointerDown"
        @pointermove="handlePointerMove"
        @pointerup="handlePointerUp"
        @pointercancel="handlePointerUp"
        @click="handleCanvasClick"
      >
        <defs>
          <pattern :id="dotPatternId" width="24" height="24" patternUnits="userSpaceOnUse">
            <circle cx="2" cy="2" r="1.15" class="flow-grid-dot" />
          </pattern>
          <filter :id="shadowId" x="-20%" y="-30%" width="140%" height="170%">
            <feDropShadow dx="0" dy="4" stdDeviation="5" flood-color="#0f172a" flood-opacity="0.13" />
          </filter>
          <marker
            v-for="marker in markerStatuses"
            :id="arrowMarkerId(marker)"
            :key="marker"
            viewBox="0 0 12 12"
            refX="9.6"
            refY="6"
            markerWidth="9"
            markerHeight="9"
            markerUnits="userSpaceOnUse"
            orient="auto"
          >
            <path d="M 1 1.8 L 10.4 6 L 1 10.2 L 2.9 6 Z" :class="`flow-arrow is-${marker}`" />
          </marker>
        </defs>
        <rect width="100%" height="100%" :fill="`url(#${dotPatternId})`" class="flow-grid" />
        <g class="flow-viewport" :transform="`translate(${view.x} ${view.y}) scale(${view.scale})`">
          <g class="flow-edges">
            <g
              v-for="edge in layout.edges"
              :key="edge.edge.id"
              class="flow-edge-group"
              :class="edgeClass(edge)"
              :data-edge-id="edge.edge.id"
              @click.stop="handleEdgeClick(edge)"
              @mouseenter="handleEdgeHover(edge)"
              @mouseleave="handleEdgeLeave(edge)"
            >
              <title>{{ edge.edge.jobName }}</title>
              <path class="flow-edge-hit" :d="edge.path" />
              <path
                class="flow-edge-line"
                :d="edge.path"
                :marker-end="`url(#${arrowMarkerId(edge.edge.status)})`"
              />
              <g
                v-if="edge.edge.status === 'normal' && showFlowDots"
                class="flow-pulse"
                :class="{ 'is-paused': !flowRunning }"
              >
                <circle class="flow-pulse-halo" r="5.4" />
                <circle class="flow-pulse-core" r="2.3" />
                <animateMotion
                  :path="edge.path"
                  :dur="`${edge.flowDuration}s`"
                  :begin="`${edge.flowDelay}s`"
                  repeatCount="indefinite"
                />
              </g>
              <g
                v-if="edge.labelText"
                class="flow-edge-label"
                :transform="`translate(${edge.labelPoint.x} ${edge.labelPoint.y})`"
              >
                <rect
                  class="flow-edge-label-bg"
                  :x="-labelWidth(edge) / 2"
                  y="-10"
                  :width="labelWidth(edge)"
                  height="20"
                  rx="10"
                />
                <text class="flow-edge-label-text" text-anchor="middle" dominant-baseline="central">
                  {{ edge.labelText }}
                </text>
              </g>
            </g>
          </g>
          <g class="flow-nodes">
            <g
              v-for="item in layout.nodes"
              :key="item.node.id"
              class="flow-node-group"
              :class="nodeClass(item)"
              :data-node-id="item.node.id"
              :transform="`translate(${item.x} ${item.y})`"
              @click.stop="handleNodeClick(item)"
              @mouseenter="handleNodeHover(item)"
              @mouseleave="handleNodeLeave(item)"
            >
              <title>{{ item.node.fullName }}</title>
              <rect
                class="flow-node-shadow"
                :x="-item.width / 2"
                :y="-item.height / 2"
                :width="item.width"
                :height="item.height"
                :rx="layout.compact ? 10 : 13"
                :filter="`url(#${shadowId})`"
              />
              <rect
                class="flow-node-card"
                :x="-item.width / 2"
                :y="-item.height / 2"
                :width="item.width"
                :height="item.height"
                :rx="layout.compact ? 10 : 13"
              />
              <rect
                class="flow-node-accent"
                :x="-item.width / 2 + 9"
                :y="-item.height / 2 + (layout.compact ? 10 : 13)"
                width="3"
                :height="item.height - (layout.compact ? 20 : 26)"
                rx="1.5"
              />
              <g class="flow-node-badge">
                <rect
                  :x="-item.width / 2 + (layout.compact ? 18 : 20)"
                  :y="-item.height / 2 + (layout.compact ? 6 : 8)"
                  :width="layout.compact ? 32 : 38"
                  :height="layout.compact ? 16 : 18"
                  rx="9"
                />
                <text
                  :x="-item.width / 2 + (layout.compact ? 34 : 39)"
                  :y="-item.height / 2 + (layout.compact ? 14.4 : 17.5)"
                  text-anchor="middle"
                  dominant-baseline="central"
                >
                  {{ item.badge }}
                </text>
              </g>
              <circle
                class="flow-node-status"
                :cx="item.width / 2 - 18"
                :cy="-item.height / 2 + (layout.compact ? 14 : 17)"
                r="3.6"
              />
              <text
                class="flow-node-title"
                :class="{ 'is-compact': layout.compact }"
                :x="-item.width / 2 + (layout.compact ? 56 : 20)"
                :y="layout.compact ? 0 : 3"
                dominant-baseline="central"
              >
                {{ item.title }}
              </text>
              <text
                v-if="item.subtitle && !layout.compact"
                class="flow-node-subtitle"
                :x="-item.width / 2 + 20"
                y="21"
                dominant-baseline="central"
              >
                {{ displaySubtitle(item.subtitle) }}
              </text>
            </g>
          </g>
        </g>
      </svg>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, shallowRef, watch } from 'vue'

import type { LineageEdge, LineageMap, LineageNode } from '../types/lineage'
import {
  buildLineageFlowGraphIndex,
  buildLineageFlowLayout,
  collectLineageFlowEdgeChain,
  collectLineageFlowNodeChain,
  shouldUseCompactLineageFlow,
  type LineageFlowChain,
  type LineageFlowEdgeLayout,
  type LineageFlowNodeLayout
} from '../utils/lineageFlowGraph'
import '../styles/lineage-flow.css'

const props = withDefaults(
  defineProps<{
    map: LineageMap
    focusNodeId?: string
    autoFocus?: boolean
    flowEnabled?: boolean
    topInset?: number
  }>(),
  {
    focusNodeId: '',
    autoFocus: true,
    flowEnabled: true,
    topInset: 96
  }
)

const emit = defineEmits<{
  inspect: [
    payload:
      | { type: 'node'; id: string; node: LineageNode }
      | { type: 'edge'; id: string; edge: LineageEdge }
      | null
  ]
}>()

const instanceId = Math.random().toString(36).slice(2, 8)
const dotPatternId = `lineage-flow-dots-${instanceId}`
const shadowId = `lineage-flow-shadow-${instanceId}`
const markerStatuses = ['normal', 'failed', 'impacted'] as const

const containerRef = ref<HTMLDivElement | null>(null)
const svgRef = ref<SVGSVGElement | null>(null)
const viewport = reactive({ width: 0, height: 0 })
const view = reactive({ x: 0, y: 0, scale: 1 })
const dragging = ref(false)
const hoveredNodeId = ref('')
const hoveredEdgeId = ref('')
const hoverChain = shallowRef<LineageFlowChain | null>(null)
const reducedMotion = ref(false)

const layout = computed(() =>
  buildLineageFlowLayout(props.map, shouldUseCompactLineageFlow(props.map))
)
const graphIndex = computed(() => buildLineageFlowGraphIndex(props.map))
const isEmpty = computed(() => props.map.nodes.length === 0)
const focusChain = computed<LineageFlowChain | null>(() =>
  props.focusNodeId
    ? collectLineageFlowNodeChain(graphIndex.value, props.focusNodeId)
    : null
)
const activeChain = computed(() => hoverChain.value ?? focusChain.value)
const showFlowDots = computed(() => !reducedMotion.value)
const flowRunning = computed(() => props.flowEnabled && !reducedMotion.value)

let resizeObserver: ResizeObserver | null = null
let removeMotionListener: (() => void) | null = null
let rafId = 0
let suppressCanvasClick = false
let userAdjusted = false
let panState: {
  pointerId: number
  startX: number
  startY: number
  viewX: number
  viewY: number
  moved: boolean
} | null = null

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value))
}

function arrowMarkerId(status: string) {
  return `lineage-flow-arrow-${instanceId}-${status}`
}

function setupReducedMotion() {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
  const query = window.matchMedia('(prefers-reduced-motion: reduce)')
  reducedMotion.value = query.matches
  const handleChange = (event: MediaQueryListEvent) => {
    reducedMotion.value = event.matches
  }
  if (typeof query.addEventListener === 'function') {
    query.addEventListener('change', handleChange)
    removeMotionListener = () => query.removeEventListener('change', handleChange)
  } else if (typeof query.addListener === 'function') {
    query.addListener(handleChange)
    removeMotionListener = () => query.removeListener(handleChange)
  }
}

function cancelViewAnimation() {
  if (rafId) {
    cancelAnimationFrame(rafId)
    rafId = 0
  }
}

function animateView(target: { x: number; y: number; scale: number }, duration = 360) {
  cancelViewAnimation()
  if (typeof requestAnimationFrame === 'undefined') {
    view.x = target.x
    view.y = target.y
    view.scale = target.scale
    return
  }
  const start = { x: view.x, y: view.y, scale: view.scale }
  const startedAt = performance.now()
  const tick = (now: number) => {
    const progress = Math.min(1, (now - startedAt) / duration)
    const eased = progress < 0.5
      ? 4 * progress * progress * progress
      : 1 - Math.pow(-2 * progress + 2, 3) / 2
    view.x = start.x + (target.x - start.x) * eased
    view.y = start.y + (target.y - start.y) * eased
    view.scale = start.scale + (target.scale - start.scale) * eased
    if (progress < 1) {
      rafId = requestAnimationFrame(tick)
    } else {
      rafId = 0
    }
  }
  rafId = requestAnimationFrame(tick)
}

function updateViewport() {
  const element = containerRef.value
  if (!element) return
  const rect = element.getBoundingClientRect()
  const width = Math.max(0, rect.width)
  const height = Math.max(0, rect.height)
  if (width === viewport.width && height === viewport.height) return
  const firstMeasure = viewport.width === 0 || viewport.height === 0
  viewport.width = width
  viewport.height = height
  if (firstMeasure) {
    if (props.focusNodeId && props.autoFocus !== false) {
      focusNode(props.focusNodeId)
    } else {
      fitView(false)
    }
  } else if (!userAdjusted) {
    fitView(false)
  }
}

function displaySubtitle(subtitle: string) {
  return subtitle || ''
}

function labelWidth(edge: LineageFlowEdgeLayout) {
  let units = 0
  for (const char of edge.labelText) {
    units += /[\u2e80-\u9fff\uf900-\ufaff\uff00-\uffef]/.test(char) ? 1.7 : 1
  }
  return Math.max(42, Math.ceil(units * 11 + 20))
}

function nodeClass(item: LineageFlowNodeLayout) {
  const classes = [`is-${item.node.status}`]
  if (item.node.kind === 'external') classes.push('is-external')
  const chain = activeChain.value
  if (chain) {
    if (chain.nodes.has(item.node.id)) classes.push('is-highlighted')
    else classes.push('is-dimmed')
  }
  if (props.focusNodeId === item.node.id || hoveredNodeId.value === item.node.id) {
    classes.push('is-focused')
  }
  return classes.join(' ')
}

function edgeClass(edge: LineageFlowEdgeLayout) {
  const classes = [`is-${edge.edge.status}`]
  if (edge.edge.lineageType === 'external') classes.push('is-external')
  const chain = activeChain.value
  if (chain) {
    if (chain.edges.has(edge.edge.id)) classes.push('is-highlighted')
    else classes.push('is-dimmed')
  }
  if (hoveredEdgeId.value === edge.edge.id) classes.push('is-focused')
  return classes.join(' ')
}

function handleNodeClick(item: LineageFlowNodeLayout) {
  if (suppressCanvasClick) {
    suppressCanvasClick = false
    return
  }
  emit('inspect', { type: 'node', id: item.node.id, node: item.node })
}

function handleEdgeClick(edge: LineageFlowEdgeLayout) {
  if (suppressCanvasClick) {
    suppressCanvasClick = false
    return
  }
  emit('inspect', { type: 'edge', id: edge.edge.id, edge: edge.edge })
}

function handleCanvasClick() {
  if (suppressCanvasClick) {
    suppressCanvasClick = false
    return
  }
  emit('inspect', null)
}

function handleNodeHover(item: LineageFlowNodeLayout) {
  if (hoveredNodeId.value === item.node.id && hoveredEdgeId.value === '') return
  hoveredNodeId.value = item.node.id
  hoveredEdgeId.value = ''
  hoverChain.value = collectLineageFlowNodeChain(graphIndex.value, item.node.id)
}

function handleNodeLeave(item: LineageFlowNodeLayout) {
  if (hoveredNodeId.value !== item.node.id) return
  hoveredNodeId.value = ''
  hoverChain.value = null
}

function handleEdgeHover(edge: LineageFlowEdgeLayout) {
  if (hoveredEdgeId.value === edge.edge.id && hoveredNodeId.value === '') return
  hoveredEdgeId.value = edge.edge.id
  hoveredNodeId.value = ''
  hoverChain.value = collectLineageFlowEdgeChain(graphIndex.value, edge.edge)
}

function handleEdgeLeave(edge: LineageFlowEdgeLayout) {
  if (hoveredEdgeId.value !== edge.edge.id) return
  hoveredEdgeId.value = ''
  hoverChain.value = null
}

function computeFitScale() {
  const bounds = layout.value.bounds
  if (viewport.width <= 0 || viewport.height <= 0) return 1
  if (bounds.width <= 0 || bounds.height <= 0) return 1
  const padding = layout.value.compact ? 44 : 60
  const topInset = Math.max(0, props.topInset)
  const usableWidth = Math.max(120, viewport.width - padding * 2)
  const usableHeight = Math.max(120, viewport.height - topInset - padding * 2)
  return clamp(
    Math.min(usableWidth / bounds.width, usableHeight / bounds.height),
    0.12,
    1.25
  )
}

function applyView(target: { x: number; y: number; scale: number }, animated: boolean) {
  cancelViewAnimation()
  if (animated && !reducedMotion.value) {
    animateView(target)
    return
  }
  view.x = target.x
  view.y = target.y
  view.scale = target.scale
}

function fitView(animated = true) {
  if (viewport.width <= 0 || viewport.height <= 0) return
  userAdjusted = false
  if (layout.value.nodes.length === 0) {
    applyView({ x: 0, y: 0, scale: 1 }, animated)
    return
  }
  const bounds = layout.value.bounds
  const padding = layout.value.compact ? 44 : 60
  const topInset = Math.max(0, props.topInset)
  const usableWidth = Math.max(120, viewport.width - padding * 2)
  const usableHeight = Math.max(120, viewport.height - topInset - padding * 2)
  const scale = clamp(
    Math.min(usableWidth / Math.max(bounds.width, 1), usableHeight / Math.max(bounds.height, 1)),
    0.12,
    1.25
  )
  const centerX = (bounds.minX + bounds.maxX) / 2
  const centerY = (bounds.minY + bounds.maxY) / 2
  const screenX = viewport.width / 2
  const screenY = topInset + (viewport.height - topInset) / 2
  applyView({ x: screenX - centerX * scale, y: screenY - centerY * scale, scale }, animated)
}

function focusNode(nodeId: string, animated = true) {
  if (viewport.width <= 0 || viewport.height <= 0) return
  const item = layout.value.nodeMap.get(nodeId)
  if (!item) {
    fitView(animated)
    return
  }
  userAdjusted = false
  const fitScale = computeFitScale()
  const scale = clamp(Math.max(fitScale * 1.4, 0.9), 0.5, 1.25)
  const topInset = Math.max(0, props.topInset)
  const screenX = viewport.width / 2
  const screenY = topInset + (viewport.height - topInset) / 2
  applyView({ x: screenX - item.x * scale, y: screenY - item.y * scale, scale }, animated)
}

function handleWheel(event: WheelEvent) {
  if (isEmpty.value) return
  const element = containerRef.value
  if (!element) return
  const rect = element.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return
  const viewX = ((event.clientX - rect.left) / rect.width) * viewport.width
  const viewY = ((event.clientY - rect.top) / rect.height) * viewport.height
  const delta =
    event.deltaMode === 1 ? event.deltaY * 16 : event.deltaMode === 2 ? event.deltaY * 400 : event.deltaY
  const factor = Math.exp(-clamp(delta, -240, 240) * 0.0015)
  const nextScale = clamp(view.scale * factor, 0.18, 2.6)
  if (Math.abs(nextScale - view.scale) < 1e-6) return
  cancelViewAnimation()
  const worldX = (viewX - view.x) / view.scale
  const worldY = (viewY - view.y) / view.scale
  view.x = viewX - worldX * nextScale
  view.y = viewY - worldY * nextScale
  view.scale = nextScale
  userAdjusted = true
}

function handlePointerDown(event: PointerEvent) {
  if (isEmpty.value) return
  if (event.pointerType === 'mouse' && event.button !== 0) return
  const target = event.target
  if (target instanceof Element && target.closest('.flow-node-group, .flow-edge-group')) return
  if (panState) return
  cancelViewAnimation()
  panState = {
    pointerId: event.pointerId,
    startX: event.clientX,
    startY: event.clientY,
    viewX: view.x,
    viewY: view.y,
    moved: false
  }
  dragging.value = false
  try {
    svgRef.value?.setPointerCapture(event.pointerId)
  } catch {
    // Pointer capture is best-effort; panning still works without it.
  }
}

function handlePointerMove(event: PointerEvent) {
  const state = panState
  if (!state || state.pointerId !== event.pointerId) return
  const dx = event.clientX - state.startX
  const dy = event.clientY - state.startY
  if (!state.moved) {
    if (Math.hypot(dx, dy) < 3) return
    state.moved = true
    dragging.value = true
    userAdjusted = true
  }
  const element = containerRef.value
  const rect = element?.getBoundingClientRect()
  const ratioX = rect && rect.width > 0 ? viewport.width / rect.width : 1
  const ratioY = rect && rect.height > 0 ? viewport.height / rect.height : 1
  view.x = state.viewX + dx * ratioX
  view.y = state.viewY + dy * ratioY
}

function handlePointerUp(event: PointerEvent) {
  const state = panState
  if (!state || state.pointerId !== event.pointerId) return
  const moved = state.moved
  panState = null
  dragging.value = false
  try {
    svgRef.value?.releasePointerCapture(event.pointerId)
  } catch {
    // Ignore capture release failures.
  }
  if (moved && event.type !== 'pointercancel') {
    suppressCanvasClick = true
    window.clearTimeout(suppressResetTimer)
    suppressResetTimer = window.setTimeout(() => {
      suppressCanvasClick = false
      suppressResetTimer = 0
    }, 0)
  }
}

let suppressResetTimer = 0

function syncFlowAnimation() {
  const svg = svgRef.value
  if (!svg) return
  try {
    if (flowRunning.value) svg.unpauseAnimations?.()
    else svg.pauseAnimations?.()
  } catch {
    // Ignore environments without SMIL animation controls.
  }
}

watch(
  () => props.map,
  () => {
    hoveredNodeId.value = ''
    hoveredEdgeId.value = ''
    hoverChain.value = null
    userAdjusted = false
    if (isEmpty.value) {
      cancelViewAnimation()
      return
    }
    nextTick(() => {
      const element = containerRef.value
      if (!element) return
      const rect = element.getBoundingClientRect()
      const width = Math.max(0, rect.width)
      const height = Math.max(0, rect.height)
      if (width <= 0 || height <= 0) return
      viewport.width = width
      viewport.height = height
      if (props.focusNodeId && props.autoFocus !== false) {
        focusNode(props.focusNodeId, false)
      } else {
        fitView(false)
      }
      syncFlowAnimation()
    })
  },
  { deep: true }
)

watch(
  () => props.focusNodeId,
  (next, prev) => {
    if (next === prev || isEmpty.value) return
    nextTick(() => {
      if (viewport.width <= 0 || viewport.height <= 0) return
      userAdjusted = false
      if (next && props.autoFocus !== false) focusNode(next, true)
      else fitView(true)
    })
  }
)

watch(
  flowRunning,
  () => {
    nextTick(syncFlowAnimation)
  }
)

watch(
  svgRef,
  () => {
    syncFlowAnimation()
  },
  { flush: 'post' }
)

watch(
  containerRef,
  (element) => {
    if (resizeObserver) {
      resizeObserver.disconnect()
      resizeObserver = null
    }
    if (!element) return
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(() => {
        updateViewport()
      })
      resizeObserver.observe(element)
    }
    nextTick(() => {
      updateViewport()
      syncFlowAnimation()
    })
  },
  { immediate: true, flush: 'post' }
)

setupReducedMotion()

onBeforeUnmount(() => {
  cancelViewAnimation()
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
  if (removeMotionListener) {
    removeMotionListener()
    removeMotionListener = null
  }
  if (suppressResetTimer) {
    window.clearTimeout(suppressResetTimer)
    suppressResetTimer = 0
  }
  panState = null
  dragging.value = false
})

defineExpose({ fitView })
</script>
