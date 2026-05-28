<template>
  <form class="ai-chat-composer" @submit.prevent="submit">
    <textarea
      ref="textareaRef"
      :value="modelValue"
      rows="1"
      placeholder="输入任务名、数据源名或表名，然后描述你要排查/检查/执行的事"
      :disabled="disabled"
      @input="onInput"
      @keydown.enter="onEnter"
    ></textarea>
    <button class="composer-send" type="submit" :disabled="disabled || !modelValue.trim()">
      <span v-if="loading" class="composer-spinner"></span>
      <span>{{ loading ? '处理中' : '发送' }}</span>
    </button>
  </form>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    modelValue: string
    disabled?: boolean
    loading?: boolean
  }>(),
  {
    disabled: false,
    loading: false
  }
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  submit: []
}>()

const textareaRef = ref<HTMLTextAreaElement | null>(null)

function onInput(event: Event) {
  emit('update:modelValue', (event.target as HTMLTextAreaElement).value)
  resize()
}

function onEnter(event: KeyboardEvent) {
  if (event.shiftKey || event.ctrlKey || event.metaKey || event.isComposing) return
  event.preventDefault()
  submit()
}

function submit() {
  if (props.disabled || !props.modelValue.trim()) return
  emit('submit')
}

function resize() {
  const textarea = textareaRef.value
  if (!textarea) return
  textarea.style.height = 'auto'
  textarea.style.height = `${Math.min(textarea.scrollHeight, 168)}px`
}

watch(
  () => props.modelValue,
  async () => {
    await nextTick()
    resize()
  }
)
</script>

<style scoped>
.ai-chat-composer {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 10px;
  align-items: end;
  padding: 12px;
  border: 1px solid rgba(148, 163, 184, 0.24);
  border-radius: 16px;
  background: rgba(255, 255, 255, 0.94);
  box-shadow: 0 12px 30px rgba(15, 23, 42, 0.08);
}

.ai-chat-composer textarea {
  min-height: 44px;
  max-height: 168px;
  resize: none;
  border: none;
  border-radius: 10px;
  padding: 11px 12px;
  background: #f8fafc;
  color: #0f172a;
  line-height: 1.58;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  box-shadow: none;
}

.ai-chat-composer textarea:focus {
  box-shadow: inset 0 0 0 1px rgba(2, 132, 199, 0.42);
}

.composer-send {
  min-width: 82px;
  min-height: 44px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border: none;
  border-radius: 12px;
  padding: 0 16px;
  background: linear-gradient(135deg, #0284c7, #ea580c);
  color: #ffffff;
  cursor: pointer;
  font-weight: 700;
  transition: transform 180ms ease, box-shadow 180ms ease, opacity 180ms ease;
  box-shadow: 0 12px 24px rgba(2, 132, 199, 0.22);
}

.composer-send:hover:not(:disabled) {
  transform: translateY(-1px);
}

.composer-send:disabled {
  cursor: not-allowed;
  opacity: 0.55;
  box-shadow: none;
}

.composer-spinner {
  width: 14px;
  height: 14px;
  border: 2px solid currentColor;
  border-right-color: transparent;
  border-radius: 999px;
  animation: composer-spin 0.72s linear infinite;
}

@keyframes composer-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 640px) {
  .ai-chat-composer {
    grid-template-columns: 1fr;
  }

  .composer-send {
    width: 100%;
  }
}
</style>
