import { test, expect } from '@playwright/test'

const token = (client: string) => ({id:1,name:'Synthetic token',hint:'fixture',scope:'read',mcp_id:'00000000-0000-4000-8000-000000000001',client,ips:[],expires_at:0,last_used:0,last_ip:'',created_at:1,disabled:false,recoverable:true})
test.use({serviceWorkers:'block'})
test.beforeEach(async ({page}) => {
  await page.addInitScript(() => localStorage.setItem('lmcwhm.lang','en'))
  await page.route('**/api/v1/tokens/1/secret', route => route.fulfill({json:{secret:'synthetic-credential'}}))
})
for (const client of ['kimi','deepseek','claude','chatgpt','codex']) {
  test(`restricted ${client} token locks the connection prompt`, async ({page}) => {
    await page.route('**/api/v1/tokens', route => route.fulfill({json:{items:[token(client)]}}))
    await page.goto('/ai')
    await page.locator('.n-tabs-tab').filter({hasText:/^MCP$/}).click()
    await page.getByRole('button',{name:'Token / Prompt',exact:true}).click()
    const select=page.getByTestId('mcp-prompt-client')
    await expect(select.locator('.n-base-selection')).toHaveClass(/n-base-selection--disabled/)
    const prompt=page.locator('pre').filter({hasText:'Configure and connect'})
    await expect(prompt).toContainText('synthetic-credential')
    await expect(prompt).toContainText('https://127.0.0.1/mcp/00000000-0000-4000-8000-000000000001')
    await expect(prompt).not.toContainText(':8888')
    if (client==='kimi') await expect(prompt).toContainText('~/.kimi-code/mcp.json')
    if (client==='claude') {await expect(prompt).toContainText('Bearer ${LMCWHM_TOKEN}');await expect(prompt).not.toContainText('claude mcp add --transport')}
    if (client==='deepseek') await expect(prompt).toContainText('Identify the actual MCP client first')
    if (client==='chatgpt') {await expect(prompt).toContainText('ChatGPT desktop');await expect(prompt).toContainText('ChatGPT web/hosted chats');await expect(prompt).toContainText('bearer_token_env_var')}
    await expect(page.getByRole('button',{name:'Copy connection prompt',exact:true})).toBeEnabled()
  })
}
test('any-agent token offers the four current prompts', async ({page}) => {
  await page.route('**/api/v1/tokens', route => route.fulfill({json:{items:[token('any')]}}))
  await page.goto('/ai')
  await page.locator('.n-tabs-tab').filter({hasText:/^MCP$/}).click()
  await page.getByRole('button',{name:'Token / Prompt',exact:true}).click()
  const select=page.getByTestId('mcp-prompt-client')
  await expect(select.locator('.n-base-selection')).not.toHaveClass(/n-base-selection--disabled/)
  for (const name of ['Kimi','DeepSeek','Claude','ChatGPT']) {
    await select.click()
    await expect(page.locator('.n-base-select-option')).toHaveCount(4)
    await page.locator('.n-base-select-option').filter({hasText:new RegExp(`^${name}$`)}).click()
    await expect(page.locator('pre').filter({hasText:'Configure and connect'})).toContainText(`using ${name} for`)
  }
})

test('new tokens offer ChatGPT and never offer legacy Codex', async ({page}) => {
  await page.route('**/api/v1/tokens', route => route.fulfill({json:{items:[token('codex')]}}))
  await page.goto('/ai')
  await page.locator('.n-tabs-tab').filter({hasText:/^MCP$/}).click()
  await page.getByRole('button',{name:'New API token',exact:true}).click()
  await page.locator('.n-modal .n-select').nth(1).click()
  await expect(page.locator('.n-base-select-option')).toHaveCount(5)
  await expect(page.locator('.n-base-select-option').filter({hasText:/^ChatGPT$/})).toBeVisible()
  await expect(page.locator('.n-base-select-option').filter({hasText:/Codex/})).toHaveCount(0)
})

test('token names retain a readable column on narrow screens',async({page})=>{
  await page.route('**/api/v1/tokens',route=>route.fulfill({json:{items:[{...token('any'),name:'Kimi Code'},{...token('kimi'),id:2,name:'Second Kimi Code'}]}}))
  await page.goto('/ai');await page.locator('.n-tabs-tab').filter({hasText:/^MCP$/}).click()
  const name=page.locator('.n-data-table-td b').filter({hasText:/^Kimi Code$/})
  await expect(name).toBeVisible()
  const cell=await name.evaluate(el=>({width:el.closest('td')!.getBoundingClientRect().width,textHeight:el.getBoundingClientRect().height}))
  expect(cell.width).toBeGreaterThanOrEqual(180)
  expect(cell.textHeight).toBeLessThanOrEqual(32)
  expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1)
  await page.getByRole('button',{name:'Token / Prompt',exact:true}).first().click()
  await expect(page.locator('.n-modal .n-card-header__main')).toContainText('Kimi Code')
})
