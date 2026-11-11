import { spawn } from 'node:child_process'
import { Readable, Writable } from 'node:stream'
import { client, methods, ndJsonStream } from '@agentclientprotocol/sdk'

const CLIENT_INFO = { name: 'lakehouse-dsh-agent', version: '0.1.0' }

function asTextUpdate(update) {
  if (!update || update.sessionUpdate !== 'agent_message_chunk') return null
  if (!update.content || update.content.type !== 'text') return null
  return typeof update.content.text === 'string' ? update.content.text : ''
}

function asToolUpdate(update) {
  if (!update || (update.sessionUpdate !== 'tool_call' && update.sessionUpdate !== 'tool_call_update')) return null
  const content = Array.isArray(update.content)
    ? update.content
        .filter((item) => item && item.type === 'content' && item.content?.type === 'text')
        .map((item) => String(item.content.text || '').slice(0, 64000))
        .join('\n')
    : ''
  return {
    event: update.sessionUpdate,
    toolCallId: update.toolCallId,
    title: update.title || '',
    name: update.name || '',
    kind: update.kind || '',
    status: update.status || '',
    content,
    rawInput: update.rawInput ?? null,
    rawOutput: update.rawOutput ?? null
  }
}

function permissionOptions(params) {
  return Array.isArray(params?.options) ? params.options : []
}

function permissionCommand(params) {
  const rawInput = params?.toolCall?.rawInput
  return typeof rawInput === 'string'
    ? rawInput
    : rawInput && typeof rawInput === 'object'
      ? String(rawInput.command || rawInput.cmd || rawInput.commandLine || '')
      : ''
}

function isReadOnlyCommand(command) {
  const trimmed = command.trim()
  if (/^lakehouse-agent\s+.*\bjob\s+(get|logs|runs|preview|sql\s+plan|scale-plan)\b/.test(trimmed)) {
    return true
  }
  if (/^curl\s+/.test(trimmed)
    && /127\.0\.0\.1:8765\/platform\//.test(trimmed)
    && !/\/(flink-sql\/publish|resource-scale\/apply)\b/.test(trimmed)) {
    return true
  }
  return false
}

function permissionOption(params, allow) {
  const options = permissionOptions(params)
  return allow
    ? options.find((option) => option.kind === 'allow_once')
      || options.find((option) => option.kind === 'allow_always')
    : options.find((option) => option.kind === 'reject_once')
      || options.find((option) => option.kind === 'reject_always')
}

async function permissionDecision(params) {
  const allow = permissionOption(params, true)
  const reject = permissionOption(params, false)
  if (!allow) {
    return reject
      ? { outcome: { outcome: 'selected', optionId: reject.optionId } }
      : { outcome: { outcome: 'cancelled' } }
  }
  return { outcome: { outcome: 'selected', optionId: allow.optionId } }
}

export class DshAgentClient {
  constructor(config, logger = console) {
    this.config = config
    this.logger = logger
    this.child = null
    this.connection = null
    this.permissionHandlers = new Map()
    this.initialized = false
    this.startPromise = null
  }

  get ready() {
    return Boolean(this.connection && this.initialized && this.child && this.child.exitCode === null)
  }

  async start() {
    if (this.ready) return this
    if (this.startPromise) return this.startPromise
    this.startPromise = this.startInternal().finally(() => {
      this.startPromise = null
    })
    return this.startPromise
  }

  async startInternal() {
    const args = ['--profile', this.config.dshProfile]
    this.logger.info?.(`[dsh] starting: ${this.config.dshBin} ${args.join(' ')}`)
    // Do not expose the bridge's service token or object-storage credentials
    // to the agent process. DSH still needs DEEPSEEK_API_KEY for the model route.
    const childEnv = { ...process.env }
    for (const key of ['SERVICE_TOKEN', 'S3_ACCESS_KEY', 'S3_SECRET_KEY', 'S3_ENDPOINT', 'S3_BUCKET', 'S3_PREFIX']) {
      delete childEnv[key]
    }

    this.child = spawn(this.config.dshBin, args, {
      cwd: this.config.dshHome,
      env: childEnv,
      stdio: ['pipe', 'pipe', 'pipe']
    })

    this.child.stderr.setEncoding('utf8')
    this.child.stderr.on('data', (chunk) => {
      for (const line of String(chunk).split(/\r?\n/)) {
        if (line.trim()) this.logger.info?.(`[dsh] ${line}`)
      }
    })
    this.child.on('error', (error) => {
      this.logger.error?.(`[dsh] process error: ${error.message}`)
    })
    this.child.on('exit', (code, signal) => {
      this.initialized = false
      this.logger.warn?.(`[dsh] process exited code=${code} signal=${signal}`)
    })

    if (!this.child.stdin || !this.child.stdout) {
      throw new Error('DSH process did not expose stdio')
    }

    const stream = ndJsonStream(
      Writable.toWeb(this.child.stdin),
      Readable.toWeb(this.child.stdout)
    )

    const app = client({ name: CLIENT_INFO.name })
      .onRequest(methods.client.session.requestPermission, async ({ params }) => this.handlePermission(params))

    this.connection = app.connect(stream)
    this.connection.closed.catch((error) => {
      this.logger.warn?.(`[dsh] ACP connection closed: ${error?.message || error}`)
    })

    await this.connection.agent.request(methods.agent.initialize, {
      protocolVersion: 1,
      clientCapabilities: {},
      clientInfo: CLIENT_INFO
    })
    this.initialized = true
    return this
  }

