import { test, expect } from '@playwright/test'

test.use({serviceWorkers:'block'})
test('alert center saves the WAF-only novel-block rule with selected channels', async ({page}) => {
  await page.addInitScript(()=>localStorage.setItem('lmcwhm.lang','en'))
  const rules: unknown[]=[]
  await page.route('**/api/v1/alerts/channels',route=>route.fulfill({json:{items:[{id:1,name:'Synthetic channel',kind:'webhook',config:{},enabled:true}]}}))
  await page.route('**/api/v1/alerts/rules',async route=>{
    if(route.request().method()==='POST'){
      const rule=route.request().postDataJSON()
      expect(rule.kind).toBe('firewall_ban')
      expect(rule.channels).toEqual([1])
      expect(rule.enabled).toBe(true)
      rules.push({...rule,id:1,active:0})
      await route.fulfill({json:rules[0]})
    }else await route.fulfill({json:{items:rules}})
  })
  await page.goto('/alerts')
  await page.getByRole('button',{name:'New rule',exact:true}).click()
  const dialog=page.locator('.n-modal')
  await dialog.locator('.n-select').first().click()
  const option=page.locator('.n-base-select-option').filter({hasText:/^WAF auto-ban outside other IP blocklists$/})
  if(!await option.count()) await page.locator('.n-base-select-menu .v-vl').evaluate(el=>el.scrollTop=350)
  await option.click()
  await expect(dialog.locator('input').filter({visible:true}).first()).toHaveValue('WAF auto-ban outside other IP blocklists')
  await dialog.getByRole('button',{name:'Save',exact:true}).click()
  await expect(dialog).toBeHidden()
  await expect(page.locator('.n-data-table')).toContainText('Manual, MCP, other auto-bans, list synchronisation and renewals do not notify.')
  expect(rules).toHaveLength(1)
})
