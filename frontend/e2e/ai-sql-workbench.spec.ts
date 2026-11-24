import { expect, resetAndLogin, test } from './helpers'

test('Flink SQL 工作台可以打开编辑器并取消', async ({ page }) => {
  await resetAndLogin(page, 'admin')

  await page.getByRole('row').filter({ hasText: '增长订单指标汇总' }).getByRole('button', { name: '配置' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await drawer.getByTitle('SQL 工作台').click()

  const workbench = page.getByRole('dialog', { name: 'Flink SQL 工作台' })
  await expect(workbench.locator('.flink-sql-editor-host')).toBeVisible()
  await expect(workbench.locator('.cm-editor')).toBeVisible()
  await workbench.getByRole('button', { name: /取\s*消/ }).click()
  await expect(workbench).toBeHidden()
})
