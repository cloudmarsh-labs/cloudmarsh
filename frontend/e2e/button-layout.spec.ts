import {
  button,
  closeDrawer,
  expect,
  expectButtonBelow,
  expectButtonRow,
  expectButtons,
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
  expect(apiCalls, '按钮布局回归不能请求 /api/').toEqual([])
})

test('任务列表和任务弹层按钮布局', async ({ page }) => {
  await expectButtonRow(page.locator('.ant-jobs-actions'), ['批量操作', '刷新列表'])
  await expectButtonRow(jobRow(page, '增长订单入湖'), ['配置', '详情', '日志', '更多'])

  await jobRow(page, '增长订单入湖').getByRole('button', { name: '更多' }).click()
  await page.getByRole('menuitem', { name: '克隆' }).click()
  const cloneDialog = page.getByRole('dialog', { name: '克隆同步任务' })
  await expectButtonRow(cloneDialog.locator('.clone-actions'), ['取消', '创建副本'])
  await button(cloneDialog, '取消').click()

  await page.getByRole('button', { name: '创建任务' }).click()
  await expectButtonRow(page.locator('.create-kind-grid'), ['SQL 加工任务', 'CDC YAML 任务'])
  await expectButtonBelow(page.locator('.create-kind-grid'), 'SQL 加工任务', '数据加速任务')
  await page.getByRole('button', { name: 'SQL 加工任务' }).click()
  await expectButtonRow(page.locator('.ant-job-config-footer'), ['保存任务', '取消'])
  await button(page.locator('.ant-drawer-open'), '重新选择任务类型').click()
  await page.getByRole('button', { name: 'CDC YAML 任务' }).click()
  await expectButtonRow(page.locator('.cdc-yaml-footer'), ['保存任务', '取消'])
  await button(page.locator('.ant-drawer-open'), '重新选择任务类型').click()
  await page.getByRole('button', { name: '数据加速任务' }).click()
  await expectButtonRow(page.locator('.ant-acceleration-job-footer'), ['保存任务', '取消'])
  await closeDrawer(page)

  await jobRow(page, '增长订单入湖').getByRole('button', { name: '配置' }).click()
  const configDrawer = page.locator('.ant-drawer-open')
  await expectButtonRow(configDrawer.locator('.ant-job-config-footer'), ['保存任务配置', '关闭'])
  await closeDrawer(page)

  await jobRow(page, '增长订单入湖').getByRole('button', { name: '详情' }).click()
  const runsDialog = page.getByRole('dialog', { name: '任务详情' })
  await expectButtons(runsDialog, ['刷新详情'])
  await page.locator('.ant-modal-close').click()

  await jobRow(page, '增长订单入湖').getByRole('button', { name: '更多' }).click()
  await page.getByRole('menuitem', { name: '启用组件监控' }).click()
  const confirm = page.getByRole('dialog', { name: '启用组件监控' })
  await expectButtonRow(confirm.locator('.ant-modal-footer'), ['取消', '确认启用'])
  await button(confirm, '取消').click()

  await jobRow(page, '增长订单 CDC 入湖').getByRole('button', { name: '配置' }).click()
  const cdcConfigDrawer = page.locator('.ant-drawer-open')
  await expect(cdcConfigDrawer.locator('.cdc-table-rule-head').first()).toBeVisible()
  await cdcConfigDrawer.locator('.cdc-table-rule-head').first().click()
  await cdcConfigDrawer.getByRole('switch').first().click()
  await expectButtons(cdcConfigDrawer, ['新增表达式'])
  await closeDrawer(page)
})

test('数据源、权限弹层按钮布局', async ({ page }) => {
  await openMenu(page, '数据源')
  await expectButtonRow(page.locator('.admin-toolbar .ant-space'), ['Excel 入湖', '添加数据源'])

  await page.getByRole('button', { name: '添加数据源' }).click()
  const sourceDialog = page.getByRole('dialog', { name: '新增数据源' })
  await expectButtonRow(sourceDialog.locator('.ant-modal-actions'), ['取消', '保存数据源'])
  await button(sourceDialog, '取消').click()

  await page.getByRole('button', { name: 'Excel 入湖' }).click()
  const excelDialog = page.getByRole('dialog', { name: 'Excel 入湖' })
  await expectButtons(excelDialog, ['选择 Excel 文件'])
  await expectButtonRow(excelDialog.locator('.excel-import-actions'), ['取消', '上传并入湖'])
  await button(excelDialog, '取消').click()

  await page.getByRole('row', { name: /增长 MySQL 主库/ }).getByRole('button', { name: '探表' }).click()
  const discoveryDrawer = page.locator('.ant-drawer-open')
  await expectButtons(discoveryDrawer, ['测试连接', '探测默认库'])
  await closeDrawer(page)

  await openMenu(page, '租户与权限')
  await expectButtonRow(page.locator('.access-toolbar'), ['新增租户', '新增账号'])

  await page.getByRole('button', { name: '新增租户' }).click()
  const tenantDialog = page.getByRole('dialog', { name: '新增租户' })
  await expectButtonRow(tenantDialog.locator('.ant-access-form-actions'), ['取消', '创建租户'])
  await button(tenantDialog, '取消').click()

  await page.getByRole('button', { name: '新增账号' }).click()
  const userDialog = page.getByRole('dialog', { name: '新增账号' })
  await expectButtonRow(userDialog.locator('.ant-access-form-actions'), ['取消', '创建账号'])
  await button(userDialog, '取消').click()
})

