<template>
  <section class="ai-task-console-page">
    <div class="ai-console-shell">
      <aside class="conversation-rail">
        <div class="rail-head">
          <div>
            <p class="eyebrow">AI</p>
            <h3>会话</h3>
          </div>
          <button class="icon-action" type="button" :disabled="sending || confirming" @click="startNewConversation">
            新建
          </button>
        </div>

        <div class="history-list">
          <div
            v-for="conversation in conversations"
            :key="conversation.id"
            class="history-item"
            :class="{ active: conversation.id === activeConversationId }"
          >
            <button class="history-open" type="button" @click="openConversation(conversation.id)">
              <span class="history-title">{{ conversation.title }}</span>
              <span class="history-time">{{ formatShortDate(conversation.updatedAt) }}</span>
            </button>
            <button
              class="history-delete"
              type="button"
              title="删除会话"
              :disabled="sending || confirming || deletingConversationId === conversation.id"
              @click="deleteConversation(conversation)"
            >
              ×
            </button>
          </div>
        </div>
        <p v-if="!conversations.length" class="rail-empty">暂无会话</p>
      </aside>

      <section class="chat-panel">
        <header class="chat-header">
          <div class="chat-title">
            <p class="eyebrow">AI任务控制台</p>
            <h2>{{ activeConversation?.title || '开放式任务对话' }}</h2>
            <p>输入任务名、数据源名或表名，系统识别意图后注入 SQL、日志、运行记录、表结构或可执行接口。</p>
          </div>
          <div class="capability-strip" aria-label="支持能力">
            <AIContextPill label="任务排查" />
            <AIContextPill label="SQL 检查" />
            <AIContextPill label="运行日志" />
            <AIContextPill label="刷新库表" />
            <AIContextPill label="连接测试" />
          </div>
        </header>

        <main ref="chatSurfaceRef" class="chat-thread" @scroll="handleThreadScroll">
          <div v-if="!messages.length" class="prompt-board">
            <button
              v-for="example in examples"
              :key="example"
              type="button"
              :disabled="sending || confirming"
              @click="draft = example"
            >
              {{ example }}
            </button>
          </div>

          <AIMessageList
            v-else
            :messages="messages"
            :tool-calls="toolCalls"
            :streaming-message-id="streamingMessageId"
            :confirming-tool-call-id="confirmingToolCallId"
            @confirm-tool-call="confirmToolCall"
          />
        </main>

        <footer class="chat-footer">
          <p v-if="statusText" class="status-line">{{ statusText }}</p>
          <AIChatComposer
            v-model="draft"
            :disabled="sending || confirming"
            :loading="sending"
            @submit="sendMessage"
          />
          <p v-if="errorMessage" class="notice-banner error">{{ errorMessage }}</p>
        </footer>
      </section>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'

import { aiApi } from '../api/ai'
import AIChatComposer from '../components/ai/AIChatComposer.vue'
import AIContextPill from '../components/ai/AIContextPill.vue'
import AIMessageList from '../components/ai/AIMessageList.vue'
import { aiTaskConsoleState } from '../stores/aiTaskConsoleState'
import type { AIConversation, AIMessage, AIToolCall } from '../types/ai'

const examples = [
  'users_sync 这个任务为什么失败？',
  '帮我检查 users_sync 的 SQL',
  '刷新 sample-mysql-users 的库表',
  '测试 clickhouse-prod 的连接'
]

const conversations = aiTaskConsoleState.conversations
const activeConversationId = aiTaskConsoleState.activeConversationId
const messages = aiTaskConsoleState.messages
const toolCalls = aiTaskConsoleState.toolCalls
const draft = aiTaskConsoleState.draft
const sending = aiTaskConsoleState.sending
const confirmingToolCallId = aiTaskConsoleState.confirmingToolCallId
const deletingConversationId = aiTaskConsoleState.deletingConversationId
const streamingMessageId = aiTaskConsoleState.streamingMessageId
const statusText = aiTaskConsoleState.statusText
const errorMessage = aiTaskConsoleState.errorMessage
const chatSurfaceRef = ref<HTMLElement | null>(null)
const shouldStickToBottom = ref(true)

