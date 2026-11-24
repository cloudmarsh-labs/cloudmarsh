<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Tag, message } from 'ant-design-vue';

import {
  api,
  type LineageEdge,
  type LineageMap,
  type LineageNode,
} from '#/lakehouse-api';
import LineageCanvas from '#/components/LineageCanvas.vue';

const emptyMap: LineageMap = {
  edges: [],
  nodes: [],
  stats: {
    edgeCount: 0,
    failedEdgeCount: 0,
    impactedEdgeCount: 0,
    nodeCount: 0,
    tenantCount: 0,
  },
};

const loading = ref(false);
const error = ref('');
const keyword = ref('');
const activeQuery = ref<'full' | 'neighborhood'>('full');
const lineageMap = ref<LineageMap>(emptyMap);
const selectedNode = ref<LineageNode | null>(null);
const selectedEdge = ref<LineageEdge | null>(null);

const filteredNodes = computed(() => {
  const query = keyword.value.trim().toLowerCase();
  if (!query) return lineageMap.value.nodes;
  return lineageMap.value.nodes.filter((node) =>
    `${node.fullName} ${node.searchText}`.toLowerCase().includes(query),
  );
});

const filteredEdges = computed(() => {
  const ids = new Set(filteredNodes.value.map((node) => node.id));
  return lineageMap.value.edges.filter(
    (edge) => ids.has(edge.source) && ids.has(edge.target),
  );
});

const selectedIncoming = computed(() =>
  selectedNode.value
    ? lineageMap.value.edges.filter(
        (edge) => edge.target === selectedNode.value?.id,
      )
    : [],
);

const selectedOutgoing = computed(() =>
  selectedNode.value
    ? lineageMap.value.edges.filter(
        (edge) => edge.source === selectedNode.value?.id,
      )
    : [],
);

