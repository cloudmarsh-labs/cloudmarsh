<script setup lang="ts">
defineProps<{ open: boolean; version: string }>();
const emit = defineEmits<{ refresh: [] }>();
</script>

<template>
  <div v-if="open" class="fixed right-5 top-5 z-[1200] w-[min(440px,calc(100vw-40px))]">
    <a-alert show-icon type="info">
      <template #message><div class="font-medium">有新版本待刷新</div></template>
      <template #description>
        <div class="flex items-center justify-between gap-3">
          <span>保存当前内容后刷新即可使用最新版本。<span v-if="version" class="ml-1 text-xs">{{ version }}</span></span>
          <a-button size="small" type="primary" @click="emit('refresh')">刷新</a-button>
        </div>
      </template>
    </a-alert>
  </div>
</template>
