<script lang="ts" setup>
import { computed } from 'vue';

import { useAntdDesignTokens } from '@vben/hooks';
import { preferences, usePreferences } from '@vben/preferences';

import { App, ConfigProvider, theme } from 'ant-design-vue';

import { antdLocale } from '#/locales';
import VersionUpdateModal from '#/components/VersionUpdateModal.vue';
import VersionUpdateNudge from '#/components/VersionUpdateNudge.vue';
import { useVersionUpdate } from '#/composables/useVersionUpdate';

defineOptions({ name: 'App' });

const { isDark } = usePreferences();
const { tokens } = useAntdDesignTokens();
const { displayVersion, postponeUpdate, updateNudgeVisible, updateVisible, refreshForUpdate } = useVersionUpdate();

const tokenTheme = computed(() => {
  const algorithm = isDark.value
    ? [theme.darkAlgorithm]
    : [theme.defaultAlgorithm];

  // antd 紧凑模式算法
  if (preferences.app.compact) {
    algorithm.push(theme.compactAlgorithm);
  }

  return {
    algorithm,
    token: tokens,
  };
});
</script>

<template>
  <ConfigProvider :locale="antdLocale" :theme="tokenTheme">
    <App>
      <RouterView />
    </App>
    <VersionUpdateModal
      :open="updateVisible"
      :version="displayVersion"
      @dismiss="postponeUpdate"
      @refresh="refreshForUpdate"
    />
    <VersionUpdateNudge
      :open="updateNudgeVisible"
      :version="displayVersion"
      @refresh="refreshForUpdate"
    />
  </ConfigProvider>
</template>
