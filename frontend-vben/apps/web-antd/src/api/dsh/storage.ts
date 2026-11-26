import { authState, clearSession } from '#/auth'
import { isLakehouseMockEnabled } from '#/mock-api'
import { useAppConfig } from '@vben/hooks'

import { apiBaseURLWithPageOverride, buildApiRequestURL, normalizeApiBaseURL } from '../api-url'

const { apiURL: API_BASE } = useAppConfig(import.meta.env, import.meta.env.PROD)
const apiBaseURL = normalizeApiBaseURL(apiBaseURLWithPageOverride(API_BASE))
const MOCK_STORE_KEY = 'lakehouse-platform:dsh-console:mock:v1'

export interface StoredConversation {
  id: string
  tenantId: string
  userId: string
  title: string
  createdAt: string
  updatedAt: string
}

export interface StoredMessage {
  id: string
  conversationId: string
  role: 'user' | 'assistant'
  content: string
  createdAt: string
}

export interface StoredToolCall {
  id: string
  conversationId: string
  messageId: string
  toolName: string
  status: string
  inputJson: string
  outputJson: string
  createdAt: string
  updatedAt: string
}

interface MockConsoleState {
  conversations: StoredConversation[]
  messages: Record<string, StoredMessage[]>
  tools: Record<string, StoredToolCall[]>
}

function headers() {
  const result = new Headers()
  if (authState.token) result.set('Authorization', `Bearer ${authState.token}`)
  if (authState.currentTenantId) result.set('X-Tenant-ID', authState.currentTenantId)
  return result
}

function readMockState(): MockConsoleState {
  if (typeof window === 'undefined') {
    return { conversations: [], messages: {}, tools: {} }
  }
  try {
    const raw = window.localStorage.getItem(MOCK_STORE_KEY)
    if (!raw) return { conversations: [], messages: {}, tools: {} }
    const parsed = JSON.parse(raw) as Partial<MockConsoleState>
    return {
      conversations: Array.isArray(parsed.conversations) ? parsed.conversations : [],
      messages: parsed.messages ?? {},
      tools: parsed.tools ?? {}
    }
  } catch {
    return { conversations: [], messages: {}, tools: {} }
  }
}

function writeMockState(state: MockConsoleState) {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(MOCK_STORE_KEY, JSON.stringify(state))
  } catch {
    // localStorage can be unavailable in private or restricted browser modes.
  }
}

function mockTenantId() {
  return authState.currentTenantId || 'mock-tenant'
}

function mockUserId() {
  return authState.user?.id || 'mock-user'
}

function nowIso() {
  return new Date().toISOString()
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await fetch(buildApiRequestURL(apiBaseURL, path), {
    ...options,
    headers: {
      ...Object.fromEntries(headers()),
      ...(options.body ? { 'Content-Type': 'application/json' } : {})
    }
  })
  if (response.status === 401) {
    clearSession()
    if (window.location.pathname !== '/login') window.location.href = '/login'
  }
  if (!response.ok) {
    const body = await response.json().catch(() => ({ error: response.statusText })) as { error?: string }
    throw new Error(body.error || `HTTP ${response.status}`)
  }
  if (response.status === 204) return undefined as T
  return await response.json() as T
}

export const dshConsoleStore = {
  async listConversations() {
    if (isLakehouseMockEnabled()) {
      const tenantId = mockTenantId()
      return readMockState().conversations
        .filter((conversation) => conversation.tenantId === tenantId)
        .sort((left, right) => right.updatedAt.localeCompare(left.updatedAt))
    }
    return request<StoredConversation[]>('/ai/console/conversations')
  },
  async createConversation(payload: { id: string; title: string }) {
    if (isLakehouseMockEnabled()) {
      const state = readMockState()
      const timestamp = nowIso()
      const conversation: StoredConversation = {
        createdAt: timestamp,
        id: payload.id,
        tenantId: mockTenantId(),
        title: payload.title,
        updatedAt: timestamp,
        userId: mockUserId()
      }
      state.conversations = [conversation, ...state.conversations.filter((item) => item.id !== payload.id)]
      writeMockState(state)
      return conversation
    }
    return request<StoredConversation>('/ai/console/conversations', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  async deleteConversation(id: string) {
    if (isLakehouseMockEnabled()) {
      const state = readMockState()
      state.conversations = state.conversations.filter((item) => item.id !== id)
      delete state.messages[id]
      delete state.tools[id]
      writeMockState(state)
      return undefined as void
    }
    return request<void>(`/ai/console/conversations/${encodeURIComponent(id)}`, { method: 'DELETE' })
  },
  async listMessages(id: string) {
    if (isLakehouseMockEnabled()) {
      return readMockState().messages[id] ?? []
    }
    return request<StoredMessage[]>(`/ai/console/conversations/${encodeURIComponent(id)}/messages`)
  },
  async listTools(id: string) {
    if (isLakehouseMockEnabled()) {
      return readMockState().tools[id] ?? []
    }
    return request<StoredToolCall[]>(`/ai/console/conversations/${encodeURIComponent(id)}/tools`)
  },
  async addMessage(id: string, payload: { id: string; role: string; content: string }) {
    if (isLakehouseMockEnabled()) {
      const state = readMockState()
      const message: StoredMessage = {
        content: payload.content,
        conversationId: id,
        createdAt: nowIso(),
        id: payload.id,
        role: payload.role === 'assistant' ? 'assistant' : 'user'
      }
      state.messages[id] = [...(state.messages[id] ?? []), message]
      const conversation = state.conversations.find((item) => item.id === id)
      if (conversation) conversation.updatedAt = message.createdAt
      writeMockState(state)
      return message
    }
    return request<StoredMessage>(`/ai/console/conversations/${encodeURIComponent(id)}/messages`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  async upsertTool(id: string, payload: {
    id: string
    messageId: string
    title: string
    name: string
    kind: string
    status: string
    content: string
    rawInput: unknown
    rawOutput: unknown
  }) {
    if (isLakehouseMockEnabled()) {
      const state = readMockState()
      const timestamp = nowIso()
      const tools = state.tools[id] ?? []
      const existing = tools.find((item) => item.id === payload.id)
      const tool: StoredToolCall = {
        conversationId: id,
        createdAt: existing?.createdAt ?? timestamp,
        id: payload.id,
        inputJson: JSON.stringify(payload.rawInput ?? {}),
        messageId: payload.messageId,
        outputJson: JSON.stringify(payload.rawOutput ?? {}),
        status: payload.status,
        toolName: payload.name,
        updatedAt: timestamp
      }
      state.tools[id] = [...tools.filter((item) => item.id !== payload.id), tool]
      writeMockState(state)
      return tool
    }
    return request<StoredToolCall>(`/ai/console/conversations/${encodeURIComponent(id)}/tools`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  }
}
