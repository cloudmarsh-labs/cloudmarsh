import { expect, resetAndLogin, test } from './helpers'

test.afterEach(({ apiCalls }) => {
  expect(apiCalls).toEqual([])
})

test('增长管理员看不到审计日志', async ({ page }) => {
  await resetAndLogin(page, 'growth_admin')
  await expect(page.getByText('增长管理员')).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '数据源' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '租户与权限' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '审计日志' })).toHaveCount(0)
  await page.goto('/audits')
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('heading', { name: '平台运行概览' })).toBeVisible()
})

test('零售成员没有管理菜单，也看不到增长任务', async ({ page }) => {
  await resetAndLogin(page, 'retail_member')
  await expect(page.getByText('零售分析师')).toBeVisible()
  await expect(page.getByRole('menuitem', { name: '数据源' })).toHaveCount(0)
  await expect(page.getByRole('menuitem', { name: '租户与权限' })).toHaveCount(0)
  await expect(page.getByRole('menuitem', { name: '审计日志' })).toHaveCount(0)
  await expect(page.getByText('零售交易 CDC 入湖')).toBeVisible()
  await expect(page.getByText('增长订单入湖', { exact: true })).toHaveCount(0)

  for (const path of ['/sources', '/access', '/audits']) {
    await page.goto(path)
    await expect(page).toHaveURL(/\/$/)
  }
})
