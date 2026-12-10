import { test, expect } from '@playwright/test'
import { fixtures } from './fixtures.mjs'

test.use({ serviceWorkers: 'block' })
test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('lmcwhm.lang', 'en'))
  await page.route('**/api/v1/sitemonitor/sites', route => route.fulfill({ json: { items: ['a.test', 'b.test'].map((domain, i) => ({ id: i + 1, domain, type: 'static', passthrough: false })) } }))
})

function report(domain: string) {
  const result = structuredClone(fixtures['/sitemonitor'])
  result.domain = domain
  result.total.requests = 1
  result.top.url = [{ key: `/${domain}-only`, hits: 1, bytes: 100, errors: 0, avg_ms: 1 }]
  result.top.ip = [{ key: '203.0.113.1', hits: 1, bytes: 100, errors: 0, avg_ms: 1 }]
  return result
}

test('switching sites ignores delayed report, log and live responses', async ({ page }) => {
  let release!: () => void
  const held = new Promise<void>(resolve => { release = resolve })
  const completed: string[] = []
  const started: string[] = []
  for (const endpoint of ['sitemonitor', 'sitemonitor/logs', 'sitemonitor/live']) {
    await page.route(`**/api/v1/${endpoint}?**`, async route => {
      const domain = new URL(route.request().url()).searchParams.get('domain')!
      if (domain === 'a.test') { started.push(endpoint); await held }
      const json = endpoint === 'sitemonitor' ? report(domain) : endpoint.endsWith('/logs')
        ? { items: [{ time: 1796184000, ip: '203.0.113.1', host: domain, method: 'GET', path: `/recent-${domain}`, status: 200, bytes: 100, duration: .01, ua: 'Synthetic' }] }
        : { at: 1796184000, steps: [1796184000], qps: [domain === 'a.test' ? 1 : 42], bps: [100] }
      await route.fulfill({ json })
      if (domain === 'a.test') completed.push(endpoint)
    })
  }
  await page.goto('/site-monitor?domain=a.test')
  await expect.poll(() => started.length).toBe(3)
  await page.locator('#main-content .n-select').first().click()
  await page.locator('.n-base-select-option').filter({ hasText: 'b.test' }).click()
  await expect(page.getByText('/b.test-only', { exact: true })).toBeVisible()
  const qps = page.locator('.metric').filter({ has: page.locator('span', { hasText: /^QPS$/ }) }).locator('b')
  await expect(qps).toHaveText('42.00')
  release()
  await expect.poll(() => completed.length).toBe(3)
  await expect(page).toHaveURL(/domain=b.test/)
  await expect(page.getByText('/b.test-only', { exact: true })).toBeVisible()
  await expect(page.getByText('/a.test-only', { exact: true })).toHaveCount(0)
  await expect(page.getByText('/recent-a.test', { exact: true })).toHaveCount(0)
  await expect(qps).toHaveText('42.00')
})

test('IP drill-down sends the selected site', async ({ page }) => {
  await page.route('**/api/v1/sitemonitor?**', route => route.fulfill({ json: report(new URL(route.request().url()).searchParams.get('domain')!) }))
  await page.route('**/api/v1/sitemonitor/ip?**', route => route.fulfill({ json: { activity: { summary: { hits: 1, bytes: 100, errors: 0, avg_ms: 1 }, requests: [] }, events: [] } }))
  await page.goto('/site-monitor?domain=a.test')
  await page.locator('.n-tabs-tab[data-name="ip"]').click()
  const request = page.waitForRequest(r => r.url().includes('/sitemonitor/ip?'))
  await page.locator('.n-tab-pane').filter({ visible: true }).getByText('203.0.113.1', { exact: true }).first().click()
  expect(new URL((await request).url()).searchParams.get('domain')).toBe('a.test')
  await expect(page.locator('.ip-activity')).toBeVisible()
})
