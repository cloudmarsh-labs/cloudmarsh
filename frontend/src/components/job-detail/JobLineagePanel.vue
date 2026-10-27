<template>
  <section class="job-lineage-panel">
    <header class="job-observe-head">
      <div class="job-observe-title">
        <h3>血缘</h3>
        <span class="job-observe-sub">当前任务源表与目标表的上下游</span>
      </div>
      <div class="job-observe-actions">
        <a-select
          v-model:value="depth"
          class="job-lineage-depth"
          size="small"
          :options="depthOptions"
          @change="rebuildFocusedMap"
        />
        <a-button size="small" @click="refresh">刷新</a-button>
        <a-button size="small" @click="openGlobal">全局血缘</a-button>
      </div>
    </header>

    <p class="job-observe-meta">
      <span v-if="focusedMap">
        <span class="job-observe-meta-label">表</span>
        <b>{{ focusedMap.stats.nodeCount }}</b>
      </span>
      <span v-if="focusedMap">
        <span class="job-observe-meta-label">依赖</span>
        <b>{{ focusedMap.stats.edgeCount }}</b>
      </span>
      <span v-if="focusedMap && focusedMap.stats.failedEdgeCount">
        <span class="job-observe-meta-label">失败链路</span>
        <b>{{ focusedMap.stats.failedEdgeCount }}</b>
      </span>
    </p>

    <div v-if="error" class="job-lineage-error">{{ error }}</div>
    <div v-else-if="loading" class="job-lineage-loading">
      <a-spin size="small" />
      <span>正在加载血缘...</span>
    </div>

    <template v-else-if="focusedMap && focusedMap.nodes.length">
      <div class="job-lineage-summary">
        <div>
          <span>上游任务</span>
          <strong>{{ upstreamEdges.length }}</strong>
        </div>
        <div>
          <span>下游任务</span>
          <strong>{{ downstreamEdges.length }}</strong>
        </div>
        <div>
          <span>失败链路</span>
          <strong>{{ focusedMap.stats.failedEdgeCount }}</strong>
        </div>
      </div>

      <div ref="graphWrapRef" class="job-lineage-graph" :style="{ height: `${graphHeight}px` }">
        <LineageGraphCanvas ref="graphRef" :map="focusedMap" :focus-node-id="focusNodeId" :auto-focus="false" @inspect="handleInspect" />
      </div>


      <div v-if="upstreamEdges.length || downstreamEdges.length" class="job-lineage-lists">
        <section v-if="upstreamEdges.length">
          <h4>上游任务</h4>
          <button
            v-for="edge in upstreamEdges"
            :key="`up-${edge.id}`"
            type="button"
            class="job-lineage-task"
            @click="focusEdge(edge)"
          >
            <span>{{ edge.jobName }}</span>
            <em :class="`is-${edge.status}`">{{ edgeStatusLabel(edge) }}</em>
          </button>
        </section>
        <section v-if="downstreamEdges.length">
          <h4>下游任务</h4>
          <button
            v-for="edge in downstreamEdges"
            :key="`down-${edge.id}`"
            type="button"
            class="job-lineage-task"
            @click="focusEdge(edge)"
          >
            <span>{{ edge.jobName }}</span>
            <em :class="`is-${edge.status}`">{{ edgeStatusLabel(edge) }}</em>
          </button>
        </section>
      </div>
    </template>

    <div v-else class="job-empty">
      <strong>暂无血缘关系</strong>
      <p>当前任务还没有可展示的源表/目标表依赖。</p>
    </div>

    <a-drawer
      class="job-lineage-detail-drawer"
      :open="Boolean(inspection)"
      placement="right"
      :width="380"
      title="血缘明细"
      @close="inspection = null"
    >
      <template v-if="inspection">
        <template v-if="inspection.type === 'node'">
          <div class="job-lineage-detail-name">{{ inspection.node.fullName }}</div>
          <div class="job-lineage-detail-meta">
            <a-tag>{{ inspection.node.kind === 'lakehouse' ? '湖仓表' : '外部表' }}</a-tag>
            <a-tag :color="inspection.node.status === 'failed' ? 'error' : inspection.node.status === 'impacted' ? 'warning' : 'success'">
              {{ nodeStatusLabel(inspection.node.status) }}
            </a-tag>
          </div>
          <div class="job-lineage-detail-facts">
            <div><span>上游</span><strong>{{ inspection.node.upstream }}</strong></div>
            <div><span>下游</span><strong>{{ inspection.node.downstream }}</strong></div>
          </div>

          <section v-if="inspectionIncoming.length" class="job-lineage-detail-section">
            <h4>上游任务</h4>
            <button
              v-for="edge in inspectionIncoming"
              :key="`drawer-up-${edge.id}`"
              type="button"
              class="job-lineage-task"
              @click="focusEdge(edge)"
            >
              <span>{{ edge.jobName }}</span>
              <em :class="`is-${edge.status}`">{{ edgeStatusLabel(edge) }}</em>
            </button>
          </section>

          <section v-if="inspectionOutgoing.length" class="job-lineage-detail-section">
            <h4>下游任务</h4>
            <button
              v-for="edge in inspectionOutgoing"
              :key="`drawer-down-${edge.id}`"
              type="button"
              class="job-lineage-task"
              @click="focusEdge(edge)"
            >
              <span>{{ edge.jobName }}</span>
              <em :class="`is-${edge.status}`">{{ edgeStatusLabel(edge) }}</em>
            </button>
          </section>
        </template>
        <template v-else>
          <div class="job-lineage-detail-name">{{ inspection.edge.jobName }}</div>
          <div class="job-lineage-detail-meta">
            <a-tag :color="inspection.edge.status === 'failed' ? 'error' : inspection.edge.status === 'impacted' ? 'warning' : 'success'">
              {{ edgeStatusLabel(inspection.edge) }}
            </a-tag>
            <a-tag>{{ inspection.edge.lineageType }}</a-tag>
          </div>
          <div class="job-lineage-detail-section">
            <h4>来源</h4>
            <div class="job-lineage-detail-path">{{ lineageNodeName(inspection.edge.source) }}</div>
            <h4>目标</h4>
            <div class="job-lineage-detail-path">{{ lineageNodeName(inspection.edge.target) }}</div>
          </div>
          <div v-if="inspection.edge.errorSummary" class="job-lineage-detail-error">
            {{ inspection.edge.errorSummary }}
          </div>
        </template>
      </template>
    </a-drawer>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import { api } from '../../api/client'
