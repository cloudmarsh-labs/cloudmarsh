<template>
  <Page title="AI 任务控制台">
    <template #extra>
      <Space>
        <Button v-if="aiEnabled" @click="router.push('/lakehouse/ai-diagnosis')">失败任务诊断</Button>
      </Space>
    </template>
    <section class="ai-task-console-page">
    <div class="ai-console-shell">
      <aside class="conversation-rail">
        <div class="rail-head">
          <div>
            <h3>会话</h3>
          </div>
          <a-button size="small" :disabled="sending" @click="startNewConversation">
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
          <h2>{{ activeConversation?.title || '新会话' }}</h2>
          </div>
        </header>

        <main ref="threadRef" class="chat-thread" @scroll="handleScroll">
          <div v-if="!activeConversation?.messages.length" class="prompt-board">
            <button
              v-for="example in examples"
              :key="example"
              type="button"
              :disabled="sending"
              @click="draft = example"
            >
              {{ example }}
            </button>
          </div>

          <div v-else class="dsh-thread">
            <div
              v-for="message in activeConversation.messages"
              :key="message.id"
              class="dsh-turn"
            >
              <Bubble
                v-if="message.role === 'user' || message.content"
                class="dsh-bubble"
                :class="[`is-${message.role}`, { 'is-error': message.error }]"
                :placement="message.role === 'user' ? 'end' : 'start'"
                :variant="message.role === 'user' ? 'filled' : 'outlined'"
                shape="corner"
                :content="message.content"
              >
                <template #avatar>
                  <span class="dsh-avatar">{{ message.role === 'user' ? '你' : 'AI' }}</span>
                </template>
                <template #message>
                  <MarkdownContent v-if="message.role === 'assistant'" :content="message.content" />
                  <p v-else class="dsh-message-text">{{ message.content }}</p>
                </template>
              </Bubble>
              <section
                v-if="message.role === 'assistant' && visibleTools(message.tools).length"
                class="dsh-tool-list"
              >
                <DSHToolCard
                  v-for="tool in visibleTools(message.tools)"
                  :key="tool.toolCallId"
                  :event="tool"
                />
              </section>

              <details
                v-if="executionTools(message.tools).length"
                class="dsh-execution"
              >
                <summary>
                  <span v-if="sending && streamingMessageId === message.id" class="dsh-execution-running">
                    <span class="dsh-execution-dot" />
                    正在执行：{{ currentStepLabel(message.tools) }}
                  </span>
                  <span v-else>执行过程 · {{ executionTools(message.tools).length }} 步</span>
                </summary>
                <div class="dsh-execution-list">
                  <div v-for="tool in executionTools(message.tools)" :key="tool.toolCallId" class="dsh-execution-item">
                    <span class="dsh-execution-state">{{ toolState(tool) }}</span>
                    <div>
                      <strong>{{ toolDescription(tool) }}</strong>
                      <code v-if="toolCommand(tool)">{{ toolCommand(tool) }}</code>
                    </div>
                  </div>
                </div>
              </details>

            </div>

          </div>
        </main>

        <footer class="chat-footer">
          <p v-if="statusText && !sending" class="status-line">{{ statusText }}</p>
          <div class="dsh-composer-row" :class="{ 'is-sending': sending }">
            <Sender
              class="dsh-composer"
              :value="draft"
              :loading="false"
              :disabled="sending"
              :send-disabled="!draft.trim()"
              placeholder="输入任务或 SQL，Enter 发送"
              submit-type="enter"
              :auto-size="{ minRows: 1, maxRows: 4 }"
              @update:value="draft = $event"
              @submit="sendMessage"
            />
            <a-button
              v-if="!sending"
              class="dsh-send-btn"
              shape="circle"
              type="primary"
              aria-label="发送"
              :disabled="!draft.trim()"
              @click="sendMessage()"
            >
              <template #icon><ArrowUpOutlined /></template>
            </a-button>
            <a-button
              v-else
              class="dsh-stop-btn"
              shape="circle"
              danger
              aria-label="停止"
              :loading="stopping"
              @click="stopStreaming"
            >
              <template #icon><span class="dsh-stop-square" /></template>
            </a-button>
          </div>
          <p v-if="errorMessage" class="notice-banner error">{{ errorMessage }}</p>
        </footer>
      </section>
    </div>

    <a-modal
      :open="Boolean(currentQuestion)"
      title="需要你确认"
      :closable="false"
      :mask-closable="false"
      :footer="null"
    >
      <div v-if="currentQuestion" class="dsh-question">
        <p>继续前需要你做一个选择：</p>
        <section v-for="item in currentQuestion.questions" :key="item.id" class="dsh-question-item">
          <strong v-if="item.header">{{ item.header }}</strong>
          <p>{{ item.question }}</p>
          <pre v-if="item.detail">{{ item.detail }}</pre>
          <a-select
            v-if="item.multiSelect"
            v-model:value="ensureQuestionDraft(item.id).selected"
            mode="multiple"
            style="width: 100%"
            :options="questionOptions(item)"
            placeholder="选择答案"
          />
          <a-select
            v-else
            v-model:value="ensureQuestionDraft(item.id).single"
            style="width: 100%"
            :options="questionOptions(item)"
            placeholder="选择答案"
            allow-clear
          />
          <a-input
            v-model:value="ensureQuestionDraft(item.id).custom"
            style="margin-top: 8px"
            placeholder="其他答案（可选）"
          />
        </section>
        <p class="dsh-permission-note">提交后继续执行；跳过本次问题。</p>
        <a-space>
          <a-button :loading="questionResolving" @click="answerCurrentQuestion(true)">跳过</a-button>
          <a-button type="primary" :loading="questionResolving" @click="answerCurrentQuestion(false)">提交</a-button>
        </a-space>
      </div>
    </a-modal>

    <a-modal
      :open="Boolean(currentPermission)"
      title="高风险操作确认"
      :closable="false"
      :mask-closable="false"
      :footer="null"
    >
      <div v-if="currentPermission" class="dsh-permission">
        <p>请求执行高风险操作，需要你确认：</p>
        <strong>{{ currentPermission.title || '平台操作' }}</strong>
        <pre>{{ currentPermission.command || '(命令内容未提供)' }}</pre>
        <p class="dsh-permission-note">拒绝后，本次操作不会执行；允许后仅授权这一次请求。</p>
        <a-space>
          <a-button :loading="permissionResolving" @click="resolvePermission(false)">拒绝</a-button>
          <a-button type="primary" danger :loading="permissionResolving" @click="resolvePermission(true)">允许执行</a-button>
        </a-space>
      </div>
    </a-modal>
    </section>
  </Page>
