import { button, expect, jobRow, resetAndLogin, test } from './helpers'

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

test('AI 任务控制台使用 DSH 流式消息和执行详情', async ({ page }) => {
  await page.route('**/api/v1/ai/console/**', async (route) => {
    const request = route.request()
    const pathname = new URL(request.url()).pathname
    const now = '2026-01-01T00:00:00.000Z'

    if (pathname.endsWith('/chat/stream')) {
      await route.fulfill({
        status: 200,
        contentType: 'text/event-stream; charset=utf-8',
        body: [
          'event: start\ndata: {"ok":true}\n\n',
          'event: delta\ndata: {"text":"已查询任务。"}\n\n',
          'event: tool\ndata: {"event":"tool_call","toolCallId":"tool-e2e","title":"bash","name":"","kind":"other","status":"completed","content":"{}","rawInput":{"command":"lakehouse-agent job get job-growth-orders-ods"},"rawOutput":null}\n\n',
          'event: done\ndata: {"conversationId":"conv-e2e","message":"已查询任务。"}\n\n'
        ].join('')
      })
      return
    }

    if (request.method() === 'GET') {
      await route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
      return
    }

    const body = request.postDataJSON() as Record<string, unknown> | null
    if (pathname.endsWith('/conversations')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          id: String(body?.id || 'conv-e2e'),
          tenantId: 'tenant-growth',
          userId: 'user-admin',
          title: String(body?.title || '新会话'),
          createdAt: now,
          updatedAt: now
        })
      })
      return
    }

    if (pathname.endsWith('/messages')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          id: String(body?.id || 'message-e2e'),
          conversationId: 'conv-e2e',
          role: String(body?.role || 'user'),
          content: String(body?.content || ''),
          createdAt: now
        })
      })
      return
    }

    if (pathname.endsWith('/tools')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          id: String(body?.id || 'tool-e2e'),
          conversationId: 'conv-e2e',
          messageId: String(body?.messageId || 'message-e2e'),
          toolName: String(body?.name || body?.title || 'bash'),
          status: String(body?.status || 'completed'),
          inputJson: JSON.stringify(body?.rawInput || {}),
          outputJson: JSON.stringify(body?.rawOutput || {}),
          createdAt: now,
          updatedAt: now
        })
      })
      return
    }

    await route.fulfill({ status: 204, body: '' })
  })

  await resetAndLogin(page, 'admin')
  await page.goto('/ai-task-console?mock=1')
  await expect(page.getByRole('heading', { name: 'AI任务控制台' })).toBeVisible()
  await page.locator('.dsh-composer textarea').fill('查一下任务状态')
  await page.getByRole('button', { name: '发送' }).click()

  await expect(page.locator('.dsh-thread')).toContainText('已查询任务。')
  await expect(page.locator('.dsh-execution')).toContainText('lakehouse-agent job get job-growth-orders-ods')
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
  expect(apiCalls.filter((call) => !call.includes('/api/v1/ai/'))).toEqual([])
})
