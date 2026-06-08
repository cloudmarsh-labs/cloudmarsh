<template>
  <a-modal
    :open="open"
    :title="title"
    centered
    :mask-closable="false"
    :z-index="2200"
    @cancel="$emit('cancel')"
  >
    <p class="confirm-dialog-message">{{ message }}</p>
    <template #footer>
      <a-space>
        <a-button @click="$emit('cancel')">取消</a-button>
        <a-button danger type="primary" @click="$emit('confirm')">
          {{ confirmLabel || '确认' }}
        </a-button>
      </a-space>
    </template>
  </a-modal>
</template>

<script setup lang="ts">
defineProps<{
  open: boolean
  title: string
  message: string
  confirmLabel?: string
}>()

defineEmits<{
  (e: 'confirm'): void
  (e: 'cancel'): void
}>()
</script>

<style scoped>
.confirm-dialog-message {
  margin: 0;
  color: #334155;
  line-height: 1.7;
  overflow-wrap: anywhere;
}
</style>