</template>

<script setup lang="ts">
import { computed, h, nextTick, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Bubble, Conversations, Sender } from 'ant-design-x-vue'
import { ArrowUpOutlined, CheckCircleOutlined, CloseCircleOutlined, DeleteOutlined, LoadingOutlined, PlusOutlined } from '@ant-design/icons-vue'
import type { MenuProps } from 'ant-design-vue'
import { Button, Space } from 'ant-design-vue'
import { Page } from '@vben/common-ui'

import { answerDSHConsoleQuestion, cancelDSHConsole, resolveDSHConsolePermission, streamDSHConsole } from '#/api/dsh/console'
import type { DSHConsolePermission, DSHConsoleQuestion, DSHConsoleToolEvent, DSHQuestion } from '#/api/dsh/console'
import { dshConsoleStore } from '#/api/dsh/storage'
import { aiEnabled } from '#/platform-features'
import type { StoredToolCall } from '#/api/dsh/storage'
import DSHToolCard from '../../../legacy/components/ai/DSHToolCard.vue'
import MarkdownContent from '../../../legacy/components/ai/MarkdownContent.vue'
import '../../../legacy/styles/ai-task-console.css'

defineOptions({ name: 'AITaskConsoleView' })

const router = useRouter()

const examples = [
  'users_sync 这个任务为什么失败？',
  '帮我看看最近失败任务的日志',
  '把当前 FlinkSQL 的并行度建议一下',
  '这个任务资源不足，帮我看看能不能扩容'
]

type ChatMessage = {
  id: string
  role: 'user' | 'assistant'
  content: string
  createdAt: string
  error?: boolean
  tools?: DSHConsoleToolEvent[]
}

type ConsoleConversation = {
  id: string
  title: string
  createdAt: string
  updatedAt: string
  messages: ChatMessage[]
}

const conversations = ref<ConsoleConversation[]>([])
const activeConversationId = ref('')
const draft = ref('')
const creating = ref(false)
const streamingMessageId = ref('')
const statusText = ref('')
const errorMessage = ref('')
const pendingPermissions = ref<DSHConsolePermission[]>([])
const pendingQuestions = ref<DSHConsoleQuestion[]>([])
const questionDrafts = reactive<Record<string, { single: string; selected: string[]; custom: string }>>({})
const questionResolving = ref(false)
const permissionResolving = ref(false)
const stopping = ref(false)
const threadRef = ref<HTMLElement | null>(null)
let shouldStickToBottom = true

