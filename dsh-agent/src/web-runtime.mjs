import { spawn } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import WebSocket from 'ws'

function waitForUrl(child, timeoutMs = 30000) {
  return new Promise((resolve, reject) => {
    let buffer = ''
    const timer = setTimeout(() => {
      cleanup()
      reject(new Error('dsh web startup timed out'))
    }, timeoutMs)
    const cleanup = () => {
      clearTimeout(timer)
      child.stdout?.off('data', onData)
      child.stderr?.off('data', onData)
    }
    const onData = (chunk) => {
      buffer += chunk.toString()
      const match = buffer.match(/dsh web:\s+(http:\/\/[^\s]+)/)
      if (!match) return
      cleanup()
      resolve(match[1].trim())
    }
    child.stdout?.on('data', onData)
    child.stderr?.on('data', onData)
  })
}

function cookieFrom(response) {
  const values = response.headers.getSetCookie?.() || []
  const raw = values[0] || response.headers.get('set-cookie') || ''
  return raw.split(';', 1)[0].trim()
}

export class DshWebRuntime {
  constructor(config, logger = console) {
    this.config = config
    this.logger = logger
    this.child = null
    this.origin = ''
    this.cookie = ''
    this.ready = false
    this.socket = null
    this.socketPromise = null
    this.streams = new Map()
    this.eventClientId = ''
    this.eventHandlers = null
    this.startPromise = null
  }

  async start() {
    if (this.ready) return
    if (this.startPromise) return this.startPromise
    this.startPromise = this.startInternal().finally(() => { this.startPromise = null })
    return this.startPromise
  }

  async startInternal() {
    const args = ['web', '--no-open', '--host', '127.0.0.1', '--port', String(this.config.dshWebPort)]
    this.logger.info?.(`[web] starting: ${this.config.dshBin} ${args.join(' ')}`)
    this.child = spawn(this.config.dshBin, args, {
      cwd: this.config.dshHome,
      env: {
        ...process.env,
        DSH_HOME: this.config.dshHome,
        DSH_WEB_URL: '',
        BROWSER: 'none'
      },
      stdio: ['ignore', 'pipe', 'pipe']
    })
    this.child.stdout.on('data', (chunk) => {
      for (const line of String(chunk).split(/\r?\n/)) if (line.trim()) this.logger.info?.(`[web] ${line}`)
    })
    this.child.stderr.on('data', (chunk) => {
      for (const line of String(chunk).split(/\r?\n/)) if (line.trim()) this.logger.warn?.(`[web] ${line}`)
    })
    this.child.on('error', (error) => {
      this.ready = false
      this.logger.error?.(`[web] process error: ${error.message}`)
    })
    this.child.on('exit', (code, signal) => {
      this.ready = false
      this.logger.warn?.(`[web] exited code=${code} signal=${signal}`)
    })
    const url = await waitForUrl(this.child)
    const parsed = new URL(url)
    this.origin = parsed.origin
    const token = parsed.searchParams.get('token') || ''
    const response = await fetch(`${this.origin}/connect?token=${encodeURIComponent(token)}&interactions=answer`, { redirect: 'manual' })
    this.cookie = cookieFrom(response)
    if (!this.cookie) throw new Error('dsh web authentication failed: no cookie')
    this.ready = true
    this.logger.info?.(`[web] ready at ${this.origin}`)
  }

  async rpc(method, args) {
    await this.start()
    const rpcId = randomUUID()
    const response = await fetch(`${this.origin}/api/${method}`, {
      method: 'POST',
      headers: {
        'content-type': 'application/json',
        cookie: this.cookie
      },
      body: JSON.stringify({ type: 'client-request', rpcId, method, payload: { args } })
    })
    if (!response.ok) throw new Error(`dsh web ${method} HTTP ${response.status}`)
    const body = await response.json()
    if (body?.result?.ok !== true) {
      throw new Error(body?.result?.error?.message || `dsh web ${method} failed`)
    }
    return body.result.value
  }

  async listSessions() {
    const value = await this.rpc('session/list', { _request: {} })
    return Array.isArray(value?.items) ? value.items : []
  }

  async createSession(cwd) {
    const value = await this.rpc('session/create', { request: { cwd } })
    return value.sessionId
  }

