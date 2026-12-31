<template>
  <div class="lineage-map-view">
    <div class="lineage-map-toolbar">
      <div class="lineage-map-stats">
        <strong>{{ mapTitle }}</strong>
        <span>{{ lineageMap.stats.nodeCount }} 表</span>
        <span>{{ lineageMap.stats.edgeCount }} 依赖</span>
        <span v-if="lineageMap.stats.failedEdgeCount > 0" class="is-danger">
          {{ lineageMap.stats.failedEdgeCount }} 失败链路
        </span>
        <span v-if="lineageMap.stats.impactedEdgeCount > 0" class="is-warning">
          {{ lineageMap.stats.impactedEdgeCount }} 下游受影响
        </span>
      </div>

      <div class="lineage-map-actions">
        <a-select
          v-model:value="selectedNodeId"
          class="lineage-table-select"
          :options="searchOptions"
          placeholder="搜索表名定位"
          show-search
          allow-clear
          option-filter-prop="label"
          @change="handleNodeSelect"
        />
        <a-input-search
          v-model:value="keyword"
          class="lineage-keyword-search"
          placeholder="输入表名"
          enter-button
          @search="handleKeywordSearch"
        />
        <a-button @click="fitGraph">
          <template #icon>
            <AimOutlined />
          </template>
          全局
        </a-button>
        <a-button :loading="loading" @click="refreshLineage">
          <template #icon>
            <ReloadOutlined />
          </template>
          刷新
        </a-button>
        <label class="lineage-flow-toggle" title="切换链路流动动效">
          <a-switch v-model:checked="flowEnabled" size="small" />
          <span>动效</span>
        </label>
      </div>
    </div>

    <div class="lineage-map-legend">
      <span><i class="lineage-dot is-normal" />正常</span>
      <span><i class="lineage-dot is-failed" />失败</span>
      <span><i class="lineage-dot is-impacted" />受影响</span>
    </div>

    <LineageFlowCanvas
      ref="graphCanvasRef"
      :map="lineageMap"
      :focus-node-id="focusedNodeId"
      :flow-enabled="flowEnabled"
      :top-inset="flowTopInset"
      @inspect="handleInspect"
    />

    <div v-if="loading" class="lineage-loading-mask">血缘地图加载中...</div>
    <div v-if="notice" class="lineage-map-notice">{{ notice }}</div>

    <aside v-if="inspection" class="lineage-inspector">
      <div class="lineage-inspector-head">
        <div>
          <span>{{ inspection.type === 'node' ? '表详情' : '任务依赖' }}</span>
          <strong>{{ inspectionTitle }}</strong>
        </div>
        <a-button type="text" size="small" @click="inspection = null">
          <template #icon>
            <CloseOutlined />
          </template>
        </a-button>
      </div>

      <template v-if="inspection.type === 'node'">
        <div class="lineage-inspector-grid">
          <span>状态</span>
          <strong :class="`lineage-status-${inspection.node.status}`">{{ statusText(inspection.node.status) }}</strong>
          <span>类型</span>
          <strong>{{ inspection.node.kind === 'external' ? '外部数据源' : '湖仓表' }}</strong>
          <span>上游</span>
          <strong>{{ inspection.node.upstream }}</strong>
          <span>下游</span>
          <strong>{{ inspection.node.downstream }}</strong>
        </div>

        <div v-if="selectedIncoming.length > 0" class="lineage-inspector-section">
          <span>上游任务</span>
          <button
            v-for="edge in selectedIncoming"
            :key="edge.id"
            class="lineage-task-row"
            type="button"
            @click="inspectEdge(edge.id)"
          >
            <span class="lineage-task-main">
              <strong>{{ edge.jobName }}</strong>
              <small>{{ tenantLabel(edge) }}</small>
            </span>
            <em :class="`lineage-status-${edge.status}`">{{ statusText(edge.status) }}</em>
          </button>
        </div>

        <div v-if="selectedOutgoing.length > 0" class="lineage-inspector-section">
          <span>下游任务</span>
          <button
            v-for="edge in selectedOutgoing"
            :key="edge.id"
            class="lineage-task-row"
            type="button"
            @click="inspectEdge(edge.id)"
          >
            <span class="lineage-task-main">
              <strong>{{ edge.jobName }}</strong>
              <small>{{ tenantLabel(edge) }}</small>
            </span>
            <em :class="`lineage-status-${edge.status}`">{{ statusText(edge.status) }}</em>
          </button>
        </div>
      </template>

      <template v-else>
        <div class="lineage-inspector-grid">
          <span>状态</span>
          <strong :class="`lineage-status-${inspection.edge.status}`">{{ statusText(inspection.edge.status) }}</strong>
          <span>源表</span>
          <strong>{{ tableName(inspection.edge.source) }}</strong>
          <span>目标表</span>
          <strong>{{ tableName(inspection.edge.target) }}</strong>
          <span>链路类型</span>
          <strong>{{ lineageTypeText(inspection.edge.lineageType) }}</strong>
          <span>所在空间</span>
          <strong>{{ tenantLabel(inspection.edge) }}</strong>
          <span>任务ID</span>
          <strong>{{ inspection.edge.jobId }}</strong>
        </div>

        <p v-if="inspection.edge.errorSummary" class="lineage-error-summary">
          {{ inspection.edge.errorSummary }}
        </p>
      </template>
    </aside>
  </div>
