<script lang="ts" setup>
import { computed, ref, watch } from 'vue';

import {
  ARCH_NODES,
  ARCH_NODE_BY_ID,
  ARCH_STAGES,
  downstreamOf,
  stageOfNode,
  upstreamOf,
} from './architecture-model';
import type { ArchHandle } from './architecture-scene';

defineOptions({ name: 'ArchitectureModel' });

const props = withDefaults(
  defineProps<{
    dark?: boolean;
  }>(),
  { dark: false },
);

const host = ref<HTMLDivElement>();
const fallback = ref(false);
const fallbackReason = ref('');
const selectedId = ref<string | null>(null);
const hovered = ref<{ id: string; x: number; y: number } | null>(null);
const dragging = ref(false);
let handle: ArchHandle | undefined;

const selectedNode = computed(() =>
  selectedId.value ? ARCH_NODE_BY_ID.get(selectedId.value) ?? null : null,
);
const selectedStage = computed(() =>
  selectedNode.value ? stageOfNode(selectedNode.value.id) ?? null : null,
);
const selectedUpstream = computed(() =>
  selectedNode.value ? upstreamOf(selectedNode.value.id) : [],
);
const selectedDownstream = computed(() =>
  selectedNode.value ? downstreamOf(selectedNode.value.id) : [],
);
const hoveredNode = computed(() =>
  hovered.value ? ARCH_NODE_BY_ID.get(hovered.value.id) ?? null : null,
);
const hoveredStage = computed(() =>
  hoveredNode.value ? stageOfNode(hoveredNode.value.id) ?? null : null,
);
const hoverStyle = computed(() => {
  if (!hovered.value) return {};
  return {
    left: `${hovered.value.x}px`,
    top: `${Math.max(hovered.value.y - 16, 48)}px`,
  };
});

function nodesOfStage(stageId: string) {
  return ARCH_NODES.filter((node) => node.stage === stageId);
}

function onSelect(nodeId: string | null) {
  selectedId.value = nodeId;
  if (!nodeId) hovered.value = null;
}

function onHover(nodeId: string | null, clientX: number, clientY: number) {
  if (!nodeId || !host.value) {
    hovered.value = null;
    return;
  }
  const rect = host.value.getBoundingClientRect();
  if (!rect.width || !rect.height) return;
  const padding = 96;
  hovered.value = {
    id: nodeId,
    x: Math.min(Math.max(clientX - rect.left, padding), rect.width - padding),
    y: Math.max(clientY - rect.top, 0),
  };
}

function selectRelated(nodeId: string) {
  selectedId.value = nodeId;
  handle?.setSelected(nodeId);
}

function clearSelection() {
  selectedId.value = null;
  handle?.setSelected(null);
}

function resetView() {
  handle?.resetView();
}

function zoomIn() {
  handle?.zoomBy(0.84);
}

function zoomOut() {
  handle?.zoomBy(1.19);
}

function markFallback(reason: string) {
  if (handle) {
    handle.dispose();
    handle = undefined;
  }
  fallbackReason.value = reason;
  fallback.value = true;
  hovered.value = null;
}

watch(host, (element, _, onCleanup) => {
  if (!element) return;
  element.dataset.colorScheme = props.dark ? 'dark' : 'light';
  fallback.value = false;
  fallbackReason.value = '';
  let active = true;
  onCleanup(() => {
    active = false;
    handle?.dispose();
    handle = undefined;
  });

  void (async () => {
    try {
      const [THREE, scene] = await Promise.all([
        import('three'),
        import('./architecture-scene'),
      ]);
      if (!active) return;
      handle = scene.renderArchitecture(THREE, element, {
        onError: () => {
          if (active) markFallback('WebGL 上下文丢失');
        },
        onHover,
        onSelect,
        selectedId: selectedId.value,
      });
    } catch (cause) {
      if (!active) return;
      console.warn('3D 架构模型加载失败，已切换为静态架构视图', cause);
      markFallback('当前环境未启用 WebGL');
    }
  })();
}, { flush: 'post' });

watch(
  () => props.dark,
  (dark) => {
    if (host.value) host.value.dataset.colorScheme = dark ? 'dark' : 'light';
  },
);

watch(selectedId, (nodeId) => {
  handle?.setSelected(nodeId);
});

watch(dragging, (value) => {
  if (host.value) host.value.classList.toggle('is-dragging', value);
});
</script>

