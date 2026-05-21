<template>
  <button
    :class="buttonClass"
    :type="type"
    :disabled="disabled || loading"
    @click="$emit('click', $event)"
  >
    <span v-if="loading" class="ui-button-spinner"></span>
    <span><slot>{{ loading ? loadingText : label }}</slot></span>
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    variant?: 'primary' | 'ghost' | 'danger'
    size?: 'normal' | 'small'
    type?: 'button' | 'submit' | 'reset'
    label?: string
    loadingText?: string
    loading?: boolean
    disabled?: boolean
  }>(),
  {
    variant: 'ghost',
    size: 'normal',
    type: 'button',
    label: '',
    loadingText: '处理中...',
    loading: false,
    disabled: false
  }
)

defineEmits<{
  click: [event: MouseEvent]
}>()

const buttonClass = computed(() => [
  props.variant === 'primary' ? 'primary-button' : props.variant === 'danger' ? 'danger-button' : 'ghost-button',
  props.size === 'small' ? 'small' : '',
  'ui-button'
])
</script>

<style scoped>
.ui-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.45rem;
}

.ui-button-spinner {
  width: 0.82rem;
  height: 0.82rem;
  border: 2px solid currentColor;
  border-right-color: transparent;
  border-radius: 999px;
  animation: ui-button-spin 0.72s linear infinite;
  opacity: 0.72;
}

@keyframes ui-button-spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
