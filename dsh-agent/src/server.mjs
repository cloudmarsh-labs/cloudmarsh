import http from 'node:http'
import { execFile } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { mkdir, readdir, rm, stat } from 'node:fs/promises'
import path from 'node:path'

import { DshAgentClient } from './acp.mjs'
import { DshWebRuntime } from './web-runtime.mjs'
import { loadConfig } from './config.mjs'
import { authorize, healthPayload } from './service-guard.mjs'
import { buildCopilotPrompt, buildTaskConsolePrompt, normalizeContext, parseConsoleResult, parseCopilotResult } from './prompt.mjs'
import { conversationWorkspace, installSkills, listSkills } from './skills.mjs'

const config = loadConfig()
const logger = {
  info: (...args) => { if (config.logLevel !== 'silent') console.log(...args) },
  warn: (...args) => { if (config.logLevel !== 'silent') console.warn(...args) },
  error: (...args) => console.error(...args)
}

const agent = new DshAgentClient(config, logger)
const webAgent = new DshWebRuntime(config, logger)
const sessions = new Map()
const pendingSessions = new Map()
const pendingPermissions = new Map()
const pendingQuestions = new Map()
const questionRoutes = new Map()

function json(res, status, body, extraHeaders = {}) {
  const payload = JSON.stringify(body)
  res.writeHead(status, {
    'content-type': 'application/json; charset=utf-8',
    'content-length': Buffer.byteLength(payload),
    'cache-control': 'no-store',
    ...extraHeaders
  })
  res.end(payload)
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = []
    let size = 0
    req.on('data', (chunk) => {
      size += chunk.length
      if (size > config.maxBodyBytes) {
        reject(Object.assign(new Error('request body too large'), { statusCode: 413 }))
        req.destroy()
        return
      }
      chunks.push(chunk)
    })
    req.on('end', () => {
      if (!chunks.length) {
        reject(Object.assign(new Error('request body is required'), { statusCode: 400 }))
        return
      }
      try {
        resolve(JSON.parse(Buffer.concat(chunks).toString('utf8')))
      } catch {
        reject(Object.assign(new Error('invalid JSON body'), { statusCode: 400 }))
      }
    })
    req.on('error', reject)
  })
}

function validateChatRequest(body) {
  if (!body || typeof body !== 'object') {
    throw Object.assign(new Error('invalid request'), { statusCode: 400 })
  }
  const message = typeof body.message === 'string' ? body.message.trim() : ''
  if (!message) {
    throw Object.assign(new Error('message is required'), { statusCode: 400 })
  }
  if (message.length > 20000) {
    throw Object.assign(new Error('message is too long'), { statusCode: 400 })
  }
  const conversationId = typeof body.conversationId === 'string' && body.conversationId.trim()
    ? body.conversationId.trim().slice(0, 128)
    : `conv-${randomUUID()}`
  const context = normalizeContext(body.context && typeof body.context === 'object' ? body.context : {}, config)
  return { message, conversationId, context }
}

async function getSession(conversationId, context) {
  const existing = sessions.get(conversationId)
  if (existing) return existing
  if (pendingSessions.has(conversationId)) return pendingSessions.get(conversationId)

  const pending = (async () => {
    const workspace = conversationWorkspace(config.workspaceRoot, conversationId)
    await mkdir(workspace, { recursive: true })
    await installSkills({ skillsDir: config.skillsDir, workspace, logger })
    let session
    if (config.dshTransport === 'web') {
      const persisted = (await webAgent.listSessions().catch((error) => {
        logger.warn?.(`[session] list persisted failed: ${error.message}`)
        return []
      }))
        .filter((item) => item.cwd === workspace && !item.parentSessionId)
        .sort((left, right) => Number(right.updatedAt || 0) - Number(left.updatedAt || 0))
      session = { sessionId: persisted[0]?.sessionId || await webAgent.createSession(workspace) }
      if (persisted[0]?.sessionId) {
        logger.info?.(`[session] resume conversation=${conversationId} session=${session.sessionId}`)
      }
    } else {
      session = await agent.createSession(workspace)
    }
    const state = { session, workspace, busy: false, createdAt: new Date().toISOString() }
    sessions.set(conversationId, state)
    logger.info?.(`[session] ${conversationId} -> ${session.sessionId} cwd=${workspace}`)
    return state
  })()

  pendingSessions.set(conversationId, pending)
  try {
    return await pending
  } finally {
    pendingSessions.delete(conversationId)
  }
}

