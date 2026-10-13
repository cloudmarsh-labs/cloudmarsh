import type { Locator, Page } from '@playwright/test'
import {
  button,
  confirmDialog,
  expect,
  formItem,
  jobRow,
  openMenu,
  pickAntOption,
  pickSensorTrigger,
  resetAndLogin,
  test
} from './helpers'

test.beforeEach(async ({ page }) => {
  await resetAndLogin(page, 'admin')
})

test.afterEach(({ apiCalls }) => {
  expect(apiCalls, '生命周期回归也不能请求 /api/').toEqual([])
})

test('可以修改已有任务配置', async ({ page }) => {
  const drawer = await openJobConfig(page, '增长客户维表')
  const name = drawer.getByPlaceholder('users-sync')
  await expect(name).toHaveValue('增长客户维表')
  await name.fill('e2e 客户维表')
  await drawer.getByRole('button', { name: '保存任务配置' }).click()

  await expect(page.getByText('配置已保存')).toBeVisible()
  await expect(jobRow(page, 'e2e 客户维表')).toBeVisible()
})

test('可以发布任务并批量下线', async ({ page }) => {
  const drawer = await openJobConfig(page, '增长客户维表')
  await drawer.getByRole('button', { name: '发布到 K8s' }).click()
  await expect(page.getByText('任务已提交', { exact: true })).toBeVisible()
  await page.locator('.ant-drawer-open .ant-drawer-close').click()
  await expect(jobRow(page, '增长客户维表')).toContainText('已发布')

  await page.getByRole('button', { name: '批量操作' }).click()
  await jobRow(page, '增长客户维表').getByRole('checkbox').check()
  await page.getByRole('button', { name: '下线选中' }).click()
  await confirmDialog(page, '批量下线同步任务', '确认下线')
  await expect(page.getByText('批量下线已提交：1 个任务。')).toBeVisible()
  await expect(jobRow(page, '增长客户维表')).toContainText('已下线')
})

test('可以回滚发布版本并删除历史版本', async ({ page }) => {
  const drawer = await openJobConfig(page, '增长订单入湖')
  await drawer.getByRole('button', { name: '回滚到此版本并发布' }).first().click()
  await expect(page.getByText('回滚成功')).toBeVisible()
  await drawer.getByRole('button', { name: '删除历史版本' }).first().click()
  await confirmDialog(page, '删除历史版本', '确认删除')
  await expect(page.getByText('历史版本已删除')).toBeVisible()
})

test('可以删除任务', async ({ page }) => {
  await jobRow(page, '增长客户维表').getByRole('button', { name: '更多' }).click()
  await page.getByRole('menuitem', { name: '删除' }).click()
  await confirmDialog(page, '删除同步任务', '确认删除')
  await expect(page.getByText('任务已删除')).toBeVisible()
  await expect(jobRow(page, '增长客户维表')).toHaveCount(0)
})

test('可以打开任务执行详情页', async ({ page }) => {
  await page.goto('/jobs/job-growth-orders-ods/runs')
  await expect(page.getByRole('heading', { name: '增长订单入湖' })).toBeVisible()
  await expect(page.getByText('最近 20 次执行结果')).toBeVisible()
  await expect(page.getByText('成功').first()).toBeVisible()
  await page.getByRole('button', { name: '返回任务列表' }).click()
  await expect(page).toHaveURL(/\/jobs$/)
})

