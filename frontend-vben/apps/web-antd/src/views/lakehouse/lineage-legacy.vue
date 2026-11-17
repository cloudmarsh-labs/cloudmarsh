<script lang="ts" setup>
import { usePreferences } from '@vben/preferences';

import LegacyLineage from '../../../legacy/views/LineageMapView.vue';

defineOptions({ name: 'LakehouseLineageLegacy' });

const { isDark } = usePreferences();
</script>

<template>
  <div class="legacy-lineage-page">
    <LegacyLineage :key="isDark ? 'dark' : 'light'" />
  </div>
</template>

<style scoped>
.legacy-lineage-page {
  height: calc(100vh - 210px);
  min-height: 600px;
  color: hsl(var(--foreground));
}

.legacy-lineage-page :deep(.lineage-map-view) {
  height: 100%;
  min-height: 100%;
  border: 1px solid hsl(var(--border));
  border-radius: 16px;
  background: hsl(var(--card));
}

.legacy-lineage-page :deep(.lineage-map-stats),
.legacy-lineage-page :deep(.lineage-map-actions),
.legacy-lineage-page :deep(.lineage-map-legend) {
  border-color: hsl(var(--border));
  background: hsl(var(--card) / 0.94);
  color: hsl(var(--foreground));
}

.legacy-lineage-page :deep(.lineage-map-stats span) {
  color: hsl(var(--muted-foreground));
}

.legacy-lineage-page :deep(.lineage-map-stats strong) {
  color: hsl(var(--foreground));
}

.legacy-lineage-page :deep(.lineage-inspector) {
  border-color: hsl(var(--border));
  background: hsl(var(--card));
  color: hsl(var(--foreground));
}

.legacy-lineage-page :deep(.lineage-task-row) {
  border-color: hsl(var(--border));
  background: hsl(var(--muted) / 0.5);
  color: hsl(var(--foreground));
}

.legacy-lineage-page :deep(.lineage-inspector-grid span),
.legacy-lineage-page :deep(.lineage-task-main small) {
  color: hsl(var(--muted-foreground));
}

.legacy-lineage-page :deep(.lineage-loading-mask),
.legacy-lineage-page :deep(.lineage-map-notice) {
  background: hsl(var(--card) / 0.92);
  color: hsl(var(--foreground));
}

.legacy-lineage-page :deep(input)::placeholder {
  color: hsl(var(--muted-foreground)) !important;
}

.legacy-lineage-page :deep(.ant-select-selection-placeholder) {
  color: hsl(var(--muted-foreground)) !important;
}
</style>
