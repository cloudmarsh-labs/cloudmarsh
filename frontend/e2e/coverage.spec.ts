import type { Locator, Page } from '@playwright/test'
import {
  button,
  closeDrawer,
  confirmDialog,
  expect,
  formItem,
  jobRow,
  openMenu,
  pickAntOption,
  resetAndLogin,
  test
} from './helpers'

test.beforeEach(async ({ page }) => {
  await resetAndLogin(page, 'admin')
})

test.afterEach(({ apiCalls }) => {
  expect(apiCalls, '补齐回归也不能请求 /api/').toEqual([])
})

test('可以批量发布草稿，并给任务加上增量字段', async ({ page }) => {
  await page.getByRole('button', { name: '批量操作' }).click()
  await jobRow(page, '增长客户维表').getByRole('checkbox').check()
  await page.getByRole('button', { name: '发布选中' }).click()
  await confirmDialog(page, '批量发布同步任务', '确认发布')
  await expect(page.getByText('批量发布已提交：1 个任务。')).toBeVisible()
  await expect(jobRow(page, '增长客户维表')).toContainText('已发布')

  const drawer = await openJobConfig(page, '增长订单入湖')
  await drawer.getByRole('button', { name: '增加字段' }).click()
  await drawer.getByRole('button', { name: '保存任务配置' }).click()
  await expect(page.getByText('任务基础信息和调度配置已更新。')).toBeVisible()
})

test('可以下线单个任务，并开关调度', async ({ page }) => {
  const published = await openJobConfig(page, '增长订单入湖')
  const schedule = published.locator('section').filter({ has: page.getByRole('heading', { name: '调度配置' }) })
  await schedule.getByRole('switch').click()
  await published.getByRole('button', { name: '保存任务配置' }).click()
  await expect(page.getByText('调度已关闭', { exact: true })).toBeVisible()

  await published.getByRole('button', { name: '下线并清理资源' }).click()
  await confirmDialog(page, '下线并清理资源', '确认清理')
  await expect(page.getByText('任务已下线', { exact: true })).toBeVisible()
  await closeDrawer(page)

  const draft = await openJobConfig(page, '增长客户维表')
  const draftSchedule = draft.locator('section').filter({ has: page.getByRole('heading', { name: '调度配置' }) })
  await expect(draftSchedule).toContainText('单次执行')
  await draftSchedule.getByRole('switch').click()
  await draftSchedule.getByPlaceholder('*/30 * * * *').fill('0 * * * *')
  await draft.getByRole('button', { name: '保存任务配置' }).click()
  await expect(page.getByText('调度已启用', { exact: true })).toBeVisible()
  await expect(jobRow(page, '增长客户维表')).toContainText('0 * * * *')
})

test('可以编辑产物、用 SQL 工作台保存，并恢复生成结果', async ({ page }) => {
  const drawer = await openJobConfig(page, '增长订单指标汇总')
  await drawer.getByRole('button', { name: '重新生成预览' }).click()
  await expect(drawer.locator('.artifact-code-preview').first()).toBeVisible()
  await expect(page.getByText('预览生成失败')).toHaveCount(0)

  await button(drawer, '编辑').click()
  await drawer.locator('textarea.artifact-code-editor').fill('SELECT 1 AS e2e_marker')
  await drawer.getByRole('button', { name: '保存产物' }).click()
  await expect(page.getByText('产物已保存', { exact: true })).toBeVisible()

  await drawer.getByRole('button', { name: '恢复生成产物' }).click()
  await expect(page.getByText('已恢复产物', { exact: true })).toBeVisible()
  await expect(drawer.locator('textarea.artifact-code-editor')).not.toContainText('e2e_marker')

  await drawer.getByTitle('SQL 工作台').click()
  const workbench = page.getByRole('dialog', { name: 'Flink SQL 工作台' })
  await button(workbench, '保存').click()
  await expect(page.getByText('产物已保存', { exact: true })).toBeVisible()
})

