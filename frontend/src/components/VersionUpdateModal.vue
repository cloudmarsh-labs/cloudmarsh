<template>
  <a-modal
    class="version-update-modal"
    :open="open"
    title="发现版本更新"
    :closable="false"
    :mask-closable="false"
    :keyboard="false"
    centered
    width="420px"
  >
    <div class="version-update-body">
      <p>平台前端已发布新版本，刷新后即可使用最新功能。</p>
      <p class="version-update-muted">你可以先复制或保存当前页面内容，稍后再刷新。</p>
      <span v-if="version" class="version-update-code">版本：{{ version }}</span>
    </div>
    <template #footer>
      <a-button @click="$emit('dismiss')">稍后刷新</a-button>
      <a-button type="primary" @click="$emit('refresh')">立即刷新</a-button>
    </template>
  </a-modal>
</template>

<script setup lang="ts">
defineProps<{
  open: boolean
  version: string
}>()

defineEmits<{
  (event: 'dismiss'): void
  (event: 'refresh'): void
}>()
</script>

<style scoped>
.version-update-body {
  display: grid;
  gap: 10px;
  color: #334155;
  line-height: 1.7;
}

.version-update-body p {
  margin: 0;
}

.version-update-muted {
  color: #64748b;
}

.version-update-code {
  width: fit-content;
  padding: 3px 8px;
  border-radius: 6px;
  background: #f1f5f9;
  color: #64748b;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
}
</style>