type StreamState = {
  controller: AbortController
  current: ChatMessage
  statusText: string
}

const streamStates = new Map<string, StreamState>()
const conversationStatus = reactive<Record<string, 'running' | 'done' | 'error'>>({})
const sending = computed(() => streamStates.has(activeConversationId.value))

const activeConversation = computed(() =>
  conversations.value.find((conversation) => conversation.id === activeConversationId.value) || null
)

const currentPermission = computed(() => pendingPermissions.value[0] || null)
const currentQuestion = computed(() => pendingQuestions.value[0] || null)

const conversationItems = computed(() =>
  conversations.value.map((conversation) => {
    const status = conversationStatus[conversation.id]
    const icon = status === 'running'
      ? h(LoadingOutlined, { spin: true, class: 'dsh-conversation-icon is-running' })
      : status === 'done'
        ? h(CheckCircleOutlined, { class: 'dsh-conversation-icon is-success' })
        : status === 'error'
          ? h(CloseCircleOutlined, { class: 'dsh-conversation-icon is-failed' })
          : undefined
    return {
      key: conversation.id,
      label: conversation.title,
      timestamp: new Date(conversation.updatedAt).getTime(),
      icon
    }
  })
)

function newId(prefix: string) {
  return `${prefix}-${globalThis.crypto?.randomUUID?.() || Date.now()}`
}

function storedToolToEvent(tool: StoredToolCall): DSHConsoleToolEvent {
  let output: Record<string, unknown> = {}
  let input: unknown = null
  try {
    output = JSON.parse(tool.outputJson || '{}') as Record<string, unknown>
  } catch { /* ignore malformed legacy output */ }
  try {
    input = JSON.parse(tool.inputJson || 'null')
  } catch { /* ignore malformed legacy input */ }
  const status = ['completed', 'success'].includes(tool.status)
    ? 'completed'
    : ['failed', 'error'].includes(tool.status)
      ? 'failed'
      : ['in_progress', 'running'].includes(tool.status)
        ? 'in_progress'
        : 'pending'
  return {
    event: 'tool_call_update',
    toolCallId: tool.id,
    title: String(output.title || tool.toolName || ''),
    name: String(output.name || ''),
    kind: String(output.kind || ''),
    status,
    content: String(output.content || ''),
    rawInput: input,
    rawOutput: Object.keys(output).length ? output.rawOutput ?? output : null,
    messageId: tool.messageId
  }
}

async function loadConversation(id: string) {
  const conversation = conversations.value.find((item) => item.id === id)
  if (!conversation) return
  const [messages, tools] = await Promise.all([
    dshConsoleStore.listMessages(id),
    dshConsoleStore.listTools(id)
  ])
  const events = tools.map(storedToolToEvent)
  conversation.messages = messages.map((message) => ({
    id: message.id,
    role: message.role,
    content: message.content,
    createdAt: message.createdAt,
    tools: message.role === 'assistant'
      ? events.filter((tool) => tool.messageId === message.id)
      : undefined
  }))
}

async function loadAll() {
  try {
    const stored = await dshConsoleStore.listConversations()
    conversations.value = stored.map((conversation) => ({
      id: conversation.id,
      title: conversation.title,
      createdAt: conversation.createdAt,
      updatedAt: conversation.updatedAt,
      messages: []
    }))
    if (!conversations.value.length) {
      await startNewConversation()
      return
    }
    const firstConversation = conversations.value[0]
    if (!firstConversation) return
    activeConversationId.value = firstConversation.id
    await loadConversation(activeConversationId.value)
    await scrollToBottom(true)
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '加载会话失败'
  }
}

async function startNewConversation() {
  if (creating.value) return
  creating.value = true
  try {
    const id = newId('conv')
    const created = await dshConsoleStore.createConversation({ id, title: '新会话' })
    const conversation: ConsoleConversation = {
      id: created.id,
      title: created.title,
      createdAt: created.createdAt,
      updatedAt: created.updatedAt,
      messages: []
    }
    conversations.value.unshift(conversation)
    activeConversationId.value = conversation.id
    statusText.value = ''
    errorMessage.value = ''
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '创建会话失败'
  } finally {
    creating.value = false
  }
}

