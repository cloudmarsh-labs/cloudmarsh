import { authState, clearSession } from '../auth'

const API_BASE = '/api/v1'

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

function headers() {
  const result = new Headers()
  if (authState.token) result.set('Authorization', `Bearer ${authState.token}`)
  if (authState.currentTenantId) result.set('X-Tenant-ID', authState.currentTenantId)
  return result
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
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
  listConversations() {
    return request<StoredConversation[]>('/ai/console/conversations')
  },
  createConversation(payload: { id: string; title: string }) {
    return request<StoredConversation>('/ai/console/conversations', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  deleteConversation(id: string) {
    return request<void>(`/ai/console/conversations/${encodeURIComponent(id)}`, { method: 'DELETE' })
  },
  listMessages(id: string) {
    return request<StoredMessage[]>(`/ai/console/conversations/${encodeURIComponent(id)}/messages`)
  },
  listTools(id: string) {
    return request<StoredToolCall[]>(`/ai/console/conversations/${encodeURIComponent(id)}/tools`)
  },
  addMessage(id: string, payload: { id: string; role: string; content: string }) {
    return request<StoredMessage>(`/ai/console/conversations/${encodeURIComponent(id)}/messages`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  upsertTool(id: string, payload: {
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
    return request<StoredToolCall>(`/ai/console/conversations/${encodeURIComponent(id)}/tools`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  }
}
