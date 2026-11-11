import { mkdir, readFile, rename, writeFile } from 'node:fs/promises'
import path from 'node:path'
import process from 'node:process'

const VERSION = '0.1.0'
const TOKEN_REFRESH_SKEW_SECONDS = 60
const DEFAULT_API_BASE = 'http://lakehouse-platform-api.lakehouse.svc.cluster.local:8080/api/v1'

let activeTenant = ''

const config = {
  apiBase: (process.env.LAKEHOUSE_API_URL || DEFAULT_API_BASE).replace(/\/+$/, ''),
  tokenUrl: process.env.LAKEHOUSE_AGENT_TOKEN_URL || '',
  clientId: process.env.LAKEHOUSE_AGENT_CLIENT_ID || '',
  clientSecret: process.env.LAKEHOUSE_AGENT_CLIENT_SECRET || '',
  tenantId: process.env.LAKEHOUSE_TENANT_ID || '',
  accessToken: process.env.LAKEHOUSE_ACCESS_TOKEN || '',
  tokenCache: process.env.LAKEHOUSE_TOKEN_CACHE || '/tmp/lakehouse-agent/token.json'
}

function fail(message, code = 1) {
  console.error(`lakehouse-agent: ${message}`)
  process.exit(code)
}

function printJSON(value) {
  console.log(JSON.stringify(value, null, 2))
}

function parseFlags(args) {
  const flags = {}
  const rest = []
  for (let index = 0; index < args.length; index += 1) {
    const arg = args[index]
    if (arg === '--json') flags.json = true
    else if (arg === '--yes' || arg === '-y') flags.yes = true
    else if (arg === '--lines') flags.lines = Number.parseInt(args[++index], 10)
    else if (arg === '--file') flags.file = args[++index]
    else if (arg === '--tenant') flags.tenant = args[++index]
    else if (arg === '--help' || arg === '-h') flags.help = true
    else rest.push(arg)
  }
  return { flags, rest }
}

function requireValue(value, name) {
  if (!value) fail(`${name} is required`)
  return value
}

async function readCachedToken() {
  try {
    const raw = await readFile(config.tokenCache, 'utf8')
    const parsed = JSON.parse(raw)
    if (!parsed.accessToken || !parsed.expiresAt) return null
    if (parsed.tokenUrl !== (config.tokenUrl || `${config.apiBase}/auth/agent-token`)) return null
    if (parsed.expiresAt - Date.now() / 1000 <= TOKEN_REFRESH_SKEW_SECONDS) return null
    return parsed.accessToken
  } catch {
    return null
  }
}

async function writeCachedToken(token, expiresIn) {
  const directory = path.dirname(config.tokenCache)
  await mkdir(directory, { recursive: true, mode: 0o700 })
  const payload = JSON.stringify({
    accessToken: token,
    expiresAt: Math.floor(Date.now() / 1000) + Number(expiresIn || 0),
    tokenUrl: config.tokenUrl || `${config.apiBase}/auth/agent-token`
  })
  const temporary = `${config.tokenCache}.${process.pid}.tmp`
  await writeFile(temporary, payload, { mode: 0o600 })
  await rename(temporary, config.tokenCache)
}

async function fetchToken({ force = false } = {}) {
  if (config.accessToken) return config.accessToken
  if (!force) {
    const cached = await readCachedToken()
    if (cached) return cached
  }
  if (!config.clientId || !config.clientSecret) {
    fail('LAKEHOUSE_AGENT_CLIENT_ID and LAKEHOUSE_AGENT_CLIENT_SECRET are required (or set LAKEHOUSE_ACCESS_TOKEN)')
  }

  const tokenUrl = config.tokenUrl || `${config.apiBase}/auth/agent-token`
  const body = new URLSearchParams({
    grant_type: 'client_credentials',
    client_id: config.clientId,
    client_secret: config.clientSecret
  })
  const response = await fetch(tokenUrl, {
    method: 'POST',
    headers: {
      accept: 'application/json',
      'content-type': 'application/x-www-form-urlencoded'
    },
    body,
    signal: AbortSignal.timeout(15000)
  })
  const text = await response.text()
  let result
  try {
    result = JSON.parse(text)
  } catch {
    fail(`token endpoint returned non-JSON (HTTP ${response.status})`)
  }
  if (!response.ok || !result.access_token) {
    fail(`token request failed (HTTP ${response.status}): ${result.error || result.error_description || 'no access_token'}`)
  }
  const expiresIn = Number(result.expires_in || 900)
  await writeCachedToken(result.access_token, expiresIn)
  return result.access_token
}

async function apiRequest(pathname, options = {}, retry = true) {
  const token = await fetchToken()
  const headers = {
    accept: 'application/json',
    authorization: `Bearer ${token}`,
    ...(options.body ? { 'content-type': 'application/json' } : {}),
    ...(options.tenant || activeTenant ? { 'x-tenant-id': options.tenant || activeTenant } : {}),
    ...(options.headers || {})
  }
  const response = await fetch(`${config.apiBase}${pathname}`, {
    method: options.method || 'GET',
    headers,
    body: options.body ? JSON.stringify(options.body) : undefined,
    signal: AbortSignal.timeout(options.timeoutMs || 30000)
  })
  if (response.status === 401 && retry) {
    await fetchToken({ force: true })
    return apiRequest(pathname, options, false)
  }
  const text = await response.text()
  let data = null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = text
  }
  if (!response.ok) {
    const message = typeof data === 'object' && data && (data.error || data.message)
      ? data.error || data.message
      : String(data || response.statusText).slice(0, 500)
    fail(`API ${options.method || 'GET'} ${pathname} failed (HTTP ${response.status}): ${message}`)
  }
  return data
}

