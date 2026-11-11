import http from 'node:http'
import { readFile, readdir } from 'node:fs/promises'
import path from 'node:path'

function decodeJWT(token) {
  const parts = String(token || '').trim().split('.')
  if (parts.length < 2) return null
  try {
    return JSON.parse(Buffer.from(parts[1], 'base64url').toString('utf8'))
  } catch {
    return null
  }
}

function requiredScope(method, pathname) {
  const route = `${method.toUpperCase()} ${pathname}`
  if (/^GET \/jobs$/.test(route)) return 'job:read'
  if (/^GET \/jobs\/[^/]+$/.test(route)) return 'job:read'
  if (/^GET \/jobs\/[^/]+\/runtime-logs$/.test(route)) return 'logs:read'
  if (/^GET \/jobs\/[^/]+\/runs$/.test(route)) return 'runs:read'
  if (/^GET \/jobs\/[^/]+\/releases$/.test(route)) return 'job:read'
  if (/^POST \/jobs\/[^/]+\/preview$/.test(route)) return 'job:read'
  if (/^POST \/jobs\/[^/]+\/flink-sql\/plan$/.test(route)) return 'sql:plan'
  if (/^POST \/jobs\/[^/]+\/flink-sql\/publish$/.test(route)) return 'sql:publish'
  if (/^POST \/jobs\/[^/]+\/resource-scale\/plan$/.test(route)) return 'scale:plan'
  if (/^POST \/jobs\/[^/]+\/resource-scale\/apply$/.test(route)) return 'scale:apply'
  return ''
}

async function loadCredential(dir, metaName) {
  const alias = metaName.replace(/\.json$/i, '')
  let meta
  try {
    meta = JSON.parse(await readFile(path.join(dir, metaName), 'utf8'))
  } catch {
    return null
  }
  const tokenAlias = String(meta.alias || alias)
  let token = ''
  try {
    token = (await readFile(path.join(dir, `${tokenAlias}.jwt`), 'utf8')).trim()
  } catch {
    try {
      token = (await readFile(path.join(dir, `${alias}.jwt`), 'utf8')).trim()
    } catch {
      return null
    }
  }
  if (!token) return null
  const claims = decodeJWT(token)
  const scopes = Array.isArray(meta.scopes) ? meta.scopes.map(String) : []
  return {
    alias: tokenAlias,
    tenantId: String(meta.tenantId || claims?.tenantId || claims?.tenant || ''),
    scopes,
    token,
    expiresAt: Number(claims?.exp || 0) * 1000
  }
}

export async function startPlatformProxy(config, logger) {
  const credentials = new Map()
  const directory = config.credentialsDir

  async function reload() {
    let names = []
    try {
      names = (await readdir(directory)).filter((name) => name.endsWith('.json'))
    } catch {
      if (credentials.size) logger.warn?.(`[platform-proxy] credentials directory unavailable: ${directory}`)
      credentials.clear()
      return
    }
    const next = new Map()
    for (const name of names) {
      const credential = await loadCredential(directory, name)
      if (!credential) continue
      if (!credential.tenantId) {
        logger.warn?.(`[platform-proxy] credential ${credential.alias} has no tenantId`)
        continue
      }
      next.set(credential.alias, credential)
    }
    credentials.clear()
    for (const [alias, credential] of next) credentials.set(alias, credential)
    logger.info?.(`[platform-proxy] credentials=${[...credentials.keys()].join(',') || 'none'}`)
  }

  await reload()
  setInterval(() => { void reload() }, 10_000).unref()

  const server = http.createServer((req, res) => {
    const url = new URL(req.url || '/', 'http://localhost')
    if (url.pathname === '/healthz') {
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify({
        ok: true,
        aliases: [...credentials.keys()].map((alias) => {
          const credential = credentials.get(alias)
          return { alias, tenantId: credential.tenantId, scopes: credential.scopes, expiresAt: credential.expiresAt }
        })
      }))
      return
    }

    if (!url.pathname.startsWith('/platform/')) {
      res.writeHead(404, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ error: 'not found' }))
      return
    }

    const alias = String(req.headers['x-credential-alias'] || config.defaultCredentialAlias || '').trim()
    const credential = credentials.get(alias)
    if (!credential) {
      res.writeHead(401, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ error: 'credential alias not available' }))
      return
    }
    if (credential.expiresAt && credential.expiresAt <= Date.now()) {
      res.writeHead(401, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ error: 'credential expired' }))
      return
    }

    const upstreamPath = url.pathname.slice('/platform'.length)
    const scope = requiredScope(req.method, upstreamPath)
    if (!scope) {
      res.writeHead(403, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ error: 'API path is not allowed through the platform proxy' }))
      return
    }
    if (!credential.scopes.includes(scope)) {
      res.writeHead(403, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ error: `credential ${credential.alias} lacks ${scope}` }))
      return
    }

    const target = new URL(`${config.platformApiUrl}${upstreamPath}${url.search}`)
    const headers = {
      accept: req.headers.accept || 'application/json',
      authorization: `Bearer ${credential.token}`,
      'x-tenant-id': credential.tenantId
    }
    if (req.headers['content-type']) headers['content-type'] = String(req.headers['content-type'])
    const upstream = http.request(target, { method: req.method, headers }, (response) => {
      res.writeHead(response.statusCode || 502, response.headers)
      response.pipe(res)
      logger.info?.(`[platform-proxy] alias=${credential.alias} method=${req.method} path=${upstreamPath} status=${response.statusCode}`)
    })
    upstream.on('error', (error) => {
      logger.warn?.(`[platform-proxy] alias=${credential.alias} path=${upstreamPath} error=${error.message}`)
      if (!res.headersSent) {
        res.writeHead(502, { 'content-type': 'application/json' })
      }
      res.end(JSON.stringify({ error: 'platform API unreachable' }))
    })
    req.pipe(upstream)
  })

  server.listen(config.platformProxyPort, '127.0.0.1', () => {
    logger.info?.(`[platform-proxy] listening on http://127.0.0.1:${config.platformProxyPort}`)
  })
  return server
}
