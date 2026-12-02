import { test, expect } from '@playwright/test'

test.use({ serviceWorkers: 'block' })
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('lmcwhm.lang', 'zh-HK')
    localStorage.setItem('lmcwhm.theme', 'dark')
  })
})

test('loading monitoring charts does not indent the mobile file list', async ({ page }, info) => {
  test.skip(info.project.name === 'desktop')
  await page.goto('/site-monitor')
  const chart = page.locator('.viz-root .area').first()
  await expect(chart).toBeVisible()
  if (await page.locator('html').evaluate(el => el.classList.contains('mobile-ui'))) {
    expect(await chart.evaluate(el => getComputedStyle(el).marginLeft)).toBe('56px')
  }
  // SPA navigation keeps the chart stylesheet loaded after leaving website monitoring.
  if (!await page.locator('a[href="/files"]').count()) await page.locator('.header-leading button').first().click()
  await page.locator('a[href="/files"]').first().click()
  await expect(page.locator('.mobile-files')).toBeVisible()
  await expect(page.locator('.n-drawer')).toBeHidden()
  const boxes = await page.locator('.browser').evaluate(el => {
    const rect = (selector: string) => {
      const box = el.querySelector(selector)!.getBoundingClientRect()
      return { x: box.x, right: box.right, width: box.width }
    }
    return { path: rect('.pathbar'), toolbar: rect('.mobile-file-toolbar'), list: rect('.mobile-files') }
  })
  if (info.project.name === 'iphone-14-pro-max') await page.screenshot({path: info.outputPath('file-list.png')})
  expect(Math.abs(boxes.list.x - boxes.path.x)).toBeLessThanOrEqual(1)
  expect(Math.abs(boxes.list.right - boxes.path.right)).toBeLessThanOrEqual(1)
  expect(Math.abs(boxes.list.width - boxes.toolbar.width)).toBeLessThanOrEqual(1)
  expect(await page.locator('.browser > .area').evaluate(el => getComputedStyle(el).marginLeft)).toBe('0px')
})
