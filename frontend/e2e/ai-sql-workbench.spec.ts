import { expect, resetAndLogin, test } from './helpers'

test('Flink SQL 工作台在编辑器内逐行确认，全部接受后交给 DSH 发布与监测', async ({ page }) => {
  await resetAndLogin(page, 'admin')

  await page.getByRole('row').filter({ hasText: '增长订单指标汇总' }).getByRole('button', { name: '配置' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await drawer.getByTitle('SQL 工作台').click()

  const workbench = page.getByRole('dialog', { name: 'Flink SQL 工作台' })
  await expect(workbench.locator('.flink-sql-ai-panel')).toBeVisible()
  await expect(workbench.locator('.flink-sql-ai-head')).toContainText('增长订单指标汇总')

  await workbench.locator('.flink-sql-ai-composer textarea').fill('给这段 SQL 补一段注释，逻辑不要变')
  await workbench.locator('.flink-sql-ai-composer .ant-btn').click()

  await expect(workbench.locator('.flink-sql-editor-host')).toBeVisible()
  await expect(workbench.getByRole('button', { name: '确认并自动发布' })).toHaveCount(0)
  await expect(workbench.locator('.flink-sql-ai-review-status')).toContainText('已确认 0')

  await expect(workbench.locator('.cm-review-gutter-button.is-accept').first()).toBeVisible()
  await workbench.getByRole('button', { name: '全部接受' }).click()

  await expect(workbench.locator('.flink-sql-ai-messages')).toContainText('已由 DSH 自动发布并完成运行监测')
  await expect(workbench.locator('.flink-sql-editor-review')).toHaveCount(0)
})
