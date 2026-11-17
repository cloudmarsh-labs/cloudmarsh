<template>
  <div class="lineage-graph-canvas">
    <div v-if="isEmpty" class="lineage-empty-state">
      <strong>暂无血缘关系</strong>
      <span>创建任务后会自动根据源表和目标表生成依赖地图</span>
    </div>
    <div ref="containerRef" class="lineage-graph-container" />
  </div>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { computed, markRaw, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { Graph } from '@antv/g6'
import type { EdgeData, IElementEvent, NodeData } from '@antv/g6'

import type { LineageEdge, LineageMap, LineageNode } from '../types/lineage'
import {
  buildLineageGraphData,
  isDarkLineageTheme,
  lineageEdgeStroke,
  lineageEdgeWidth,
  lineageElementOpacity,
  lineageNodeLabelText,
  lineageNodeFill,
  lineageNodeStroke,
  shouldUseCompactLineageMode,
  type LineageFocusState
} from '../utils/lineageGraph'

const props = defineProps<{
  map: LineageMap
  focusNodeId?: string
  autoFocus?: boolean
}>()

const emit = defineEmits<{
  inspect: [
    payload:
      | { type: 'node'; id: string; node: LineageNode }
      | { type: 'edge'; id: string; edge: LineageEdge }
      | null
  ]
}>()

const containerRef = ref<HTMLDivElement | null>(null)
const graphRef = shallowRef<Graph | null>(null)
const isEmpty = computed(() => props.map.nodes.length === 0)
let compactMode = false
let renderSerial = 0
let resizeObserver: ResizeObserver | null = null

watch(
  () => props.map,
  async () => {
    await syncGraph(Boolean(props.focusNodeId) && props.autoFocus !== false)
  }
)

watch(
  () => props.focusNodeId,
  async (nodeId) => {
    await syncGraph(Boolean(nodeId) && props.autoFocus !== false)
  }
)

onMounted(async () => {
  await nextTick()
  await syncGraph(false)
  if (containerRef.value && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      if (!graphRef.value || !containerRef.value) return
      const { width, height } = containerRef.value.getBoundingClientRect()
      if (width > 0 && height > 0) {
        graphRef.value.resize(width, height)
      }
    })
    resizeObserver.observe(containerRef.value)
  }
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
  graphRef.value?.destroy()
  graphRef.value = null
})

async function syncGraph(shouldFocus: boolean) {
  if (!containerRef.value || isEmpty.value) {
    graphRef.value?.destroy()
    graphRef.value = null
    return
  }

  const nextCompactMode = shouldUseCompactLineageMode(props.map)
  const graphData = buildLineageGraphData(props.map, props.focusNodeId ?? '', nextCompactMode)
  if (!graphRef.value) {
    compactMode = nextCompactMode
    graphRef.value = markRaw(createGraph(containerRef.value, graphData, compactMode))
  } else if (compactMode !== nextCompactMode) {
    graphRef.value.destroy()
    compactMode = nextCompactMode
    graphRef.value = markRaw(createGraph(containerRef.value, graphData, compactMode))
  } else {
    graphRef.value.setData(graphData)
  }

  const currentSerial = ++renderSerial
  await graphRef.value.render()
  if (currentSerial !== renderSerial || !graphRef.value) {
    return
  }
  if (shouldFocus && props.focusNodeId) {
    const animation = {
      duration: 420,
      easing: 'ease-in-out'
    }
    await graphRef.value.focusElement(props.focusNodeId, animation)
    if (graphRef.value.getZoom() < 0.72) {
      await graphRef.value.zoomTo(0.82, animation)
      await graphRef.value.focusElement(props.focusNodeId, animation)
    }
    return
  }
  await graphRef.value.fitView({ when: 'always', direction: 'both' })
}