</template>

<script setup lang="ts">
// @ts-nocheck -- 生产版本原样复用的血缘/DAG 页面。
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AimOutlined, CloseOutlined, ReloadOutlined } from '@ant-design/icons-vue'

import { api, type LineageMapQuery } from '../api/client'
import LineageFlowCanvas from '../components/LineageFlowCanvas.vue'
import type { LineageEdge, LineageMap, LineageNode } from '../types/lineage'
import { buildLineageSearchOptions, matchLineageNode } from '../utils/lineageGraph'
import '../styles/lineage-map.css'

type LineageInspection =
  | { type: 'node'; id: string; node: LineageNode }
  | { type: 'edge'; id: string; edge: LineageEdge }

const emptyLineageMap: LineageMap = {
  nodes: [],
  edges: [],
  stats: {
    nodeCount: 0,
    edgeCount: 0,
    failedEdgeCount: 0,
    impactedEdgeCount: 0,
    tenantCount: 0
  }
}

const lineageMap = ref<LineageMap>(emptyLineageMap)
const loading = ref(false)
const notice = ref('')
const keyword = ref('')
const selectedNodeId = ref<string>()
const focusedNodeId = ref('')
const inspection = ref<LineageInspection | null>(null)
const graphCanvasRef = ref<InstanceType<typeof LineageFlowCanvas> | null>(null)
const flowEnabled = ref(true)
const viewportWidth = ref(typeof window === 'undefined' ? 1280 : window.innerWidth)
const activeQuery = ref<LineageMapQuery>({ mode: 'full', scope: 'global', depth: 2 })

const searchOptions = computed(() => buildLineageSearchOptions(lineageMap.value.nodes))
const nodeLookup = computed(() => new Map(lineageMap.value.nodes.map((node) => [node.id, node])))
const edgeLookup = computed(() => new Map(lineageMap.value.edges.map((edge) => [edge.id, edge])))
const mapTitle = computed(() => (activeQuery.value.mode === 'neighborhood' ? '局部血缘' : '全租户血缘'))
const inspectionTitle = computed(() => {
  if (!inspection.value) return ''
  return inspection.value.type === 'node' ? inspection.value.node.fullName : inspection.value.edge.jobName
})
const selectedIncoming = computed(() => {
  if (inspection.value?.type !== 'node') return []
  return lineageMap.value.edges.filter((edge) => edge.target === inspection.value?.id)
})
const selectedOutgoing = computed(() => {
  if (inspection.value?.type !== 'node') return []
  return lineageMap.value.edges.filter((edge) => edge.source === inspection.value?.id)
})
const flowTopInset = computed(() => {
  if (viewportWidth.value <= 720) return 244
  if (viewportWidth.value <= 1180) return 146
  return 104
})

