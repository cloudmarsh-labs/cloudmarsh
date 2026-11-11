import assert from 'node:assert/strict'
import test from 'node:test'

import { buildCopilotPrompt, normalizeContext, parseCopilotResult } from '../src/prompt.mjs'

test('builds a structured prompt with context', () => {
  const prompt = buildCopilotPrompt({
    message: '加一个 dt 过滤',
    conversationId: 'conv-1',
    context: {
      jobName: 'flink-test',
      currentSql: 'SELECT 1',
      schema: 't(id BIGINT)'
    }
  })
  assert.match(prompt, /Flink SQL Copilot/)
  assert.match(prompt, /flink-sql-copilot/)
  assert.match(prompt, /加一个 dt 过滤/)
  assert.match(prompt, /Flink SQL/)
  assert.match(prompt, /"sql"/)
})

test('normalizes and truncates context', () => {
  const context = normalizeContext({ currentSql: 'x'.repeat(20), unsupported: 'ignored' }, {
    maxCurrentSqlChars: 10,
    maxSchemaChars: 10
  })
  assert.equal(context.unsupported, undefined)
  assert.ok(context.currentSql.startsWith('x'.repeat(10)))
  assert.match(context.currentSql, /已截断 10 字符/)
})

test('parses JSON output', () => {
  const result = parseCopilotResult('{"message":"done","sql":"SELECT 1","warnings":["w"]}')
  assert.equal(result.message, 'done')
  assert.equal(result.sql, 'SELECT 1')
  assert.deepEqual(result.warnings, ['w'])
})

test('parses JSON inside prose and code fences', () => {
  const result = parseCopilotResult('这是结果：\n```json\n{"message":"ok","sql":"SELECT 2"}\n```')
  assert.equal(result.message, 'ok')
  assert.equal(result.sql, 'SELECT 2')
})

test('falls back to a SQL fence when JSON is missing', () => {
  const result = parseCopilotResult('说明\n```sql\nSELECT 3\n```')
  assert.equal(result.sql, 'SELECT 3')
  assert.equal(result.warnings.length, 0)
})
