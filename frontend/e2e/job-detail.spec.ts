import { expect, resetAndLogin, test } from './helpers'

test('任务名进入详情页，展示任务信息，并可从侧边抽屉编辑配置', async ({ page }) => {
  await resetAndLogin(page, 'admin')

  await page.getByRole('link', { name: /增长订单 CDC 入湖/ }).click()
  await expect(page).toHaveURL(/\/jobs\/job-growth-orders-cdc$/)
  await expect(page.locator('.job-detail-title-row h2')).toHaveText('增长订单 CDC 入湖')
  await expect(page.locator('.job-detail-tab')).toHaveCount(4)

  const k8sSection = page.locator('.job-section').filter({ hasText: 'Kubernetes 资源' }).first()
  await expect(k8sSection).toContainText('growth-orders-cdc')
  await expect(k8sSection).toContainText('growth-orders-cdc-artifacts')
  await expect(k8sSection).toContainText('growth-orders-cdc-rest')
  await expect(k8sSection).toContainText('2048m')

  const flinkMetric = page.locator('.job-detail-facts').filter({ hasText: 'Flink Job ID' })
  await expect(flinkMetric).toContainText('0aeb3003dd7273')

  await page.getByRole('button', { name: '编辑任务' }).click()
  await expect(page).toHaveURL(/\/jobs\/job-growth-orders-cdc$/)
  const drawer = page.locator('.ant-drawer-open')
  await expect(drawer.getByText('配置任务与发布')).toBeVisible()
  await expect(drawer.getByText('pipeline.yaml')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  await expect(page.locator('.job-detail-title-row h2')).toHaveText('增长订单 CDC 入湖')
})

test('监控按任务类型切换 Flink 和 Grafana，批任务只保留 Flink', async ({ page }) => {
  await resetAndLogin(page, 'admin')

  await page.goto('/jobs/job-growth-orders-cdc?tab=monitor')
  await expect(page.locator('.mock-flink')).toBeVisible()

  const monitorSwitch = page.locator('.job-monitor-switch')
  await monitorSwitch.getByRole('tab', { name: 'Grafana 业务监控' }).click()
  await expect(page).toHaveURL(/\?tab=monitor&view=grafana/)
  await expect(page.locator('.mock-gf')).toBeVisible()
  await expect(page.locator('.job-observe-meta')).toContainText('flink-cdc-lag')

  await monitorSwitch.getByRole('tab', { name: 'Flink 运行状态' }).click()
  await expect(page.locator('.mock-flink')).toBeVisible()

  await page.goto('/jobs/job-growth-orders-ods?tab=monitor&view=grafana')
  await expect(page.locator('.mock-flink')).toBeVisible()
  await expect(page.locator('.mock-flink-state')).toContainText('已完成')
  await expect(monitorSwitch.getByRole('tab', { name: 'Grafana 业务监控' })).toBeDisabled()
})

test('任务详情可以直接提交发布', async ({ page }) => {
  await resetAndLogin(page, 'admin')

  await page.goto('/jobs/job-growth-orders-cdc')
  await page.getByRole('button', { name: '发布任务' }).click()
  const dialog = page.getByRole('dialog', { name: '发布到 Kubernetes' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('目标：lakehouse.ods.orders_cdc')
  await dialog.getByRole('button', { name: '确认发布' }).click()
  await expect(page.getByText('发布已提交', { exact: true })).toBeVisible()
  await expect(page.locator('.job-detail-title-row .job-status')).toContainText('运行中')
})

test('任务详情可以查看当前任务的聚焦血缘', async ({ page }) => {
  await resetAndLogin(page, 'admin')

  await page.goto('/jobs/job-growth-orders-cdc?tab=lineage')
  await expect(page.locator('.job-lineage-panel')).toBeVisible()
  await expect(page.locator('.lineage-graph-canvas')).toBeVisible({ timeout: 15_000 })
  await expect(page.locator('.job-lineage-summary')).toContainText('上游任务')
})


test('任务详情可以查看运行日志', async ({ page }) => {
  await resetAndLogin(page, 'admin')

  await page.goto('/jobs/job-growth-orders-cdc?tab=logs')
  await expect(page.locator('.job-logs-panel')).toBeVisible()
  await expect(page.locator('.job-logs-content')).toBeVisible()
  await expect(page.locator('.job-logs-bar')).toContainText('自动刷新 10s')
  await expect(page.locator('.job-log-line').first()).toContainText('INFO')
})
