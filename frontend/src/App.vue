<template>
  <a-config-provider :locale="zhCN" :theme="antTheme">
    <RouterView v-slot="{ Component }">
      <AppShell v-if="route.meta.layout !== false">
        <component :is="Component" />
      </AppShell>
      <component :is="Component" v-else />
    </RouterView>
  </a-config-provider>
</template>

<script setup lang="ts">
import { RouterView, useRoute } from 'vue-router'
import zhCN from 'ant-design-vue/es/locale/zh_CN'

import AppShell from './layouts/AppShell.vue'

const route = useRoute()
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
