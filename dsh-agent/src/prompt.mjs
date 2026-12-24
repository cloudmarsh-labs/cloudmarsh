const KNOWN_CONTEXT_FIELDS = [
  ['tenantId', '当前租户空间 ID'],
  ['jobId', '任务 ID'],
  ['jobName', '任务名'],
  ['jobType', '任务类型'],
  ['sourceTable', '源表'],
  ['targetTable', '目标表'],
  ['currentSql', '当前 SQL'],
  ['selectedText', '用户选中的 SQL'],
  ['schema', '相关表结构'],
  ['notes', '补充说明'],
  ['logs', '相关日志'],
  ['mode', '对话模式']
]

function trimText(value, limit) {
  const text = typeof value === 'string' ? value : value == null ? '' : String(value)
  if (!limit || text.length <= limit) return text
  return `${text.slice(0, limit)}\n[已截断 ${text.length - limit} 字符]`
}

export function normalizeContext(raw = {}, config = {}) {
  const context = {}
  for (const [key] of KNOWN_CONTEXT_FIELDS) {
    if (raw[key] == null) continue
    const limit = key === 'currentSql'
      ? (config.maxCurrentSqlChars || 60000)
      : key === 'schema'
        ? (config.maxSchemaChars || 30000)
        : 12000
    context[key] = trimText(raw[key], limit)
  }
  return context
}

export function buildCopilotPrompt({ message, context, conversationId }) {
  const sections = [
    '你是云泽大数据管理平台的 Flink SQL Copilot，负责根据用户要求修改 Flink SQL。',
    '',
    '执行规则：',
    '1. 先加载并遵守 flink-sql-copilot skill；如果它没有出现在技能目录中，仍然遵守下面的输出约定。',
    '2. 必须保留用户没有要求改变的业务语义，不要凭空发明字段、表名或库名。',
    '3. 如果上下文不足，优先在 message 中说明缺少什么，不要编造 schema。',
    '4. 生成阶段不要执行 SQL、不要发布任务、不要调用写操作。',
    '5. 只有在用户消息明确包含“逐行确认完成：全部接受”时，才允许通过平台 API 执行发布和运行监测；其他情况一律不得发布。',
    '6. 发布后是否监测由你根据用户意图和 skill 决定；用户明确说不要监测时不得继续轮询。',
    '7. 资源扩容只能通过平台 API 的 resource-scale plan/apply 执行；平台限制不可绕过，apply 前必须获得用户明确确认。',
    '8. 只返回一个 JSON 对象，不要用 Markdown 代码块包裹，不要输出 JSON 之外的文字。',
    '',
    'JSON 结构：',
    '{"message":"给用户看的简短说明","sql":"完整的修改后 Flink SQL","warnings":["可选的风险提示"]}',
    '',
    '如果用户只是询问、不要求改 SQL，可以返回 sql 为空字符串。',
    '',
    `会话 ID：${conversationId}`,
    ''
  ]

  for (const [key, label] of KNOWN_CONTEXT_FIELDS) {
    const value = context[key]
    if (!value) continue
    sections.push(`## ${label}（${key}）`, value, '')
  }

  sections.push('## 用户要求', message, '')
  sections.push('现在返回符合上述结构的 JSON。')
  return sections.join('\n')
}

function extractCodeFence(text) {
  const match = text.match(/```(?:sql)?\s*([\s\S]*?)```/i)
  return match ? match[1].trim() : ''
}

function extractJSONObject(text) {
  const first = text.indexOf('{')
  const last = text.lastIndexOf('}')
  if (first < 0 || last <= first) return null
  try {
    return JSON.parse(text.slice(first, last + 1))
  } catch {
    return null
  }
}

export function parseCopilotResult(text) {
  const raw = typeof text === 'string' ? text.trim() : ''
  const parsed = extractJSONObject(raw)
  if (parsed && typeof parsed === 'object') {
    const sql = typeof parsed.sql === 'string' ? parsed.sql.trim() : ''
    const message = typeof parsed.message === 'string' ? parsed.message.trim() : ''
    const warnings = Array.isArray(parsed.warnings)
      ? parsed.warnings.filter((item) => typeof item === 'string').slice(0, 20)
      : []
    if (sql || message) {
      return { message, sql, warnings, raw }
    }
  }

  const sql = extractCodeFence(raw)
  return {
    message: sql ? '已生成 SQL，请确认后应用。' : raw,
    sql,
    warnings: [],
    raw
  }
}


export function buildTaskConsolePrompt({ message, context, conversationId }) {
  const sections = [
    '你是云泽大数据管理平台的 AI 任务控制台。通过对话帮助用户排查任务、修改 FlinkSQL、查看日志和资源。',
    '',
    '执行规则：',
    '1. 先加载并遵守 flink-sql-copilot skill。',
    '2. 需要平台数据时，使用 lakehouse-agent CLI 查询；不要自己拼接 Authorization，不要读取 token 或 Secret。',
    '3. 修改 FlinkSQL 时，先给出修改说明和完整 SQL；用户明确确认后才能执行发布。',
    '4. 资源扩容使用 lakehouse-agent job scale-plan/scale-apply，平台限制不可绕过；apply 前必须获得用户确认。',
    '5. 不要调用旧的平台 AI 意图接口。',
    '6. 用简洁中文回答；工具执行过程和结果要说明。',
    '7. 每次调用 bash/CLI 时，rawInput.description 必须用不超过 30 字的中文说明目的。',
    '8. 可以只读查看 /app/platform-src 的 API 代码；不要修改平台代码，不要读取 Secret/token。',
    '',
    `会话 ID：${conversationId}`,
    ''
  ]
  for (const [key, label] of KNOWN_CONTEXT_FIELDS) {
    if (key === 'mode') continue
    const value = context[key]
    if (!value) continue
    sections.push(`## ${label}`, String(value), '')
  }
  sections.push('## 用户消息', message)
  return sections.join('\n')
}


export function parseConsoleResult(text) {
  const raw = typeof text === 'string' ? text.trim() : ''
  if (!raw) return { message: '', sql: '', warnings: [] }
  const fenced = raw.match(/^```(?:json)?\s*([\s\S]*?)```$/i)
  const candidate = fenced ? fenced[1].trim() : raw
  if (!candidate.startsWith('{')) return { message: raw, sql: '', warnings: [] }
  try {
    const parsed = JSON.parse(candidate)
    if (!parsed || typeof parsed !== 'object' || typeof parsed.message !== 'string') {
      return { message: raw, sql: '', warnings: [] }
    }
    const warnings = Array.isArray(parsed.warnings)
      ? parsed.warnings.filter((item) => typeof item === 'string' && item.trim()).map((item) => item.trim())
      : []
    let message = parsed.message.trim()
    if (warnings.length) {
      message += `\n\n**风险提示**\n${warnings.map((item) => `- ${item}`).join('\n')}`
    }
    return {
      message: message || raw,
      sql: typeof parsed.sql === 'string' ? parsed.sql : '',
      warnings
    }
  } catch {
    return { message: raw, sql: '', warnings: [] }
  }
}
