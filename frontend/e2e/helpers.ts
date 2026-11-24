import { expect, test as base, type Locator, type Page } from '@playwright/test'

type MockFixtures = {
  apiCalls: string[]
}

export const test = base.extend<MockFixtures>({
  apiCalls: async ({ page }, use) => {
    const calls: string[] = []
    page.on('request', (request) => {
      const path = new URL(request.url()).pathname
      if (path === '/api' || path.startsWith('/api/')) {
        calls.push(`${request.method()} ${path}`)
      }
    })
    await use(calls)
  }
})

export { expect }

const storageKeys = [
  'lakehouse-platform:mock-state',
  'lakehouse-platform:mock-session-user-id',
  'lakehouse-platform-token',
  'lakehouse-platform-auth-context'
]

export async function resetAndLogin(page: Page, username: string) {
  await page.goto('/login?mock=1')
  await expect(page.getByText('本地演示账号：admin / admin')).toBeVisible()
  await page.evaluate((keys) => {
    localStorage.setItem('lakehouse-platform:mock-api-enabled', '1')
    for (const key of keys) localStorage.removeItem(key)
    document.cookie = 'lakehouse-platform-token=; Path=/; Max-Age=0; SameSite=Lax'
    document.cookie = 'lakehouse-platform-tenant=; Path=/; Max-Age=0; SameSite=Lax'
  }, storageKeys)
  await page.goto('/login?mock=1')
  await expect(page.getByText('本地演示账号：admin / admin')).toBeVisible()
  await expect.poll(() => page.evaluate(() => localStorage.getItem('lakehouse-platform:mock-api-enabled'))).toBe('1')
  await page.getByPlaceholder('请输入账号').fill(username)
  await page.getByPlaceholder('请输入密码').fill('admin')
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page).toHaveURL(/\/jobs$/)
}

export async function openMenu(page: Page, label: string) {
  await page.getByRole('menuitem', { name: label }).click()
}

export function button(scope: Page | Locator, label: string) {
  return scope.getByRole('button', { name: buttonName(label) })
}

export async function expectButtonRow(scope: Page | Locator, labels: string[]) {
  await expectLocatorRow(labels.map((label) => ({ label, locator: button(scope, label).first() })))
}

export async function expectButtonColumn(scope: Page | Locator, labels: string[]) {
  await expectLocatorColumn(labels.map((label) => ({ label, locator: button(scope, label).first() })))
}

export async function expectButtonBelow(scope: Page | Locator, topLabel: string, bottomLabel: string) {
  const top = button(scope, topLabel).first()
  const bottom = button(scope, bottomLabel).first()
  await expect(top, `缺少按钮「${topLabel}」`).toBeVisible()
  await expect(bottom, `缺少按钮「${bottomLabel}」`).toBeVisible()
  const topBox = await top.boundingBox()
  const bottomBox = await bottom.boundingBox()
  expect(topBox, `按钮「${topLabel}」没有布局尺寸`).not.toBeNull()
  expect(bottomBox, `按钮「${bottomLabel}」没有布局尺寸`).not.toBeNull()
  expect((bottomBox?.y ?? 0) + (bottomBox?.height ?? 0) / 2).toBeGreaterThan(
    (topBox?.y ?? 0) + (topBox?.height ?? 0) / 2
  )
}

export async function expectLocatorRow(items: Array<{ label: string; locator: Locator }>) {
  await expectLocatorGeometry(items, 'row')
}

export async function expectLocatorColumn(items: Array<{ label: string; locator: Locator }>) {
  await expectLocatorGeometry(items, 'column')
}

async function expectLocatorGeometry(items: Array<{ label: string; locator: Locator }>, direction: 'row' | 'column') {
  const boxes: Array<{ label: string; x: number; y: number }> = []
  for (const { label, locator } of items) {
    await expect(locator, `缺少按钮「${label}」`).toBeVisible()
  }
  await items[0].locator.page().waitForTimeout(350)
  for (const { label, locator } of items) {
    const box = await locator.boundingBox()
    expect(box, `按钮「${label}」没有布局尺寸`).not.toBeNull()
    boxes.push({
      label,
      x: (box?.x ?? 0) + (box?.width ?? 0) / 2,
      y: (box?.y ?? 0) + (box?.height ?? 0) / 2
    })
  }

  for (let index = 1; index < boxes.length; index += 1) {
    const previous = boxes[index - 1]
    const current = boxes[index]
    if (direction === 'row') {
      expect(Math.abs(current.y - previous.y), `按钮「${previous.label}」「${current.label}」不在同一行`).toBeLessThanOrEqual(24)
      expect(current.x, `按钮「${current.label}」应在「${previous.label}」右侧`).toBeGreaterThan(previous.x)
    } else {
      expect(Math.abs(current.x - previous.x), `按钮「${previous.label}」「${current.label}」不在同一列`).toBeLessThanOrEqual(24)
      expect(current.y, `按钮「${current.label}」应在「${previous.label}」下方`).toBeGreaterThan(previous.y)
    }
  }
}