function warmAgentToken() {
  return new Promise((resolve) => {
    execFile('lakehouse-agent', ['auth', 'whoami'], {
      env: process.env,
      timeout: 30000
    }, (error, stdout, stderr) => {
      if (error) {
        logger.warn?.(`[agent-cli] token warmup failed: ${(stderr || error.message).trim().slice(0, 300)}`)
      } else {
        logger.info?.('[agent-cli] token cache ready')
      }
      resolve()
    })
  })
}

function toolFromWebCall(event) {
  const data = event?.data || event || {}
  let rawInput = null
  try {
    rawInput = typeof data.arguments === 'string' ? JSON.parse(data.arguments) : data.arguments
  } catch {
    rawInput = { arguments: String(data.arguments || '') }
  }
  const command = rawInput && typeof rawInput === 'object' ? String(rawInput.command || '') : ''
  return {
    event: 'tool_call',
    toolCallId: String(data.callId || ''),
    title: String(rawInput?.description || data.name || '工具调用'),
    name: String(data.name || ''),
    kind: 'execute',
    status: 'in_progress',
    content: '',
    rawInput,
    rawOutput: null,
    command
  }
}

function webToolResult(event) {
  const data = event?.data || event || {}
  const content = Array.isArray(data.message?.content)
    ? data.message.content.filter((item) => item?.type === 'text').map((item) => item.text).join('\n')
    : ''
  return {
    event: 'tool_call_update',
    toolCallId: String(data.toolCallId || data.message?.toolCallId || ''),
    title: '',
    name: '',
    kind: '',
    status: data.message?.isError ? 'failed' : 'completed',
    content: content.slice(0, 60000),
    rawInput: null,
    rawOutput: content
  }
}

async function removeSessionDirectories(sessionId) {
  if (!/^[A-Za-z0-9_-]+$/.test(sessionId || '')) return
  const root = path.join(config.dshHome, 'sessions')
  async function walk(directory, depth) {
    let entries
    try { entries = await readdir(directory, { withFileTypes: true }) } catch { return false }
    for (const entry of entries) {
      if (!entry.isDirectory()) continue
      const full = path.join(directory, entry.name)
      if (entry.name === sessionId) {
        await rm(full, { recursive: true, force: true })
        return true
      }
      if (depth < 4 && await walk(full, depth + 1)) return true
    }
    return false
  }
  await walk(root, 0)
}

async function deleteConversation(conversationId) {
  const state = sessions.get(conversationId)
  if (state?.busy) {
    throw Object.assign(new Error('会话正在运行，请先停止后再删除'), { statusCode: 409 })
  }
  const workspace = conversationWorkspace(config.workspaceRoot, conversationId)
  const root = path.resolve(config.workspaceRoot)
  const target = path.resolve(workspace)
  if (!target.startsWith(root + path.sep)) {
    throw Object.assign(new Error('invalid workspace path'), { statusCode: 400 })
  }
  let sessionId = state?.session?.sessionId || ''
  if (!sessionId && config.dshTransport === 'web') {
    const persisted = await webAgent.listSessions().catch(() => [])
    sessionId = persisted.find((item) => item.cwd === workspace && !item.parentSessionId)?.sessionId || ''
  }
  sessions.delete(conversationId)
  if (sessionId) await removeSessionDirectories(sessionId)
  await rm(target, { recursive: true, force: true })
  logger.info?.(`[session] deleted conversation=${conversationId} session=${sessionId || '-'} workspace=${target}`)
}