test('DAG、补数和审计弹层按钮布局', async ({ page }) => {
  await openMenu(page, 'DAG编排')
  await page.getByRole('button', { name: '新建 DAG' }).click()
  const dagDialog = page.getByRole('dialog', { name: '新建 DAG' })
  await expectButtonRow(dagDialog.locator('.ant-modal-actions'), ['取消', '创建 DAG'])
  await button(dagDialog, '取消').click()

  await openMenu(page, '回溯与补数')
  await expectLocatorRow([
    { label: '重置', locator: button(page.locator('.manual-backfill-toolbar'), '重置') },
    {
      label: '提交补数',
      locator: page.locator('.manual-backfill-toolbar').getByRole('button', { name: /提交 \d+ 个实例$/ })
    }
  ])

  await page.getByRole('tab', { name: '自动感知' }).click()
  await expectButtonRow(page.locator('.sensor-actions'), ['刷新', '新建感知任务'])
  await page.getByRole('button', { name: '新建感知任务' }).click()
  const sensorDrawer = page.locator('.ant-drawer-open')
  await expectButtonRow(sensorDrawer.locator('.ant-drawer-footer'), ['取消', '保存'])
  await button(sensorDrawer, '取消').click()

  await page.getByRole('tab', { name: '补数记录' }).click()
  await page
    .getByRole('row')
    .filter({ has: page.getByRole('button', { name: /取消/ }) })
    .first()
    .getByRole('button', { name: '任务明细' })
    .click()
  const runDrawer = page.locator('.ant-drawer-open')
  await expectButtons(runDrawer, ['刷新', '取消批次', '删除任务'])
  await closeDrawer(page)

  await openMenu(page, '审计日志')
  await expectButtonRow(page.locator('.audit-filter-actions'), ['重置', '刷新'])
  await page.getByRole('button', { name: '详情' }).first().click()
  await expect(page.getByRole('dialog', { name: '审计详情' })).toBeVisible()
  await page.locator('.ant-modal-close').click()
})

test('版本、AI SQL 工作台和任务日志按钮布局', async ({ page }) => {
  await page.goto('/jobs?mock=1&mockVersionUpdate=1')
  const versionDialog = page.getByRole('dialog', { name: '发现版本更新' })
  await expectButtonRow(versionDialog.locator('.ant-modal-footer'), ['稍后刷新', '立即刷新'])
  await button(versionDialog, '稍后刷新').click()

  await jobRow(page, '增长订单指标汇总').getByRole('button', { name: '配置' }).click()
  const drawer = page.locator('.ant-drawer-open')
  await drawer.getByTitle('SQL 工作台').click()
  const workbench = page.getByRole('dialog', { name: 'Flink SQL 工作台' })
  await expectButtonRow(workbench.locator('.flink-sql-workbench-header .ant-space'), ['取消', '保存'])
  await button(workbench, '取消').click()

  await button(drawer, '编辑').click()
  await expectButtons(drawer, ['退出编辑', '保存产物', '恢复生成产物'])
  await button(drawer, '退出编辑').click()

  await button(drawer, 'AI 生成 SQL').click()
  const prompt = page.getByRole('dialog', { name: 'AI 生成 SQL' })
  await expectButtonRow(prompt.locator('.ai-sql-modal .ant-space'), ['开始生成', '取消'])
  await prompt.getByPlaceholder(/按我当前业务表/).fill('只保留订单主键和更新时间')
  await button(prompt, '开始生成').click()
  const preview = page.getByRole('dialog', { name: 'AI SQL 草稿确认' })
  const previewActions = preview.locator('.ant-space').filter({ hasText: '确认应用到编辑器' })
  await expectButtonRow(previewActions, ['确认应用到编辑器', '暂不应用'])
  await button(preview, '暂不应用').click()
  await closeDrawer(page)

  await jobRow(page, '增长订单入湖').getByRole('button', { name: '日志' }).click()
  const logModal = page.locator('.overlay-modal')
  await expectButtons(logModal, ['手动刷新', 'AI 分析'])
  await logModal.locator('.icon-button').click()
})

test('任务详情和 DAG 设计子页按钮布局', async ({ page }) => {
  await page.goto('/jobs/job-growth-orders-ods/runs')
  await expectButtonRow(page.locator('.job-runs-actions'), ['返回任务列表', '刷新详情'])

  await openMenu(page, 'DAG编排')
  await page.getByRole('row', { name: /增长核心指标链路/ }).getByRole('button', { name: '设计' }).click()
  const connectionPort = page.locator('.dag-node-card').first().getByRole('button', { name: '上游连接点' })
  const portBox = await connectionPort.boundingBox()
  expect(portBox).not.toBeNull()
  await page.mouse.move((portBox?.x ?? 0) + (portBox?.width ?? 0) / 2, (portBox?.y ?? 0) + (portBox?.height ?? 0) / 2)
  await page.mouse.down()
  await page.mouse.move((portBox?.x ?? 0) + 80, (portBox?.y ?? 0) + 40)
  await expect(button(page, '取消连线')).toBeVisible()
  await button(page, '取消连线').click()
  await page.mouse.up()
  await page.locator('.dag-node-card').first().locator('strong').click()
  await expectButtonRow(page.locator('.dag-designer-actions'), ['返回列表', '从当前节点运行', '保存编排'])
  await expectButtons(page, ['复制 Job ID'])
  await expect(page.locator('.dag-edge-delete').first()).toHaveAttribute('title', '删除这条依赖')
  await page.getByRole('button', { name: '返回列表' }).click()
})