export async function expectButtons(scope: Page | Locator, labels: string[]) {
  for (const label of labels) {
    await expect(
      scope.getByRole('button', { name: buttonVisibleName(label) }).first(),
      `缺少按钮「${label}」`
    ).toBeVisible()
  }
}

function buttonVisibleName(label: string) {
  const escaped = label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return new RegExp(escaped.split('').join('\\s*'))
}

export async function expectMenuItems(scope: Page | Locator, labels: string[]) {
  for (const label of labels) {
    await expect(scope.getByRole('menuitem', { name: label }).first(), `缺少菜单「${label}」`).toBeVisible()
  }
}

export async function switchTenant(page: Page, name: string) {
  await page.locator('.ant-tenant-select-control').click()
  await chooseOpenOption(page, name)
  await expect(page.locator('.ant-tenant-select-control')).toContainText(name)
}

export function jobRow(page: Page, name: string) {
  return page.getByRole('row').filter({ has: page.getByText(name, { exact: true }) })
}

export function formItem(root: Page | Locator, label: string) {
  const escaped = label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return root.locator('.ant-form-item').filter({
    hasText: new RegExp(`\\*?\\s*${escaped}`)
  })
}

export async function pickAntOption(
  page: Page,
  field: Locator,
  option: string,
  match: 'exact' | 'contains' = 'exact'
) {
  await field.locator('.ant-select').click()
  await chooseOpenOption(page, option, match)
}

function buttonName(label: string) {
  return /^[\u4e00-\u9fa5]{2}$/.test(label)
    ? new RegExp(`(?<!\\S)${label[0]}\\s*${label[1]}(?!\\S)`)
    : label
}

function exactText(label: string) {
  return new RegExp(`^${label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`)
}

async function chooseOpenOption(page: Page, option: string, match: 'exact' | 'contains' = 'exact') {
  const dropdown = page.locator('.ant-select-dropdown').filter({ visible: true })
  if (match === 'contains') {
    await dropdown.locator('.ant-select-item-option').filter({ hasText: option }).first().click()
    return
  }
  await dropdown.locator('.ant-select-item-option-content').filter({ hasText: exactText(option) }).click()
}

export async function clearAntSelect(field: Locator) {
  const select = field.locator('.ant-select')
  await select.hover()
  await select.locator('.ant-select-clear').click()
}

export async function closeDrawer(page: Page) {
  await page.locator('.ant-drawer-open .ant-drawer-close').click()
}

export async function confirmDialog(page: Page, title: string, label: string) {
  const dialog = page.getByRole('dialog', { name: title })
  await dialog.getByRole('button', { name: label }).click()
}

export async function pickSensorTrigger(page: Page, drawer: Locator, name: string) {
  const field = formItem(drawer, '触发对象')
  const select = field.locator('.ant-select')
  const dropdown = page.locator('.sensor-trigger-target-dropdown')
  await expect(select).not.toHaveClass(/ant-select-disabled/)
  await select.click()
  await expect(select).not.toHaveClass(/ant-select-disabled/)
  if ((await dropdown.count()) === 0 || (await dropdown.evaluate((element) => getComputedStyle(element).display)) !== 'block') {
    await select.click()
  }
  // Ant Design virtualizes the option rows and may replace the row element while
  // it settles. Click the stable option content node required by the UI-regression
  // contract instead of retaining a potentially detached row locator.
  const option = dropdown.locator('.ant-select-item-option-content').filter({ hasText: name }).first()
  const holder = dropdown.locator('.rc-virtual-list-holder')
  await expect.poll(async () => {
    if (await option.isVisible()) return true
    await holder.evaluate((element) => {
      element.scrollTop += Math.max(element.clientHeight - 40, 40)
    })
    return false
  }).toBe(true)
  // The virtual list can recycle the option between the visibility poll and a
  // normal stability check. Force the click on the freshly-resolved content
  // node once it is visible so the option's own click handler receives it.
  await option.click({ force: true })
  await expect(field).toContainText(name)
}