<template>
  <div class="arch-model" :class="{ 'is-dark': props.dark }">
    <div class="arch-stage">
      <div
        v-show="!fallback"
        ref="host"
        class="arch-scene"
        :class="{ 'is-dragging': dragging }"
        @pointerdown="dragging = true"
        @pointerup="dragging = false"
        @pointercancel="dragging = false"
        @pointerleave="dragging = false"
      ></div>

      <div v-if="fallback" class="arch-fallback">
        <p class="arch-fallback-note">
          {{ fallbackReason || '当前环境未启用 WebGL' }}，已展示静态架构视图，仍可点击组件查看说明。
        </p>
        <ol class="arch-fallback-stages">
          <li
            v-for="stage in ARCH_STAGES"
            :key="stage.id"
            class="arch-fallback-stage"
            :style="{ '--stage-accent': stage.accentCss }"
          >
            <div class="arch-fallback-head">
              <span class="arch-fallback-order">{{ stage.order }}</span>
              <strong>{{ stage.title }}</strong>
              <small>{{ stage.en }}</small>
            </div>
            <div class="arch-fallback-nodes">
              <button
                v-for="node in nodesOfStage(stage.id)"
                :key="node.id"
                type="button"
                class="arch-fallback-node"
                :class="{ selected: node.id === selectedId }"
                :aria-pressed="node.id === selectedId"
                @click="onSelect(node.id === selectedId ? null : node.id)"
              >
                <strong>{{ node.name }}</strong>
                <small>{{ node.role }}</small>
              </button>
            </div>
          </li>
        </ol>
      </div>

      <div v-if="hoveredNode && hoveredStage && !fallback && !dragging" class="arch-hover" :style="hoverStyle">
        <span class="arch-hover-stage" :style="{ color: hoveredStage.accentCss }">{{ hoveredStage.title }}</span>
        <strong>{{ hoveredNode.name }}</strong>
        <small>{{ hoveredNode.role }} · 点击查看说明</small>
      </div>

      <div v-if="!fallback" class="arch-controls" role="group" aria-label="架构模型视角控制">
        <button type="button" aria-label="放大架构模型" title="放大" @click="zoomIn">＋</button>
        <button type="button" aria-label="缩小架构模型" title="缩小" @click="zoomOut">－</button>
        <button type="button" aria-label="复位架构模型视角" title="复位视角" @click="resetView">↺</button>
      </div>

      <p v-if="!fallback" class="arch-hint">
        <span class="arch-hint-desktop"
          >拖动旋转 · 滚轮缩放 · 点击节点查看说明</span
        >
        <span class="arch-hint-mobile"
          >拖动旋转 · 双指缩放 · 点击节点查看说明</span
        >
      </p>
    </div>

    <div v-if="selectedNode && selectedStage" class="arch-detail" aria-live="polite">
      <div class="arch-detail-head">
        <div class="arch-detail-title">
          <span class="arch-detail-accent" :style="{ background: selectedStage.accentCss }"></span>
          <Tag class="arch-stage-tag" :style="{ color: selectedStage.accentCss, borderColor: `${selectedStage.accentCss}55` }">
            {{ selectedStage.order }} {{ selectedStage.title }}
          </Tag>
          <strong>{{ selectedNode.name }}</strong>
          <span class="arch-detail-role">{{ selectedNode.role }}</span>
        </div>
        <button type="button" class="arch-close" aria-label="关闭架构说明" @click="clearSelection">关闭</button>
      </div>
      <p class="arch-detail-desc">{{ selectedNode.description }}</p>
      <div class="arch-relations">
        <div class="arch-relation">
          <span class="arch-relation-label">上游</span>
          <template v-if="selectedUpstream.length">
            <button
              v-for="item in selectedUpstream"
              :key="`up-${selectedId}-${item.id}`"
              type="button"
              class="arch-relation-chip"
              @click="selectRelated(item.id)"
            >
              {{ item.name }}
            </button>
          </template>
          <span v-else class="arch-relation-empty">架构入口</span>
        </div>
        <div class="arch-relation">
          <span class="arch-relation-label">下游</span>
          <template v-if="selectedDownstream.length">
            <button
              v-for="item in selectedDownstream"
              :key="`down-${selectedId}-${item.id}`"
              type="button"
              class="arch-relation-chip"
              @click="selectRelated(item.id)"
            >
              {{ item.name }}
            </button>
          </template>
          <span v-else class="arch-relation-empty">架构出口</span>
        </div>
        <p class="arch-stage-desc">{{ selectedStage.description }}</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.arch-model {
  color: hsl(var(--foreground));
  background: transparent;
}
.arch-stage {
  position: relative;
  height: clamp(480px, 40vw, 640px);
  overflow: hidden;
  background: transparent;
}
.arch-model.is-dark .arch-stage {
  background: transparent;
}
.arch-scene {
  position: absolute;
  inset: 0;
  cursor: grab;
  touch-action: pan-y;
}
.arch-scene.is-dragging {
  cursor: grabbing;
}
.arch-controls {
  position: absolute;
  top: 12px;
  right: 12px;
  z-index: 4;
  display: flex;
  gap: 6px;
}
.arch-controls button {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  padding: 0;
  color: hsl(var(--foreground));
  font-size: 16px;
  line-height: 1;
  cursor: pointer;
  background: hsl(var(--card) / 92%);
  border: 1px solid hsl(var(--border));
  border-radius: 9px;
  box-shadow: 0 2px 8px rgb(15 23 42 / 8%);
  transition: border-color 0.15s, background 0.15s;
}
.arch-controls button:hover {
  background: hsl(var(--card));
  border-color: hsl(var(--primary) / 65%);
}
.arch-controls button:focus-visible,
.arch-close:focus-visible,
.arch-relation-chip:focus-visible,
.arch-fallback-node:focus-visible {
  outline: 2px solid hsl(var(--primary));
  outline-offset: 2px;
}
.arch-hint {
  position: absolute;
  bottom: 10px;
  left: 12px;
  z-index: 3;
  margin: 0;
  padding: 0;
  color: hsl(var(--muted-foreground) / 88%);
  font-size: 11.5px;
  letter-spacing: 0.01em;
  line-height: 1.4;
  pointer-events: none;
}
.arch-model.is-dark .arch-hint {
  color: hsl(var(--muted-foreground) / 95%);
}
.arch-hint-mobile {
  display: none;
}
.arch-hover {
  position: absolute;
  z-index: 5;
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 128px;
  max-width: 220px;
  padding: 8px 11px;
  color: hsl(var(--foreground));
  pointer-events: none;
  background: hsl(var(--popover));
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
  box-shadow: 0 8px 22px rgb(15 23 42 / 16%);
  transform: translate(-50%, -100%);
}
.arch-hover-stage {
  font-size: 11.5px;
  font-weight: 650;
  letter-spacing: 0.04em;
}
.arch-hover strong {
  font-size: 13px;
  font-weight: 650;
  line-height: 1.3;
}
.arch-hover small {
  color: hsl(var(--muted-foreground));
  font-size: 11px;
  line-height: 1.35;
}
.arch-detail {
  width: min(100%, 1180px);
  margin: 0 auto 4px;
  padding: 14px 22px 16px;
  background: linear-gradient(
    180deg,
    hsl(var(--card) / 62%),
    hsl(var(--card) / 30%)
  );
  border: 1px solid hsl(var(--border) / 30%);
  border-radius: calc(var(--radius) + 10px);
  box-shadow:
    inset 0 1px 0 hsl(0 0% 100% / 45%),
    0 22px 46px -38px hsl(215 45% 35% / 50%);
  backdrop-filter: blur(10px);
}
.arch-model.is-dark .arch-detail {
  background: linear-gradient(
    180deg,
    hsl(var(--card) / 62%),
    hsl(var(--card) / 30%)
  );
  border-color: hsl(var(--border) / 48%);
  box-shadow:
    inset 0 1px 0 hsl(0 0% 100% / 6%),
    0 24px 48px -34px rgb(0 0 0 / 65%);
}
.arch-detail-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
}
.arch-detail-title {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 9px;
  min-width: 0;
}
.arch-detail-accent {
  width: 4px;
  height: 20px;
  border-radius: 999px;
}
.arch-stage-tag {
  margin: 0;
  background: transparent;
}
.arch-detail-title strong {
  font-size: 16px;
  font-weight: 650;
}
.arch-detail-role {
  color: hsl(var(--muted-foreground));
  font-size: 12.5px;
}
.arch-close {
  padding: 3px 9px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  cursor: pointer;
  background: transparent;
  border: 1px solid hsl(var(--border));
  border-radius: 7px;
}
.arch-close:hover {
  color: hsl(var(--foreground));
  border-color: hsl(var(--primary) / 55%);
}
.arch-detail-desc {
  margin: 10px 0 0;
  font-size: 13.5px;
  line-height: 1.6;
}
.arch-relations {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 18px;
  margin-top: 11px;
}
.arch-relation {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.arch-relation-label {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}
.arch-relation-chip {
  padding: 3px 9px;
  color: hsl(var(--foreground));
  font-size: 12px;
  font-weight: 550;
  cursor: pointer;
  background: hsl(var(--background-deep));
  border: 1px solid hsl(var(--border));
  border-radius: 999px;
  transition: border-color 0.15s, color 0.15s;
}
.arch-relation-chip:hover {
  color: hsl(var(--primary));
  border-color: hsl(var(--primary) / 55%);
}
.arch-relation-empty {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}
.arch-stage-desc {
  flex: 1 1 260px;
  margin: 0;
  padding-left: 14px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  line-height: 1.5;
  border-left: 1px solid hsl(var(--border));
}
.arch-fallback {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px;
  overflow: auto;
}
.arch-fallback-note {
  margin: 0;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  line-height: 1.4;
}
.arch-fallback-stages {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.arch-fallback-stage {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  padding: 10px;
  background: hsl(var(--card) / 92%);
  border: 1px solid hsl(var(--border));
  border-top: 3px solid var(--stage-accent);
  border-radius: 12px;
}
.arch-fallback-head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 3px 6px;
}
.arch-fallback-order {
  display: inline-grid;
  place-items: center;
  min-width: 22px;
  height: 20px;
  padding: 0 4px;
  color: #fff;
  font-size: 11px;
  font-weight: 700;
  background: var(--stage-accent);
  border-radius: 6px;
}
.arch-fallback-head strong {
  font-size: 13px;
  font-weight: 650;
}
.arch-fallback-head small {
  flex-basis: 100%;
  color: hsl(var(--muted-foreground));
  font-size: 10.5px;
  letter-spacing: 0.05em;
}
.arch-fallback-nodes {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.arch-fallback-node {
  display: flex;
  flex-direction: column;
  gap: 1px;
  padding: 7px 8px;
  color: hsl(var(--foreground));
  text-align: left;
  cursor: pointer;
  background: hsl(var(--background-deep));
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}
.arch-fallback-node:hover {
  border-color: var(--stage-accent);
}
.arch-fallback-node.selected {
  background: hsl(var(--card));
  border-color: var(--stage-accent);
  box-shadow: 0 0 0 1px var(--stage-accent);
}
.arch-fallback-node strong {
  font-size: 12px;
  font-weight: 650;
  line-height: 1.25;
}
.arch-fallback-node small {
  color: hsl(var(--muted-foreground));
  font-size: 10.5px;
  line-height: 1.3;
}
@media (max-width: 1000px) {
  .arch-fallback-stages {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
@media (max-width: 720px) {
  .arch-stage {
    height: 520px;
  }
  .arch-hint {
    right: 12px;
    bottom: 10px;
    left: 12px;
    font-size: 11px;
    text-align: center;
  }
  .arch-hint-desktop {
    display: none;
  }
  .arch-hint-mobile {
    display: inline;
  }
  .arch-controls {
    top: 10px;
    right: 10px;
  }
  .arch-controls button {
    width: 34px;
    height: 34px;
    font-size: 17px;
  }
  .arch-detail {
    padding: 12px 16px 14px;
  }
  .arch-stage-desc {
    flex-basis: 100%;
    padding: 8px 0 0;
    border-top: 1px solid hsl(var(--border));
    border-left: 0;
  }
  .arch-fallback {
    padding: 12px;
  }
  .arch-fallback-stages {
    grid-template-columns: 1fr;
  }
  .arch-fallback-stage {
    flex-direction: row;
    align-items: flex-start;
  }
  .arch-fallback-head {
    flex: 0 0 94px;
    align-content: flex-start;
  }
  .arch-fallback-nodes {
    flex: 1;
    flex-direction: row;
    flex-wrap: wrap;
  }
  .arch-fallback-node {
    flex: 1 1 82px;
  }
}
</style>