async function openConversation(id: string) {
  if (id === activeConversationId.value) return
  activeConversationId.value = id
  errorMessage.value = ''
  const stream = streamStates.get(id)
  if (stream) {
    statusText.value = stream.statusText
    streamingMessageId.value = stream.current.id
    await scrollToBottom(true)
    return
  }
  statusText.value = ''
  streamingMessageId.value = ''
  try {
    await loadConversation(id)
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '加载会话失败'
  }
  await scrollToBottom(true)
}

function conversationMenu(item: { key: string }): MenuProps {
  return {
    items: [{
      key: 'delete',
      label: '删除会话',
      danger: true,
      disabled: sending.value,
      icon: h(DeleteOutlined)
    }],
    onClick: ({ key }) => {
      if (String(key) !== 'delete') return
      void deleteConversation(item.key)
    }
  }
}

async function deleteConversation(id: string) {
  if (streamStates.has(id)) return
  try {
    await dshConsoleStore.deleteConversation(id)
    conversations.value = conversations.value.filter((conversation) => conversation.id !== id)
    if (activeConversationId.value === id) {
      activeConversationId.value = conversations.value[0]?.id || ''
      if (activeConversationId.value) await loadConversation(activeConversationId.value)
    }
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '删除会话失败'
  }
}

function visibleTools(tools: DSHConsoleToolEvent[] | undefined) {
  return (tools || []).filter((tool) => {
    if (tool.title === 'FlinkSQL 修改') return true
    if (tool.status !== 'completed') return false
    const text = `${tool.content || ''}\n${JSON.stringify(tool.rawOutput || null)}`
    return text.includes('"before"') && text.includes('"after"')
  })
}

function extractPartialJsonString(source: string, field: string) {
  const key = `"${field}"`
  const keyIndex = source.indexOf(key)
  if (keyIndex < 0) return ''
  let index = source.indexOf(':', keyIndex + key.length)
  if (index < 0) return ''
  index += 1
  while (index < source.length && /\s/.test(source.charAt(index))) index += 1
  if (source[index] !== '"') return ''
  index += 1
  let escaped = false
  let output = ''
  for (; index < source.length; index += 1) {
    const char = source[index]
    if (escaped) {
      if (char === 'n') output += '\n'
      else if (char === 'r') output += '\r'
      else if (char === 't') output += '\t'
      else if (char === '"' || char === '\\' || char === '/') output += char
      else output += char
      escaped = false
      continue
    }
    if (char === '\\') {
      escaped = true
      continue
    }
    if (char === '"') break
    output += char
  }
  return output
}

function isPlatformTool(tool: DSHConsoleToolEvent) {
  if (tool.title === 'skill' || tool.name === 'skill' || tool.title === 'read') return false
  const input = tool.rawInput
  if (!input || typeof input !== 'object') return false
  const command = String((input as { command?: unknown }).command || '')
  return command.includes('lakehouse-agent') || command.includes('platform-api')
}

function executionTools(tools: DSHConsoleToolEvent[] | undefined) {
  return (tools || []).filter(isPlatformTool)
}

function toolCommand(tool: DSHConsoleToolEvent) {
  const input = tool.rawInput
  if (!input || typeof input !== 'object') return ''
  const command = String((input as { command?: unknown }).command || '')
  if (!command || /token\.json|printenv|export\s+LAKEHOUSE/.test(command)) return ''
  return command.slice(0, 500)
}

function toolDescription(tool: DSHConsoleToolEvent) {
  const input = tool.rawInput
  if (input && typeof input === 'object') {
    const description = (input as { description?: unknown }).description
    if (typeof description === 'string' && description.trim()) return description.trim()
  }
  return '执行平台命令'
}

function toolState(tool: DSHConsoleToolEvent) {
  if (tool.status === 'completed') return '✓'
  if (tool.status === 'failed') return '✗'
  if (tool.status === 'in_progress') return '…'
  return '·'
}

function currentStepLabel(tools: DSHConsoleToolEvent[] | undefined) {
  const list = executionTools(tools)
  const running = [...list].reverse().find((tool) => tool.status === 'in_progress')
  return list.length ? toolDescription(running ?? list[list.length - 1]!) : '执行平台命令'
}