onMounted(() => {
  window.addEventListener('resize', handleViewportResize, { passive: true })
  void loadLineage()
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleViewportResize)
})

function handleViewportResize() {
  viewportWidth.value = window.innerWidth
}

async function loadLineage(query: LineageMapQuery = activeQuery.value) {
  loading.value = true
  notice.value = ''
  try {
    const nextQuery: LineageMapQuery = {
      mode: query.mode ?? 'full',
      scope: query.scope ?? 'global',
      depth: query.depth ?? 2,
      nodeId: query.nodeId,
      q: query.q
    }
    activeQuery.value = nextQuery
    lineageMap.value = await api.getLineageMap({ ...nextQuery, refresh: query.refresh })
    if (selectedNodeId.value && !lineageMap.value.nodes.some((node) => node.id === selectedNodeId.value)) {
      selectedNodeId.value = undefined
      focusedNodeId.value = ''
      inspection.value = null
    }
  } catch (error) {
    notice.value = error instanceof Error ? error.message : '血缘地图加载失败'
  } finally {
    loading.value = false
  }
}

async function refreshLineage() {
  await loadLineage({ ...activeQuery.value, refresh: true })
}

function handleNodeSelect(value: string | number | undefined) {
  const nextValue = value == null ? '' : String(value)
  selectedNodeId.value = nextValue || undefined
  focusedNodeId.value = nextValue
  inspection.value = nextValue ? nodeInspection(nextValue) : null
}

async function handleKeywordSearch(value: string) {
  notice.value = ''
  const cleanValue = value.trim()
  if (!cleanValue) {
    await loadLineage({ mode: 'full', scope: 'global', depth: 2 })
    return
  }
  const matched = matchLineageNode(lineageMap.value.nodes, cleanValue)
  if (!matched) {
    notice.value = '没有匹配到对应表'
    return
  }

  selectedNodeId.value = matched.id
  focusedNodeId.value = matched.id
  inspection.value = nodeInspection(matched.id)
}

async function fitGraph() {
  focusedNodeId.value = ''
  selectedNodeId.value = undefined
  inspection.value = null
  if (activeQuery.value.mode === 'neighborhood') {
    keyword.value = ''
    await loadLineage({ mode: 'full', scope: 'global', depth: 2 })
  }
  void graphCanvasRef.value?.fitView()
}

function handleInspect(payload: LineageInspection | null) {
  inspection.value = payload
  if (payload?.type === 'node') {
    selectedNodeId.value = payload.id
    focusedNodeId.value = payload.id
  }
}

function nodeInspection(id: string): LineageInspection | null {
  const node = nodeLookup.value.get(id)
  return node ? { type: 'node', id, node } : null
}

function inspectEdge(id: string) {
  const edge = edgeLookup.value.get(id)
  if (!edge) return
  inspection.value = { type: 'edge', id, edge }
}

function tableName(id: string) {
  return nodeLookup.value.get(id)?.fullName ?? id
}

function tenantLabel(edge: LineageEdge) {
  return edge.tenantName || edge.tenantCode || edge.tenantId || '未标记空间'
}

function statusText(status: string) {
  if (status === 'failed') return '失败'
  if (status === 'impacted') return '受影响'
  return '正常'
}

function lineageTypeText(type?: string) {
  if (type === 'ingest') return '外部入湖'
  if (type === 'model') return '湖仓建模'
  if (type === 'export') return '湖仓出湖'
  if (type === 'external') return '外部直连'
  return '未知'
}
</script>
