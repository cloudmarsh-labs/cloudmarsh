<template>
  <section class="ai-task-console-page">
    <div class="ai-console-shell">
      <aside class="conversation-rail">
        <div class="rail-head">
          <div>
            <p class="eyebrow">AI</p>
            <h3>会话</h3>
          </div>
          <a-button size="small" :disabled="sending || confirming" @click="startNewConversation">
            <template #icon><PlusOutlined /></template>
            新建
          </a-button>
        </div>

        <Conversations
          class="ai-conversations"
          :items="conversationItems"
          :active-key="activeConversationId"
          :menu="conversationMenu"
          :on-active-change="openConversation"
        />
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
            :key="composerKey"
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
import { computed, h, nextTick, onMounted, ref, watch } from 'vue'
import { Conversations } from 'ant-design-x-vue'
import { DeleteOutlined, PlusOutlined } from '@ant-design/icons-vue'
import type { MenuProps } from 'ant-design-vue'

import { aiApi } from '../api/ai'
import AIChatComposer from '../components/ai/AIChatComposer.vue'
import AIContextPill from '../components/ai/AIContextPill.vue'
import AIMessageList from '../components/ai/AIMessageList.vue'
import { aiTaskConsoleState } from '../stores/aiTaskConsoleState'
import type { AIConversation, AIMessage, AIToolCall } from '../types/ai'
import '../styles/ai-task-console.css'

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
const composerKey = ref(0)

const confirming = computed(() => confirmingToolCallId.value !== '')
const activeConversation = computed(() =>
  conversations.value.find((conversation) => conversation.id === activeConversationId.value)
)

const conversationItems = computed(() =>
  conversations.value.map((conversation) => ({
    key: conversation.id,
    label: conversation.title,
    timestamp: new Date(conversation.updatedAt).getTime()
  }))
)

function conversationMenu(item: { key: string }): MenuProps {
  return {
    items: [
      {
        key: 'delete',
        label: '删除会话',
        danger: true,
        disabled: sending.value || confirming.value || deletingConversationId.value === item.key,
        icon: h(DeleteOutlined)
      }
    ],
    onClick: ({ key }) => {
      if (String(key) !== 'delete') return
      const conversation = conversations.value.find((current) => current.id === item.key)
      if (conversation) {
        void deleteConversation(conversation)
      }
    }
  }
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

async function sendMessage(submittedMessage?: string) {
  const message = (submittedMessage ?? draft.value).trim()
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
  composerKey.value += 1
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