test('可以在任务里生成并应用 AI SQL', async ({ page }) => {
  const drawer = await openJobConfig(page, '增长订单入湖')
  await drawer.getByRole('button', { name: 'AI 生成 SQL' }).click()
  const prompt = page.getByRole('dialog', { name: 'AI 生成 SQL' })
  await prompt.getByPlaceholder(/按我当前业务表/).fill('只保留订单主键和更新时间')
  await prompt.getByRole('button', { name: '开始生成' }).click()

  await expect(page.getByText('AI 草稿已生成', { exact: true })).toBeVisible()
  const preview = page.getByRole('dialog', { name: 'AI SQL 草稿确认' })
  await expect(preview.locator('pre')).toContainText('AI optimized SQL')
  await preview.getByRole('button', { name: '确认应用到编辑器' }).click()
  await expect(page.getByText('AI SQL 已应用', { exact: true })).toBeVisible()
  await expect(drawer.locator('.artifact-code-preview, textarea.artifact-code-editor').first()).toContainText('AI optimized SQL')
})

test('可以启用组件监控，并刷新日志后做分析', async ({ page }) => {
  await jobRow(page, '增长客户维表').getByRole('button', { name: '更多' }).click()
  await page.getByRole('menuitem', { name: '启用组件监控' }).click()
  await confirmDialog(page, '启用组件监控', '确认启用')
  await expect(page.getByText('组件监控已启用', { exact: true })).toBeVisible()
  await expect(jobRow(page, '增长客户维表')).toContainText('已启用')
  await jobRow(page, '增长客户维表').getByRole('button', { name: '更多' }).click()
  await page.getByRole('menuitem', { name: '关闭组件监控' }).click()
  await confirmDialog(page, '关闭组件监控', '确认关闭')
  await expect(page.getByText('组件监控已关闭', { exact: true })).toBeVisible()
  await expect(jobRow(page, '增长客户维表')).toContainText('未启用')

  await jobRow(page, '增长订单指标汇总').getByRole('button', { name: '日志' }).click()
  await expect(page.getByRole('heading', { name: '运行日志' })).toBeVisible()
  await page.getByRole('button', { name: '手动刷新' }).click()
  await expect(page.locator('.log-preview')).not.toHaveText('暂无日志输出。')
  await page.getByRole('button', { name: 'AI 分析' }).click()
  await expect(page.locator('.log-ai-content')).toContainText('mock 分析')
  await page.getByRole('button', { name: '收起' }).click()
  await expect(page.locator('.log-ai-content')).toHaveCount(0)
})

test('可以刷新任务详情里的执行记录', async ({ page }) => {
  await jobRow(page, '增长订单入湖').getByRole('button', { name: '详情' }).click()
  const dialog = page.getByRole('dialog', { name: '任务详情' })
  await dialog.getByRole('button', { name: '刷新详情' }).click()
  await expect(dialog.getByText('最近结果')).toBeVisible()
  await expect(dialog.getByText('执行记录')).toBeVisible()
  await expect(dialog.locator('.ant-job-runs-table')).toBeVisible()
  await expect(dialog.getByText('当前还没有采集到执行记录。')).toHaveCount(0)
  await page.locator('.ant-modal-close').click()

  await page.goto('/jobs/job-growth-orders-ods/runs')
  await page.getByRole('button', { name: '刷新详情' }).click()
  await expect(page.getByRole('heading', { name: '增长订单入湖' })).toBeVisible()
  await expect(page.getByText('最近 20 次执行结果')).toBeVisible()
  await expect(page.getByText('当前还没有采集到执行记录。')).toHaveCount(0)
})

test('可以保存已有的 CDC 和数据加速任务', async ({ page }) => {
  const cdc = await openJobConfig(page, '增长订单 CDC 入湖')
  const cdcName = cdc.getByPlaceholder('mysql-collector-cdc-yaml')
  await expect(cdc.locator('.artifact-code-preview').first()).toContainText('增长订单 CDC 入湖')
  await expect(cdcName).toHaveValue('增长订单 CDC 入湖')
  await cdcName.fill('e2e CDC 已改')
  await cdc.getByRole('button', { name: '保存任务' }).click()
  await expect(page.getByText('CDC YAML 配置已更新。')).toBeVisible()
  await closeDrawer(page)
  await expect(jobRow(page, 'e2e CDC 已改')).toBeVisible()

  const acceleration = await openJobConfig(page, '增长订单指标加速')
  await expect(acceleration.getByText('增长 ClickHouse')).toBeVisible()
  await expect(acceleration.getByText('order_date + channel')).toBeVisible()
  await acceleration.getByPlaceholder('orders-acceleration').fill('e2e 指标加速')
  await acceleration.getByRole('button', { name: '保存任务' }).click()
  await expect(page.getByText('数据加速任务配置已更新。')).toBeVisible()
  await closeDrawer(page)
  await expect(jobRow(page, 'e2e 指标加速')).toBeVisible()
})

