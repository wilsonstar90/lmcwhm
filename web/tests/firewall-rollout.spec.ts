import { test, expect } from '@playwright/test'

test.use({ serviceWorkers: 'block' })
const prot = { on: true, observe: false, fake_spider: false, cdn: false, idc: false, crawler: false, cc: 20 }
const site = { domain: 'review.example.test', aliases: [], type: 'static', supported: true, proxied: false, protect: prot, blocked: 0, blocked_24h: 0 }

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('lmcwhm.lang', 'en'))
  await page.route('**/api/v1/protect/sites', route => route.fulfill({ json: { sites: [site], info: { rules_on: false, spiders: [], has_asn: false } } }))
})

test('site auto-ban overrides preserve default observation and server scope', async ({ page }) => {
  let saved: any
  await page.route('**/api/v1/security/autoban', async route => {
    const original = { enabled: true, scope: 'site', mode: 'observe', sites: {}, window: 5, threshold: 10, ban_minutes: 60, sources: ['waf'] }
    if (route.request().method() === 'PUT') saved = route.request().postDataJSON()
    await route.fulfill({ json: saved ?? original })
  })
  await page.goto('/security?tab=events')
  const editor = page.locator('.ab')
  await editor.locator('.n-select').nth(1).click()
  await page.locator('.n-base-select-option').filter({ hasText: /^review\.example\.test$/ }).click()
  await editor.locator('.n-select').nth(2).click()
  await page.locator('.n-base-select-option').filter({ hasText: /^Enforce$/ }).click()
  await editor.getByRole('button', { name: 'Save', exact: true }).click()
  await expect.poll(() => saved?.sites['review.example.test']?.mode).toBe('enforce')
  expect(saved.scope).toBe('site')
  expect(saved.mode).toBe('observe')
  expect(saved.sites['review.example.test'].threshold).toBe(10)
  await expect(page.getByText('Auto-ban decisions', { exact: true })).toBeVisible()
})

test('website rollout previews without applying and requires explicit confirmation', async ({ page }) => {
  let writes = 0
  let current = { ...prot }
  await page.route('**/api/v1/protect/sites', async route => {
    if (route.request().method() === 'PUT') { writes++; expect(route.request().postDataJSON().version).toBe('synthetic-version'); current = route.request().postDataJSON().items[site.domain]; await route.fulfill({ json: { ok: true } }); return }
    await route.fulfill({ json: { sites: [{ ...site, protect: current }], info: { rules_on: false, spiders: [], has_asn: false } } })
  })
  await page.route('**/api/v1/protect/sites/preview', route => route.fulfill({ json: { applied: false, version: 'synthetic-version', changes: [{ site: site.domain, before: current, after: route.request().postDataJSON().items[site.domain] }] } }))
  await page.goto('/security?tab=protect')
  const choose = async () => {
    const select = page.locator('.n-data-table .n-select').first()
    await select.scrollIntoViewIfNeeded(); await select.click()
    await page.locator('.n-base-select-option').filter({ hasText: /^Observe$/ }).click()
    await expect(page.getByText('Review website protection changes', { exact: true })).toBeVisible()
  }
  await choose()
  const modal = page.locator('.n-modal')
  await expect(modal).toContainText('Enforce → Observe')
  expect(writes).toBe(0)
  await modal.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(modal).toBeHidden()
  expect(writes).toBe(0)
  await choose()
  await modal.getByRole('button', { name: 'Confirm', exact: true }).click()
  await expect.poll(() => writes).toBe(1)
  expect(current.observe).toBe(true)
})

test('manual whitelist is unified without a scoped exemption editor', async ({ page }) => {
  await page.goto('/security?tab=ips')
  await expect(page.getByText('Scoped IP exemptions', { exact: true })).toHaveCount(0)
  await expect(page.getByText(/One manual IP list applies/)).toBeVisible()
})

test('history restore uses preview and preserves version before writing', async ({ page }) => {
  let writes = 0
  await page.route('**/api/v1/protect/sites/history*', route => route.fulfill({ json: { items: [{ id: 2, created_at: 1700000000, before: { [site.domain]: { ...prot, observe: true } }, after: { [site.domain]: prot } }] } }))
  await page.route('**/api/v1/protect/sites/preview', route => route.fulfill({ json: { version: 'restored-version', changes: [{ site: site.domain, before: prot, after: route.request().postDataJSON().items[site.domain] }] } }))
  await page.route('**/api/v1/protect/sites', async route => {
    if (route.request().method() === 'PUT') { writes++; expect(route.request().postDataJSON().version).toBe('restored-version'); expect(Object.keys(route.request().postDataJSON().items)).toEqual([site.domain]); await route.fulfill({ json: { ok: true } }); return }
    await route.fulfill({ json: { sites: [site], info: { rules_on: false, spiders: [], has_asn: false } } })
  })
  await page.goto('/security?tab=protect')
  await page.getByRole('button', { name: 'Policy versions', exact: true }).click()
  await page.locator('.n-modal').getByRole('button', { name: 'Review website protection changes', exact: true }).click()
  const modal = page.locator('.n-modal').filter({ hasText: 'Policy comparison only.' })
  await expect(modal).toContainText('Enforce → Observe')
  expect(writes).toBe(0)
  await modal.getByRole('button', { name: 'Confirm', exact: true }).click()
  await expect.poll(() => writes).toBe(1)
})

test('legacy migration preview requires confirmation and shows resolved visitor', async ({ page }) => {
  let writes = 0
  await page.route('**/api/v1/settings/firewall-migration', async route => {
    if (route.request().method() === 'POST') { writes++; const data = route.request().postDataJSON(); expect(data).toEqual({ version: 'migration-version', login: true, autoban: true }); await route.fulfill({ json: { ok: true } }); return }
    await route.fulfill({ json: { version: 'migration-version', current: { login_scope: 'ip', autoban_scope: 'global', autoban_mode: 'enforce' }, address: { Peer: '192.0.2.1', Client: '198.51.100.7', known: true, source: 'CF-Connecting-IP' } } })
  })
  await page.goto('/security?tab=firewall')
  await expect(page.getByText('Resolved visitor IP: 198.51.100.7', { exact: false })).toBeVisible()
  const open = page.getByRole('button', { name: 'Preview safer legacy settings', exact: true })
  await open.click()
  const modal = page.locator('.n-modal')
  await expect(modal).toContainText('global / enforce → site / observe')
  expect(writes).toBe(0)
  await modal.getByRole('button', { name: 'Cancel', exact: true }).click()
  expect(writes).toBe(0)
  await open.click()
  await modal.getByRole('button', { name: 'Confirm', exact: true }).click()
  await expect.poll(() => writes).toBe(1)
})
