<template>
  <div class="ai-message-list">
    <template v-for="message in messages" :key="message.id">
      <div class="ai-message-row" :class="message.role">
        <Bubble
          class="ai-message-bubble"
          :placement="message.role === 'user' ? 'end' : 'start'"
          :avatar="avatarNode(message.role)"
          :content="message.content || ' '"
          :header="messageHeader(message)"
          :message-render="(content) => renderMessageContent(message, content)"
          :variant="message.role === 'user' ? 'filled' : 'outlined'"
          shape="corner"
        />
      </div>

      <div v-if="toolCallsByMessage(message.id).length" class="inline-tool-call-list">
        <AIToolCallCard
          v-for="call in toolCallsByMessage(message.id)"
          :key="call.id"
          :call="call"
          :loading="confirmingToolCallId === call.id"
          @confirm="$emit('confirm-tool-call', $event)"
        />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { h } from 'vue'
import { Bubble } from 'ant-design-x-vue'

import AIToolCallCard from './AIToolCallCard.vue'
import MarkdownContent from './MarkdownContent.vue'
import type { AIMessage, AIMessageRole, AIToolCall } from '../../types/ai'

const props = defineProps<{
  messages: AIMessage[]
  toolCalls?: AIToolCall[]
  streamingMessageId?: string
  confirmingToolCallId?: string
}>()

defineEmits<{
  'confirm-tool-call': [toolCallId: string]
}>()

function toolCallsByMessage(messageId: string) {
  return (props.toolCalls ?? []).filter((call) => call.messageId === messageId)
}

function formatDate(value: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : ''
}

function roleLabel(role: AIMessageRole) {
  if (role === 'user') return '你'
  if (role === 'system_summary') return '系统摘要'
  return 'AI任务控制台'
}

function avatarLabel(role: AIMessageRole) {
  if (role === 'user') return '我'
  if (role === 'system_summary') return 'S'
  return 'AI'
}

function avatarNode(role: AIMessageRole) {
  return h(
    'span',
    {
      class: ['ai-bubble-avatar', `is-${role}`]
    },
    avatarLabel(role)
  )
}

function messageHeader(message: AIMessage) {
  return h('div', { class: 'ai-bubble-header' }, [
    h('strong', roleLabel(message.role)),
    h('span', formatDate(message.createdAt))
  ])
}

function renderMessageContent(message: AIMessage, content: string | number) {
  if (message.role === 'user') {
    return h('p', { class: 'user-content' }, String(content))
  }

  const isStreaming = message.id === props.streamingMessageId
  const text = String(content || '').trim()
  if (!text && isStreaming) {
    return h('span', { class: 'stream-cursor is-empty' })
  }

  return h('div', { class: 'assistant-content' }, [
    h(MarkdownContent, { content: String(content || ' ') }),
    isStreaming ? h('span', { class: 'stream-cursor is-inline' }) : null
  ])
}
</script>

<style scoped>
.ai-message-list {
  display: grid;
  gap: 18px;
}

.ai-message-row {
  min-width: 0;
}

.ai-message-row.user {
  display: flex;
  justify-content: flex-end;
}

.ai-message-bubble {
  max-width: min(880px, 100%);
}

.ai-message-row.user .ai-message-bubble {
  max-width: min(720px, 100%);
}

.ai-message-bubble :deep(.ant-bubble-content) {
  min-width: 0;
  border-radius: 8px;
  overflow-wrap: anywhere;
}

.ai-message-row.user .ai-message-bubble :deep(.ant-bubble-content) {
  background: #eaf6ff;
}

.ai-bubble-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: #64748b;
  font-size: 12px;
}

.ai-bubble-header strong {
  color: #0f172a;
}

:deep(.ai-bubble-avatar) {
  width: 32px;
  height: 32px;
  display: inline-grid;
  place-items: center;
  border-radius: 8px;
  background: #e8eef5;
  color: #334155;
  font-size: 12px;
  font-weight: 800;
}

:deep(.ai-bubble-avatar.is-assistant),
:deep(.ai-bubble-avatar.is-system_summary) {
  background: #e0f2fe;
  color: #075985;
}

.user-content {
  margin: 0;
  color: #0f172a;
  line-height: 1.62;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.assistant-content {
  min-width: 0;
}

.inline-tool-call-list {
  display: grid;
  gap: 10px;
  max-width: min(860px, calc(100% - 42px));
  margin-top: -8px;
  margin-left: 42px;
}

:deep(.stream-cursor) {
  width: 6px;
  height: 16px;
  display: inline-block;
  border-radius: 999px;
  background: #0284c7;
  animation: cursor-blink 0.95s ease-in-out infinite;
}

:deep(.stream-cursor.is-empty) {
  margin: 3px 0;
}

:deep(.stream-cursor.is-inline) {
  margin-left: 3px;
  vertical-align: -2px;
}

@keyframes cursor-blink {
  0%,
  100% {
    opacity: 0.18;
  }

  50% {
    opacity: 1;
  }
}

@media (max-width: 640px) {
  .inline-tool-call-list {
    max-width: calc(100% - 38px);
    margin-left: 38px;
  }
}
</style>