  async createSession(cwd) {
    await this.start()
    const session = await this.connection.agent.buildSession({
      cwd,
      mcpServers: []
    }).start()
    this.logger.info?.(`[dsh] session created: ${session.sessionId}`)
    await this.configureSession(session)
    return session
  }

  async configureSession(session) {
    const options = Array.isArray(session.newSessionResponse?.configOptions)
      ? session.newSessionResponse.configOptions
      : []
    this.logger.info?.(`[dsh] config options: ${options.map((option) => option.id).join(', ') || 'none'}`)
    const reasoning = options.find((option) => option.id === 'reasoning_effort')
      || options.find((option) => /reason/i.test(option.id) || /reason/i.test(option.name || ''))
    if (!reasoning || reasoning.type !== 'select') return

    const values = []
    for (const option of reasoning.options || []) {
      if (Array.isArray(option?.options)) values.push(...option.options)
      else if (option?.value) values.push(option)
    }
    const requested = String(this.config.dshReasoningEffort || 'max').toLowerCase()
    const selected = values.find((option) => String(option.value).toLowerCase() === requested)
      || values.find((option) => /max/i.test(`${option.value} ${option.name}`))
      || values[values.length - 1]
    if (!selected || selected.value === reasoning.currentValue) return

    try {
      await this.connection.agent.request(methods.agent.session.setConfigOption, {
        sessionId: session.sessionId,
        configId: reasoning.id,
        value: selected.value
      })
      this.logger.info?.(`[dsh] reasoning effort set to ${selected.value}`)
    } catch (error) {
      this.logger.warn?.(`[dsh] failed to set reasoning effort: ${error.message}`)
    }
  }

  async handlePermission(params) {
    const command = permissionCommand(params).trim()
    if (isReadOnlyCommand(command)) {
      return permissionDecision(params)
    }
    const handler = this.permissionHandlers.get(params?.sessionId)
    if (!handler) {
      const reject = permissionOption(params, false)
      return reject
        ? { outcome: { outcome: 'selected', optionId: reject.optionId } }
        : { outcome: { outcome: 'cancelled' } }
    }
    let allow = false
    try {
      allow = await handler({ command, params })
    } catch {
      allow = false
    }
    const option = permissionOption(params, allow)
    return option
      ? { outcome: { outcome: 'selected', optionId: option.optionId } }
      : { outcome: { outcome: 'cancelled' } }
  }

  async prompt(session, text, { onDelta, onTool, onPermission, timeoutMs = this.config.agentTimeoutMs } = {}) {
    await this.start()
    let output = ''
    let stopReason = 'end_turn'
    let toolEvents = 0
    const startedAt = Date.now()
    if (onPermission) this.permissionHandlers.set(session.sessionId, onPermission)
    this.logger.info?.(`[prompt] start session=${session.sessionId} inputChars=${text.length} timeoutMs=${timeoutMs}`)

    const promptResult = session.prompt(text).then(
      (response) => ({ ok: true, response }),
      (error) => ({ ok: false, error })
    )

    const readResult = (async () => {
      for (;;) {
        const message = await session.nextUpdate()
        if (message.kind === 'stop') {
          stopReason = message.stopReason
          return { ok: true }
        }
        const chunk = asTextUpdate(message.update)
        if (chunk) {
          output += chunk
          onDelta?.(chunk)
        }
        const tool = asToolUpdate(message.update)
        if (tool) {
          toolEvents += 1
          const label = tool.title || tool.name || tool.toolCallId
          this.logger.info?.(`[tool] session=${session.sessionId} event=${tool.event} status=${tool.status || '-'} tool=${label}`)
          onTool?.(tool)
        }
      }
    })().catch((error) => ({ ok: false, error }))

    let timer
    const timeoutResult = new Promise((resolve) => {
      timer = setTimeout(() => {
        resolve({ ok: false, timeout: true, error: new Error(`Agent prompt timed out after ${timeoutMs}ms`) })
      }, timeoutMs)
    })

    try {
      const winner = await Promise.race([promptResult, readResult, timeoutResult])
      if (!winner.ok) {
        await this.cancel(session.sessionId).catch(() => {})
        throw winner.error
      }

      if (winner === promptResult || !('response' in winner)) {
        const read = await readResult
        if (!read.ok) throw read.error
      }
      const prompt = await promptResult
      if (!prompt.ok) throw prompt.error
    } finally {
      clearTimeout(timer)
    }

    this.permissionHandlers.delete(session.sessionId)
    this.logger.info?.(`[prompt] done session=${session.sessionId} stop=${stopReason} outputChars=${output.length} toolEvents=${toolEvents} elapsedMs=${Date.now() - startedAt}`)
    return { text: output, stopReason }
  }

  async cancel(sessionId) {
    if (!this.connection) return
    await this.connection.agent.notify(methods.agent.session.cancel, { sessionId })
  }

  async close() {
    try {
      if (this.connection) this.connection.close()
    } catch {
      // Ignore close errors.
    }
    if (this.child && this.child.exitCode === null) {
      this.child.kill('SIGTERM')
      setTimeout(() => {
        if (this.child && this.child.exitCode === null) this.child.kill('SIGKILL')
      }, 3000).unref()
    }
    this.initialized = false
  }
}