const confirming = computed(() => confirmingToolCallId.value !== '')
const activeConversation = computed(() =>
  conversations.value.find((conversation) => conversation.id === activeConversationId.value)
)

function formatShortDate(value: string) {
  if (!value) return ''
  return new Date(value).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
}

async function loadConversations() {
  conversations.value = await aiApi.listConversations()
}

async function openConversation(conversationId: string) {
  activeConversationId.value = conversationId
  errorMessage.value = ''
  statusText.value = ''
  const [nextMessages, nextToolCalls] = await Promise.all([
    aiApi.listMessages(conversationId),
    aiApi.listToolCalls(conversationId)
  ])
  messages.value = nextMessages
  toolCalls.value = nextToolCalls
  await scrollToBottom(true)
}

function startNewConversation() {
  activeConversationId.value = ''
  messages.value = []
  toolCalls.value = []
  streamingMessageId.value = ''
  statusText.value = ''
  errorMessage.value = ''
}

async function deleteConversation(conversation: AIConversation) {
  if (sending.value || confirming.value) return
  const confirmed = window.confirm(`删除会话「${conversation.title}」？`)
  if (!confirmed) return

  deletingConversationId.value = conversation.id
  errorMessage.value = ''
  try {
    await aiApi.deleteConversation(conversation.id)
    conversations.value = conversations.value.filter((item) => item.id !== conversation.id)
    if (activeConversationId.value === conversation.id) {
      startNewConversation()
    }
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '删除会话失败'
  } finally {
    deletingConversationId.value = ''
  }
}

async function sendMessage() {
  const message = draft.value.trim()
  if (!message || sending.value) return

  const createdAt = new Date().toISOString()
  const tempUserId = `local-user-${Date.now()}`
  const tempAssistantId = `local-assistant-${Date.now()}`
  const tempConversationId = activeConversationId.value || 'pending'
  const tempUser: AIMessage = {
    id: tempUserId,
    conversationId: tempConversationId,
    role: 'user',
    content: message,
    createdAt
  }
  const tempAssistant: AIMessage = {
    id: tempAssistantId,
    conversationId: tempConversationId,
    role: 'assistant',
    content: '',
    createdAt
  }

  draft.value = ''
  sending.value = true
  errorMessage.value = ''
  statusText.value = '正在识别意图并注入上下文...'
  streamingMessageId.value = tempAssistantId
  messages.value.push(tempUser, tempAssistant)
  shouldStickToBottom.value = true
  await scrollToBottom(true)

  try {
    const streamResult = await aiApi.sendMessageStream(
      {
        conversationId: activeConversationId.value || undefined,
        message,
        context: {
          page: 'ai_task_console'
        }
      },
      {
        onStart(meta) {
          if (meta.conversationId) {
            activeConversationId.value = meta.conversationId
          }
          if (meta.userMessageId) {
            replaceMessage(tempUserId, {
              ...tempUser,
              id: meta.userMessageId,
              conversationId: meta.conversationId || tempConversationId
            })
          }
        },
        onDelta(chunk) {
          const assistant = messages.value.find((item) => item.id === tempAssistantId)
          if (assistant) {
            assistant.content += chunk
          }
          void scrollToBottom()
        }
      }
    )

    if (streamResult.conversationId) {
      activeConversationId.value = streamResult.conversationId
      const [nextMessages, nextToolCalls] = await Promise.all([
        aiApi.listMessages(streamResult.conversationId),
        aiApi.listToolCalls(streamResult.conversationId)
      ])
      messages.value = nextMessages
      toolCalls.value = nextToolCalls
    } else {
      replaceMessage(tempAssistantId, {
        ...tempAssistant,
        content: streamResult.content
      })
    }
    await loadConversations()
  } catch (error) {
    replaceMessage(tempAssistantId, {
      ...tempAssistant,
      content: '处理失败：' + (error instanceof Error ? error.message : '发送失败')
    })
    errorMessage.value = error instanceof Error ? error.message : '发送失败'
  } finally {
    sending.value = false
    streamingMessageId.value = ''
    statusText.value = ''
    await scrollToBottom()
  }
}

