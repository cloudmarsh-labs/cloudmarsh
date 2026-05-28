import { authState, clearSession } from '../auth'
import type {
  AIConversation,
  AIMessage,
  AIToolCall,
  AITaskConsoleMessagePayload,
  AITaskConsoleResponse
} from '../types/ai'

const API_BASE = '/api/v1'

function buildHeaders(options?: RequestInit) {
  const headers = new Headers(options?.headers ?? {})
  if (!headers.has('Content-Type') && options?.body) {
    headers.set('Content-Type', 'application/json')
  }
  if (authState.token) {
    headers.set('Authorization', `Bearer ${authState.token}`)
  }
  if (authState.currentTenantId) {
    headers.set('X-Tenant-ID', authState.currentTenantId)
  }
  return headers
}

async function parseError(response: Response, path: string) {
  const body = (await response.json().catch(() => ({ error: response.statusText }))) as { error?: string }
  if (response.status === 401 && path !== '/auth/login') {
    clearSession()
    if (window.location.pathname !== '/login') {
      window.location.href = '/login'
    }
  }
  return new Error(body.error ?? 'Request failed')
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers: buildHeaders(options)
  })

  if (!response.ok) {
    throw await parseError(response, path)
  }
  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json()) as T
}

export interface AITaskConsoleStreamHandlers {
  signal?: AbortSignal
  onStart?: (meta: AITaskConsoleStreamMeta) => void
  onDelta?: (chunk: string) => void
}

export interface AITaskConsoleStreamMeta {
  conversationId: string
  userMessageId: string
  intent: string
}

export interface AITaskConsoleStreamResult extends AITaskConsoleStreamMeta {
  content: string
}

async function requestTaskConsoleStream(
  payload: AITaskConsoleMessagePayload,
  handlers: AITaskConsoleStreamHandlers = {}
) {
  const body = JSON.stringify(payload)
  const response = await fetch(`${API_BASE}/ai/task-console/messages/stream`, {
    method: 'POST',
    body,
    headers: buildHeaders({ body }),
    signal: handlers.signal
  })

  if (!response.ok) {
    throw await parseError(response, '/ai/task-console/messages/stream')
  }
  if (!response.body) {
    throw new Error('当前浏览器不支持流式响应')
  }

  const meta: AITaskConsoleStreamMeta = {
    conversationId: response.headers.get('X-AI-Conversation-ID') ?? '',
    userMessageId: response.headers.get('X-AI-User-Message-ID') ?? '',
    intent: response.headers.get('X-AI-Intent') ?? ''
  }
  handlers.onStart?.(meta)

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let content = ''

  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    const chunk = decoder.decode(value, { stream: true })
    if (!chunk) continue
    content += chunk
    handlers.onDelta?.(chunk)
  }

  const tail = decoder.decode()
  if (tail) {
    content += tail
    handlers.onDelta?.(tail)
  }

  return {
    ...meta,
    content
  }
}

export const aiApi = {
  listConversations() {
    return request<AIConversation[]>('/ai/conversations')
  },
  deleteConversation(conversationId: string) {
    return request<void>(`/ai/conversations/${conversationId}`, {
      method: 'DELETE'
    })
  },
  listMessages(conversationId: string) {
    return request<AIMessage[]>(`/ai/conversations/${conversationId}/messages`)
  },
  listToolCalls(conversationId: string) {
    return request<AIToolCall[]>(`/ai/conversations/${conversationId}/tool-calls`)
  },
  sendMessage(payload: AITaskConsoleMessagePayload) {
    return request<AITaskConsoleResponse>('/ai/task-console/messages', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  sendMessageStream(payload: AITaskConsoleMessagePayload, handlers: AITaskConsoleStreamHandlers = {}) {
    return requestTaskConsoleStream(payload, handlers)
  },
  confirmToolCall(toolCallId: string) {
    return request<AITaskConsoleResponse>('/ai/tool-calls/confirm', {
      method: 'POST',
      body: JSON.stringify({ toolCallId })
    })
  }
}