test('可以新建 MongoDB 和 ClickHouse 数据源，并删除未被引用的源', async ({ page }) => {
  await openMenu(page, '数据源')
  await createSource(page, async (dialog) => {
    await dialog.getByRole('textbox', { name: '数据源名称' }).fill('e2e Mongo')
    await pickAntOption(page, formItem(dialog, '类型'), 'MongoDB')
    await dialog.locator('textarea').fill('mongodb://127.0.0.1:27017/admin')
    await dialog.getByRole('textbox', { name: '默认探测库' }).fill('e2e_events')
  })
  await expect(page.getByRole('row', { name: /e2e Mongo/ })).toBeVisible()

  await createSource(page, async (dialog) => {
    await dialog.getByRole('textbox', { name: '数据源名称' }).fill('e2e ClickHouse')
    await pickAntOption(page, formItem(dialog, '类型'), 'ClickHouse')
    await dialog.getByRole('textbox', { name: '主机' }).fill('127.0.0.1')
    await dialog.getByRole('textbox', { name: '默认数据库' }).fill('e2e_ck')
    await dialog.getByRole('textbox', { name: '用户名' }).fill('e2e_ck')
    await dialog.getByRole('textbox', { name: '密码' }).fill('secret')
  })

  const created = page.getByRole('row', { name: /e2e ClickHouse/ })
  await created.getByRole('button', { name: '编辑' }).click()
  const editor = page.getByRole('dialog', { name: '编辑数据源' })
  await editor.getByRole('textbox', { name: '密码' }).fill('rotated-secret')
  await editor.getByRole('button', { name: '保存修改' }).click()
  await expect(page.getByText('数据源已更新：e2e ClickHouse')).toBeVisible()

  await created.getByRole('button', { name: '删除' }).click()
  await confirmDialog(page, '删除数据源', '确认删除')
  await expect(page.getByText('数据源已删除：e2e ClickHouse')).toBeVisible()
  await expect(created).toHaveCount(0)

  await page.getByRole('row', { name: /增长 MySQL 主库/ }).getByRole('button', { name: '删除' }).click()
  await confirmDialog(page, '删除数据源', '确认删除')
  await expect(page.getByText('该数据源仍被同步任务引用，无法删除')).toBeVisible()
  await expect(page.getByRole('row', { name: /增长 MySQL 主库/ })).toBeVisible()
})

test('可以在探表抽屉里搜索表并测试连接', async ({ page }) => {
  await openMenu(page, '数据源')
  await page.getByRole('row', { name: /增长 MySQL 主库/ }).getByRole('button', { name: '探表' }).click()
  const drawer = page.locator('.ant-drawer-open')
  const search = drawer.getByPlaceholder('搜索表名或 库名.表名')
  await search.fill('customers')
  await search.press('Enter')
  await expect(drawer.getByText('customers', { exact: true })).toBeVisible()
  await expect(drawer.getByText('orders', { exact: true })).toHaveCount(0)

  await drawer.getByRole('button', { name: '测试连接' }).click()
  await expect(drawer.getByText(/连接测试成功：增长 MySQL 主库/)).toBeVisible()
})