async function runWebChat(body, { onDelta, onTool, onQuestion, onSession } = {}) {
  const { message, conversationId, context } = validateChatRequest(body)
  const state = await getSession(conversationId, context)
  if (state.busy) {
    throw Object.assign(new Error('conversation is already processing a request'), { statusCode: 409 })
  }
  state.busy = true
  if (onQuestion) questionRoutes.set(state.session.sessionId, onQuestion)
  onSession?.(state.session.sessionId)
  const startedAt = Date.now()
  logger.info?.(`[chat] start conversation=${conversationId} session=${state.session.sessionId} mode=${context.mode || 'flink-sql'} transport=web`)
  let follow = null
  let settled = false
  let resolveTurn
  let rejectTurn
  const turnDone = new Promise((resolve, reject) => {
    resolveTurn = resolve
    rejectTurn = reject
  })
  let finalText = ''
  let streamedText = ''
  try {
    await installSkills({ skillsDir: config.skillsDir, workspace: state.workspace, logger })
    const consoleMode = context.mode === 'task-console'
    const prompt = consoleMode
      ? buildTaskConsolePrompt({ message, context, conversationId })
      : buildCopilotPrompt({ message, context, conversationId })

    follow = await webAgent.follow(state.session.sessionId, {
      onChunk: (chunk) => {
        if (chunk?.type !== 'text-delta') return
        const text = String(chunk.text || '')
        if (!text) return
        streamedText += text
        onDelta?.(text)
      },
      onEvent: (event) => {
        if (event?.type === 'tool/call') {
          logger.info?.(`[web] tool/call ${JSON.stringify(event).slice(0, 500)}`)
          onTool?.(toolFromWebCall(event))
          return
        }
        if (event?.type === 'tool/result') {
          onTool?.(webToolResult(event))
          return
        }
        if (event?.type === 'assistant/message') {
          const content = Array.isArray(event.data?.message?.content) ? event.data.message.content : []
          const text = content.filter((item) => item?.type === 'text').map((item) => item.text).join('')
          if (text.trim()) finalText = text
          return
        }
        if (event?.type === 'turn/end') {
          settled = true
          resolveTurn(event.data?.reason || { kind: 'completed' })
        }
      },
      onError: (error) => {
        if (!settled) rejectTurn(error)
      },
      onClose: () => {
        if (!settled) rejectTurn(new Error('DSH web stream closed'))
      }
    })
    await webAgent.prompt(state.session.sessionId, prompt)
    const reason = await Promise.race([
      turnDone,
      new Promise((_, reject) => setTimeout(() => reject(new Error('DSH web turn timed out')), config.agentTimeoutMs))
    ])
    const raw = finalText || streamedText
    const parsed = consoleMode ? parseConsoleResult(raw) : parseCopilotResult(raw)
    const stopReason = reason?.kind === 'cancelled' ? 'cancelled' : 'end_turn'
    logger.info?.(`[chat] done conversation=${conversationId} stop=${stopReason} sqlChars=${parsed.sql.length} warnings=${parsed.warnings.length} elapsedMs=${Date.now() - startedAt} transport=web`)
    return {
      conversationId,
      sessionId: state.session.sessionId,
      message: parsed.message,
      sql: parsed.sql,
      warnings: parsed.warnings,
      stopReason
    }
  } finally {
    settled = true
    questionRoutes.delete(state.session.sessionId)
    follow?.close()
    state.busy = false
  }
}

