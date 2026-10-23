import { defineConfig, devices } from '@playwright/test'

const port = 5175
const baseURL = `http://127.0.0.1:${port}`
const slowMo = Number(process.env.PW_SLOWMO || 0)

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL,
    locale: 'zh-CN',
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
    video: 'off',
    ...(slowMo > 0 ? { launchOptions: { slowMo } } : {})
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] }
    }
  ],
  webServer: {
    command: `npm run dev -- --host 127.0.0.1 --port ${port} --strictPort`,
    url: `${baseURL}/login?mock=1`,
    reuseExistingServer: false,
    timeout: 120_000,
    env: {
      ...process.env,
      VITE_USE_MOCK: '1',
      VITE_GRAFANA_EMBED_MODE: 'mock',
      VITE_API_PROXY_TARGET: 'http://127.0.0.1:9'
    }
  }
})
