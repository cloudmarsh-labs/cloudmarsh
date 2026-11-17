<template>
  <Transition name="version-nudge">
    <div v-if="open" class="version-update-nudge" role="status" aria-live="polite">
      <a-alert type="info" show-icon>
        <template #message>
          <div class="version-update-nudge-title">有新版本待刷新</div>
        </template>
        <template #description>
          <div class="version-update-nudge-content">
            <span>保存当前内容后刷新即可使用最新版本。</span>
            <span v-if="version" class="version-update-nudge-code">{{ version }}</span>
          </div>
        </template>
        <template #action>
          <a-button type="primary" size="small" @click="$emit('refresh')">刷新</a-button>
        </template>
      </a-alert>
    </div>
  </Transition>
</template>

<script setup lang="ts">
defineProps<{
  open: boolean
  version: string
}>()

defineEmits<{
  (event: 'refresh'): void
}>()
</script>

<style scoped>
.version-update-nudge {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 1100;
  width: min(360px, calc(100vw - 32px));
  box-shadow: 0 18px 40px rgba(15, 23, 42, 0.16);
}

.version-update-nudge :deep(.ant-alert) {
  align-items: flex-start;
  border-radius: 10px;
}

.version-update-nudge-title {
  color: #0f172a;
  font-weight: 600;
}

.version-update-nudge-content {
  display: grid;
  gap: 6px;
  color: #475569;
  line-height: 1.6;
}

.version-update-nudge-code {
  width: fit-content;
  padding: 2px 7px;
  border-radius: 6px;
  background: rgba(2, 132, 199, 0.1);
  color: #0369a1;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
}

.version-nudge-enter-active,
.version-nudge-leave-active {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.version-nudge-enter-from,
.version-nudge-leave-to {
  opacity: 0;
  transform: translateY(10px);
}

@media (max-width: 640px) {
  .version-update-nudge {
    right: 16px;
    bottom: 16px;
  }
}
</style>