async function confirmToolCall(toolCallId: string) {
  confirmingToolCallId.value = toolCallId
  errorMessage.value = ''
  try {
    const response = await aiApi.confirmToolCall(toolCallId)
    appendMessage(response.assistantMessage)
    mergeToolCalls(response.toolCalls ?? [])
    await loadConversations()
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '执行失败'
  } finally {
    confirmingToolCallId.value = ''
  }
}

function appendMessage(message?: AIMessage) {
  if (!message) return
  const index = messages.value.findIndex((item) => item.id === message.id)
  if (index >= 0) {
    messages.value.splice(index, 1, message)
    return
  }
  messages.value.push(message)
}

function replaceMessage(currentId: string, message: AIMessage) {
  const index = messages.value.findIndex((item) => item.id === currentId)
  if (index >= 0) {
    messages.value.splice(index, 1, message)
    return
  }
  const existingIndex = messages.value.findIndex((item) => item.id === message.id)
  if (existingIndex >= 0) {
    messages.value.splice(existingIndex, 1, message)
    return
  }
  appendMessage(message)
}

function mergeToolCalls(calls: AIToolCall[]) {
  for (const call of calls) {
    const index = toolCalls.value.findIndex((item) => item.id === call.id)
    if (index >= 0) {
      toolCalls.value.splice(index, 1, call)
    } else {
      toolCalls.value.push(call)
    }
  }
}

function handleThreadScroll() {
  const surface = chatSurfaceRef.value
  if (!surface) return
  shouldStickToBottom.value = surface.scrollTop + surface.clientHeight >= surface.scrollHeight - 80
}

async function scrollToBottom(force = false) {
  await nextTick()
  const surface = chatSurfaceRef.value
  if (!surface) return
  if (!force && !shouldStickToBottom.value) return
  surface.scrollTop = surface.scrollHeight
  shouldStickToBottom.value = true
}

watch(
  messages,
  () => {
    void scrollToBottom()
  },
  { deep: true }
)

onMounted(async () => {
  try {
    await loadConversations()
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '加载 AI 会话失败'
  }
})
</script>

<style scoped>
.ai-task-console-page {
  width: 100%;
  height: calc(100vh - 126px);
  min-height: 0;
  display: grid;
  min-width: 0;
}

:global(.content-surface:has(.ai-task-console-page)) {
  display: grid;
  padding: 0;
  overflow: hidden;
}

.ai-console-shell {
  display: grid;
  grid-template-columns: 224px minmax(0, 1fr);
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  border: 1px solid rgba(15, 23, 42, 0.08);
  border-radius: 18px;
  background: rgba(255, 255, 255, 0.76);
  box-shadow: 0 16px 40px rgba(37, 99, 235, 0.08);
  backdrop-filter: blur(12px);
}

.conversation-rail {
  display: grid;
  grid-template-rows: auto minmax(0, 1fr) auto;
  gap: 12px;
  min-width: 0;
  padding: 14px;
  border-right: 1px solid rgba(148, 163, 184, 0.2);
  background: rgba(248, 250, 252, 0.78);
}

.rail-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.rail-head h3,
.chat-title h2 {
  margin: 0;
}

.icon-action {
  flex: 0 0 auto;
  border: 1px solid rgba(148, 163, 184, 0.26);
  border-radius: 10px;
  padding: 7px 10px;
  background: #ffffff;
  color: #334155;
  cursor: pointer;
  font-size: 0.82rem;
  font-weight: 700;
}

.icon-action:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.history-list {
  display: grid;
  align-content: start;
  gap: 6px;
  min-height: 0;
  overflow: auto;
}

