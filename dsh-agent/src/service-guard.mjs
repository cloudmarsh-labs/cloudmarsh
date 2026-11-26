import { timingSafeEqual } from 'node:crypto'

export function bearerMatches(header, expected) {
  if (!expected || typeof header !== 'string') return false
  const prefix = 'Bearer '
  if (!header.startsWith(prefix)) return false
  const actualBytes = Buffer.from(header.slice(prefix.length))
  const expectedBytes = Buffer.from(expected)
  return actualBytes.length === expectedBytes.length && timingSafeEqual(actualBytes, expectedBytes)
}

export function authorize(req, serviceToken) {
  return bearerMatches(req.headers?.authorization, serviceToken)
}

export function healthPayload(ready, sessions) {
  return {
    ok: Boolean(ready),
    dsh: ready ? 'ready' : 'starting',
    sessions
  }
}

export function publicConfig(config) {
  return {
    dshBin: config.dshBin,
    dshProfile: config.dshProfile,
    dshReasoningEffort: config.dshReasoningEffort,
    dshTransport: config.dshTransport,
    dshWebPort: config.dshWebPort,
    artifactDir: config.artifactDir,
    agentTimeoutMs: config.agentTimeoutMs,
    platformProxyPort: config.platformProxyPort
  }
}