import LineageGraphCanvas from '../LineageGraphCanvas.vue'
import type { SyncJob } from '../../types/domain'
import type { LineageEdge, LineageMap, LineageNode } from '../../types/lineage'
import '../../styles/lineage-map.css'

type LineageInspection =
  | { type: 'node'; id: string; node: LineageNode }
  | { type: 'edge'; id: string; edge: LineageEdge }

const props = defineProps<{
  job: SyncJob
}>()

const router = useRouter()
const depth = ref(2)
const loading = ref(false)
const error = ref('')
const fullMap = ref<LineageMap | null>(null)
const focusedMap = ref<LineageMap | null>(null)
const focusNodeId = ref('')
const graphRef = ref<InstanceType<typeof LineageGraphCanvas> | null>(null)
const graphWrapRef = ref<HTMLElement | null>(null)
const graphHeight = ref(620)
let fitTimer: number | undefined
const inspection = ref<LineageInspection | null>(null)

const depthOptions = [
  { label: '1 层', value: 1 },
  { label: '2 层', value: 2 },
  { label: '3 层', value: 3 }
]

const taskEdges = computed(() =>
  (fullMap.value?.edges ?? []).filter((edge) => edge.jobId === props.job.id)
)

const taskSourceIds = computed(() => new Set(taskEdges.value.map((edge) => edge.source)))
const taskTargetIds = computed(() => new Set(taskEdges.value.map((edge) => edge.target)))

const upstreamEdges = computed(() =>
  uniqueEdges(
    (fullMap.value?.edges ?? []).filter(
      (edge) => edge.jobId !== props.job.id && taskSourceIds.value.has(edge.target)
    )
  )
)

const downstreamEdges = computed(() =>
  uniqueEdges(
    (fullMap.value?.edges ?? []).filter(
      (edge) => edge.jobId !== props.job.id && taskTargetIds.value.has(edge.source)
    )
  )
)

async function loadLineage(force = false) {
  loading.value = true
  error.value = ''
  inspection.value = null
  try {
    const map = await api.getLineageMap({ mode: 'full', scope: 'current', refresh: force })
    fullMap.value = map
    rebuildFocusedMap()
  } catch (err) {
    error.value = err instanceof Error ? err.message : '血缘加载失败'
    fullMap.value = null
    focusedMap.value = null
  } finally {
    loading.value = false
  }
}

