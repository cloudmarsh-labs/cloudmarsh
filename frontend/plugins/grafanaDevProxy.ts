import http from 'node:http'
import type { IncomingMessage, ServerResponse } from 'node:http'
import type { Plugin } from 'vite'

export interface GrafanaDevProxyOptions {
  /** Grafana 根地址，例如 http://198.51.100.47:3000 */
  target: string
  /** Basic Auth 账号，例如 admin:password；只读取服务端环境变量，不会打包进前端 */
  basicAuth: string
  /** 本地代理监听端口 */
  port: number
  /** 监听地址，默认只监听本机 */
  host?: string
}

/**
 * Grafana 默认带 X-Frame-Options: deny，并且需要登录，浏览器无法直接 iframe。
 * 开发环境把 Grafana 反向代理到独立端口：注入 Basic Auth、去掉 frame 限制，
 * 前端用 http://127.0.0.1:<port>/d/... 即可在 iframe 中看到真实看板。
 */
export function grafanaDevProxy(options: GrafanaDevProxyOptions): Plugin {
  let server: http.Server | null = null

  return {
    name: 'lakehouse-grafana-dev-proxy',
    apply: 'serve',
    configureServer(viteServer) {
      if (!options.target || !options.basicAuth) {
        return
      }

      let targetUrl: URL
      try {
        targetUrl = new URL(options.target)
      } catch {
        console.warn(`[grafana-proxy] Invalid GRAFANA_PROXY_TARGET: ${options.target}`)
        return
      }

      const authorization = `Basic ${Buffer.from(options.basicAuth).toString('base64')}`
      const listenHost = options.host || '127.0.0.1'

      server = http.createServer((request, response) => {
        proxyRequest(request, response, targetUrl, authorization)
      })

      server.on('error', (error: NodeJS.ErrnoException) => {
        if (error.code === 'EADDRINUSE') {
          console.warn(
            `[grafana-proxy] Port ${options.port} is already in use. Set GRAFANA_PROXY_PORT to another port.`
          )
          return
        }
        console.warn(`[grafana-proxy] ${error.message}`)
      })

      server.listen(options.port, listenHost, () => {
        console.log(
          `[grafana-proxy] ${targetUrl.origin} -> http://${listenHost}:${options.port} (Basic Auth injected, X-Frame-Options stripped)`
        )
      })

      const closeServer = () => {
        server?.close()
        server = null
      }
      viteServer.httpServer?.on('close', closeServer)
      process.once('exit', closeServer)
    }
  }
}

function proxyRequest(request: IncomingMessage, response: ServerResponse, target: URL, authorization: string) {
  const headers: http.OutgoingHttpHeaders = { ...request.headers }
  headers.host = target.host
  headers.authorization = authorization
  delete headers.origin
  delete headers.referer

  const proxyRequest = http.request(
    {
      protocol: target.protocol,
      hostname: target.hostname,
      port: target.port || (target.protocol === 'https:' ? 443 : 80),
      path: request.url,
      method: request.method,
      headers
    },
    (proxyResponse) => {
      const responseHeaders: http.OutgoingHttpHeaders = { ...proxyResponse.headers }
      delete responseHeaders['x-frame-options']
      for (const key of ['content-security-policy', 'content-security-policy-report-only']) {
        const value = responseHeaders[key]
        if (typeof value === 'string') {
          responseHeaders[key] = value.replace(/frame-ancestors[^;]*;?/gi, '')
        }
      }
      // 把 Grafana 绝对跳转改写回代理地址，避免浏览器跳出 iframe 域名
      if (typeof responseHeaders.location === 'string' && responseHeaders.location.startsWith(target.origin)) {
        responseHeaders.location = responseHeaders.location.slice(target.origin.length) || '/'
      }

      response.writeHead(proxyResponse.statusCode ?? 502, responseHeaders)
      proxyResponse.pipe(response)
    }
  )

  proxyRequest.on('error', (error) => {
    response.writeHead(502, { 'content-type': 'text/plain; charset=utf-8' })
    response.end(`Grafana proxy error: ${error.message}`)
  })

  request.pipe(proxyRequest)
}