function jobID(args) {
  return requireValue(args[0], 'jobId')
}

async function main() {
  const args = process.argv.slice(2)
  const { flags, rest } = parseFlags(args)
  activeTenant = flags.tenant || config.tenantId
  const [command, subcommand, ...tail] = rest

  if (!command || command === 'help' || flags.help) {
    console.log(`lakehouse-agent ${VERSION}

Usage:
  lakehouse-agent auth whoami
  lakehouse-agent job get <jobId>
  lakehouse-agent job logs <jobId> [--lines 200] [--json]
  lakehouse-agent job runs <jobId>
  lakehouse-agent job preview <jobId>
  lakehouse-agent job publish <jobId> --yes
  lakehouse-agent job scale-plan <jobId>
  lakehouse-agent job scale-apply <jobId> --yes
  lakehouse-agent job sql plan <jobId> --file <path>
  lakehouse-agent job sql publish <jobId> --file <path> --yes

Environment:
  LAKEHOUSE_API_URL                 platform API base (default: ${DEFAULT_API_BASE})
  LAKEHOUSE_AGENT_TOKEN_URL         OAuth2 token endpoint (default: <api>/auth/agent-token)
  LAKEHOUSE_AGENT_CLIENT_ID         OAuth2 client id
  LAKEHOUSE_AGENT_CLIENT_SECRET     OAuth2 client secret
  LAKEHOUSE_TENANT_ID               optional fallback tenant id
  --tenant <id>                     tenant for this command (preferred)
  LAKEHOUSE_ACCESS_TOKEN            short-lived token override (dev only)
  LAKEHOUSE_TOKEN_CACHE             token cache path (default: /tmp/lakehouse-agent/token.json)

Publishing and scaling are intentionally explicit: --yes is required. The agent
must ask the user for approval before running them. Scaling limits are enforced
by the platform.`)
    return
  }

  if (command === 'auth' && subcommand === 'whoami') {
    printJSON(await apiRequest('/auth/me'))
    return
  }

  if (command === 'job') {
    if (subcommand === 'sql') {
      const action = tail[0]
      const id = jobID(tail.slice(1))
      if (action !== 'plan' && action !== 'publish') {
        fail(`unknown command: job sql ${action || ''}`)
      }
      const file = requireValue(flags.file, '--file')
      let sql = ''
      try {
        sql = await readFile(file, 'utf8')
      } catch (error) {
        fail(`cannot read SQL file ${file}: ${error.message}`)
      }
      if (!sql.trim()) fail('SQL file is empty')
      if (action === 'plan') {
        printJSON(await apiRequest(`/jobs/${encodeURIComponent(id)}/flink-sql/plan`, {
          method: 'POST',
          body: { sql },
          timeoutMs: 120000
        }))
        return
      }
      if (!flags.yes) {
        fail('refusing to publish SQL without --yes; get explicit user approval first', 2)
      }
      printJSON(await apiRequest(`/jobs/${encodeURIComponent(id)}/flink-sql/publish`, {
        method: 'POST',
        body: { sql },
        timeoutMs: 120000
      }))
      return
    }
    const id = jobID(tail)
    if (subcommand === 'get') {
      printJSON(await apiRequest(`/jobs/${encodeURIComponent(id)}`))
      return
    }
    if (subcommand === 'logs') {
      const data = await apiRequest(`/jobs/${encodeURIComponent(id)}/runtime-logs`)
      if (flags.json) {
        printJSON(data)
        return
      }
      const content = String(data?.content || '')
      const lines = Number.isFinite(flags.lines) && flags.lines > 0 ? flags.lines : 0
      const output = lines ? content.split(/\r?\n/).slice(-lines).join('\n') : content
      console.log(output)
      return
    }
    if (subcommand === 'runs') {
      printJSON(await apiRequest(`/jobs/${encodeURIComponent(id)}/runs`))
      return
    }
    if (subcommand === 'preview') {
      printJSON(await apiRequest(`/jobs/${encodeURIComponent(id)}/preview`, { method: 'POST' }))
      return
    }
    if (subcommand === 'publish') {
      if (!flags.yes) {
        fail('refusing to publish without --yes; get explicit user approval first', 2)
      }
      printJSON(await apiRequest(`/jobs/${encodeURIComponent(id)}/release`, { method: 'POST', timeoutMs: 120000 }))
      return
    }
    if (subcommand === 'scale-plan') {
      printJSON(await apiRequest(`/jobs/${encodeURIComponent(id)}/resource-scale/plan`, { method: 'POST' }))
      return
    }
    if (subcommand === 'scale-apply') {
      if (!flags.yes) {
        fail('refusing to scale without --yes; get explicit user approval first', 2)
      }
      printJSON(await apiRequest(`/jobs/${encodeURIComponent(id)}/resource-scale/apply`, {
        method: 'POST',
        timeoutMs: 120000
      }))
      return
    }
  }

  fail(`unknown command: ${rest.join(' ')}`)
}

main().catch((error) => {
  fail(error?.message || String(error))
})
