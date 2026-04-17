<template>
  <RouterView v-slot="{ Component }">
    <AppShell v-if="route.meta.layout !== false">
      <component :is="Component" />
    </AppShell>
    <component :is="Component" v-else />
  </RouterView>
</template>

<script setup lang="ts">
import { RouterView, useRoute } from 'vue-router'

import AppShell from './layouts/AppShell.vue'

const route = useRoute()
</script>
