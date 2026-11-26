import { authState, clearSession } from '#/auth'
import { isLakehouseMockEnabled } from '#/mock-api'
import { useAppConfig } from '@vben/hooks'

import { apiBaseURLWithPageOverride, buildApiRequestURL, normalizeApiBaseURL } from '../api-url'

const { apiURL: API_BASE } = useAppConfig(import.meta.env, import.meta.env.PROD)
const apiBaseURL = normalizeApiBaseURL(apiBaseURLWithPageOverride(API_BASE))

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

function handleUnauthorized(response: Response) {
  if (response.status !== 401) return false
  clearSession()
  if (typeof window !== 'undefined' && window.location.pathname !== '/login') {
    window.location.href = '/login'
  }
  return true
}

async function throwResponseError(response: Response, fallback: string) {
  const text = await response.text().catch(() => response.statusText)
  throw new Error(text || fallback)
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


function mockDelay(ms: number, signal?: AbortSignal) {
  return new Promise<void>((resolve) => {
    if (signal?.aborted) {
      resolve()
      return
    }
    const timer = setTimeout(resolve, ms)
    signal?.addEventListener(
      'abort',
      () => {
        clearTimeout(timer)
        resolve()
      },
      { once: true }
    )
  })
}

function buildMockDSHReply(message: string) {
  const trimmed = message.trim()
  const subject = trimmed
    ? `你刚才问的是“${trimmed.slice(0, 60)}${trimmed.length > 60 ? '…' : ''}”。`
    : ''
  return `${subject}

当前是本地 Mock 模式，没有连接 DSH 服务，所以不会真的执行 Flink SQL、读取集群日志或调整资源。

接入真实 DSH 后，我会先拉取任务详情、Flink 运行状态和最近日志，再给出诊断结论；涉及改 SQL、扩资源或重跑任务时，会先展示变更内容并等待确认。`
}

async function streamMockDSHConsole(
  payload: { message: string; conversationId: string },
  handlers: DSHConsoleHandlers
) {
  handlers.onStart?.()
  const lower = payload.message.toLowerCase()
  const emitTool = async (tool: DSHConsoleToolEvent) => {
    handlers.onTool?.(tool)
    await mockDelay(140, handlers.signal)
  }

  // Keep the local demo faithful to the legacy DSH rendering contract. These
  // events never call a backend; they only exercise the same command timeline
  // and structured SQL/resource cards used by the real stream.
  const inspectToolId = `mock-inspect-${Date.now()}`
  await emitTool({
    event: 'tool_call',
    toolCallId: inspectToolId,
    title: '读取任务运行状态',
    name: 'platform_command',
    kind: 'read',
    status: 'in_progress',
    content: '',
    rawInput: { command: 'lakehouse-agent job inspect', description: '读取任务详情和最近运行记录' },
    rawOutput: null,
  })
  await emitTool({
    event: 'tool_call_update',
    toolCallId: inspectToolId,
    title: '读取任务运行状态',
    name: 'platform_command',
    kind: 'read',
    status: 'completed',
    content: '',
    rawInput: { command: 'lakehouse-agent job inspect', description: '读取任务详情和最近运行记录' },
    rawOutput: { status: 'success' },
  })

  if (lower.includes('sql') || lower.includes('flinksql') || lower.includes('并行度')) {
    await emitTool({
      event: 'tool_call_update',
      toolCallId: `mock-sql-${Date.now()}`,
      title: 'FlinkSQL 修改',
      name: 'job_sql_plan',
      kind: 'edit',
      status: 'completed',
      content: '',
      rawInput: { command: 'lakehouse-agent job sql plan', description: '生成 FlinkSQL 变更建议' },
      rawOutput: {
        before: 'INSERT INTO lakehouse.orders.ods_orders SELECT * FROM mysql.orders.orders;',
        after: 'INSERT INTO lakehouse.orders.ods_orders SELECT * FROM mysql.orders.orders /* 建议并行度 2 */;',
      },
    })
  }

  if (lower.includes('扩容') || lower.includes('资源') || lower.includes('slot')) {
    await emitTool({
      event: 'tool_call_update',
      toolCallId: `mock-resource-${Date.now()}`,
      title: '资源扩容',
      name: 'job_resource_plan',
      kind: 'edit',
      status: 'completed',
      content: '',
      rawInput: { command: 'lakehouse-agent job resource plan', description: '评估 TaskManager 资源调整' },
      rawOutput: {
        before: { resources: { taskManagerMemory: '1024m', taskSlots: '2' } },
        after: { resources: { taskManagerMemory: '2048m', taskSlots: '4' } },
      },
    })
  }

  const reply = buildMockDSHReply(payload.message)
  const chunks = reply.match(/[\s\S]{1,16}/g) ?? [reply]
  for (const chunk of chunks) {
    await mockDelay(35, handlers.signal)
    if (handlers.signal?.aborted) return
    handlers.onDelta?.(chunk)
  }
  handlers.onDone?.({
    conversationId: payload.conversationId,
    message: reply
  })
}

export async function streamDSHConsole(
  payload: { message: string; conversationId: string },
  handlers: DSHConsoleHandlers = {}
) {
  if (isLakehouseMockEnabled()) {
    await streamMockDSHConsole(payload, handlers)
    return
  }

  const response = await fetch(buildApiRequestURL(apiBaseURL, '/ai/console/chat/stream'), {
    method: 'POST',
    headers: headers(),
    body: JSON.stringify(payload),
    signal: handlers.signal
  })

  handleUnauthorized(response)
  if (!response.ok) {
    await throwResponseError(response, `HTTP ${response.status}`)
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
  if (isLakehouseMockEnabled()) return
  const response = await fetch(buildApiRequestURL(apiBaseURL, '/ai/console/permissions'), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(authState.token ? { Authorization: `Bearer ${authState.token}` } : {}),
      ...(authState.currentTenantId ? { 'X-Tenant-ID': authState.currentTenantId } : {})
    },
    body: JSON.stringify(payload)
  })
  handleUnauthorized(response)
  if (!response.ok) await throwResponseError(response, `HTTP ${response.status}`)
}

export async function cancelDSHConsole(conversationId: string, signal?: AbortSignal) {
  if (isLakehouseMockEnabled()) return
  const response = await fetch(buildApiRequestURL(apiBaseURL, '/ai/console/chat/cancel'), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(authState.token ? { Authorization: `Bearer ${authState.token}` } : {}),
      ...(authState.currentTenantId ? { 'X-Tenant-ID': authState.currentTenantId } : {})
    },
    body: JSON.stringify({ conversationId }),
    signal
  })
  handleUnauthorized(response)
  if (!response.ok) await throwResponseError(response, `HTTP ${response.status}`)
}


export async function answerDSHConsoleQuestion(payload: {
  questionId: string
  conversationId: string
  answers: Array<{ id: string; selected: string[]; custom?: string }>
}) {
  if (isLakehouseMockEnabled()) return
  const response = await fetch(buildApiRequestURL(apiBaseURL, '/ai/console/questions'), {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(authState.token ? { Authorization: `Bearer ${authState.token}` } : {}),
      ...(authState.currentTenantId ? { 'X-Tenant-ID': authState.currentTenantId } : {})
    },
    body: JSON.stringify(payload)
  })
  handleUnauthorized(response)
  if (!response.ok) await throwResponseError(response, `HTTP ${response.status}`)
}
