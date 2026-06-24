<template>
  <section class="ai-tool-card" :class="call.status">
    <div class="ai-tool-card-main">
      <div>
        <p class="ai-tool-kicker">{{ riskLabel }}</p>
        <strong>{{ toolLabel }}</strong>
      </div>
      <span class="ai-tool-status">{{ statusLabel }}</span>
    </div>
    <p v-if="description" class="ai-tool-description">{{ description }}</p>
    <p v-if="call.error" class="ai-tool-error">{{ call.error }}</p>
    <a-button
      v-if="call.status === 'planned'"
      type="primary"
      size="small"
      :loading="loading"
      @click="$emit('confirm', call.id)"
    >
      {{ loading ? '执行中...' : '确认执行' }}
    </a-button>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'

import type { AIToolCall } from '../../types/ai'

const props = defineProps<{
  call: AIToolCall
  loading?: boolean
}>()

defineEmits<{
  confirm: [toolCallId: string]
}>()

const toolLabel = computed(() => {
  switch (props.call.toolName) {
    case 'discover_source_tables':
      return '刷新库表'
    case 'test_source':
      return '连接测试'
    case 'resource_scale_up_release':
      return '资源扩容发布'
    default:
      return props.call.toolName
  }
})

const statusLabel = computed(() => {
  switch (props.call.status) {
    case 'planned':
      return '待确认'
    case 'running':
      return '执行中'
    case 'success':
      return '已完成'
    case 'failed':
      return '失败'
    case 'canceled':
      return '已取消'
    default:
      return props.call.status
  }
})

const riskLabel = computed(() => {
  if (props.call.riskLevel === 'high') return '高风险确认'
  if (props.call.riskLevel === 'medium') return '需要确认'
  if (props.call.riskLevel === 'draft') return '草稿确认'
  if (props.call.riskLevel === 'readonly') return '只读'
  return props.call.riskLevel
})

const description = computed(() => {
  try {
    const input = JSON.parse(props.call.inputJson || '{}') as { sourceName?: string; jobName?: string; jobId?: string }
    const target = input.sourceName || input.jobName || input.jobId
    return target ? `对象：${target}` : ''
  } catch {
    return ''
  }
})
</script>

<style scoped>
.ai-tool-card {
  display: grid;
  gap: 10px;
  padding: 12px;
  border: 1px solid rgba(148, 163, 184, 0.22);
  border-radius: 8px;
  background: #ffffff;
}

.ai-tool-card.success {
  border-color: rgba(22, 163, 74, 0.24);
  background: rgba(240, 253, 244, 0.72);
}

.ai-tool-card.failed {
  border-color: rgba(220, 38, 38, 0.22);
  background: rgba(254, 242, 242, 0.72);
}

.ai-tool-card-main {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.ai-tool-kicker,
.ai-tool-description,
.ai-tool-error {
  margin: 0;
}

.ai-tool-kicker {
  color: #64748b;
  font-size: 0.76rem;
  font-weight: 800;
}

.ai-tool-status {
  flex: 0 0 auto;
  color: #475569;
  font-size: 0.78rem;
  font-weight: 800;
}

.ai-tool-description {
  color: #475569;
  font-size: 0.86rem;
  overflow-wrap: anywhere;
}

.ai-tool-error {
  color: #b91c1c;
  font-size: 0.86rem;
  overflow-wrap: anywhere;
}
</style>