async function runChat(body, { onDelta, onTool, onPermission, onQuestion, onSession } = {}) {
  if (config.dshTransport === 'web') {
    return runWebChat(body, { onDelta, onTool, onQuestion, onSession })
  }
  const { message, conversationId, context } = validateChatRequest(body)
  const state = await getSession(conversationId, context)
  if (state.busy) {
    throw Object.assign(new Error('conversation is already processing a request'), { statusCode: 409 })
  }
  state.busy = true
  onSession?.(state.session.sessionId)
  const startedAt = Date.now()
  logger.info?.(`[chat] start conversation=${conversationId} session=${state.session.sessionId} mode=${context.mode || 'flink-sql'}`)
  try {
    // Re-copy before each turn so a skills sync from object storage is visible
    // to existing conversations without creating a new ACP session.
    await installSkills({ skillsDir: config.skillsDir, workspace: state.workspace, logger })
    const consoleMode = context.mode === 'task-console'
    const prompt = consoleMode
      ? buildTaskConsolePrompt({ message, context, conversationId })
      : buildCopilotPrompt({ message, context, conversationId })
    await warmAgentToken()
    const result = await agent.prompt(state.session, prompt, { onDelta, onTool, onPermission })
    const parsed = consoleMode
      ? parseConsoleResult(result.text)
      : parseCopilotResult(result.text)
    logger.info?.(`[chat] done conversation=${conversationId} stop=${result.stopReason} sqlChars=${parsed.sql.length} warnings=${parsed.warnings.length} elapsedMs=${Date.now() - startedAt}`)
    return {
      conversationId,
      sessionId: state.session.sessionId,
      message: parsed.message,
      sql: parsed.sql,
      warnings: parsed.warnings,
      stopReason: result.stopReason
    }
  } finally {
    state.busy = false
  }
}

