<script lang="ts" setup>
import { ConfigProvider, theme } from 'ant-design-vue';

import LegacyDags from '../../../legacy/views/DagsView.vue';

defineOptions({ name: 'LakehouseDagsLegacy' });

const lightTheme = {
  algorithm: theme.defaultAlgorithm,
  token: {
    colorBgContainer: '#ffffff',
    colorBgElevated: '#ffffff',
    colorBorder: '#e2e8f0',
    colorPrimary: '#0284c7',
    colorText: '#0f172a',
    colorTextSecondary: '#64748b',
  },
};
</script>

<template>
  <ConfigProvider :theme="lightTheme">
    <div class="legacy-dag-page">
      <LegacyDags />
    </div>
  </ConfigProvider>
</template>

<style scoped>
.legacy-dag-page :deep(.dag-workspace-head),
.legacy-dag-page :deep(.dag-workspace-head strong),
.legacy-dag-page :deep(.dag-workspace-head p) {
  color: #0f172a !important;
}

.legacy-dag-page {
  min-height: calc(100vh - 210px);
  padding: 16px;
  border-radius: 16px;
  background: linear-gradient(180deg, #f4f7fb 0%, #eef3f8 100%);
  color: #0f172a;
}

.legacy-dag-page :deep(.ant-card-head-title),
.legacy-dag-page :deep(.dag-workspace-head strong),
.legacy-dag-page :deep(.admin-toolbar h3) {
  color: #0f172a;
}

.legacy-dag-page :deep(input)::placeholder {
  color: #94a3b8 !important;
}
</style>
