import { expect, openMenu, resetAndLogin, test } from './helpers'

test.afterEach(({ apiCalls }) => {
  expect(apiCalls, 'mock 回归不能请求 /api/').toEqual([])
})

test('超管只读页面都能打开', async ({ page }) => {
  await resetAndLogin(page, 'admin')
  await expect(page.getByText('平台管理员')).toBeVisible()
  await expect(page.getByText('增长业务').first()).toBeVisible()
  await expect(page.getByText('增长订单入湖', { exact: true })).toBeVisible()
  await expect(page.getByText('零售交易 CDC 入湖')).toHaveCount(0)

  await openMenu(page, '概览')
  await expect(page.getByRole('heading', { name: '平台运行概览' })).toBeVisible()
  for (const label of ['数据源', '已发现表', '同步任务', '发布版本', 'AI 使用次数']) {
    await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
  }

  await openMenu(page, '数据源')
  await expect(page.getByRole('heading', { name: '数据源管理' }).first()).toBeVisible()
  await expect(page.getByText('增长 MySQL 主库')).toBeVisible()

  await openMenu(page, '血缘地图')
  await expect(page.getByText(/\d+ 表/)).toBeVisible()
  await expect(page.getByText(/\d+ 依赖/)).toBeVisible()

  await openMenu(page, '湖仓资产')
  await expect(page.getByRole('heading', { name: '湖仓资产' }).first()).toBeVisible()
  await expect(page.getByText('ads.order_metrics')).toBeVisible()

  await openMenu(page, '同步任务')
  await expect(page.getByRole('heading', { name: '同步任务管理' }).first()).toBeVisible()

  await openMenu(page, 'DAG编排')
  await expect(page.getByRole('heading', { name: 'DAG 编排' }).first()).toBeVisible()
  await expect(page.getByText('增长核心指标链路')).toBeVisible()

  await openMenu(page, '回溯与补数')
  await expect(page.getByRole('tab', { name: '手动补数' })).toBeVisible()

  await openMenu(page, '租户与权限')
  await expect(page.getByRole('heading', { name: '租户与权限' }).first()).toBeVisible()
  await expect(page.getByText('零售供应链').first()).toBeVisible()
  await expect(page.getByText('最后登录', { exact: true })).toBeVisible()

  await openMenu(page, '审计日志')
  await expect(page.getByRole('heading', { name: '审计日志' }).first()).toBeVisible()
  await expect(page.getByRole('button', { name: '详情' }).first()).toBeVisible()
})