function writeEvent(res, event, data) {
  if (res.writableEnded || res.destroyed) return
  res.write(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`)
}

async function handleChatStream(req, res) {
  let body
  try {
    body = await readBody(req)
  } catch (error) {
    json(res, error.statusCode || 400, { error: error.message })
    return
  }

  res.writeHead(200, {
    'content-type': 'text/event-stream; charset=utf-8',
    'cache-control': 'no-cache, no-transform',
    connection: 'keep-alive',
    'x-accel-buffering': 'no'
  })
  res.flushHeaders?.()
  writeEvent(res, 'start', { ok: true })

  const requestPermissions = new Set()
  const requestQuestions = new Set()
  const conversationId = typeof body.conversationId === 'string' ? body.conversationId : ''
  let activeSessionId = ''
  res.on('close', () => {
    if (res.writableEnded) return
    if (activeSessionId) {
      logger.info?.(`[chat] client disconnected, cancelling session=${activeSessionId}`)
      if (config.dshTransport === 'web') void webAgent.cancel(activeSessionId).catch(() => {})
      else void agent.cancel(activeSessionId).catch(() => {})
    }
  })
  const onPermission = ({ command, params }) => new Promise((resolve) => {
    const permissionId = `perm-${randomUUID()}`
    const toolCall = params?.toolCall || {}
    const timer = setTimeout(() => {
      if (!pendingPermissions.has(permissionId)) return
      pendingPermissions.delete(permissionId)
      requestPermissions.delete(permissionId)
      resolve(false)
    }, 120000)
    pendingPermissions.set(permissionId, {
      conversationId,
      resolve: (allow) => {
        clearTimeout(timer)
        pendingPermissions.delete(permissionId)
        requestPermissions.delete(permissionId)
        resolve(allow)
      }
    })
    requestPermissions.add(permissionId)
    logger.info?.(`[permission] request id=${permissionId} conversation=${conversationId} title=${toolCall.title || ''}`)
    writeEvent(res, 'permission', {
      permissionId,
      conversationId,
      title: toolCall.title || '平台操作',
      command: String(command || '').slice(0, 2000),
      toolCallId: toolCall.toolCallId || ''
    })
  })

  try {
    const result = await runChat(body, {
      onDelta: (text) => writeEvent(res, 'delta', { text }),
      onTool: (tool) => writeEvent(res, 'tool', tool),
      onPermission,
      onQuestion: ({ eventId, questions }) => new Promise((resolve, reject) => {
        requestQuestions.add(eventId)
        pendingQuestions.set(eventId, {
          resolve: (answers) => {
            requestQuestions.delete(eventId)
            pendingQuestions.delete(eventId)
            resolve(answers)
          },
          reject: (error) => {
            requestQuestions.delete(eventId)
            pendingQuestions.delete(eventId)
            reject(error)
          }
        })
        writeEvent(res, 'question', {
          questionId: eventId,
          conversationId,
          questions
        })
      }),
      onSession: (sessionId) => { activeSessionId = sessionId }
    })
    writeEvent(res, 'done', result)
  } catch (error) {
    writeEvent(res, 'error', { error: error.message })
  } finally {
    for (const permissionId of requestPermissions) {
      pendingPermissions.get(permissionId)?.resolve(false)
    }
    for (const questionId of requestQuestions) {
      pendingQuestions.get(questionId)?.reject(new Error('question cancelled'))
    }
    res.end()
  }
}


async function handleChat(req, res) {
  let body
  try {
    body = await readBody(req)
  } catch (error) {
    json(res, error.statusCode || 400, { error: error.message })
    return
  }
  try {
    const result = await runChat(body)
    json(res, 200, result)
  } catch (error) {
    json(res, error.statusCode || 500, { error: error.message })
  }
}

const server = http.createServer(async (req, res) => {
  const url = new URL(req.url || '/', `http://${req.headers.host || 'localhost'}`)
  if (req.method === 'GET' && url.pathname === '/healthz') {
    const ready = config.dshTransport === 'web' ? webAgent.ready : agent.ready
    const body = healthPayload(ready, sessions.size)
    json(res, 200, body)
    return
  }

  if (req.method === 'GET' && url.pathname === '/readyz') {
    const ready = config.dshTransport === 'web' ? webAgent.ready : agent.ready
    json(res, ready ? 200 : 503, { ok: ready })
    return
  }

  if (!authorize(req, config.serviceToken)) {
    json(res, 401, { error: 'unauthorized' })
    return
  }

  if (req.method === 'GET' && url.pathname === '/v1/skills') {
    json(res, 200, { skills: await listSkills(config.skillsDir) })
    return
  }

  if (req.method === 'POST' && url.pathname === '/v1/chat') {
    await handleChat(req, res)
    return
  }

  if (req.method === 'POST' && url.pathname === '/v1/chat/stream') {
    await handleChatStream(req, res)
    return
  }

  if (req.method === 'POST' && url.pathname === '/v1/chat/delete') {
    let body
    try {
      body = await readBody(req)
    } catch (error) {
      json(res, error.statusCode || 400, { error: error.message })
      return
    }
    const conversationId = typeof body.conversationId === 'string' ? body.conversationId.trim() : ''
    if (!conversationId) {
      json(res, 400, { error: 'conversationId is required' })
      return
    }
    try {
      await deleteConversation(conversationId)
      json(res, 200, { ok: true })
    } catch (error) {
      json(res, error.statusCode || 500, { error: error.message })
    }
    return
  }

  if (req.method === 'POST' && url.pathname === '/v1/chat/cancel') {
    let body
    try {
      body = await readBody(req)
    } catch (error) {
      json(res, error.statusCode || 400, { error: error.message })
      return
    }
    const conversationId = typeof body.conversationId === 'string' ? body.conversationId : ''
    const state = sessions.get(conversationId)
    if (!state) {
      json(res, 404, { error: 'conversation is not active' })
      return
    }
    logger.info?.(`[chat] cancel conversation=${conversationId} session=${state.session.sessionId}`)
    if (config.dshTransport === 'web') await webAgent.cancel(state.session.sessionId).catch(() => {})
    else await agent.cancel(state.session.sessionId).catch(() => {})
    json(res, 200, { ok: true })
    return
  }

  if (req.method === 'POST' && url.pathname === '/v1/chat/question') {
    let body
    try {
      body = await readBody(req)
    } catch (error) {
      json(res, error.statusCode || 400, { error: error.message })
      return
    }
    const questionId = typeof body.questionId === 'string' ? body.questionId.trim() : ''
    const pending = pendingQuestions.get(questionId)
    if (!pending) {
      json(res, 410, { error: 'question is no longer pending' })
      return
    }
    try {
      pending.resolve(Array.isArray(body.answers) ? body.answers : [])
      json(res, 200, { ok: true })
    } catch (error) {
      json(res, 500, { error: error.message })
    }
    return
  }

  if (req.method === 'POST' && url.pathname === '/v1/chat/permission') {
    let body
    try {
      body = await readBody(req)
    } catch (error) {
      json(res, error.statusCode || 400, { error: error.message })
      return
    }
    const permissionId = typeof body.permissionId === 'string' ? body.permissionId.trim() : ''
    const pending = pendingPermissions.get(permissionId)
    if (!pending) {
      json(res, 410, { error: 'permission request is no longer pending' })
      return
    }
    const allow = body.decision === 'allow'
    logger.info?.(`[permission] decision id=${permissionId} allow=${allow}`)
    pending.resolve(allow)
    json(res, 200, { ok: true })
    return
  }

  json(res, 404, { error: 'not found' })
})

