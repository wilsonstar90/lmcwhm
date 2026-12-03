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

test('scoped exemption submits only the selected exemption and expiry', async ({ page }) => {
  const entries: any[] = []
  await page.route('**/api/v1/firewall/policy*', route => route.fulfill({ json: { exemptions: entries, decisions: [], total: 0, limit: 50, apply: {} } }))
  await page.route('**/api/v1/firewall/exemptions', async route => { entries.push({ ...route.request().postDataJSON(), id: 1 }); await route.fulfill({ json: entries[0] }) })
  await page.goto('/security?tab=ips')
  const card = page.locator('.n-card').filter({ hasText: 'Scoped IP exemptions' })
  await card.getByPlaceholder('IP / CIDR').fill('198.51.100.7')
  await card.getByRole('button', { name: 'Create', exact: true }).click()
  await expect.poll(() => entries.length).toBe(1)
  expect(entries[0].scope).toBe('autoban')
  expect(entries[0].expires_at).toBeGreaterThan(Date.now() / 1000)
  await expect(card.locator('.n-data-table')).toContainText('198.51.100.7')
})
