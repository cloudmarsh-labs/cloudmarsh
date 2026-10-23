import {
  button,
  closeDrawer,
  expect,
  expectButtonBelow,
  expectButtons,
  expectButtonRow,
  expectMenuItems,
  expectLocatorRow,
  jobRow,
  openMenu,
  resetAndLogin,
  test
} from './helpers'

test.beforeEach(async ({ page }) => {
  await resetAndLogin(page, 'admin')
})

test.afterEach(({ apiCalls }) => {
  expect(apiCalls, 'mock 回归不能请求 /api/').toEqual([])
})

test('侧栏菜单还在', async ({ page }) => {
  await expectMenuItems(page, [
    '概览',
    'AI任务控制台',
    '数据源',
    '血缘地图',
    '湖仓资产',
    '同步任务',
    'DAG编排',
    '回溯与补数',
    '租户与权限',
    '审计日志'
  ])
})

test('同步任务页主操作按钮还在', async ({ page }) => {
  await expect(page.getByRole('heading', { name: '同步任务管理' }).first()).toBeVisible()
  await expectButtons(page, ['创建任务', '批量操作', '刷新列表', '配置', '详情', '日志', '更多'])
  await expectButtonRow(page.locator('.ant-jobs-actions'), ['批量操作', '刷新列表'])
  await expectButtonRow(jobRow(page, '增长订单入湖'), ['配置', '详情', '日志', '更多'])

  await jobRow(page, '增长订单入湖').getByRole('button', { name: '更多' }).click()
  await expectMenuItems(page, ['同步状态', '组件监控', '克隆', '删除'])
  await page.keyboard.press('Escape')

  await page.getByRole('button', { name: '批量操作' }).click()
  await expectButtonRow(page.locator('.ant-jobs-batch'), ['发布选中', '下线选中', '退出批量'])
  await page.getByRole('button', { name: '退出批量' }).click()

  await page.getByRole('button', { name: '创建任务' }).click()
  await expectButtons(page.locator('.ant-drawer-open'), ['SQL 加工任务', 'CDC YAML 任务', '数据加速任务'])
  await expectButtonRow(page.locator('.create-kind-grid'), ['SQL 加工任务', 'CDC YAML 任务'])
  await expectButtonBelow(page.locator('.create-kind-grid'), 'SQL 加工任务', '数据加速任务')
  await closeDrawer(page)
})

test('数据源页主操作按钮还在', async ({ page }) => {
  await openMenu(page, '数据源')
  await expect(page.getByRole('heading', { name: '数据源管理' }).first()).toBeVisible()
  await expectButtons(page, ['Excel 入湖', '添加数据源', '刷新列表', '编辑', '测试', '探表', '删除'])
  await expectButtonRow(page.locator('.admin-toolbar .ant-space'), ['Excel 入湖', '添加数据源'])
  await expectButtonRow(page.getByRole('row').filter({ hasText: '增长 MySQL 主库' }), ['编辑', '测试', '探表', '删除'])
})

test('血缘、资产、DAG 页主操作按钮还在', async ({ page }) => {
  await openMenu(page, '血缘地图')
  await expectButtons(page, ['全局', '刷新'])
  await expectButtonRow(page.locator('.lineage-map-actions'), ['全局', '刷新'])

  await openMenu(page, '湖仓资产')
  await expect(page.getByRole('heading', { name: '湖仓资产' }).first()).toBeVisible()
  await expectButtons(page, ['刷新列表', '查看'])
  await expectButtonRow(page.getByRole('row').filter({ hasText: 'ads.order_metrics' }), ['查看'])

  await openMenu(page, 'DAG编排')
  await expect(page.getByRole('heading', { name: 'DAG 编排' }).first()).toBeVisible()
  await expectButtons(page, ['新建 DAG', '刷新列表', '设计', '配置', '删除'])
  await expectButtonRow(page.getByRole('row').filter({ hasText: '增长核心指标链路' }), ['设计', '配置', '删除'])
})

test('回溯、权限、审计页主操作按钮还在', async ({ page }) => {
  await openMenu(page, '回溯与补数')
  await expect(page.getByRole('tab', { name: '手动补数' })).toBeVisible()
  await expect(page.getByRole('tab', { name: '自动感知' })).toBeVisible()
  await expect(page.getByRole('tab', { name: '补数记录' })).toBeVisible()
  await expectLocatorRow([
    { label: '重置', locator: button(page.locator('.manual-backfill-toolbar'), '重置') },
    {
      label: '提交补数',
      locator: page.locator('.manual-backfill-toolbar').getByRole('button', { name: /提交 \d+ 个实例$/ })
    }
  ])
  await page.getByRole('tab', { name: '自动感知' }).click()
  await expectButtons(page, ['刷新', '新建感知任务', '事件', '配置', '立即感知'])
  await expectButtonRow(page.locator('.sensor-actions'), ['刷新', '新建感知任务'])
  await expectButtonRow(
    page.getByRole('row').filter({ hasText: 'collector 历史分区感知' }),
    ['事件', '配置', '立即感知', '暂停']
  )

  await openMenu(page, '租户与权限')
  await expect(page.getByRole('heading', { name: '租户与权限' }).first()).toBeVisible()
  await expectButtons(page, ['新增租户', '新增账号'])
  await expectButtonRow(page.locator('.access-toolbar'), ['新增租户', '新增账号'])
  await expectButtonRow(page.locator('.ant-tenant-card').first(), ['编辑', '删除'])
  await expectButtonRow(page.getByRole('row').filter({ hasText: '增长管理员' }), ['编辑', '删除'])

  await openMenu(page, '审计日志')
  await expect(page.getByRole('heading', { name: '审计日志' }).first()).toBeVisible()
  await expectButtons(page, ['重置', '刷新', '详情'])
  await expectButtonRow(page.locator('.audit-filter-actions'), ['重置', '刷新'])
})
