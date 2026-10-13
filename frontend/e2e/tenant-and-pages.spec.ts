import { button, closeDrawer, expect, openMenu, resetAndLogin, switchTenant, test } from './helpers'

test.beforeEach(async ({ page }) => {
  await resetAndLogin(page, 'admin')
})

test.afterEach(async ({ apiCalls, page }) => {
  expect(apiCalls).toEqual([])
  await expect.poll(() => page.evaluate(() => localStorage.getItem('lakehouse-platform:mock-api-enabled'))).toBe('1')
})

test('切换空间后只看到该空间的数据', async ({ page }) => {
  await switchTenant(page, '零售供应链')
  await expect(page.getByText('零售交易 CDC 入湖')).toBeVisible()
  await expect(page.getByText('增长订单入湖', { exact: true })).toHaveCount(0)

  await openMenu(page, '数据源')
  await expect(page.getByText('零售 MySQL 交易库')).toBeVisible()
  await expect(page.getByText('增长 MySQL 主库')).toHaveCount(0)

  await openMenu(page, 'DAG编排')
  await expect(page.getByText('零售交易入湖链路')).toBeVisible()
  await expect(page.getByText('增长核心指标链路')).toHaveCount(0)

  await switchTenant(page, '增长业务')
  await openMenu(page, '同步任务')
  await expect(page.getByText('增长订单入湖', { exact: true })).toBeVisible()
  await expect(page.getByText('零售交易 CDC 入湖')).toHaveCount(0)
})

test('数据源、资产、血缘和 DAG 只打开后关闭', async ({ page }) => {
  await openMenu(page, '数据源')
  await expect(page.getByText('4 个数据源')).toBeVisible()
  await page.getByRole('button', { name: '添加数据源' }).click()
  await expect(page.getByRole('dialog', { name: '新增数据源' })).toBeVisible()
  await button(page.getByRole('dialog', { name: '新增数据源' }), '取消').click()

  const source = page.getByRole('row', { name: /增长 MySQL 主库/ })
  await source.getByRole('button', { name: '测试', exact: true }).click()
  await expect(page.getByText(/连接测试成功：增长 MySQL 主库/)).toBeVisible()

  await openMenu(page, '湖仓资产')
  const assetSearch = page.getByPlaceholder('搜索表名 / 库名 / 来源任务')
  await assetSearch.fill('order_metrics')
  await expect(page.getByText('ads.order_metrics')).toBeVisible()
  await page.locator('.ant-admin-search .ant-input-clear-icon').click()
  await page.locator('.asset-filter-select').first().click()
  await page
    .locator('.ant-select-dropdown').filter({ visible: true }).locator('.ant-select-item-option-content')
    .filter({ hasText: /^异常$/ })
    .click()
  await expect(page.getByText('ads.order_metrics')).toBeVisible()
  await page.locator('.asset-filter-select').first().hover()
  await page.locator('.asset-filter-select').first().locator('.ant-select-clear').click()

  await page.getByRole('row', { name: /ads\.order_metrics/ }).getByRole('button', { name: '查看' }).click()
  await expect(page.locator('.ant-drawer-open')).toBeVisible()
  await closeDrawer(page)

  await openMenu(page, '血缘地图')
  await expect(page.getByText('8 表')).toBeVisible()
  await expect(page.getByText('8 依赖')).toBeVisible()
  await page.getByRole('button', { name: '刷新' }).click()
  await page.getByRole('button', { name: '全局' }).click()
  await page.locator('.lineage-table-select').click()
  await page.locator('.ant-select-dropdown').filter({ visible: true }).locator('.ant-select-item-option-content').first().click()

  await openMenu(page, 'DAG编排')
  await page.getByRole('button', { name: '新建 DAG' }).click()
  await expect(page.getByRole('dialog', { name: '新建 DAG' })).toBeVisible()
  await button(page.getByRole('dialog', { name: '新建 DAG' }), '取消').click()
  await page.getByRole('row', { name: /增长核心指标链路/ }).getByRole('button', { name: '设计' }).click()
  await expect(page).toHaveURL(/\/dags\//)
  await expect(page.getByRole('button', { name: '返回列表' })).toBeVisible()
  await page.getByRole('button', { name: '返回列表' }).click()
  await expect(page).toHaveURL(/\/dags$/)
})

test('补数、权限和审计只查看不提交', async ({ page }) => {
  await openMenu(page, '回溯与补数')
  await expect(page.getByRole('heading', { name: '发起手动补数' })).toBeVisible()
  await page.getByRole('tab', { name: '自动感知' }).click()
  await page.getByRole('button', { name: '新建感知任务' }).click()
  await expect(page.getByText('新建感知任务').last()).toBeVisible()
  await button(page.locator('.ant-drawer-open'), '取消').click()
  await page.getByRole('tab', { name: '补数记录' }).click()
  await page.getByRole('button', { name: '任务明细' }).first().click()
  await expect(page.getByText('补数任务明细')).toBeVisible()
  await closeDrawer(page)

  await openMenu(page, '租户与权限')
  await page.getByRole('button', { name: '新增租户' }).click()
  await expect(page.getByRole('dialog', { name: '新增租户' })).toBeVisible()
  await button(page.getByRole('dialog', { name: '新增租户' }), '取消').click()
  await page.getByRole('button', { name: '新增账号' }).click()
  await expect(page.getByRole('dialog', { name: '新增账号' })).toBeVisible()
  await button(page.getByRole('dialog', { name: '新增账号' }), '取消').click()

  await openMenu(page, '审计日志')
  await button(page, '重置').click()
  await button(page, '刷新').click()
  await page.getByRole('button', { name: '详情' }).first().click()
  await expect(page.getByRole('dialog', { name: '审计详情' })).toBeVisible()
  await page.locator('.ant-modal-close').click()
})
