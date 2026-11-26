import assert from 'node:assert/strict'
import test from 'node:test'

import { loadConfig, publicConfig } from '../src/config.mjs'
import { authorize, healthPayload } from '../src/service-guard.mjs'

function request(authorization) {
  return { headers: authorization ? { authorization } : {} }
}

test('requires a non-empty service token in configuration', () => {
  assert.throws(() => loadConfig({ SERVICE_TOKEN: '   ' }), /SERVICE_TOKEN is required/)
})

test('rejects requests whose bearer token does not match', () => {
  assert.equal(authorize(request(), 'service-token'), false)
  assert.equal(authorize(request('Bearer other-token'), 'service-token'), false)
  assert.equal(authorize(request('Bearer service-token'), 'service-token'), true)
})

test('health response exposes readiness and session count only', () => {
  assert.deepEqual(healthPayload(true, 2), { ok: true, dsh: 'ready', sessions: 2 })
  assert.deepEqual(healthPayload(false, 0), { ok: false, dsh: 'starting', sessions: 0 })
})

test('public diagnostic config omits internal paths and secrets', () => {
  const config = {
    dshBin: 'dsh', dshProfile: 'acp', dshReasoningEffort: 'max', dshTransport: 'acp',
    dshWebPort: 39876, artifactDir: 'artifacts', agentTimeoutMs: 180000, platformProxyPort: 8765,
    dshHome: '/sensitive/home', workspaceRoot: '/sensitive/workspaces',
    skillsDir: '/sensitive/skills', credentialsDir: '/sensitive/credentials', serviceToken: 'do-not-return'
  }
  assert.deepEqual(publicConfig(config), {
    dshBin: 'dsh', dshProfile: 'acp', dshReasoningEffort: 'max', dshTransport: 'acp',
    dshWebPort: 39876, artifactDir: 'artifacts', agentTimeoutMs: 180000, platformProxyPort: 8765
  })
})
