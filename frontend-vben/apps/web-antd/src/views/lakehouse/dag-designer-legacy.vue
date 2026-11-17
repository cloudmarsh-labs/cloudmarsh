<script lang="ts" setup>
import LegacyDagDesigner from '../../../legacy/views/DagDesignerView.vue';

defineOptions({ name: 'LakehouseDagDesignerLegacy' });
</script>

<template>
  <div class="legacy-dag-page">
    <LegacyDagDesigner />
  </div>
</template>

<style scoped>
.legacy-dag-page {
  min-height: calc(100vh - 210px);
  padding: 16px;
  border-radius: 16px;
  background: hsl(var(--background));
  color: hsl(var(--foreground));
}

.legacy-dag-page :deep(.admin-toolbar),
.legacy-dag-page :deep(.panel-shell),
.legacy-dag-page :deep(.dag-workspace) {
  border-color: hsl(var(--border));
  background: hsl(var(--card));
  box-shadow: none;
  color: hsl(var(--foreground));
}

.legacy-dag-page :deep(.dag-workspace-head strong),
.legacy-dag-page :deep(.dag-workspace-head),
.legacy-dag-page :deep(.admin-toolbar h3) {
  color: hsl(var(--foreground)) !important;
}

.legacy-dag-page :deep(.muted),
.legacy-dag-page :deep(.dag-node-id),
.legacy-dag-page :deep(.dag-node-hint),
.legacy-dag-page :deep(.dag-node-actions),
.legacy-dag-page :deep(.ant-dag-task-main span),
.legacy-dag-page :deep(.ant-dag-palette-hint),
.legacy-dag-page :deep(.ant-dag-palette-empty),
.legacy-dag-page :deep(.ant-dag-palette-page) {
  color: hsl(var(--muted-foreground)) !important;
}

.legacy-dag-page :deep(.dag-canvas) {
  border-color: hsl(var(--border));
  background-color: hsl(var(--background));
  background-image:
    linear-gradient(rgba(148, 163, 184, 0.09) 1px, transparent 1px),
    linear-gradient(90deg, rgba(148, 163, 184, 0.09) 1px, transparent 1px);
  background-size: 24px 24px;
}

.legacy-dag-page :deep(.dag-node-card) {
  border-color: hsl(var(--border));
  background: hsl(var(--card));
  color: hsl(var(--foreground));
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.28);
}

.legacy-dag-page :deep(.dag-node-card:hover) {
  border-color: hsl(var(--primary) / 0.55);
}

.legacy-dag-page :deep(.dag-node-card.is-selected) {
  border-color: hsl(var(--primary));
  box-shadow: 0 0 0 3px hsl(var(--primary) / 0.18);
}

.legacy-dag-page :deep(.dag-node-card header strong),
.legacy-dag-page :deep(.dag-node-target) {
  color: hsl(var(--foreground));
}

.legacy-dag-page :deep(.dag-node-port) {
  border-color: hsl(var(--card));
  background: hsl(var(--primary));
  box-shadow: 0 6px 16px hsl(var(--primary) / 0.35);
}

.legacy-dag-page :deep(.dag-node-port.input) {
  background: #f59e0b;
  box-shadow: 0 6px 16px rgba(245, 158, 11, 0.35);
}

.legacy-dag-page :deep(.dag-node-copy) {
  color: hsl(var(--muted-foreground));
}

.legacy-dag-page :deep(.dag-node-run-pill) {
  border-color: hsl(var(--border));
  background: hsl(var(--muted));
  color: hsl(var(--muted-foreground));
}

.legacy-dag-page :deep(.dag-edge-line) {
  stroke: #38bdf8;
}

.legacy-dag-page :deep(.dag-edge-preview) {
  stroke: #fbbf24;
}

.legacy-dag-page :deep(.dag-edge-delete) {
  border-color: hsl(var(--border));
  background: hsl(var(--card));
  color: hsl(var(--foreground));
}

.legacy-dag-page :deep(.dag-edge-delete:hover) {
  background: hsl(var(--destructive) / 0.14) !important;
}

.legacy-dag-page :deep(.ant-dag-task-card) {
  border-color: hsl(var(--border));
  background: hsl(var(--card));
}

.legacy-dag-page :deep(.ant-dag-task-card:hover) {
  border-color: hsl(var(--primary) / 0.45);
  box-shadow: 0 10px 24px rgba(0, 0, 0, 0.24);
}

.legacy-dag-page :deep(.ant-dag-task-card.is-added) {
  background: hsl(var(--muted));
}

.legacy-dag-page :deep(.ant-dag-task-card.is-conflict) {
  border-color: rgba(245, 158, 11, 0.35);
  background: rgba(245, 158, 11, 0.08);
}

.legacy-dag-page :deep(.ant-dag-task-main strong) {
  color: hsl(var(--foreground));
}

.legacy-dag-page :deep(.ant-dag-palette) {
  background: hsl(var(--card));
  border-color: hsl(var(--border));
  box-shadow: none;
}

.legacy-dag-page :deep(.dag-empty) {
  border-color: hsl(var(--border));
  background: hsl(var(--card));
  color: hsl(var(--muted-foreground));
}
</style>
