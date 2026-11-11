import path from 'node:path'
import process from 'node:process'

function integer(value, fallback) {
  const parsed = Number.parseInt(String(value ?? ''), 10)
  return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback
}

export function loadConfig(env = process.env) {
  const workspaceRoot = path.resolve(env.WORKSPACE_ROOT || '/tmp/lakehouse-dsh-workspaces')
  return {
    port: integer(env.PORT, 8080),
    host: env.HOST || '0.0.0.0',
    serviceToken: env.SERVICE_TOKEN || '',
    dshBin: env.DSH_BIN || 'dsh',
    dshProfile: env.DSH_AGENT_PROFILE || 'acp',
    dshHome: path.resolve(env.DSH_HOME || '/tmp/lakehouse-dsh-home'),
    dshReasoningEffort: String(env.DSH_REASONING_EFFORT || 'max').trim() || 'max',
    workspaceRoot,
    skillsDir: path.resolve(env.SKILLS_DIR || path.join(process.cwd(), 'skills')),
    agentTimeoutMs: integer(env.AGENT_TIMEOUT_MS, 180000),
    dshTransport: String(env.DSH_TRANSPORT || 'acp').trim().toLowerCase(),
    dshWebPort: integer(env.DSH_WEB_PORT, 39876),
    platformApiUrl: String(env.PLATFORM_API_URL || 'http://lakehouse-platform-api.lakehouse.svc.cluster.local:8080/api/v1').replace(/\/+$/, ''),
    artifactDir: String(env.ARTIFACT_DIR || 'artifacts').replace(/^\/+|\/+$/g, ''),
    platformApiUrl: String(env.LAKEHOUSE_API_URL || 'http://lakehouse-platform-api.lakehouse.svc.cluster.local:8080/api/v1').replace(/\/+$/, ''),
    credentialsDir: path.resolve(env.LAKEHOUSE_CREDENTIALS_DIR || '/var/run/lakehouse/credentials'),
    platformProxyPort: integer(env.LAKEHOUSE_PROXY_PORT, 8765),
    defaultCredentialAlias: String(env.LAKEHOUSE_CREDENTIAL_ALIAS || '').trim(),
    maxBodyBytes: integer(env.MAX_BODY_BYTES, 2 * 1024 * 1024),
    maxCurrentSqlChars: integer(env.MAX_CURRENT_SQL_CHARS, 60000),
    maxSchemaChars: integer(env.MAX_SCHEMA_CHARS, 30000),
    logLevel: env.LOG_LEVEL || 'info'
  }
}

export function publicConfig(config) {
  return {
    dshBin: config.dshBin,
    dshProfile: config.dshProfile,
    dshHome: config.dshHome,
    dshReasoningEffort: config.dshReasoningEffort,
    dshTransport: config.dshTransport,
    dshWebPort: config.dshWebPort,
    artifactDir: config.artifactDir,
    workspaceRoot: config.workspaceRoot,
    skillsDir: config.skillsDir,
    agentTimeoutMs: config.agentTimeoutMs,
    platformProxyPort: config.platformProxyPort,
    credentialsDir: config.credentialsDir
  }
}