async function sendMessage(submitted?: string) {
  const text = (submitted ?? draft.value).trim()
  if (!text || streamStates.has(activeConversationId.value)) return
  if (!activeConversation.value) await startNewConversation()
  const conversation = activeConversation.value
  if (!conversation) return

  draft.value = ''
  errorMessage.value = ''
  statusText.value = '处理中...'
  shouldStickToBottom = true

  const now = new Date().toISOString()
  const userMessage: ChatMessage = {
    id: newId('user'),
    role: 'user',
    content: text,
    createdAt: now
  }
  let assistantMessage: ChatMessage = {
    id: newId('assistant'),
    role: 'assistant',
    content: '',
    createdAt: now
  }
  const assistantMessages: ChatMessage[] = [assistantMessage]
  conversation.messages.push(userMessage, assistantMessage)
  streamingMessageId.value = assistantMessage.id
  if (conversation.title === '新会话') conversation.title = text.slice(0, 32)
  conversation.updatedAt = now
  await scrollToBottom(true)

  await dshConsoleStore.addMessage(conversation.id, {
    id: userMessage.id,
    role: 'user',
    content: text
  }).catch((error) => {
    errorMessage.value = error instanceof Error ? error.message : '用户消息保存失败'
  })

  const controller = new AbortController()
  const streamState: StreamState = { controller, current: assistantMessage, statusText: '处理中...' }
  streamStates.set(conversation.id, streamState)
  conversationStatus[conversation.id] = 'running'
  let needsNewAssistant = false
  let segmentBuffer = ''
  let suppressStructured = false

  function startAssistantSegment() {
    if (!needsNewAssistant) return assistantMessage
    assistantMessage = {
      id: newId('assistant'),
      role: 'assistant',
      content: '',
      createdAt: new Date().toISOString()
    }
    assistantMessages.push(assistantMessage)
    conversation!.messages.push(assistantMessage)
    streamingMessageId.value = assistantMessage.id
    needsNewAssistant = false
    segmentBuffer = ''
    suppressStructured = false
    return assistantMessage
  }

  try {
    await streamDSHConsole({ message: text, conversationId: conversation.id }, {
      signal: controller.signal,
      onDelta: (chunk) => {
        startAssistantSegment()
        segmentBuffer += chunk
        const trimmed = segmentBuffer.trimStart()
        if (!suppressStructured && (/^```(?:json)?\s*\{/.test(trimmed) || trimmed.startsWith('{'))) {
          suppressStructured = true
        }
        if (suppressStructured) {
          const partial = extractPartialJsonString(segmentBuffer, 'message')
          if (partial) assistantMessage.content = partial
        } else {
          assistantMessage.content = segmentBuffer
        }
        conversation.updatedAt = new Date().toISOString()
        void scrollToBottom(false)
      },
      onPermission: (permission) => {
        pendingPermissions.value.push(permission)
      },
      onQuestion: (question) => {
        pendingQuestions.value.push(question)
        for (const item of question.questions) {
          if (!questionDrafts[item.id]) {
            questionDrafts[item.id] = { single: '', selected: [], custom: '' }
          }
        }
      },
      onTool: (tool) => {
        const content = typeof tool.content === 'string'
          && tool.content.includes('"before"')
          && tool.content.includes('"after"')
          ? tool.content.slice(0, 60000)
          : ''
        const safeTool = { ...tool, content, messageId: assistantMessage.id }
        let isNewTool = false
        if (!assistantMessage.tools) assistantMessage.tools = []
        const existing = assistantMessage.tools.find((item) => item.toolCallId === safeTool.toolCallId)
        if (existing) {
          if (safeTool.event) existing.event = safeTool.event
          if (safeTool.title) existing.title = safeTool.title
          if (safeTool.name) existing.name = safeTool.name
          if (safeTool.kind) existing.kind = safeTool.kind
          if (safeTool.status) existing.status = safeTool.status
          if (safeTool.content) existing.content = safeTool.content
          if (safeTool.rawInput != null) existing.rawInput = safeTool.rawInput
          if (safeTool.rawOutput != null) existing.rawOutput = safeTool.rawOutput
        } else {
          assistantMessage.tools.push(safeTool)
          isNewTool = true
        }
        if (isNewTool) {
          // A tool event is a real boundary. Whether text came before it or
          // not, later assistant text belongs to a new segment so DOM order
          // matches the DSH event order.
          needsNewAssistant = true
        }
        if (safeTool.status === 'in_progress' && isPlatformTool(safeTool)) {
          streamState.statusText = `正在执行：${toolDescription(safeTool)}`
          if (activeConversationId.value === conversation.id) statusText.value = streamState.statusText
        }
        conversation.updatedAt = new Date().toISOString()
        void scrollToBottom(false)
      },
      onDone: (result) => {
        startAssistantSegment()
        if (result.message) assistantMessage.content = result.message
        if (result.sql?.trim()) {
          if (!assistantMessage.tools) assistantMessage.tools = []
          const hasPlanCard = assistantMessage.tools.some((tool) => {
            const command = String((tool.rawInput as { command?: unknown } | null)?.command || '')
            const output = tool.rawOutput && typeof tool.rawOutput === 'object'
              ? tool.rawOutput as Record<string, unknown>
              : null
            return command.includes('job sql plan')
              || (typeof output?.before === 'string' && typeof output?.after === 'string')
          })
          if (hasPlanCard) {
            streamState.statusText = ''
            if (activeConversationId.value === conversation.id) statusText.value = ''
            return
          }
          const toolId = `sql-${assistantMessage.id}`
          const proposal: DSHConsoleToolEvent = {
            event: 'tool_call_update',
            toolCallId: toolId,
            title: 'FlinkSQL 修改',
            name: '',
            kind: 'edit',
            status: 'completed',
            content: '',
            rawInput: null,
            rawOutput: { after: result.sql },
            messageId: assistantMessage.id
          }
          const existing = assistantMessage.tools.find((tool) => tool.toolCallId === toolId)
          if (existing) Object.assign(existing, proposal)
          else assistantMessage.tools.push(proposal)
        }
        streamState.statusText = ''
        if (activeConversationId.value === conversation.id) statusText.value = ''
      }
    })
  } catch (error) {
    if (controller.signal.aborted) {
      assistantMessage.content = assistantMessage.content || '已停止。'
      conversationStatus[conversation.id] = 'done'
      streamState.statusText = '已停止'
      if (activeConversationId.value === conversation.id) statusText.value = '已停止'
    } else {
      const message = error instanceof Error ? error.message : 'DSH 请求失败'
      assistantMessage.error = true
      assistantMessage.content = /network|fetch/i.test(message)
        ? '连接中断，AI 可能仍在后台执行。刷新后可在会话记录中查看最新结果。'
        : message
      conversationStatus[conversation.id] = 'error'
      errorMessage.value = assistantMessage.content
      streamState.statusText = ''
      if (activeConversationId.value === conversation.id) statusText.value = ''
    }
  } finally {
    if (conversationStatus[conversation.id] === 'running') conversationStatus[conversation.id] = 'done'
    streamStates.delete(conversation.id)
    if (activeConversationId.value === conversation.id) {
      streamingMessageId.value = ''
      statusText.value = ''
    }
    pendingPermissions.value = []
    pendingQuestions.value = []
    for (const key of Object.keys(questionDrafts)) delete questionDrafts[key]
    conversation.updatedAt = new Date().toISOString()
    for (const message of assistantMessages) {
      if (message.content.trim()) await persistExchange(conversation, message)
    }
    await scrollToBottom(false)
  }
}

async function persistExchange(conversation: ConsoleConversation, assistantMessage: ChatMessage) {
  const tools = executionTools(assistantMessage.tools)
  if (!assistantMessage.content.trim() && !tools.length) return
  try {
    if (assistantMessage.content.trim()) {
      await dshConsoleStore.addMessage(conversation.id, {
        id: assistantMessage.id,
        role: 'assistant',
        content: assistantMessage.content
      })
    }
    for (const tool of tools) {
      await dshConsoleStore.upsertTool(conversation.id, {
        id: tool.toolCallId,
        messageId: assistantMessage.id,
        title: tool.title,
        name: tool.name,
        kind: tool.kind,
        status: tool.status,
        content: tool.content,
        rawInput: tool.rawInput,
        rawOutput: tool.rawOutput
      })
    }
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '会话保存失败'
  }
}

function questionOptions(question: DSHQuestion) {
  return (question.options || []).map((option) => ({ label: option.label, value: option.label }))
}

function ensureQuestionDraft(id: string) {
  return (questionDrafts[id] ||= { single: '', selected: [], custom: '' })
}

async function answerCurrentQuestion(skip = false) {
  const question = currentQuestion.value
  if (!question || questionResolving.value) return
  questionResolving.value = true
  try {
    const answers = question.questions.map((item) => {
      const draft = questionDrafts[item.id] || { single: '', selected: [], custom: '' }
      const selected = skip
        ? []
        : item.multiSelect
          ? [...draft.selected]
          : draft.single ? [draft.single] : []
      return {
        id: item.id,
        selected,
        ...(draft.custom.trim() ? { custom: draft.custom.trim() } : {})
      }
    })
    await answerDSHConsoleQuestion({
      questionId: question.questionId,
      conversationId: question.conversationId,
      answers
    })
    pendingQuestions.value.shift()
    for (const item of question.questions) delete questionDrafts[item.id]
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '提交回答失败'
    pendingQuestions.value.shift()
  } finally {
    questionResolving.value = false
  }
}

async function resolvePermission(allow: boolean) {
  const permission = currentPermission.value
  if (!permission || permissionResolving.value) return
  permissionResolving.value = true
  try {
    await resolveDSHConsolePermission({
      permissionId: permission.permissionId,
      conversationId: permission.conversationId,
      decision: allow ? 'allow' : 'deny'
    })
    pendingPermissions.value.shift()
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '权限确认失败'
    pendingPermissions.value.shift()
  } finally {
    permissionResolving.value = false
  }
}

function stopStreaming() {
  if (!sending.value || stopping.value) return
  stopping.value = true
  statusText.value = '正在停止...'
  const conversationId = activeConversation.value?.id || ''
  const stream = streamStates.get(conversationId)
  if (conversationId) {
    void cancelDSHConsole(conversationId, AbortSignal.timeout(5000)).catch(() => {})
  }
  stream?.controller.abort()
  stopping.value = false
}

function handleScroll() {
  const element = threadRef.value
  if (!element) return
  shouldStickToBottom = element.scrollHeight - element.scrollTop - element.clientHeight < 80
}

async function scrollToBottom(force: boolean) {
  await nextTick()
  if (!force && !shouldStickToBottom) return
  const element = threadRef.value
  if (element) element.scrollTop = element.scrollHeight
}

onMounted(loadAll)
</script>


<style scoped>
.ai-console-shell {
  border-radius: 12px;
  box-shadow: 0 4px 16px hsl(var(--foreground) / 0.05);
  backdrop-filter: none;
}

.conversation-rail {
  gap: 8px;
  padding: 12px;
  background: hsl(var(--muted) / 0.24);
}

.chat-header {
  padding: 14px 18px 12px;
}

.chat-thread {
  padding: 18px;
}

.chat-footer {
  padding: 10px 18px 12px;
}

.eyebrow {
  color: hsl(var(--muted-foreground));
}

.dsh-thread {
  display: grid;
  gap: 14px;
}

.dsh-turn {
  display: grid;
  gap: 9px;
}

.dsh-execution {
  margin-left: 36px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--card) / 0.72);
}

.dsh-execution summary {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  cursor: pointer;
  user-select: none;
}

.dsh-execution-running {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: hsl(var(--primary));
}

.dsh-execution-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: hsl(var(--primary));
  animation: dsh-pulse 1.2s ease-in-out infinite;
}

@keyframes dsh-pulse {
  0%, 100% { opacity: 0.35; }
  50% { opacity: 1; }
}

.dsh-execution-list {
  display: grid;
  gap: 8px;
  padding: 4px 10px 10px;
  border-top: 1px solid hsl(var(--border));
}

.dsh-execution-item {
  display: flex;
  gap: 8px;
  color: hsl(var(--foreground));
  font-size: 12px;
}

.dsh-execution-state {
  color: hsl(var(--success));
  font-weight: 700;
}

.dsh-execution-item strong {
  display: block;
  font-weight: 500;
}

.dsh-execution-item code {
  display: block;
  margin-top: 3px;
  overflow-wrap: anywhere;
  color: hsl(var(--muted-foreground));
  font-size: 11px;
}

.dsh-bubble {
  max-width: 100%;
}

.dsh-bubble :deep(.ant-bubble-content) {
  border-color: hsl(var(--border));
  background: hsl(var(--card));
  color: hsl(var(--card-foreground, var(--foreground)));
}

.dsh-bubble.is-user :deep(.ant-bubble-content) {
  border-color: hsl(var(--primary));
  background: hsl(var(--primary));
  color: hsl(var(--primary-foreground, var(--foreground)));
}

.dsh-bubble.is-error :deep(.ant-bubble-content) {
  border-color: hsl(var(--destructive) / 0.4);
  background: hsl(var(--destructive) / 0.1);
  color: hsl(var(--destructive));
}

.dsh-message-text {
  margin: 0;
  color: inherit;
  white-space: pre-wrap;
  line-height: 1.7;
}

.dsh-avatar {
  display: grid;
  width: 28px;
  height: 28px;
  place-items: center;
  border-radius: 8px;
  background: hsl(var(--muted));
  color: hsl(var(--muted-foreground));
  font-size: 11px;
  font-weight: 700;
}

.dsh-tool-list {
  display: grid;
  gap: 8px;
  margin-left: 36px;
}

.dsh-running {
  display: flex;
  align-items: center;
  gap: 8px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.dsh-composer-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: end;
  gap: 8px;
}

.dsh-composer :deep(.ant-sender-actions-btn) {
  display: none;
}

.dsh-send-btn,
.dsh-stop-btn {
  width: 40px;
  height: 40px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.dsh-stop-square {
  display: block;
  width: 12px;
  height: 12px;
  border-radius: 2px;
  background: hsl(var(--destructive));
}

.dsh-composer :deep(.ant-sender) {
  border-color: hsl(var(--border));
  background: hsl(var(--card));
  color: hsl(var(--foreground));
  box-shadow: none;
}

.dsh-composer :deep(.ant-sender:hover),
.dsh-composer :deep(.ant-sender:focus-within) {
  border-color: hsl(var(--primary));
  box-shadow: 0 0 0 1px hsl(var(--primary) / 0.18);
}

.dsh-composer :deep(.ant-sender-content) {
  min-height: 38px;
  padding: 2px 6px;
}

.dsh-composer :deep(textarea) {
  color: hsl(var(--foreground));
  font-size: 13px;
  line-height: 1.55;
}

.dsh-composer :deep(textarea::placeholder) {
  color: hsl(var(--muted-foreground));
}

@media (max-width: 900px) {
  .ai-console-shell {
    grid-template-columns: 1fr;
  }

  .chat-header {
    padding: 10px 12px 8px;
  }

  .chat-title h2 {
    font-size: 1.15rem;
  }

  .chat-thread,
  .chat-footer {
    padding-left: 12px;
    padding-right: 12px;
  }

  .dsh-thread {
    padding: 12px;
  }

  .dsh-turn {
    width: 100%;
    min-width: 0;
    overflow: hidden;
  }

  .dsh-bubble {
    width: 100%;
    max-width: 100%;
    min-width: 0;
  }

  .dsh-bubble :deep(.ant-bubble-content) {
    max-width: 100%;
    min-width: 0;
    overflow-wrap: anywhere;
    word-break: break-word;
  }

  .dsh-bubble :deep(.ant-bubble-content),
  .dsh-bubble :deep(.ant-bubble-content p) {
    white-space: normal;
  }

  .dsh-execution {
    margin-left: 0;
  }

  .dsh-tool-list {
    margin-left: 0;
  }

  .dsh-execution-item code {
    overflow-wrap: anywhere;
  }
}

.dsh-question {
  display: grid;
  gap: 10px;
  color: hsl(var(--foreground));
}

.dsh-question-item {
  display: grid;
  gap: 7px;
  padding: 10px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--card));
}

.dsh-question-item p {
  margin: 0;
  color: hsl(var(--foreground));
}

.dsh-question-item pre {
  max-height: 140px;
  margin: 0;
  overflow: auto;
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
  padding: 8px;
  background: hsl(var(--muted));
  color: hsl(var(--foreground));
  white-space: pre-wrap;
  font-size: 12px;
}

.dsh-permission {
  color: hsl(var(--foreground));
}

.dsh-permission pre {
  max-height: 240px;
  margin: 10px 0;
  overflow: auto;
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
  padding: 10px;
  background: hsl(var(--muted));
  color: hsl(var(--foreground));
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.dsh-permission-note {
  color: hsl(var(--muted-foreground));
}

.chat-footer .notice-banner.error {
  border: 1px solid hsl(var(--destructive) / 0.35);
  background: hsl(var(--destructive) / 0.1);
  color: hsl(var(--destructive));
}

.ai-conversations :deep(.ant-conversations-item) {
  color: hsl(var(--foreground));
}

.ai-conversations :deep(.ant-conversations-item:hover),
.ai-conversations :deep(.ant-conversations-item-active) {
  background: hsl(var(--muted));
  color: hsl(var(--foreground));
}

.ai-conversations :deep(.ant-conversations-item-label),
.ai-conversations :deep(.ant-conversations-item-label-content),
.ai-conversations :deep(.ant-conversations-item-label-content > span) {
  color: inherit;
}

.ai-conversations :deep(.dsh-conversation-icon.is-running) {
  color: hsl(var(--primary)) !important;
}

.ai-conversations :deep(.dsh-conversation-icon.is-success) {
  color: hsl(var(--success)) !important;
}

.ai-conversations :deep(.dsh-conversation-icon.is-failed) {
  color: hsl(var(--destructive)) !important;
}
</style>
