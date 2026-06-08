<template>
  <Sender
    class="ai-chat-composer"
    :value="modelValue"
    :loading="loading"
    :disabled="disabled"
    :send-disabled="disabled || !modelValue.trim()"
    placeholder="输入任务名、数据源名或表名，然后描述你要排查/检查/执行的事"
    submit-type="enter"
    :auto-size="{ minRows: 2, maxRows: 6 }"
    @update:value="onUpdateValue"
    @submit="submit"
  />
</template>

<script setup lang="ts">
import { Sender } from 'ant-design-x-vue'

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
  submit: [message: string]
}>()

function onUpdateValue(value: string) {
  emit('update:modelValue', value)
}

function submit(message: string) {
  const nextMessage = message.trim()
  if (props.disabled || !nextMessage) return
  emit('update:modelValue', '')
  emit('submit', nextMessage)
}
</script>

<style scoped>
.ai-chat-composer {
  border-radius: 8px;
  box-shadow: 0 12px 30px rgba(15, 23, 42, 0.08);
}

.ai-chat-composer :deep(.ant-sender-content) {
  min-height: 70px;
}

.ai-chat-composer :deep(textarea) {
  line-height: 1.62;
  overflow-wrap: anywhere;
}
</style>