async function loadLineage(refresh = false) {
  loading.value = true;
  error.value = '';
  selectedNode.value = null;
  selectedEdge.value = null;
  try {
    lineageMap.value = await api.getLineageMap({
      depth: 2,
      mode: activeQuery.value,
      refresh,
      // Keep the graph scoped to the selected tenant. Global scope includes every tenant
      // for platform admins and can surface another tenant's demo/test jobs.
      scope: 'current',
    });
  } catch (cause) {
    lineageMap.value = emptyMap;
    error.value = cause instanceof Error ? cause.message : '血缘地图加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function nodeName(id: string) {
  return lineageMap.value.nodes.find((node) => node.id === id)?.fullName ?? id;
}

function inspectNode(node: LineageNode) {
  selectedNode.value = node;
  selectedEdge.value = null;
}

function inspectEdge(edge: LineageEdge) {
  selectedEdge.value = edge;
  selectedNode.value = null;
}

function statusLabel(status: LineageNode['status'] | LineageEdge['status']) {
  return { failed: '失败', impacted: '受影响', normal: '正常' }[status] ?? status;
}

function statusColor(status: LineageNode['status'] | LineageEdge['status']) {
  return { failed: 'red', impacted: 'orange', normal: 'green' }[status] ?? 'default';
}

onMounted(() => loadLineage());
</script>

<template>
  <Page title="血缘地图">
    <template #extra>
      <Button :loading="loading" @click="loadLineage(true)">刷新</Button>
    </template>

    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-3">
        <a-input-search
          v-model:value="keyword"
          allow-clear
          placeholder="搜索表名或库名"
          style="width: 280px"
        />
        <a-radio-group
          v-model:value="activeQuery"
          button-style="solid"
          @change="() => loadLineage()"
        >
          <a-radio-button value="full">全局血缘</a-radio-button>
          <a-radio-button value="neighborhood">局部血缘</a-radio-button>
        </a-radio-group>
      </div>
      <span class="text-xs text-muted-foreground">
        当前租户 {{ lineageMap.stats.nodeCount }} 表 · {{ lineageMap.stats.edgeCount }} 条依赖
      </span>
    </div>

    <a-alert v-if="error" class="mb-4" :message="error" show-icon type="error" />

    <div class="mb-5 grid grid-cols-2 gap-4 md:grid-cols-5">
      <Card><div class="text-xs text-muted-foreground">表节点</div><div class="mt-2 text-2xl font-semibold">{{ lineageMap.stats.nodeCount }}</div></Card>
      <Card><div class="text-xs text-muted-foreground">依赖链路</div><div class="mt-2 text-2xl font-semibold">{{ lineageMap.stats.edgeCount }}</div></Card>
      <Card><div class="text-xs text-muted-foreground">失败链路</div><div class="mt-2 text-2xl font-semibold text-red-500">{{ lineageMap.stats.failedEdgeCount }}</div></Card>
      <Card><div class="text-xs text-muted-foreground">受影响链路</div><div class="mt-2 text-2xl font-semibold text-amber-500">{{ lineageMap.stats.impactedEdgeCount }}</div></Card>
      <Card><div class="text-xs text-muted-foreground">租户数</div><div class="mt-2 text-2xl font-semibold">{{ lineageMap.stats.tenantCount }}</div></Card>
    </div>

    <div class="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_340px]">
      <Card :bordered="false" title="依赖关系">
        <div v-if="loading" class="py-20 text-center text-muted-foreground">血缘地图加载中...</div>
        <div v-else-if="!filteredNodes.length" class="py-20 text-center text-muted-foreground">暂无匹配的血缘节点</div>
        <template v-else>
          <LineageCanvas
            :edges="filteredEdges"
            :nodes="filteredNodes"
            :selected-id="selectedNode?.id ?? ''"
            @edge-click="inspectEdge"
            @node-click="inspectNode"
          />
          <div v-if="filteredEdges.length" class="mt-4">
            <div class="mb-2 font-medium">依赖链路</div>
            <div class="max-h-56 space-y-2 overflow-auto">
              <button
                v-for="edge in filteredEdges"
                :key="edge.id"
                class="flex w-full items-center justify-between rounded border bg-background px-3 py-2 text-left text-sm hover:border-primary"
                type="button"
                @click="inspectEdge(edge)"
              >
                <span class="min-w-0 truncate">
                  {{ edge.jobName || edge.label }}
                  <span class="text-muted-foreground"> · {{ nodeName(edge.source) }} → {{ nodeName(edge.target) }}</span>
                </span>
                <Tag :color="statusColor(edge.status)">{{ statusLabel(edge.status) }}</Tag>
              </button>
            </div>
          </div>
        </template>
      </Card>

      <Card :bordered="false" title="详情">
        <template v-if="selectedNode">
          <div class="space-y-3">
            <div><div class="text-xs text-muted-foreground">表名</div><div class="mt-1 font-medium">{{ selectedNode.fullName }}</div></div>
            <div><div class="text-xs text-muted-foreground">类型</div><div class="mt-1">{{ selectedNode.kind === 'external' ? '外部数据源' : '湖仓表' }}</div></div>
            <div><div class="text-xs text-muted-foreground">状态</div><Tag :color="statusColor(selectedNode.status)">{{ statusLabel(selectedNode.status) }}</Tag></div>
            <div>
              <div class="text-xs text-muted-foreground">上游任务</div>
              <div class="mt-1 space-y-1">
                <button v-for="edge in selectedIncoming" :key="edge.id" class="block w-full truncate rounded bg-muted px-2 py-1 text-left text-xs" type="button" @click="inspectEdge(edge)">{{ edge.jobName || edge.label }}</button>
                <span v-if="!selectedIncoming.length" class="text-xs text-muted-foreground">暂无</span>
              </div>
            </div>
            <div>
              <div class="text-xs text-muted-foreground">下游任务</div>
              <div class="mt-1 space-y-1">
                <button v-for="edge in selectedOutgoing" :key="edge.id" class="block w-full truncate rounded bg-muted px-2 py-1 text-left text-xs" type="button" @click="inspectEdge(edge)">{{ edge.jobName || edge.label }}</button>
                <span v-if="!selectedOutgoing.length" class="text-xs text-muted-foreground">暂无</span>
              </div>
            </div>
          </div>
        </template>
        <template v-else-if="selectedEdge">
          <div class="space-y-3">
            <div><div class="text-xs text-muted-foreground">任务</div><div class="mt-1 font-medium">{{ selectedEdge.jobName || selectedEdge.label }}</div></div>
            <div><div class="text-xs text-muted-foreground">源表</div><div class="mt-1 break-all text-sm">{{ nodeName(selectedEdge.source) }}</div></div>
            <div><div class="text-xs text-muted-foreground">目标表</div><div class="mt-1 break-all text-sm">{{ nodeName(selectedEdge.target) }}</div></div>
            <div><div class="text-xs text-muted-foreground">状态</div><Tag :color="statusColor(selectedEdge.status)">{{ statusLabel(selectedEdge.status) }}</Tag></div>
            <div v-if="selectedEdge.errorSummary"><div class="text-xs text-muted-foreground">错误摘要</div><div class="mt-1 text-xs text-red-500">{{ selectedEdge.errorSummary }}</div></div>
          </div>
        </template>
        <div v-else class="py-16 text-center text-sm text-muted-foreground">点击节点或链路查看详情。</div>
      </Card>
    </div>
  </Page>
</template>
