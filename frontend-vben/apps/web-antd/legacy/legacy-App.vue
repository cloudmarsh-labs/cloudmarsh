<template>
  <a-config-provider :locale="zhCN" :theme="antTheme">
    <RouterView v-slot="{ Component }">
      <AppShell v-if="route.meta.layout !== false">
        <KeepAlive include="AITaskConsoleView">
          <component :is="Component" />
        </KeepAlive>
      </AppShell>
      <component :is="Component" v-else />
    </RouterView>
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
  </a-config-provider>
</template>

<script setup lang="ts">
import { KeepAlive } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import zhCN from 'ant-design-vue/es/locale/zh_CN'

import AppShell from './layouts/AppShell.vue'
import VersionUpdateModal from './components/VersionUpdateModal.vue'
import VersionUpdateNudge from './components/VersionUpdateNudge.vue'
import { useVersionUpdate } from './composables/useVersionUpdate'

const route = useRoute()
const { displayVersion, postponeUpdate, updateNudgeVisible, updateVisible, refreshForUpdate } = useVersionUpdate()
const antTheme = {
  token: {
    colorPrimary: '#0284c7',
    colorSuccess: '#16a34a',
    colorWarning: '#d97706',
    colorError: '#dc2626',
    borderRadius: 8,
    fontFamily: '"IBM Plex Sans", "Avenir Next", "PingFang SC", sans-serif'
  },
  components: {
    Button: {
      borderRadius: 8,
      controlHeight: 40
    },
    Card: {
      borderRadiusLG: 12
    },
    Table: {
      headerBg: '#f8fafc',
      headerColor: '#334155',
      rowHoverBg: '#f8fafc'
    }
  }
}
</script>
