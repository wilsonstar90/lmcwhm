import { test, expect, type Page } from '@playwright/test'

test.use({ serviceWorkers: 'block' })
test.beforeEach(async ({ page }, info) => {
  test.skip(info.project.name === 'desktop')
  await page.addInitScript(() => localStorage.setItem('lmcwhm.lang', 'en'))
})

async function readableFields(page: Page) {
  const fields = page.locator('input:not([type="checkbox"]):not([type="radio"]):not([type="file"]):not([type="hidden"]):not([type="range"]), textarea, select, [contenteditable="true"]')
  const small = await fields.evaluateAll(elements => elements.filter(el => {
    const field = el as HTMLInputElement
    return field.getClientRects().length && !field.disabled && parseFloat(getComputedStyle(field).fontSize) < 16
  }).map(el => ({ field: el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.className, font: getComputedStyle(el).fontSize })))
  expect(small, 'Portable text fields need at least 16px text to avoid iOS focus zoom').toEqual([])
}

for (const route of ['/files','/website','/site-monitor','/settings','/security','/ai','/database','/cron','/backup']) {
  test(`portable input typography: ${route}`, async ({ page }) => {
    await page.goto(route)
    await expect(page.locator('#main-content')).toBeVisible()
    await expect(page.locator('#boot')).toHaveCount(0)
    await readableFields(page)
    const viewport = await page.locator('meta[name="viewport"]').getAttribute('content')
    expect(viewport).toContain('width=device-width')
    expect(viewport).not.toMatch(/user-scalable\s*=\s*no|maximum-scale\s*=\s*1(?:[,.\s]|$)/i)
  })
}

test('file rename and editor search keep portable input text readable', async ({page}, info) => {
  test.skip(info.project.name === 'tablet')
  await page.goto('/files')
  await page.getByRole('button',{name:'Actions for index.php',exact:true}).click()
  await page.locator('.n-dropdown-option-body').filter({hasText:/^Rename$/}).click()
  await expect(page.locator('.n-modal input')).toBeVisible()
  await readableFields(page)
  await page.locator('.n-modal').getByRole('button',{name:'Cancel',exact:true}).click()
  await page.getByRole('button',{name:'Open index.php',exact:true}).click()
  await expect(page.locator('.cm-content')).toBeVisible()
  await readableFields(page)
  await page.locator('.cm-content').click()
  await page.keyboard.press('ControlOrMeta+f')
  await expect(page.locator('.cm-search input[name="search"]')).toBeVisible()
  await readableFields(page)
})

test('compact file search expands from an icon and restores the full list when closed',async({page})=>{
  await page.goto('/files')
  await expect(page.locator('.mobile-files')).toBeVisible()
  const search=page.getByRole('textbox',{name:'Search files / folders',exact:true})
  await expect(search).toHaveCount(0)
  const path=page.locator('.pathbar'), initial=(await path.boundingBox())!.height
  await page.getByRole('button',{name:'Search files / folders',exact:true}).click()
  await expect(search).toBeFocused()
  expect(await search.evaluate(el=>parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16)
  expect((await path.boundingBox())!.height).toBeGreaterThan(initial)
  await search.fill('index.php');await expect(page.locator('.file-row')).toHaveCount(1)
  await page.getByRole('button',{name:'Clear and hide search',exact:true}).click()
  await expect(search).toHaveCount(0)
  await expect(page.locator('.file-row').first()).toContainText('public')
  const toggle=page.getByRole('button',{name:'Search files / folders',exact:true})
  await toggle.click();await search.fill('nothing-matches');await search.press('Escape')
  await expect(search).toHaveCount(0);await expect(toggle).toBeFocused()
  await page.screenshot({path:test.info().outputPath('compact-file-search.png')})
})
