import { button, expect, jobRow, resetAndLogin, test } from './helpers'

const conversation = {
  id: 'conv-e2e',
  tenantId: 'tenant-growth',
  userId: 'user-admin',
  title: '排查同步任务失败',
  page: 'ai_task_console',
  contextType: 'job',
  contextId: 'job-growth-orders-ods',
  createdAt: '2026-10-11T08:00:00.000Z',
  updatedAt: '2026-10-11T08:05:00.000Z'
}

const message = {
  id: 'message-e2e',
  conversationId: conversation.id,
  role: 'assistant' as const,
  content: '我先检查最近一次运行日志。',
  intent: 'job_diagnosis',
  entityType: 'job',
  entityId: 'job-growth-orders-ods',
  createdAt: '2026-10-11T08:01:00.000Z'
}

const toolCall = {
  id: 'tool-e2e',
  conversationId: conversation.id,
  messageId: message.id,
  toolName: 'discover_source_tables',
  riskLevel: 'readonly' as const,
  status: 'planned' as const,
  inputJson: JSON.stringify({ sourceName: '增长 MySQL 主库' }),
  outputJson: '{}',
  createdAt: '2026-10-11T08:01:30.000Z',
  updatedAt: '2026-10-11T08:01:30.000Z'
}

test('版本更新弹窗和提醒条可以打开、稍后关闭', async ({ page, apiCalls }) => {
  await resetAndLogin(page, 'admin')
  await page.goto('/jobs?mock=1&mockVersionUpdate=1')

  const dialog = page.getByRole('dialog', { name: '发现版本更新' })
  await expect(dialog).toBeVisible()
  await button(dialog, '稍后刷新').click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('status').filter({ hasText: '有新版本待刷新' })).toBeVisible()
  expect(apiCalls).toEqual([])
})

test('同步状态弹窗可以打开、刷新和关闭，且只访问本地拦截响应', async ({ page, apiCalls }) => {
  const dashboardRequests: string[] = []
  await page.route('**/api/v1/jobs/*/dashboard/', async (route) => {
    dashboardRequests.push(route.request().url())
    await route.fulfill({
      status: 200,
      contentType: 'text/html; charset=utf-8',
      body: '<!doctype html><title>Mock dashboard</title><p>本地同步状态占位</p>'
    })
  })

  await resetAndLogin(page, 'admin')
  await jobRow(page, '增长订单入湖').getByRole('button', { name: '更多' }).click()
  await page.getByRole('menuitem', { name: '同步状态' }).click()

  const dialog = page.getByRole('dialog', { name: '同步状态 · 增长订单入湖' })
  await expect(dialog).toBeVisible()
  await expect(page.frameLocator('.job-dashboard-frame').getByText('本地同步状态占位')).toBeVisible()

  await button(dialog, '刷新页面').click()
  await expect(page.frameLocator('.job-dashboard-frame').getByText('本地同步状态占位')).toBeVisible()
  await expect.poll(() => dashboardRequests.length).toBe(2)

  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  expect(dashboardRequests.every((url) => new URL(url).pathname.endsWith('/dashboard/'))).toBe(true)
  expect(apiCalls.filter((call) => !call.endsWith('/dashboard/'))).toEqual([])
})

test('AI 任务控制台子页可以加载会话、消息和工具确认卡', async ({ page, apiCalls }) => {
  await page.route('**/api/v1/ai/**', async (route) => {
    const url = new URL(route.request().url())
    const method = route.request().method()
    const responseJson = (body: unknown) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })

    if (method === 'GET' && url.pathname.endsWith('/conversations')) {
      await responseJson([conversation])
      return
    }
    if (method === 'GET' && url.pathname.endsWith('/messages')) {
      await responseJson([message])
      return
    }
    if (method === 'GET' && url.pathname.endsWith('/tool-calls')) {
      await responseJson([toolCall])
      return
    }
    if (method === 'POST' && url.pathname.endsWith('/tool-calls/confirm')) {
      await responseJson({
        conversation,
        assistantMessage: {
          ...message,
          id: 'message-e2e-confirmed',
          content: '已确认执行，库表刷新完成。'
        },
        toolCalls: [{ ...toolCall, status: 'success', outputJson: '{"tables":2}' }],
        intent: 'job_diagnosis',
        entityType: 'job',
        entityId: 'job-growth-orders-ods',
        requiresSelection: false
      })
      return
    }
    await route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"未配置的 AI mock"}' })
  })

  await resetAndLogin(page, 'admin')
  await page.goto('/ai-task-console?mock=1')
  await expect(page.getByRole('heading', { name: 'AI任务控制台' })).toBeVisible()
  await page.getByText('排查同步任务失败', { exact: true }).click()
  await expect(page.getByText('我先检查最近一次运行日志。')).toBeVisible()
  await expect(page.locator('.ai-tool-card').filter({ hasText: '刷新库表' })).toBeVisible()
  await expect(page.getByRole('button', { name: '确认执行' })).toBeVisible()

  await page.getByRole('button', { name: '确认执行' }).click()
  await expect(page.getByText('已确认执行，库表刷新完成。')).toBeVisible()
  await expect(page.locator('.ai-tool-card').filter({ hasText: '已完成' })).toBeVisible()
  expect(apiCalls.filter((call) => !call.startsWith('GET /api/v1/ai/') && !call.startsWith('POST /api/v1/ai/'))).toEqual([])
})

test('旧入口会跳到当前子页', async ({ page, apiCalls }) => {
  await page.route('**/api/v1/ai/**', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
  )
  await resetAndLogin(page, 'admin')

  await page.goto('/assets?mock=1')
  await expect(page).toHaveURL(/\/lakehouse-assets\?mock=1/)

  await page.goto('/ai-diagnosis?mock=1')
  await expect(page).toHaveURL(/\/ai-task-console\?mock=1/)
  expect(apiCalls.filter((call) => !call.startsWith('GET /api/v1/ai/'))).toEqual([])
})