test('可以编辑数据源并探表', async ({ page }) => {
  await openMenu(page, '数据源')
  const row = page.getByRole('row', { name: /增长 MySQL 主库/ })
  await row.getByRole('button', { name: '编辑' }).click()
  const dialog = page.getByRole('dialog', { name: '编辑数据源' })
  await dialog.getByRole('textbox', { name: '数据源名称' }).fill('e2e 增长 MySQL')
  await dialog.getByRole('button', { name: '保存修改' }).click()
  await expect(page.getByText('数据源已更新：e2e 增长 MySQL')).toBeVisible()

  await page.getByRole('row', { name: /e2e 增长 MySQL/ }).getByRole('button', { name: '探表' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await expect(drawer.getByText('连接测试与探表')).toBeVisible()
  await drawer.getByRole('button', { name: '探测默认库' }).click()
  await expect(drawer.getByText(/探测完成/)).toBeVisible()
})

test('可以上传 Excel 并生成入湖任务', async ({ page }) => {
  await openMenu(page, '数据源')
  await page.getByRole('button', { name: 'Excel 入湖' }).click()
  const dialog = page.getByRole('dialog', { name: 'Excel 入湖' })
  await dialog.locator('input[type="file"]').setInputFiles({
    name: 'e2e.xlsx',
    mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    buffer: Buffer.from('e2e')
  })
  await dialog.getByPlaceholder('ods_excel_table').fill('e2e_excel')
  await dialog.getByRole('button', { name: '上传并入湖' }).click()
  await expect(dialog.getByText(/Excel 入湖完成，已发布 2 个任务/)).toBeVisible()
})

test('可以给 DAG 加节点、连线并保存', async ({ page }) => {
  await openMenu(page, 'DAG编排')
  await page.getByRole('button', { name: '新建 DAG' }).click()
  const dialog = page.getByRole('dialog', { name: '新建 DAG' })
  await dialog.getByPlaceholder('sample-hourly-pipeline').fill('e2e 画布')
  await dialog.getByRole('button', { name: '创建 DAG' }).click()
  await expect(page).toHaveURL(/\/dags\//)

  await addDagJob(page, '增长订单 CDC 入湖')
  await addDagJob(page, '增长客户维表')
  const cards = page.locator('.dag-node-card')
  await expect(cards).toHaveCount(2)
  await cards.nth(0).getByRole('button', { name: '上游连接点' }).dragTo(cards.nth(1))
  await expect(page.getByText('1 条依赖')).toBeVisible()
  await page.getByRole('button', { name: '保存编排' }).click()
  await expect(page.getByText('编排已保存', { exact: true })).toBeVisible()
})

test('可以运行已启用的 DAG', async ({ page }) => {
  await openMenu(page, 'DAG编排')
  await page.getByRole('row', { name: /增长核心指标链路/ }).getByRole('button', { name: '设计' }).click()
  await expect(page.getByRole('button', { name: '运行一次' })).toBeEnabled()
  await page.getByRole('button', { name: '运行一次' }).click()
  await expect(page.getByText('DAG 已开始运行')).toBeVisible()
})

test('可以提交手动补数并取消批次', async ({ page }) => {
  await openMenu(page, '回溯与补数')
  const submit = page.getByRole('button', { name: /提交 \d+ 个实例/ })
  await expect(submit).toBeEnabled()
  await submit.click()
  await expect(page.getByText('补数批次已提交')).toBeVisible()

  await page.getByRole('tab', { name: '补数记录' }).click()
  await page.getByRole('tabpanel', { name: '补数记录' }).getByRole('button', { name: '取消' }).first().click()
  await page.getByRole('button', { name: '确认取消' }).click()
  await expect(page.getByText('补数批次已取消')).toBeVisible()
})

test('可以编辑感知任务并查看事件', async ({ page }) => {
  await openMenu(page, '回溯与补数')
  await page.getByRole('tab', { name: '自动感知' }).click()
  const row = sensorRow(page, 'collector 历史分区感知')
  await row.getByRole('button', { name: '事件' }).click()
  await expect(page.getByRole('columnheader', { name: '时间窗口' })).toBeVisible()
  await page.locator('.event-modal-wrap .ant-modal-close').click()

  await row.getByRole('button', { name: '配置' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await expect(drawer.getByText('编辑感知任务')).toBeVisible()
  await expect(button(drawer, '保存')).toBeEnabled()
  await drawer.getByPlaceholder('例如 collector 历史窗口感知').fill('e2e 已改感知')
  await button(drawer, '保存').click()
  await expect(page.getByText('配置已保存')).toBeVisible()
  await expect(page.getByText('e2e 已改感知')).toBeVisible()
})

test('可以按指定时间和时间范围创建感知任务', async ({ page }) => {
  await createSensor(page, 'e2e 指定时间', async (drawer) => {
    await drawer.getByRole('button', { name: '指定时间' }).click()
    const input = formItem(drawer, '指定业务时间').locator('input')
    await input.fill('2026-06-27')
    await input.press('Enter')
  })
  await createSensor(page, 'e2e 时间范围', async (drawer) => {
    await drawer.getByRole('button', { name: '时间范围' }).click()
    await formItem(drawer, '起始时间').locator('input').fill('2026-06-20')
    await formItem(drawer, '结束时间').locator('input').fill('2026-06-22')
  })
})

test('可以用 DAG 作为感知触发对象并立即感知', async ({ page }) => {
  await createSensor(
    page,
    'e2e DAG 感知',
    async (drawer) => {
      await drawer.getByRole('button', { name: 'DAG任务' }).click()
      await pickSensorTrigger(page, drawer, '增长核心指标链路')
    },
    true
  )
  await sensorRow(page, 'collector 历史分区感知').getByRole('button', { name: '立即感知' }).click()
  await expect(page.getByText('感知完成', { exact: true })).toBeVisible()
})

test('可以编辑租户和账号', async ({ page }) => {
  await openMenu(page, '租户与权限')
  await button(page.locator('article').filter({ has: page.getByText('增长业务', { exact: true }) }), '编辑').click()
  const tenantDialog = page.getByRole('dialog', { name: '编辑租户' })
  await tenantDialog.getByPlaceholder('增长业务部').fill('e2e 增长业务')
  await tenantDialog.getByRole('button', { name: '保存租户' }).click()
  await expect(page.getByText('已保存 e2e 增长业务 的最新配置。')).toBeVisible()

  await page.getByRole('row', { name: /增长管理员/ }).getByRole('button', { name: '编辑' }).click()
  const userDialog = page.getByRole('dialog', { name: '编辑账号' })
  await userDialog.getByPlaceholder('运营管理员').fill('e2e 增长管理员')
  await userDialog.getByRole('button', { name: '保存账号' }).click()
  await expect(page.getByText('已保存 e2e 增长管理员 的权限配置。')).toBeVisible()
})

async function openJobConfig(page: Page, name: string) {
  await jobRow(page, name).getByRole('button', { name: '配置' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await expect(drawer.getByText('配置任务与发布')).toBeVisible()
  return drawer
}

function sensorRow(page: Page, name: string) {
  return page.getByRole('row').filter({ hasText: name })
}

async function addDagJob(page: Page, name: string) {
  const card = page.locator('.ant-dag-task-card').filter({ hasText: name })
  await card.getByRole('button', { name: '添加' }).click()
  await expect(page.locator('.dag-node-card').filter({ hasText: name })).toBeVisible()
}

async function createSensor(
  page: Page,
  name: string,
  prepare: (drawer: Locator) => Promise<void>,
  triggerReady = false
) {
  await openMenu(page, '回溯与补数')
  await page.getByRole('tab', { name: '自动感知' }).click()
  await page.getByRole('button', { name: '新建感知任务' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await drawer.getByPlaceholder('例如 collector 历史窗口感知').fill(name)
  await pickAntOption(page, formItem(drawer, '监控表'), 'lakehouse.mysql_sync_sample.collector')
  await expect(drawer.getByText(/dt · DATE/)).toBeVisible()
  await prepare(drawer)
  if (!triggerReady) {
    await pickSensorTrigger(page, drawer, '增长客户维表')
  }
  await expect(button(drawer, '保存')).toBeEnabled()
  await button(drawer, '保存').click()
  await expect(page.getByText('配置已保存')).toBeVisible()
  await expect(page.getByText(name)).toBeVisible()
}
