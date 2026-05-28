<template>
  <div class="ai-message-list">
    <template v-for="message in messages" :key="message.id">
      <article class="ai-message" :class="message.role">
        <div class="ai-message-avatar">{{ avatarLabel(message.role) }}</div>
        <div class="ai-message-body">
          <div class="ai-message-meta">
            <strong>{{ roleLabel(message.role) }}</strong>
            <span>{{ formatDate(message.createdAt) }}</span>
          </div>
          <p v-if="message.role === 'user'" class="user-content">{{ message.content }}</p>
          <MarkdownContent v-else :content="message.content || ' '" />
          <span v-if="message.id === streamingMessageId" class="stream-cursor"></span>
        </div>
      </article>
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
import AIToolCallCard from './AIToolCallCard.vue'
import MarkdownContent from './MarkdownContent.vue'
import type { AIMessage, AIToolCall } from '../../types/ai'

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

function roleLabel(role: AIMessage['role']) {
  if (role === 'user') return '你'
  if (role === 'system_summary') return '系统摘要'
  return 'AI任务控制台'
}

function avatarLabel(role: AIMessage['role']) {
  if (role === 'user') return '我'
  if (role === 'system_summary') return 'S'
  return 'AI'
}
</script>

<style scoped>
.ai-message-list {
  display: grid;
  gap: 18px;
}

.inline-tool-call-list {
  display: grid;
  gap: 10px;
  max-width: min(860px, calc(100% - 42px));
  margin-top: -8px;
  margin-left: 42px;
}

.ai-message {
  display: flex;
  gap: 10px;
  width: 100%;
  min-width: 0;
}

.ai-message.user {
  flex-direction: row-reverse;
}

.ai-message-avatar {
  flex: 0 0 auto;
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  border-radius: 10px;
  background: #e8eef5;
  color: #334155;
  font-size: 0.78rem;
  font-weight: 800;
}

.ai-message.assistant .ai-message-avatar {
  background: linear-gradient(135deg, rgba(2, 132, 199, 0.18), rgba(234, 88, 12, 0.16));
  color: #075985;
}

.ai-message-body {
  display: grid;
  gap: 7px;
  min-width: 0;
  max-width: min(860px, calc(100% - 42px));
  padding: 12px 14px;
  border: 1px solid rgba(148, 163, 184, 0.2);
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.9);
}

.ai-message.user .ai-message-body {
  max-width: min(720px, calc(100% - 42px));
  border-color: rgba(2, 132, 199, 0.18);
  background: #eaf6ff;
}

.ai-message-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: #64748b;
  font-size: 0.78rem;
}

.ai-message-meta strong {
  color: #0f172a;
}

.user-content {
  margin: 0;
  color: #0f172a;
  font-size: 0.94rem;
  line-height: 1.62;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.stream-cursor {
  width: 7px;
  height: 16px;
  display: inline-block;
  border-radius: 999px;
  background: #0284c7;
  animation: cursor-blink 0.95s ease-in-out infinite;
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
  .ai-message-avatar {
    width: 28px;
    height: 28px;
    border-radius: 8px;
  }

  .ai-message-body,
  .ai-message.user .ai-message-body {
    max-width: calc(100% - 38px);
  }

  .inline-tool-call-list {
    max-width: calc(100% - 38px);
    margin-left: 38px;
  }
}
</style>