function createGraph(container: HTMLDivElement, data: ReturnType<typeof buildLineageGraphData>, compact: boolean) {
  const graph = new Graph({
    container,
    autoResize: true,
    background: 'transparent',
    padding: [116, 72, 72, 72],
    zoomRange: [0.08, 2.4],
    animation: false,
    data,
    node: {
      type: 'rect',
      style: (datum) => {
        const node = readNodePayload(datum)
        const focusState = readFocusState(datum)
        const isFocus = focusState === 'focus'
        const isCompact = readCompactMode(datum)
        const showLabel = !isCompact || focusState !== 'normal' || node.status !== 'normal'
        const labelText = lineageNodeLabelText(node, isCompact)
        const labelLineCount = labelText.split('\n').length
        const nodeWidth = isCompact ? 174 : 236
        const nodeHeight = showLabel
          ? Math.max(isCompact ? 48 : 62, labelLineCount * (isCompact ? 15 : 16) + 28)
          : 42
        return {
          size: showLabel ? [nodeWidth, nodeHeight] : [150, 42],
          radius: isCompact ? 6 : 8,
          fill: lineageNodeFill(node, focusState),
          stroke: lineageNodeStroke(node, focusState),
          lineWidth: isFocus ? 2.8 : node.status === 'normal' ? 1.3 : 2.2,
          shadowBlur: isCompact ? 0 : isFocus ? 20 : 8,
          shadowColor: isFocus ? 'rgba(37, 99, 235, 0.2)' : 'rgba(15, 23, 42, 0.08)',
          opacity: lineageElementOpacity(focusState),
          label: showLabel,
          labelText,
          labelPlacement: 'center',
          labelFill: node.status === 'failed' ? (isDarkLineageTheme() ? '#fca5a5' : '#991b1b') : (isDarkLineageTheme() ? '#e5e7eb' : '#0f172a'),
          labelFontSize: isCompact ? 11 : 12,
          labelFontWeight: 600,
          labelLineHeight: 16,
          labelMaxWidth: nodeWidth - 28,
          labelWordWrap: true,
          cursor: 'pointer',
          icon: false,
          badge: false,
          port: false
        }
      }
    },
    edge: {
      type: 'polyline',
      style: (datum) => {
        const edge = readEdgePayload(datum)
        const focusState = readFocusState(datum)
        const isCompact = readCompactMode(datum)
        const stroke = lineageEdgeStroke(edge)
        const isImportant = edge.status !== 'normal'
        return {
          stroke,
          lineWidth: lineageEdgeWidth(edge, focusState),
          opacity: lineageElementOpacity(focusState),
          lineDash: edge.status === 'impacted' ? [8, 5] : undefined,
          endArrow: true,
          endArrowFill: stroke,
          endArrowStroke: stroke,
          label: isImportant && (!isCompact || focusState !== 'dimmed'),
          labelText: edge.status === 'failed' ? '失败' : edge.status === 'impacted' ? '受影响' : '',
          labelFill: edge.status === 'failed' ? (isDarkLineageTheme() ? '#fca5a5' : '#b91c1c') : edge.status === 'impacted' ? (isDarkLineageTheme() ? '#fbbf24' : '#b45309') : (isDarkLineageTheme() ? '#cbd5e1' : '#475569'),
          labelFontSize: 11,
          labelFontWeight: 700,
          labelBackground: true,
          labelBackgroundFill: isDarkLineageTheme() ? '#1c1e23' : '#ffffff',
          labelBackgroundRadius: 4
        }
      }
    },
    behaviors: [
      { type: 'drag-canvas' },
      { type: 'zoom-canvas' }
    ]
  })

  graph.on('node:click', (event: IElementEvent) => {
    const nodeData = graph.getElementData(event.target.id) as NodeData
    emit('inspect', {
      type: 'node',
      id: String(nodeData.id),
      node: readNodePayload(nodeData)
    })
  })

  graph.on('edge:click', (event: IElementEvent) => {
    const edgeData = graph.getElementData(event.target.id) as EdgeData
    emit('inspect', {
      type: 'edge',
      id: String(edgeData.id ?? event.target.id),
      edge: readEdgePayload(edgeData)
    })
  })

  graph.on('canvas:click', () => {
    emit('inspect', null)
  })

  return graph
}

function readNodePayload(datum: NodeData) {
  return datum.data as unknown as LineageNode
}

function readEdgePayload(datum: EdgeData) {
  return datum.data as unknown as LineageEdge
}

function readFocusState(datum: NodeData | EdgeData) {
  return ((datum.data as { focusState?: LineageFocusState } | undefined)?.focusState ?? 'normal') as LineageFocusState
}

function readCompactMode(datum: NodeData | EdgeData) {
  return Boolean((datum.data as { compact?: boolean } | undefined)?.compact)
}

defineExpose({
  fitView: async () => {
    await graphRef.value?.fitView({ when: 'always', direction: 'both' })
  }
})
</script>