test('可以改 DAG 配置，调整画布后从当前节点运行，再删除新建 DAG', async ({ page }) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await openMenu(page, 'DAG编排')
  await page.getByPlaceholder('搜索 DAG 名称 / Job ID / 调度').fill('增长核心')
  await expect(page.getByText('增长核心指标链路')).toBeVisible()
  await expect(page.getByText('零售交易入湖链路')).toHaveCount(0)

  await page.getByRole('row', { name: /增长核心指标链路/ }).getByRole('button', { name: '设计' }).click()
  const cards = page.locator('.dag-node-card')
  await expect(cards).toHaveCount(3)
  await page.locator('.dag-edge-delete').first().click()
  await expect(page.getByText('1 条依赖')).toBeVisible()
  await cards.first().locator('.dag-node-remove').click()
  await expect(cards).toHaveCount(2)
  await cards.first().locator('strong').click()
  await page.getByRole('button', { name: '从当前节点运行' }).click()
  await expect(page.getByText('已从当前节点开始运行', { exact: true })).toBeVisible()
  await cards.first().getByRole('button', { name: '复制 Job ID' }).click()
  await expect(cards.first().locator('.dag-node-copy.copied')).toBeVisible()
  await page.getByRole('button', { name: '保存编排' }).click()
  await expect(page.getByText('编排已保存', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '返回列表' }).click()

  await page.getByRole('row', { name: /增长核心指标链路/ }).getByRole('button', { name: '配置' }).click()
  const dialog = page.getByRole('dialog', { name: '配置 DAG' })
  await dialog.getByPlaceholder('sample-hourly-pipeline').fill('e2e 核心链路')
  await pickAntOption(page, formItem(dialog, '状态'), '暂停')
  await dialog.getByPlaceholder('0 * * * *').fill('15 * * * *')
  await dialog.getByRole('button', { name: '保存配置' }).click()
  await expect(page.getByText('DAG 配置已保存', { exact: true })).toBeVisible()
  const configured = page.getByRole('row', { name: /e2e 核心链路/ })
  await expect(configured).toContainText('暂停')
  await expect(configured).toContainText('15 * * * *')

  await page.getByRole('button', { name: '新建 DAG' }).click()
  const creator = page.getByRole('dialog', { name: '新建 DAG' })
  await creator.getByPlaceholder('sample-hourly-pipeline').fill('e2e 待删编排')
  await creator.getByRole('button', { name: '创建 DAG' }).click()
  await expect(page).toHaveURL(/\/dags\//)
  await page.getByRole('button', { name: '返回列表' }).click()
  const removable = page.getByRole('row', { name: /e2e 待删编排/ })
  await removable.getByRole('button', { name: '删除' }).click()
  await confirmDialog(page, '删除 DAG', '确认删除')
  await expect(page.getByText('DAG 已删除', { exact: true })).toBeVisible()
  await expect(removable).toHaveCount(0)
})

test('可以按时间范围给 DAG 补数，筛选失败批次并删除成功批次', async ({ page }) => {
  await openMenu(page, '回溯与补数')
  const panel = page.locator('.manual-backfill-panel')
  await panel.getByText('DAG 编排', { exact: true }).click()
  await panel.locator('.manual-backfill-target-select').click()
  await visibleOption(page, '增长业务每日加工链路').click()
  await expect(panel.getByText('3 个节点')).toHaveCount(2)
  await panel.getByText('连续范围', { exact: true }).click()
  const pickers = panel.locator('.ant-picker input')
  await pickBackfillDate(page, pickers.nth(0), '2026年6月', 1)
  await pickBackfillDate(page, pickers.nth(1), '2026年6月', 2)
  await page.getByRole('button', { name: '提交 2 个实例' }).click()
  await expect(page.getByText('补数批次已提交', { exact: true })).toBeVisible()

  await page.getByRole('tab', { name: '补数记录' }).click()
  const records = page.locator('.manual-backfill-runs')
  const status = records.locator('.manual-backfill-status-filter')
  await status.click()
  await visibleOption(page, '失败').click()
  await expect(records.getByText('增长订单指标汇总')).toBeVisible()
  await expect(records.getByText('增长业务每日加工链路')).toHaveCount(0)
  await status.hover()
  await status.locator('.ant-select-clear').click()

  const success = records.getByRole('row').filter({ hasText: '增长业务每日加工链路' }).filter({ hasText: '成功' })
  await success.getByRole('button', { name: '删除' }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.getByText('补数任务已删除', { exact: true })).toBeVisible()
  await expect(success).toHaveCount(0)
})

