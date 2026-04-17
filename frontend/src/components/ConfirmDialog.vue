<template>
  <OverlayModal :open="open" :title="title" @close="$emit('cancel')">
    <div class="confirm-dialog">
      <p class="confirm-dialog-message">{{ message }}</p>
      <div class="form-actions confirm-dialog-actions">
        <button class="ghost-button" type="button" @click="$emit('cancel')">取消</button>
        <button class="danger-button" type="button" @click="$emit('confirm')">
          {{ confirmLabel || '确认' }}
        </button>
      </div>
    </div>
  </OverlayModal>
</template>

<script setup lang="ts">
import OverlayModal from './OverlayModal.vue'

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
