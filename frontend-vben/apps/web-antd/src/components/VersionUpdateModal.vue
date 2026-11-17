<script setup lang="ts">
import { Modal } from 'ant-design-vue';

defineProps<{ open: boolean; version: string }>();
const emit = defineEmits<{ dismiss: []; refresh: [] }>();
</script>

<template>
  <Modal
    :open="open"
    centered
    :closable="false"
    :mask-closable="false"
    :keyboard="false"
    title="发现版本更新"
    width="420px"
    @cancel="emit('dismiss')"
  >
    <p>平台前端已发布新版本，刷新后即可使用最新功能。</p>
    <p class="text-muted-foreground">你可以先复制或保存当前页面内容，稍后再刷新。</p>
    <span v-if="version" class="text-xs text-muted-foreground">版本：{{ version }}</span>
    <template #footer>
      <a-button @click="emit('dismiss')">稍后刷新</a-button>
      <a-button type="primary" @click="emit('refresh')">立即刷新</a-button>
    </template>
  </Modal>
</template>
