import {test,expect} from '@playwright/test'
import {reviewSite} from './fixtures.mjs'

test.use({serviceWorkers:'block'})
test.beforeEach(async({page})=>{
 await page.addInitScript(()=>!localStorage.getItem('lmcwhm.lang')&&localStorage.setItem('lmcwhm.lang','en'))
 await page.route('**/api/v1/sites',r=>r.fulfill({json:{items:[
  {...reviewSite,category:'Production',aliases:['alias.example.test'],remark:'Alpha project',root:'/www/alpha'},
  {...reviewSite,id:8,domain:'second.example.test',category:'Staging',remark:'Beta project',root:'/www/beta'}
 ]}}))
 await page.route('**/api/v1/sites/categories',r=>r.fulfill({json:{items:['Production','Staging']}}))
})

test('website toolbar has no category filter and expands search only on request',async({page},info)=>{
 await page.goto('/website')
 const bar=page.locator('.bar'),search=bar.getByRole('textbox',{name:'Domain, remark or root',exact:true})
 const toggle=bar.getByRole('button',{name:'Search websites',exact:true})
 const rows=page.locator('.website-table tbody tr')
 await expect(rows).toHaveCount(2)
 await expect(bar.locator('.n-select')).toHaveCount(0)
 await expect(search).toHaveCount(0)
 await expect(toggle).toHaveAttribute('aria-expanded','false')
 const controls=await toggle.getAttribute('aria-controls')
 if(info.project.name==='iphone-14-pro-max')await bar.screenshot({path:info.outputPath('website-toolbar.png')})
 await toggle.click();await expect(search).toBeFocused()
 await expect(bar.getByRole('button',{name:'Clear and hide search',exact:true})).toHaveAttribute('aria-expanded','true')
 expect(await page.locator('#'+controls).count()).toBe(1)
 if(info.project.name!=='desktop')expect(await search.evaluate(el=>parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16)
 for(const query of ['review.example.test','alias.example.test','alpha project','/www/alpha']){
  await search.fill(query);await expect(rows).toHaveCount(1);await expect(rows.first()).toContainText('review.example.test')
 }
 await bar.getByRole('button',{name:'Clear and hide search',exact:true}).click()
 await expect(search).toHaveCount(0);await expect(rows).toHaveCount(2);await expect(toggle).toBeFocused()
 await toggle.click();await search.fill('no-matching-website')
 await expect(page.locator('.website-table .n-empty')).toBeVisible()
 await search.press('Escape');await expect(search).toHaveCount(0);await expect(rows).toHaveCount(2);await expect(toggle).toBeFocused()
 await expect(bar.getByRole('button',{name:'Refresh',exact:true})).toBeVisible()
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1)
})

test('website search remains usable in all languages and across layout changes',async({page})=>{
 await page.goto('/website')
 const bar=page.locator('.bar')
 for(const language of ['zh-HK','zh-TW','zh-CN','en','ja']){
  await page.evaluate(lang=>localStorage.setItem('lmcwhm.lang',lang),language)
  await page.reload({waitUntil:'domcontentloaded'})
  await expect(bar.locator('.n-select')).toHaveCount(0)
  await expect(bar.locator('.search')).toHaveCount(0)
  const toggle=bar.locator('.search-toggle')
  await toggle.click()
  const input=bar.locator('.search input')
  await expect(input).toBeFocused();await input.fill('second.example.test')
  await expect(page.locator('.website-table tbody tr')).toHaveCount(1)
  expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1)
  await toggle.click();await expect(bar.locator('.search')).toHaveCount(0)
 }
 await bar.locator('.search-toggle').click()
 const input=bar.locator('.search input')
 await input.fill('second.example.test')
 const viewport=page.viewportSize()!
 await page.setViewportSize({width:viewport.width<768?1100:390,height:viewport.height})
 await expect(input).toHaveValue('second.example.test')
 await expect(page.locator('.website-table tbody tr')).toHaveCount(1)
 await bar.locator('.search-toggle').click()
 await expect(page.locator('.website-table tbody tr')).toHaveCount(2)
})
