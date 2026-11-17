<script lang="ts" setup>
import type { LineageEdge, LineageNode } from '#/lakehouse-api';

import { computed, ref, watch } from 'vue';

import { Button, Tag } from 'ant-design-vue';
import { MinusOutlined, PlusOutlined } from '@ant-design/icons-vue';

const props = withDefaults(
  defineProps<{
    edges: LineageEdge[];
    height?: string;
    nodes: LineageNode[];
    selectedId?: string;
  }>(),
  { height: '560px', selectedId: '' },
);

const emit = defineEmits<{
  edgeClick: [edge: LineageEdge];
  nodeClick: [node: LineageNode];
}>();

const scale = ref(1);
const offsets = ref<Record<string, { x: number; y: number }>>({});
const dragState = ref<null | {
  baseX: number;
  baseY: number;
  id: string;
  node: LineageNode;
  startX: number;
  startY: number;
}>(null);
let dragged = false;
const NODE_WIDTH = 200;
const NODE_HEIGHT = 60;
const COLUMN_WIDTH = 232;
const ROW_HEIGHT = 88;
const PADDING = 32;

const layout = computed(() => {
  const nodes = props.nodes;
  const edges = props.edges;
  const depth = new Map<string, number>();
  for (const node of nodes) depth.set(node.id, 0);

  for (let round = 0; round < nodes.length; round++) {
    let changed = false;
    for (const edge of edges) {
      if (!depth.has(edge.source) || !depth.has(edge.target)) continue;
      const next = (depth.get(edge.source) ?? 0) + 1;
      if ((depth.get(edge.target) ?? 0) < next) {
        depth.set(edge.target, next);
        changed = true;
      }
    }
    if (!changed) break;
  }

  const columns = new Map<number, LineageNode[]>();
  for (const node of nodes) {
    const column = depth.get(node.id) ?? 0;
    const list = columns.get(column) ?? [];
    list.push(node);
    columns.set(column, list);
  }

  const positions = new Map<string, { x: number; y: number }>();
  let maxRows = 1;
  let maxColumn = 0;
  for (const [column, list] of columns) {
    maxColumn = Math.max(maxColumn, column);
    maxRows = Math.max(maxRows, list.length);
    list.forEach((node, index) => {
      positions.set(node.id, {
        x: PADDING + column * COLUMN_WIDTH,
        y: PADDING + index * ROW_HEIGHT,
      });
    });
  }

  const width = PADDING * 2 + (maxColumn + 1) * COLUMN_WIDTH - (COLUMN_WIDTH - NODE_WIDTH);
  const height = PADDING * 2 + maxRows * ROW_HEIGHT - (ROW_HEIGHT - NODE_HEIGHT);

  return {
    height: Math.max(height, 220),
    positions,
    width: Math.max(width, 640),
  };
});

function positionOf(id: string) {
  const base = layout.value.positions.get(id) ?? { x: 0, y: 0 };
  const offset = offsets.value[id] ?? { x: 0, y: 0 };
  return { x: base.x + offset.x, y: base.y + offset.y };
}

function startNodeDrag(event: PointerEvent, node: LineageNode) {
  if (event.button !== 0) return;
  const position = positionOf(node.id);
  dragState.value = {
    baseX: position.x,
    baseY: position.y,
    id: node.id,
    node,
    startX: event.clientX,
    startY: event.clientY,
  };
  dragged = false;
  event.preventDefault();
}

function handlePointerMove(event: PointerEvent) {
  const state = dragState.value;
  if (!state) return;
  const dx = (event.clientX - state.startX) / scale.value;
  const dy = (event.clientY - state.startY) / scale.value;
  if (Math.abs(dx) > 3 || Math.abs(dy) > 3) dragged = true;
  const base = layout.value.positions.get(state.id) ?? { x: 0, y: 0 };
  offsets.value[state.id] = {
    x: state.baseX + dx - base.x,
    y: state.baseY + dy - base.y,
  };
}

function endNodeDrag() {
  if (dragState.value && !dragged) {
    emit('nodeClick', dragState.value.node);
  }
  dragState.value = null;
}

const viewportHeight = computed(() => {
  const max = Number.parseInt(props.height, 10) || 560;
  return `${Math.min(max, layout.value.height + 24)}px`;
});

function edgePath(edge: LineageEdge) {
  const source = positionOf(edge.source);
  const target = positionOf(edge.target);
  if (!source || !target) return '';
  const x1 = source.x + NODE_WIDTH;
  const y1 = source.y + NODE_HEIGHT / 2;
  const x2 = target.x;
  const y2 = target.y + NODE_HEIGHT / 2;
  const control = Math.max(48, (x2 - x1) / 2);
  return `M ${x1} ${y1} C ${x1 + control} ${y1}, ${x2 - control} ${y2}, ${x2} ${y2}`;
}