async function start() {
  await mkdir(config.dshHome, { recursive: true })
  await mkdir(config.workspaceRoot, { recursive: true })
  await mkdir(config.skillsDir, { recursive: true })

  if (config.dshTransport === 'web') {
    try {
      await webAgent.start()
      await webAgent.openEvents({
        onWaterfall: async (frame) => {
          if (frame?.event !== 'user-questions/request') return
          const questions = Array.isArray(frame.request?.questions)
            ? frame.request.questions.map((question) => ({
                ...question,
                multiSelect: Boolean(question?.multiSelect ?? question?.multi_select)
              }))
            : []
          const route = questionRoutes.get(String(frame.agentId || ''))
          if (!route) {
            logger.warn?.(`[question] no active route for agent=${frame.agentId}`)
            await webAgent.rejectQuestion(frame.eventId, '当前会话没有等待中的问题').catch(() => {})
            return
          }
          try {
            const answers = await route({ eventId: frame.eventId, questions })
            await webAgent.answerQuestion(frame.eventId, answers)
          } catch (error) {
            logger.warn?.(`[question] rejected: ${error.message}`)
            await webAgent.rejectQuestion(frame.eventId, error.message).catch(() => {})
          }
        }
      })
      logger.info?.(`[agent] DSH Web ready (${config.dshBin}, port=${config.dshWebPort})`)
    } catch (error) {
      logger.error?.(`[agent] DSH Web failed to start: ${error.message}`)
    }
  } else {
    try {
      await agent.start()
      logger.info?.(`[agent] DSH ACP ready (${config.dshBin}, profile=${config.dshProfile})`)
    } catch (error) {
      logger.error?.(`[agent] DSH ACP failed to start: ${error.message}`)
    }
  }

  server.listen(config.port, config.host, () => {
    logger.info?.(`[http] listening on http://${config.host}:${config.port}`)
    logger.info?.(`[http] skills=${config.skillsDir}, workspace=${config.workspaceRoot}, dshHome=${config.dshHome}`)
    void warmAgentToken()
    setInterval(() => { void warmAgentToken() }, 10 * 60 * 1000).unref()
  })
}

async function shutdown(signal) {
  logger.info?.(`[shutdown] ${signal}`)
  server.close()
  if (config.dshTransport === 'web') webAgent.close()
  else await agent.close().catch(() => {})
  process.exitCode = 0
  server.closeAllConnections?.()
}

process.on('SIGINT', () => { void shutdown('SIGINT') })
process.on('SIGTERM', () => { void shutdown('SIGTERM') })

start().catch((error) => {
  logger.error?.(`[startup] ${error.stack || error.message}`)
  process.exit(1)
})