test('可以筛选、暂停并重新启用感知任务', async ({ page }) => {
  await openMenu(page, '回溯与补数')
  await page.getByRole('tab', { name: '自动感知' }).click()
  const status = page.locator('.sensor-status-filter')
  await status.click()
  await visibleOption(page, '异常').click()
  await expect(page.getByText('服务器画像月粒度回溯')).toBeVisible()
  await expect(page.getByText('collector 历史分区感知')).toHaveCount(0)
  await status.hover()
  await status.locator('.ant-select-clear').click()

  await page.getByPlaceholder('搜索任务、表名、时间字段、触发对象').fill('collector')
  const row = page.getByRole('row').filter({ hasText: 'collector 历史分区感知' })
  await expect(row).toBeVisible()
  await expect(page.getByText('服务器画像月粒度回溯')).toHaveCount(0)
  await row.getByRole('button', { name: '暂停' }).click()
  await expect(row.getByRole('button', { name: '启用' })).toBeVisible()
  await expect(row).toContainText('已暂停')
  await row.getByRole('button', { name: '启用' }).click()
  await expect(row.getByRole('button', { name: '暂停' })).toBeVisible()
  await expect(row).toContainText('等待下次扫描')
})

test('可以筛选湖仓资产并查看字段，也可以定位血缘表', async ({ page }) => {
  await openMenu(page, '湖仓资产')
  await page.locator('.asset-filter-select').nth(1).click()
  await visibleOption(page, '批量入湖').click()
  await expect(page.getByText('ads.order_metrics')).toBeVisible()
  await expect(page.getByText('ods.orders_cdc')).toHaveCount(0)
  await page.getByRole('button', { name: '刷新列表' }).click()
  await page.getByRole('row', { name: /ads\.order_metrics/ }).getByRole('button', { name: '查看' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await expect(drawer.getByRole('heading', { name: '字段' })).toBeVisible()
  await expect(drawer.getByRole('heading', { name: '质量检查' })).toBeVisible()
  await expect(drawer.getByRole('heading', { name: '关联任务' })).toBeVisible()
  await expect(drawer.getByRole('columnheader', { name: '字段名' })).toBeVisible()
  await closeDrawer(page)

  await openMenu(page, '血缘地图')
  await expect(page.getByText('8 表')).toBeVisible()
  await page.getByRole('button', { name: '刷新' }).click()
  await expect(page.locator('.lineage-loading-mask')).toHaveCount(0)
  await expect(page.getByText('8 表')).toBeVisible()
  await page.getByRole('button', { name: '全局' }).click()
  await page.locator('.lineage-table-select').click()
  await visibleOption(page, 'lakehouse.ods.orders_ods').click()
  await expect(page.getByText('表详情')).toBeVisible()
  await expect(page.locator('.lineage-inspector')).toContainText('orders_ods')
  await page.getByRole('button', { name: '全局' }).click()
  await expect(page.locator('.lineage-inspector')).toHaveCount(0)
  const keyword = page.getByPlaceholder('输入表名')
  await keyword.fill('orders_ods')
  await page.locator('.lineage-keyword-search').getByRole('button').click()
  await expect(page.getByText('表详情')).toBeVisible()
  await expect(page.locator('.lineage-inspector')).toContainText('lakehouse.ods.orders_ods')
})

test('可以筛选审计，删除空租户和账号，并退出登录', async ({ page }) => {
  await openMenu(page, '审计日志')
  await page.locator('.audit-filter-card .ant-select').nth(0).click()
  await visibleOption(page, 'DELETE').click()
  await button(page, '刷新').click()
  await expect(page.getByText('暂无数据')).toBeVisible()
  await page.locator('.audit-filter-card .ant-select').nth(0).hover()
  await page.locator('.audit-filter-card .ant-select').nth(0).locator('.ant-select-clear').click()
  await page.getByPlaceholder('搜索用户、租户、任务 ID、路径、动作或错误').fill('release_job')
  await page.getByPlaceholder('搜索用户、租户、任务 ID、路径、动作或错误').press('Enter')
  await expect(page.getByRole('button', { name: '详情' }).first()).toBeVisible()
  await page.locator('.audit-filter-card .ant-select').nth(2).click()
  await visibleOption(page, '同步任务').click()
  await button(page, '刷新').click()
  await expect(page.getByRole('button', { name: '详情' }).first()).toBeVisible()

  await openMenu(page, '租户与权限')
  await page.getByRole('button', { name: '新增租户' }).click()
  const tenantDialog = page.getByRole('dialog', { name: '新增租户' })
  await tenantDialog.getByPlaceholder('增长业务部').fill('e2e 空租户')
  await tenantDialog.getByPlaceholder('growth-team').fill('e2e-empty')
  await tenantDialog.getByRole('button', { name: '创建租户' }).click()
  await expect(page.getByText('已新增租户空间 e2e 空租户')).toBeVisible()
  const emptyTenant = page.locator('article').filter({ has: page.getByText('e2e 空租户', { exact: true }) })
  await button(emptyTenant, '删除').click()
  await confirmDialog(page, '删除租户', '删除租户')
  await expect(page.getByText('已移除租户 e2e 空租户。')).toBeVisible()
  await expect(emptyTenant).toHaveCount(0)

  const retail = page.locator('article').filter({ has: page.getByText('零售供应链', { exact: true }) })
  const growthTenant = page.locator('article').filter({ has: page.getByText('增长业务', { exact: true }) })
  await expect(retail.getByText('内置', { exact: true })).toBeVisible()
  await expect(button(retail, '删除')).toBeDisabled()
  await expect(button(growthTenant, '删除')).toBeDisabled()

  await page.getByRole('row', { name: /增长管理员/ }).getByRole('button', { name: '编辑' }).click()
  const userDialog = page.getByRole('dialog', { name: '编辑账号' })
  await userDialog.getByPlaceholder('留空则不修改密码').fill('E2e-pass-1234')
  await userDialog.getByRole('button', { name: '添加一行' }).click()
  await userDialog.locator('.ant-membership-row').last().locator('.ant-select').first().click()
  await visibleOption(page, '零售供应链').click()
  await userDialog.getByRole('button', { name: '保存账号' }).click()
  await expect(page.getByText('已保存 增长管理员 的权限配置。')).toBeVisible()
  await expect(page.getByRole('row', { name: /增长管理员/ })).toContainText('零售供应链')

  await page.getByRole('row', { name: /零售分析师/ }).getByRole('button', { name: '删除' }).click()
  await confirmDialog(page, '删除账号', '删除账号')
  await expect(page.getByText('已删除账号 retail_member。')).toBeVisible()
  await expect(page.getByRole('row', { name: /零售分析师/ })).toHaveCount(0)

  await dismissToasts(page)
  await page.getByRole('button', { name: /平台管理员/ }).click()
  await page.getByRole('menuitem', { name: '退出登录' }).click()
  await expect(page).toHaveURL(/\/login/)
  await expect(page.getByText('本地演示账号：admin / admin')).toBeVisible()
  await expect.poll(() => page.evaluate(() => localStorage.getItem('lakehouse-platform:mock-api-enabled'))).toBe('1')
})

async function openJobConfig(page: Page, name: string) {
  await jobRow(page, name).getByRole('button', { name: '配置' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await expect(drawer.getByText('配置任务与发布')).toBeVisible()
  return drawer
}

async function createSource(page: Page, fill: (dialog: Locator) => Promise<void>) {
  await page.getByRole('button', { name: '添加数据源' }).click()
  const dialog = page.getByRole('dialog', { name: '新增数据源' })
  await fill(dialog)
  await dialog.getByRole('button', { name: '保存数据源' }).click()
  await expect(page.getByText('数据源已创建。')).toBeVisible()
  await closeDrawer(page)
}

function visibleOption(page: Page, label: string) {
  return page
    .locator('.ant-select-dropdown')
    .filter({ visible: true })
    .locator('.ant-select-item-option-content')
    .filter({ hasText: new RegExp(`^${label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`) })
}

async function pickBackfillDate(page: Page, input: Locator, monthLabel: string, day: number) {
  await input.click()
  const dropdown = page.locator('.ant-picker-dropdown').filter({ visible: true })
  const header = dropdown.locator('.ant-picker-header-view')
  for (let step = 0; step < 24; step += 1) {
    const title = (await header.innerText()).replace(/\s+/g, '')
    if (title.includes(monthLabel)) break
    await dropdown.locator('.ant-picker-header-prev-btn').click()
  }
  await dropdown.locator('.ant-picker-cell-in-view .ant-picker-cell-inner').getByText(String(day), { exact: true }).click()
  await expect(dropdown).toBeHidden()
}

async function dismissToasts(page: Page) {
  const stack = page.locator('.toast-stack')
  if ((await stack.count()) === 0) return
  await stack.evaluate((node) => {
    node.style.pointerEvents = 'none'
  })
}