function nodeTone(node: LineageNode) {
  if (node.status === 'failed') return 'border-l-red-500';
  if (node.status === 'impacted') return 'border-l-amber-500';
  return 'border-l-emerald-500';
}

function statusLabel(status: LineageNode['status']) {
  return { failed: '失败', impacted: '受影响', normal: '正常' }[status] ?? status;
}

function statusColor(status: LineageNode['status']) {
  return { failed: 'red', impacted: 'orange', normal: 'green' }[status] ?? 'default';
}

function edgeTone(edge: LineageEdge) {
  if (edge.status === 'failed') return 'stroke-red-500/80';
  if (edge.status === 'impacted') return 'stroke-amber-500/80';
  return 'stroke-slate-400/50';
}

function zoom(delta: number) {
  scale.value = Math.min(1.6, Math.max(0.5, Number((scale.value + delta).toFixed(2))));
}

function resetZoom() {
  scale.value = 1;
}

watch(
  () => props.nodes,
  () => {
    offsets.value = {};
  },
);
</script>

<template>
  <div
    class="relative overflow-hidden rounded-lg border border-border bg-muted/20"
    @pointerleave="endNodeDrag"
    @pointermove="handlePointerMove"
    @pointerup="endNodeDrag"
  >
    <div class="flex items-center justify-between border-b border-border px-3 py-1.5">
      <span class="text-xs text-muted-foreground">血缘画布</span>
      <div class="flex items-center gap-1">
        <Button size="small" type="text" @click="zoom(-0.1)"><MinusOutlined /></Button>
        <span class="w-10 text-center text-xs">{{ Math.round(scale * 100) }}%</span>
        <Button size="small" type="text" @click="zoom(0.1)"><PlusOutlined /></Button>
        <Button size="small" type="text" @click="resetZoom">重置</Button>
      </div>
    </div>

    <div class="overflow-auto" :style="{ height: viewportHeight }">
      <div
        :style="{
          height: `${layout.height * scale}px`,
          width: `${layout.width * scale}px`,
        }"
      >
        <div
          class="relative"
          :style="{
            height: `${layout.height}px`,
            transform: `scale(${scale})`,
            transformOrigin: 'top left',
            width: `${layout.width}px`,
          }"
        >
          <svg
            class="pointer-events-none absolute inset-0 h-full w-full"
            :viewBox="`0 0 ${layout.width} ${layout.height}`"
          >
            <defs>
              <marker
                id="lineage-arrow"
                markerHeight="8"
                markerWidth="8"
                orient="auto"
                refX="7"
                refY="3"
              >
                <path d="M0,0 L0,6 L8,3 z" fill="currentColor" />
              </marker>
            </defs>
            <path
              v-for="edge in edges"
              :key="edge.id"
              :class="edgeTone(edge)"
              :d="edgePath(edge)"
              class="pointer-events-auto cursor-pointer fill-none"
              marker-end="url(#lineage-arrow)"
              stroke-width="1.6"
              @click="emit('edgeClick', edge)"
            />
          </svg>

          <button
            v-for="node in nodes"
            :key="node.id"
            class="absolute flex w-[200px] cursor-pointer flex-col rounded-lg border border-border border-l-4 bg-card px-3 py-2 text-left shadow-sm transition-shadow hover:shadow-md"
            :class="[
              nodeTone(node),
              selectedId === node.id ? 'ring-2 ring-primary' : '',
            ]"
            :style="{
              left: `${positionOf(node.id).x}px`,
              top: `${positionOf(node.id).y}px`,
              touchAction: 'none',
            }"
            type="button"
            @pointerdown.stop="startNodeDrag($event, node)"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="truncate text-sm font-medium" :title="node.fullName">
                {{ node.label || node.table }}
              </span>
              <Tag :color="statusColor(node.status)">{{ statusLabel(node.status) }}</Tag>
            </div>
            <div class="mt-1 truncate text-xs text-muted-foreground">
              {{ node.database }}.{{ node.table }}
            </div>
            <div class="mt-1 flex justify-between text-xs text-muted-foreground">
              <span>上游 {{ node.upstream }}</span>
              <span>下游 {{ node.downstream }}</span>
            </div>
          </button>

          <div
            v-if="!nodes.length"
            class="flex h-full items-center justify-center text-sm text-muted-foreground"
          >
            暂无血缘节点
          </div>
        </div>
      </div>
    </div>

    <div class="flex items-center gap-4 border-t border-border px-3 py-2 text-xs text-muted-foreground">
      <span class="flex items-center gap-1"><i class="h-2 w-2 rounded-full bg-emerald-500" />正常</span>
      <span class="flex items-center gap-1"><i class="h-2 w-2 rounded-full bg-red-500" />失败</span>
      <span class="flex items-center gap-1"><i class="h-2 w-2 rounded-full bg-amber-500" />受影响</span>
      <span class="ml-auto">点击节点或连线查看详情</span>
    </div>
  </div>
</template>
