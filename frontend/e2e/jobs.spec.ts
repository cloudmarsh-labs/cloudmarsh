import { clearAntSelect, closeDrawer, expect, jobRow, pickAntOption, resetAndLogin, test } from './helpers'

test.beforeEach(async ({ page }) => {
  await resetAndLogin(page, 'admin')
})

test.afterEach(({ apiCalls }) => {
  expect(apiCalls).toEqual([])
})

test('同步任务可以搜索、筛选、打开弹层，但不保存', async ({ page }) => {
  const search = page.getByPlaceholder('搜索任务名 / Job ID / 目标表')
  await search.fill('增长订单入湖')
  await expect(page.getByText('job-growth-orders-ods', { exact: true })).toBeVisible()
  await expect(page.getByText('零售交易 CDC 入湖')).toHaveCount(0)

  await search.fill('零售交易 CDC 入湖')
  await expect(page.getByText('暂无数据')).toBeVisible()
  await page.locator('.ant-jobs-search .ant-input-clear-icon').click()
  await expect(page.getByText('8 个任务', { exact: true })).toBeVisible()

  const mode = page.locator('.ant-jobs-status-field').filter({ hasText: '模式' })
  await pickAntOption(page, mode, '增量')
  await expect(jobRow(page, '增长订单入湖')).toBeVisible()
  await expect(page.getByText('CDC YAML')).toHaveCount(0)
  await clearAntSelect(mode)
  await expect(page.getByText('8 个任务', { exact: true })).toBeVisible()

  const status = page.locator('.ant-jobs-status-field').filter({ hasText: '最近状态' })
  await pickAntOption(page, status, '失败')
  await expect(jobRow(page, '增长订单指标汇总')).toBeVisible()
  await expect(jobRow(page, '增长订单入湖')).toHaveCount(0)
  await clearAntSelect(status)

  await page.getByRole('button', { name: '刷新列表' }).click()
  await expect(page.getByText('8 个任务', { exact: true })).toBeVisible()

  await page.getByRole('button', { name: '批量操作' }).click()
  await expect(page.getByRole('button', { name: '退出批量' })).toBeVisible()
  await expect(page.getByRole('button', { name: '发布选中' })).toBeVisible()
  await page.getByRole('button', { name: '退出批量' }).click()
  await expect(page.getByRole('button', { name: '批量操作' })).toBeVisible()

  const row = jobRow(page, '增长订单入湖')
  await row.getByRole('button', { name: '更多' }).click()
  await expect(page.getByRole('menuitem', { name: '克隆' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '删除' })).toBeVisible()
  await page.keyboard.press('Escape')

  await row.getByRole('button', { name: '配置' }).click()
  await expect(page.getByText('配置任务与发布')).toBeVisible()
  await closeDrawer(page)

  await row.getByRole('button', { name: '详情' }).click()
  await expect(page.getByRole('dialog', { name: '任务详情' })).toBeVisible()
  await page.locator('.ant-modal-close').click()

  await row.getByRole('button', { name: '日志' }).click()
  await expect(page.getByRole('heading', { name: '运行日志' })).toBeVisible()
  await page.locator('.overlay-modal .icon-button').click()

  await page.getByRole('button', { name: '创建任务' }).click()
  await expect(page.getByRole('heading', { name: '选择任务类型' })).toBeVisible()
  await expect(page.getByText('SQL 加工任务')).toBeVisible()
  await expect(page.getByText('CDC YAML 任务')).toBeVisible()
  await expect(page.getByText('数据加速任务')).toBeVisible()
  await closeDrawer(page)
})
