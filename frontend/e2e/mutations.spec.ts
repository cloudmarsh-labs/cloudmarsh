import type { Locator, Page } from '@playwright/test'
import { button, closeDrawer, expect, formItem, jobRow, openMenu, pickAntOption, pickSensorTrigger, resetAndLogin, test } from './helpers'

test.beforeEach(async ({ page }) => {
  await resetAndLogin(page, 'admin')
})

test.afterEach(({ apiCalls }) => {
  expect(apiCalls, '变更套件也不能请求 /api/').toEqual([])
})

test('可以创建 SQL 加工任务并保存为草稿', async ({ page }) => {
  await page.getByRole('button', { name: '创建任务' }).click()
  await page.getByRole('button', { name: 'SQL 加工任务' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await drawer.getByPlaceholder('users-sync').fill('e2e SQL 入湖')
  await expect(drawer.getByText('增长 MySQL 主库', { exact: true })).toBeVisible()
  await expect.poll(() => drawer.getByPlaceholder('请输入目标表').inputValue()).toBe('orders')
  await button(drawer, '保存任务').click()

  await expect(page.getByText('任务已创建')).toBeVisible()
  await expect(page.getByText('配置任务与发布')).toBeVisible()
  await closeDrawer(page)
  await expect(jobRow(page, 'e2e SQL 入湖')).toContainText('草稿')
})

test('可以创建 CDC YAML 任务', async ({ page }) => {
  await page.getByRole('button', { name: '创建任务' }).click()
  await page.getByRole('button', { name: 'CDC YAML 任务' }).click()
  const drawer = page.locator('.ant-drawer-open')
  const name = drawer.getByPlaceholder('mysql-collector-cdc-yaml')
  await pickAntOption(page, formItem(drawer, '同步源'), '增长 MySQL 主库', 'contains')
  await expect(name).toHaveValue('orders-cdc-yaml')
  await name.fill('e2e CDC 入湖')
  await button(drawer, '保存任务').click()

  await expect(page.getByText('已创建 CDC YAML 任务 e2e CDC 入湖')).toBeVisible()
  await expect(page.getByText('配置任务与发布')).toBeVisible()
  await closeDrawer(page)
  await expect(jobRow(page, 'e2e CDC 入湖')).toBeVisible()
})

test('可以创建数据加速任务', async ({ page }) => {
  await page.getByRole('button', { name: '创建任务' }).click()
  await page.getByRole('button', { name: '数据加速任务' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await drawer.getByPlaceholder('orders-acceleration').fill('e2e 数据加速')
  await fillAutoComplete(page, drawer.getByRole('combobox', { name: '湖仓库' }), 'ods')
  await expect(drawer.getByRole('combobox', { name: '湖仓表' })).toBeEnabled()
  await fillAutoComplete(page, drawer.getByRole('combobox', { name: '湖仓表' }), 'orders_ods')
  await drawer.locator('.ant-segmented').getByText('全量覆盖', { exact: true }).click()
  await expect(drawer.locator('.ant-acceleration-job-inherited')).toContainText('id')
  await expect(formItem(drawer, 'ClickHouse 集群')).toContainText('增长 ClickHouse')
  await button(drawer, '保存任务').click()

  await expect(page.getByText('已创建数据加速任务 e2e 数据加速')).toBeVisible()
  await closeDrawer(page)
  await expect(jobRow(page, 'e2e 数据加速')).toBeVisible()
})

test('可以克隆任务为草稿', async ({ page }) => {
  await jobRow(page, '增长订单入湖').getByRole('button', { name: '更多' }).click()
  await page.getByRole('menuitem', { name: '克隆' }).click()
  const dialog = page.getByRole('dialog', { name: '克隆同步任务' })
  const copyName = dialog.getByPlaceholder('留空时后端自动生成')
  await expect(copyName).toHaveValue('增长订单入湖_copy')
  await page.waitForTimeout(400)
  await copyName.click()
  await copyName.press('ControlOrMeta+A')
  await copyName.pressSequentially('e2e 任务副本')
  await expect(copyName).toHaveValue('e2e 任务副本')
  await dialog.getByRole('button', { name: '创建副本' }).click()

  await expect(page.getByText('e2e 任务副本 已保存为草稿')).toBeVisible()
  await closeDrawer(page)
  await expect(jobRow(page, 'e2e 任务副本')).toContainText('草稿')
})

test('可以新增数据源', async ({ page }) => {
  await openMenu(page, '数据源')
  await page.getByRole('button', { name: '添加数据源' }).click()
  const dialog = page.getByRole('dialog', { name: '新增数据源' })
  await dialog.getByRole('textbox', { name: '数据源名称' }).fill('e2e MySQL')
  await dialog.getByRole('textbox', { name: '主机' }).fill('127.0.0.1')
  await dialog.getByRole('textbox', { name: '默认数据库' }).fill('e2e_db')
  await dialog.getByRole('textbox', { name: '用户名' }).fill('e2e_reader')
  await dialog.getByRole('textbox', { name: '密码' }).fill('secret')
  await dialog.getByRole('button', { name: '保存数据源' }).click()

  await expect(page.getByText('数据源已创建。')).toBeVisible()
  await expect(page.getByRole('row', { name: /e2e MySQL/ })).toBeVisible()
})

test('可以新建 DAG 并进入设计页', async ({ page }) => {
  await openMenu(page, 'DAG编排')
  await page.getByRole('button', { name: '新建 DAG' }).click()
  const dialog = page.getByRole('dialog', { name: '新建 DAG' })
  await dialog.getByPlaceholder('sample-hourly-pipeline').fill('e2e 编排')
  await dialog.getByRole('button', { name: '创建 DAG' }).click()

  await expect(page.getByText('DAG 已创建')).toBeVisible()
  await expect(page).toHaveURL(/\/dags\//)
  await page.getByRole('button', { name: '返回列表' }).click()
  await expect(page).toHaveURL(/\/dags$/)
  await expect(page.getByRole('row', { name: /e2e 编排/ })).toBeVisible()
})

test('可以新增租户和账号', async ({ page }) => {
  await openMenu(page, '租户与权限')
  await page.getByRole('button', { name: '新增租户' }).click()
  const tenantDialog = page.getByRole('dialog', { name: '新增租户' })
  await tenantDialog.getByPlaceholder('增长业务部').fill('e2e 业务空间')
  await tenantDialog.getByPlaceholder('growth-team').fill('e2e-space')
  await tenantDialog.getByRole('button', { name: '创建租户' }).click()
  await expect(page.getByText('已新增租户空间 e2e 业务空间')).toBeVisible()
  await expect(page.getByText('e2e 业务空间').first()).toBeVisible()

  await page.getByRole('button', { name: '新增账号' }).click()
  const userDialog = page.getByRole('dialog', { name: '新增账号' })
  await userDialog.getByPlaceholder('运营管理员').fill('e2e 操作员')
  await userDialog.getByPlaceholder('operator_admin').fill('e2e_operator')
  await userDialog.getByPlaceholder('至少 12 位，需包含大小写、数字、特殊字符').fill('E2e-pass-1234')
  await userDialog.getByRole('button', { name: '创建账号' }).click()
  await expect(page.getByText('已新增账号 e2e_operator')).toBeVisible()
  await expect(page.getByText('e2e_operator').first()).toBeVisible()
})

test('可以新建回溯感知任务', async ({ page }) => {
  await openMenu(page, '回溯与补数')
  await page.getByRole('tab', { name: '自动感知' }).click()
  await page.getByRole('button', { name: '新建感知任务' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await drawer.getByPlaceholder('例如 collector 历史窗口感知').fill('e2e 感知')
  await pickAntOption(page, formItem(drawer, '监控表'), 'lakehouse.mysql_sync_sample.collector')
  await expect(drawer.getByText(/dt · DATE/)).toBeVisible()
  await pickSensorTrigger(page, drawer, '增长客户维表')
  await button(drawer, '保存').click()

  await expect(page.getByText('配置已保存')).toBeVisible()
  await expect(page.getByText('e2e 感知')).toBeVisible()
})

async function fillAutoComplete(page: Page, input: Locator, value: string) {
  await input.click()
  await input.fill(value)
  const option = page
    .locator('.ant-select-dropdown')
    .filter({ visible: true })
    .locator('.ant-select-item-option-content')
    .filter({ hasText: new RegExp(`^${value}$`) })
  await option.click({ force: true })
}
