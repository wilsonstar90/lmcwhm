import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  workers: process.env.CI ? 2 : 4,
  retries: process.env.CI ? 1 : 0,
  reporter: [['list']],
  use: { baseURL: 'http://127.0.0.1:4175', headless: true, trace: 'retain-on-failure', screenshot: 'only-on-failure', launchOptions: process.env.CI ? {} : { channel: 'chrome' } },
  webServer: { command: 'node tests/server.mjs', port: 4175, reuseExistingServer: !process.env.CI },
  projects: [
    { name: 'desktop', use: { viewport: { width: 1440, height: 1000 } } },
    { name: 'tablet', use: { viewport: { width: 834, height: 1112 }, hasTouch: true } },
    { name: 'mobile', use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true } },
    { name: 'iphone-14-pro-max', use: { viewport: { width: 430, height: 932 }, screen: { width: 430, height: 932 }, deviceScaleFactor: 3, isMobile: true, hasTouch: true } },
    { name: 'ipad-mini', use: { viewport: { width: 744, height: 1133 }, screen: { width: 744, height: 1133 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true } },
    { name: 'pwa-small', use: { viewport: { width: 320, height: 568 }, isMobile: true, hasTouch: true } },
  ],
})