.history-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 6px;
  width: 100%;
  min-width: 0;
  border: 1px solid transparent;
  border-radius: 8px;
  padding: 4px;
  background: transparent;
  color: inherit;
}

.history-item:hover,
.history-item.active {
  border-color: rgba(2, 132, 199, 0.22);
  background: #ffffff;
}

.history-open {
  display: grid;
  gap: 4px;
  min-width: 0;
  border: none;
  padding: 5px 6px;
  background: transparent;
  color: inherit;
  cursor: pointer;
  text-align: left;
}

.history-delete {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: #94a3b8;
  cursor: pointer;
  font-size: 1.1rem;
  line-height: 1;
}

.history-delete:hover:not(:disabled) {
  background: #fee2e2;
  color: #b91c1c;
}

.history-delete:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

.history-title {
  min-width: 0;
  overflow: hidden;
  color: #0f172a;
  font-size: 0.88rem;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.history-time,
.rail-empty,
.status-line {
  color: #64748b;
  font-size: 0.78rem;
}

.rail-empty {
  margin: 0;
}

.chat-panel {
  display: grid;
  grid-template-rows: auto minmax(0, 1fr) auto;
  min-width: 0;
  min-height: 0;
  background: rgba(255, 255, 255, 0.62);
}

.chat-header {
  display: grid;
  gap: 12px;
  padding: 18px 22px 14px;
  border-bottom: 1px solid rgba(148, 163, 184, 0.18);
}

.chat-title {
  display: grid;
  gap: 5px;
}

.chat-title h2 {
  color: #0f172a;
  font-size: 1.35rem;
  line-height: 1.3;
  overflow-wrap: anywhere;
}

.chat-title p:last-child {
  max-width: 820px;
  margin: 0;
  color: #475569;
  line-height: 1.65;
}

.capability-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.chat-thread {
  min-height: 0;
  overflow: auto;
  padding: 22px;
  background:
    linear-gradient(180deg, rgba(248, 250, 252, 0.88), rgba(255, 255, 255, 0.72));
}

.prompt-board {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  max-width: 760px;
  margin: min(12vh, 96px) auto 0;
}

.prompt-board button {
  min-height: 54px;
  border: 1px solid rgba(148, 163, 184, 0.22);
  border-radius: 8px;
  padding: 12px 14px;
  background: #ffffff;
  color: #334155;
  cursor: pointer;
  line-height: 1.45;
  text-align: left;
  overflow-wrap: anywhere;
}

.prompt-board button:hover:not(:disabled) {
  border-color: rgba(2, 132, 199, 0.28);
  box-shadow: 0 10px 24px rgba(15, 23, 42, 0.06);
}

.chat-footer {
  display: grid;
  gap: 8px;
  padding: 14px 22px 18px;
  border-top: 1px solid rgba(148, 163, 184, 0.18);
  background: rgba(248, 250, 252, 0.72);
}

.status-line {
  margin: 0;
}

.chat-footer .notice-banner {
  margin: 0;
}

@media (max-width: 980px) {
  .ai-task-console-page {
    height: calc(100vh - 126px);
    min-height: 0;
  }

  .ai-console-shell {
    grid-template-columns: 1fr;
    min-height: 0;
  }

  .conversation-rail {
    grid-template-rows: auto auto;
    border-right: none;
    border-bottom: 1px solid rgba(148, 163, 184, 0.2);
  }

  .history-list {
    grid-auto-flow: column;
    grid-auto-columns: minmax(178px, 220px);
    overflow-x: auto;
  }
}

@media (max-width: 640px) {
  .ai-task-console-page {
    min-height: 0;
  }

  .ai-console-shell {
    min-height: calc(100vh - 86px);
  }

  .ai-console-shell {
    border-radius: 14px;
  }

  .chat-header,
  .chat-thread,
  .chat-footer {
    padding-left: 14px;
    padding-right: 14px;
  }

  .prompt-board {
    grid-template-columns: 1fr;
    margin-top: 20px;
  }

}
</style>