  async prompt(sessionId, text) {
    return this.rpc('session/prompt', {
      request: {
        requestId: randomUUID(),
        sessionId,
        mode: 'queue',
        content: [{ type: 'text', text }]
      }
    })
  }

  async cancel(sessionId) {
    return this.rpc('session/cancel', { request: { sessionId } })
  }

  async ensureSocket() {
    if (this.socket?.readyState === WebSocket.OPEN) return this.socket
    if (this.socketPromise) return this.socketPromise
    this.socketPromise = new Promise((resolve, reject) => {
      const ws = new WebSocket(`${this.origin.replace(/^http/, 'ws')}/api/remote.mux`, {
        headers: { cookie: this.cookie }
      })
      const fail = (error) => {
        this.socket = null
        this.socketPromise = null
        reject(error)
      }
      ws.on('open', () => {
        this.socket = ws
        this.socketPromise = null
        resolve(ws)
      })
      ws.on('message', (data) => {
        let message
        try {
          message = JSON.parse(data.toString())
        } catch {
          return
        }
        if (message.type !== 'item' || !message.streamId) return
        const handlers = this.streams.get(message.streamId)
        if (!handlers) return
        try {
          handlers(message.value)
        } catch (error) {
          this.logger.warn?.(`[web] stream handler failed: ${error.message}`)
        }
      })
      ws.on('error', fail)
      ws.on('close', () => {
        this.socket = null
        for (const [, handlers] of this.streams) handlers.onClose?.()
        this.streams.clear()
      })
    })
    return this.socketPromise
  }

  async openEvents(handlers = {}) {
    const socket = await this.ensureSocket()
    const streamId = '$events'
    this.eventHandlers = handlers
    this.streams.set(streamId, (value) => {
      if (value?.type === 'ready') {
        this.eventClientId = String(value.clientId || '')
        handlers.onReady?.({ clientId: this.eventClientId, host: value.host })
        return
      }
      if (value?.type === 'waterfall') handlers.onWaterfall?.(value)
      else if (value?.type === 'emit') handlers.onEmit?.(value)
      else if (value?.type === 'cancel') handlers.onCancel?.(value)
    })
    socket.send(JSON.stringify({ type: 'open', streamId, endpoint: '$events', payload: { args: {} } }))
    return {
      close: () => {
        this.streams.delete(streamId)
        if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: 'cancel', streamId }))
      }
    }
  }

  async answerQuestion(eventId, answers) {
    if (!this.eventClientId) throw new Error('DSH event stream is not ready')
    return this.rpc('$events/result', {
      clientId: this.eventClientId,
      eventId,
      outcome: { kind: 'result', value: { answers } }
    })
  }

  rejectQuestion(eventId, message = 'user cancelled') {
    if (!this.eventClientId) return
    return this.rpc('$events/result', {
      clientId: this.eventClientId,
      eventId,
      outcome: { kind: 'rejected', error: { name: 'UserQuestionCancelled', message, code: 'ASK_CANCELLED' } }
    })
  }

  async follow(sessionId, handlers = {}) {
    const socket = await this.ensureSocket()
    const streamId = `follow-${randomUUID()}`
    this.streams.set(streamId, (value) => {
      if (value?.type === 'assistant-stream') {
        const frame = value.frame
        if (frame?.type === 'chunk') handlers.onChunk?.(frame.chunk)
        else if (frame?.type === 'end') handlers.onStreamEnd?.(frame)
        else if (frame?.type === 'start') handlers.onStreamStart?.(frame)
      } else if (value?.type === 'event') {
        handlers.onEvent?.(value.event)
      }
    })
    socket.send(JSON.stringify({
      type: 'open',
      streamId,
      endpoint: 'session/follow',
      payload: {
        args: {
          request: {
            address: { kind: 'session', sessionId },
            assistantStream: true,
            activate: true
          }
        }
      }
    }))
    return {
      close: () => {
        this.streams.delete(streamId)
        if (socket.readyState === WebSocket.OPEN) {
          socket.send(JSON.stringify({ type: 'cancel', streamId }))
        }
      },
      cancel: () => {
        if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: 'cancel', streamId }))
      }
    }
  }

  close() {
    this.socket?.close()
    this.child?.kill('SIGTERM')
    this.ready = false
  }
}
