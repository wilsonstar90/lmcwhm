import { defineConfig } from '@playwright/test'

const chromium = { browserName: 'chromium' as const, channel: process.env.CI ? undefined : 'chrome' }

export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  workers: process.env.CI ? 2 : 4,
  retries: process.env.CI ? 1 : 0,
  reporter: [['list']],
  use: { baseURL: 'http://127.0.0.1:4175', headless: true, trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  webServer: { command: 'node tests/server.mjs', port: 4175, reuseExistingServer: !process.env.CI },
  projects: [
    { name: 'desktop', use: { ...chromium, viewport: { width: 1440, height: 1000 } } },
    { name: 'tablet', use: { ...chromium, viewport: { width: 834, height: 1112 }, hasTouch: true } },
    { name: 'mobile', use: { ...chromium, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true } },
    { name: 'iphone-14-pro-max', use: { browserName: 'webkit', viewport: { width: 430, height: 932 }, screen: { width: 430, height: 932 }, deviceScaleFactor: 3, isMobile: true, hasTouch: true } },
    { name: 'ipad-mini', use: { browserName: 'webkit', viewport: { width: 744, height: 1133 }, screen: { width: 744, height: 1133 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true } },
    { name: 'pwa-small', use: { ...chromium, viewport: { width: 320, height: 568 }, isMobile: true, hasTouch: true } },
  ],
})
