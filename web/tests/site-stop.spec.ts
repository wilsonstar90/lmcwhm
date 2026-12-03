import { test, expect, type Page } from '@playwright/test'
import { reviewSite } from './fixtures.mjs'

test.use({ serviceWorkers: 'block' })
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('lmcwhm.lang', 'en'))
})

async function openPauseSettings(page: Page, host: string) {
  const row = page.locator('.website-table tbody tr').filter({ hasText: host })
  await row.getByText('WAF', { exact: true }).click()
  const settings = page.locator('.win')
  if (page.viewportSize()!.width < 768) {
    await settings.locator('.menu-select').click()
    await page.locator('.n-base-select-option').filter({ hasText: 'Pause settings' }).click()
    await expect(page.locator('.n-base-select-menu:visible')).toHaveCount(0)
  } else await settings.getByRole('button', { name: 'Pause settings', exact: true }).click()
  return settings
}

test('paused websites keep independent custom pages and editable IP exceptions', async ({ page }, info) => {
  const sites = [
    { ...reviewSite, stopped: true, stop_mode: 'custom', stop_html: '<h1>First website</h1>', stop_allow_ips: ['203.0.113.7'] },
    { ...reviewSite, id: 8, domain: 'second.example.test', stopped: true, stop_mode: 'custom', stop_html: '<h1>Second website</h1>', stop_allow_ips: ['2001:db8::7'] },
  ]
  let saved: any
  await page.route('**/api/v1/sites', r => r.fulfill({ json: { items: sites } }))
  await page.route(`**/api/v1/sites/${reviewSite.id}`, async r => {
    if (r.request().method() === 'PATCH') {
      saved = r.request().postDataJSON()
      Object.assign(sites[0], saved)
      await r.fulfill({ json: { task_id: 'pause-setting' } })
    } else await r.fulfill({ json: sites[0] })
  })
  await page.route('**/api/v1/tasks/pause-setting', r => r.fulfill({ json: { id: 'pause-setting', status: 'success', log: '' } }))
  await page.goto('/website')
  let settings = await openPauseSettings(page, reviewSite.domain)
  const html = settings.getByRole('textbox', { name: 'Custom page HTML', exact: true })
  const ips = settings.getByRole('textbox', { name: 'Real IP exceptions', exact: true })
  await expect(html).toHaveValue('<h1>First website</h1>')
  await expect(ips).toHaveValue('203.0.113.7')
  if (info.project.name === 'iphone-14-pro-max') await settings.screenshot({ path: info.outputPath('pause-settings.png') })
  await html.fill('<h1>First website updated</h1>')
  await ips.fill('203.0.113.8\n2001:db8::/64')
  if (page.viewportSize()!.width < 768) expect(await ips.evaluate(el => parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16)
  await settings.getByRole('button', { name: 'Save', exact: true }).click()
  await expect.poll(() => saved).toEqual({ stop_mode: 'custom', stop_page: 0, stop_html: '<h1>First website updated</h1>', stop_allow_ips: ['203.0.113.8', '2001:db8::/64'] })
  expect(saved.stopped).toBeUndefined()
  await page.reload()
  settings = await openPauseSettings(page, 'second.example.test')
  await expect(settings.getByRole('textbox', { name: 'Custom page HTML', exact: true })).toHaveValue('<h1>Second website</h1>')
  await expect(settings.getByRole('textbox', { name: 'Real IP exceptions', exact: true })).toHaveValue('2001:db8::7')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width + 1)
})

test('pause dialog submits custom HTML and literal IP exceptions together', async ({ page }) => {
  let submitted: any
  await page.route('**/api/v1/sites', r => r.fulfill({ json: { items: [{ ...reviewSite, stopped: false }] } }))
  await page.route('**/api/v1/sites/batch', async r => {
    submitted = r.request().postDataJSON()
    await r.fulfill({ json: { task_id: 'pause-submit' } })
  })
  await page.route('**/api/v1/tasks/pause-submit', r => r.fulfill({ json: { id: 'pause-submit', status: 'success', log: '' } }))
  await page.goto('/website')
  await page.locator('.status-link').click()
  const dialog = page
  await dialog.getByText('Custom page for this website', { exact: true }).click()
  const button = dialog.getByRole('button', { name: 'Stop site', exact: true })
  await expect(button).toBeDisabled()
  await dialog.getByRole('textbox', { name: 'Custom page HTML', exact: true }).fill('<h1>Maintenance</h1>')
  await dialog.getByRole('textbox', { name: 'Real IP exceptions', exact: true }).fill('203.0.113.7, 203.0.113.7\n2001:db8::/64')
  await button.click()
  await expect.poll(() => submitted).toEqual({ ids: [reviewSite.id], action: 'stop', stop_mode: 'custom', stop_page: 0, stop_html: '<h1>Maintenance</h1>', stop_allow_ips: ['203.0.113.7', '2001:db8::/64'] })
})

test('batch pause preserves each website settings by default', async ({ page }) => {
  let submitted: any
  await page.route('**/api/v1/sites', r => r.fulfill({ json: { items: [
    { ...reviewSite, stopped: false, stop_mode: 'custom', stop_html: '<h1>First</h1>', stop_allow_ips: ['203.0.113.7'] },
    { ...reviewSite, id: 8, domain: 'second.example.test', stopped: false, stop_mode: '404', stop_allow_ips: ['2001:db8::7'] },
  ] } }))
  await page.route('**/api/v1/sites/batch', async r => {
    submitted = r.request().postDataJSON()
    await r.fulfill({ json: { task_id: 'batch-pause' } })
  })
  await page.route('**/api/v1/tasks/batch-pause', r => r.fulfill({ json: { id: 'batch-pause', status: 'success', log: '' } }))
  await page.goto('/website')
  await page.locator('.website-table thead .n-checkbox').click()
  await page.locator('.n-select').last().click()
  await page.locator('.n-base-select-option').getByText('Stop', { exact: true }).click()
  await page.getByRole('button', { name: 'Apply', exact: true }).click()
  await expect(page.getByText("Keep each website's saved pause settings", { exact: true })).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Custom page HTML', exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Stop site', exact: true }).click()
  await expect.poll(() => submitted).toEqual({ ids: [reviewSite.id, 8], action: 'stop' })
})