function rebuildFocusedMap() {
  const map = fullMap.value
  if (!map) {
    focusedMap.value = null
    return
  }
  const edges = taskEdges.value
  if (!edges.length) {
    focusedMap.value = { nodes: [], edges: [], stats: emptyStats() }
    focusNodeId.value = ''
    return
  }

  const anchorIds = new Set<string>()
  for (const edge of edges) {
    anchorIds.add(edge.source)
    anchorIds.add(edge.target)
  }
  focusNodeId.value = edges[0]?.target ?? ''

  const nodeIds = new Set(anchorIds)
  const edgeIds = new Set<string>()
  let frontier = new Set(anchorIds)

  for (let level = 0; level < depth.value; level += 1) {
    const next = new Set<string>()
    for (const edge of map.edges) {
      if (!frontier.has(edge.source) && !frontier.has(edge.target)) {
        continue
      }
      edgeIds.add(edge.id)
      for (const nodeId of [edge.source, edge.target]) {
        if (!nodeIds.has(nodeId)) {
          nodeIds.add(nodeId)
          next.add(nodeId)
        }
      }
    }
    frontier = next
    if (!frontier.size) break
  }

  const includeEdgeIds = new Set(edgeIds)
  for (const edge of edges) {
    includeEdgeIds.add(edge.id)
  }

  const focusEdges = map.edges.filter((edge) => includeEdgeIds.has(edge.id))
  const focusNodes = map.nodes.filter((node) => nodeIds.has(node.id))
  focusedMap.value = {
    nodes: focusNodes,
    edges: focusEdges,
    stats: {
      nodeCount: focusNodes.length,
      edgeCount: focusEdges.length,
      failedEdgeCount: focusEdges.filter((edge) => edge.status === 'failed').length,
      impactedEdgeCount: focusEdges.filter((edge) => edge.status === 'impacted').length,
      tenantCount: new Set(focusEdges.map((edge) => edge.tenantId).filter(Boolean)).size
    }
  }
}

function uniqueEdges(edges: LineageEdge[]) {
  const seen = new Set<string>()
  return edges.filter((edge) => {
    if (seen.has(edge.id)) return false
    seen.add(edge.id)
    return true
  })
}

function emptyStats() {
  return {
    nodeCount: 0,
    edgeCount: 0,
    failedEdgeCount: 0,
    impactedEdgeCount: 0,
    tenantCount: 0
  }
}

function edgeStatusLabel(edge: LineageEdge) {
  if (edge.status === 'failed' || edge.lastRunStatus === 'failed') return '失败'
  if (edge.status === 'impacted') return '受影响'
  return '正常'
}

function handleInspect(payload: LineageInspection | null) {
  inspection.value = payload
}

const inspectionIncoming = computed(() => {
  if (inspection.value?.type !== 'node') return []
  return (fullMap.value?.edges ?? []).filter((edge) => edge.target === inspection.value?.id)
})

const inspectionOutgoing = computed(() => {
  if (inspection.value?.type !== 'node') return []
  return (fullMap.value?.edges ?? []).filter((edge) => edge.source === inspection.value?.id)
})

function lineageNodeName(nodeID: string) {
  return fullMap.value?.nodes.find((node) => node.id === nodeID)?.fullName ?? nodeID
}

function nodeStatusLabel(status: string) {
  if (status === 'failed') return '失败'
  if (status === 'impacted') return '受影响'
  return '正常'
}

function focusEdge(edge: LineageEdge) {
  focusNodeId.value = edge.target
  inspection.value = { type: 'edge', id: edge.id, edge }
}

function refresh() {
  void loadLineage(true)
}

function openGlobal() {
  void router.push('/lineage')
}

async function fitGraphSoon() {
  await nextTick()
  window.clearTimeout(fitTimer)
  fitTimer = window.setTimeout(() => {
    void graphRef.value?.fitView()
  }, 180)
}

async function recalcGraphHeight() {
  await nextTick()
  const element = graphWrapRef.value
  if (!element) return
  const top = element.getBoundingClientRect().top
  const available = Math.max(360, window.innerHeight - top - 24)
  graphHeight.value = Math.min(available, 920)
  void fitGraphSoon()
}

watch(
  () => props.job.id,
  () => {
    void loadLineage()
  }
)

watch(focusedMap, () => {
  void fitGraphSoon()
})

onMounted(async () => {
  void loadLineage()
  await nextTick()
  void recalcGraphHeight()
  window.addEventListener('resize', recalcGraphHeight)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', recalcGraphHeight)
  window.clearTimeout(fitTimer)
})
</script>
