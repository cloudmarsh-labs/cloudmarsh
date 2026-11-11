import { authState, clearSession } from '../auth'

export interface DSHConsoleToolEvent {
  event: 'tool_call' | 'tool_call_update'
  toolCallId: string
  title: string
  name: string
  kind: string
  status: string
  content: string
  rawInput: unknown
  rawOutput: unknown
  messageId?: string
}

export interface DSHQuestionOption {
  label: string
  description?: string
}

export interface DSHQuestion {
  id: string
  question: string
  detail?: string
  header?: string
  options?: DSHQuestionOption[]
  multiSelect?: boolean
}

export interface DSHConsoleQuestion {
  questionId: string
  conversationId: string
  questions: DSHQuestion[]
}

export interface DSHConsolePermission {
  permissionId: string
  conversationId: string
  title: string
  command: string
  toolCallId?: string
}

export interface DSHConsoleHandlers {
  signal?: AbortSignal
  onStart?: () => void
  onDelta?: (text: string) => void
  onTool?: (tool: DSHConsoleToolEvent) => void
  onPermission?: (permission: DSHConsolePermission) => void
  onQuestion?: (question: DSHConsoleQuestion) => void
  onDone?: (result: { conversationId: string; message: string; sql?: string; warnings?: string[] }) => void
}

function headers() {
  const result = new Headers({
    'Content-Type': 'application/json',
    Accept: 'text/event-stream'
  })
  if (authState.token) result.set('Authorization', `Bearer ${authState.token}`)
  if (authState.currentTenantId) result.set('X-Tenant-ID', authState.currentTenantId)
  return result
}

function parseEvent(block: string) {
  let event = 'message'
  const data: string[] = []
  for (const line of block.split('\n')) {
    if (line.startsWith('event:')) event = line.slice(6).trim()
    else if (line.startsWith('data:')) data.push(line.slice(5).trim())
  }
  if (!data.length) return null
  const raw = data.join('\n')
  try {
    return { event, data: JSON.parse(raw) as Record<string, unknown> }
  } catch {
    return { event, data: { text: raw } }
  }
}

export async function streamDSHConsole(
  payload: { message: string; conversationId: string },
  handlers: DSHConsoleHandlers = {}
) {
  const response = await fetch('/api/v1/ai/console/chat/stream', {
    method: 'POST',
    headers: headers(),
    body: JSON.stringify(payload),
    signal: handlers.signal
  })

  if (response.status === 401) {
    clearSession()
    if (window.location.pathname !== '/login') window.location.href = '/login'
  }
  if (!response.ok) {
    const text = await response.text().catch(() => response.statusText)
    throw new Error(text || `HTTP ${response.status}`)
  }
  if (!response.body) throw new Error('当前浏览器不支持流式响应')

  handlers.onStart?.()
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    let boundary = buffer.indexOf('\n\n')
    while (boundary >= 0) {
      const block = buffer.slice(0, boundary)
      buffer = buffer.slice(boundary + 2)
      const parsed = parseEvent(block)
      if (parsed) {
        if (parsed.event === 'delta') handlers.onDelta?.(String(parsed.data.text || ''))
        else if (parsed.event === 'tool') handlers.onTool?.(parsed.data as unknown as DSHConsoleToolEvent)
        else if (parsed.event === 'permission') {
          handlers.onPermission?.(parsed.data as unknown as DSHConsolePermission)
        } else if (parsed.event === 'question') {
          handlers.onQuestion?.(parsed.data as unknown as DSHConsoleQuestion)
        }
        else if (parsed.event === 'done') {
          handlers.onDone?.({
            conversationId: String(parsed.data.conversationId || payload.conversationId),
            message: String(parsed.data.message || ''),
            sql: typeof parsed.data.sql === 'string' ? parsed.data.sql : '',
            warnings: Array.isArray(parsed.data.warnings) ? parsed.data.warnings.map(String) : []
          })
        } else if (parsed.event === 'error') {
          throw new Error(String(parsed.data.error || 'DSH 执行失败'))
        }
      }
      boundary = buffer.indexOf('\n\n')
    }
  }
}


export async function resolveDSHConsolePermission(payload: {
  permissionId: string
  conversationId: string
  decision: 'allow' | 'deny'
}) {
  const response = await fetch('/api/v1/ai/console/permissions', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(authState.token ? { Authorization: `Bearer ${authState.token}` } : {}),
      ...(authState.currentTenantId ? { 'X-Tenant-ID': authState.currentTenantId } : {})
    },
    body: JSON.stringify(payload)
  })
  if (!response.ok) {
    const text = await response.text().catch(() => response.statusText)
    throw new Error(text || `HTTP ${response.status}`)
  }
}

export async function cancelDSHConsole(conversationId: string, signal?: AbortSignal) {
  const response = await fetch('/api/v1/ai/console/chat/cancel', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(authState.token ? { Authorization: `Bearer ${authState.token}` } : {}),
      ...(authState.currentTenantId ? { 'X-Tenant-ID': authState.currentTenantId } : {})
    },
    body: JSON.stringify({ conversationId }),
    signal
  })
  if (!response.ok) {
    const text = await response.text().catch(() => response.statusText)
    throw new Error(text || `HTTP ${response.status}`)
  }
}


export async function answerDSHConsoleQuestion(payload: {
  questionId: string
  conversationId: string
  answers: Array<{ id: string; selected: string[]; custom?: string }>
}) {
  const response = await fetch('/api/v1/ai/console/questions', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(authState.token ? { Authorization: `Bearer ${authState.token}` } : {}),
      ...(authState.currentTenantId ? { 'X-Tenant-ID': authState.currentTenantId } : {})
    },
    body: JSON.stringify(payload)
  })
  if (!response.ok) {
    const text = await response.text().catch(() => response.statusText)
    throw new Error(text || `HTTP ${response.status}`)
  }
}
