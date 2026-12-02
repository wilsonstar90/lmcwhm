import {test,expect} from '@playwright/test'
test.use({serviceWorkers:'block'})
const containers=['running','exited','paused','created'].map((state,index)=>({id:'synthetic-'+index,name:['web-alpha','db-beta','cache-gamma','job-delta'][index],image:['nginx:latest','postgres:17','redis:7','alpine:3'][index],state,status:state,project:'fixture',remark:'',ports:'',created:'synthetic',created_at:1,managed:false}))
test.beforeEach(async({page})=>{
 await page.addInitScript(()=>{localStorage.setItem('lmcwhm.lang','en');if(!localStorage.getItem('lmcwhm.theme'))localStorage.setItem('lmcwhm.theme','dark')})
 await page.route('**/api/v1/docker/containers?**',r=>r.fulfill({json:{items:containers}}))
})
test('container search expands and closes without resetting the state filter',async({page},info)=>{
 await page.goto('/docker')
 const cards=page.locator('.cards > .card'),tools=page.locator('.search-tools'),search=tools.getByRole('textbox',{name:'Search name / image',exact:true}),toggle=tools.getByRole('button',{name:'Search containers',exact:true})
 await expect(cards).toHaveCount(4);await expect(search).toHaveCount(0)
 await expect(toggle).toHaveAttribute('aria-expanded','false')
 await page.getByRole('radio',{name:'Stopped 2',exact:true}).locator('..').click();await expect(cards).toHaveCount(2)
 await toggle.click();await expect(search).toBeFocused()
 if(info.project.name!=='desktop')expect(await search.evaluate(el=>parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16)
 await search.fill('postgres');await expect(cards).toHaveCount(1);await expect(cards.first()).toContainText('db-beta')
 await tools.getByRole('button',{name:'Clear and hide search',exact:true}).click()
 await expect(search).toHaveCount(0);await expect(cards).toHaveCount(2);await expect(toggle).toBeFocused()
 await expect(page.getByRole('radio',{name:'Stopped 2',exact:true})).toBeChecked()
 await toggle.click();await search.fill('nothing-matches');await expect(cards).toHaveCount(0)
 await search.press('Escape');await expect(search).toHaveCount(0);await expect(cards).toHaveCount(2);await expect(toggle).toBeFocused()
 await toggle.click();await search.fill('job-delta')
 await page.setViewportSize({width:info.project.name==='desktop'?390:1100,height:page.viewportSize()!.height})
 await expect(search).toHaveValue('job-delta');await expect(cards).toHaveCount(1)
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1)
})
test('container state highlights follow selection without detached separator lines',async({page},info)=>{
 let mutations=0
 page.on('request',r=>{if(r.url().includes('/api/')&&['POST','PUT','PATCH','DELETE'].includes(r.method()))mutations++})
 await page.goto('/docker')
 const group=page.locator('.state-filters'),cards=page.locator('.cards > .card')
 await expect(group.getByRole('radio')).toHaveCount(4);await expect(cards).toHaveCount(4)
 for(const [name,total] of [['Running 1',1],['Stopped 2',2],['Paused 1',1],['All 4',4]] as const){
  const radio=group.getByRole('radio',{name,exact:true})
  await radio.locator('..').click();await expect(radio).toBeChecked();await expect(cards).toHaveCount(total)
  await expect(group.locator('.n-radio-button--checked')).toHaveCount(1)
  await expect(group.locator('.n-radio-group__splitor:visible')).toHaveCount(0)
  await expect.poll(()=>group.evaluate(el=>getComputedStyle(el.querySelector('.n-radio-button--checked')!).backgroundColor!==getComputedStyle(el.querySelector('.n-radio-button:not(.n-radio-button--checked)')!).backgroundColor)).toBe(true)
  const geometry=await group.evaluate(el=>{const g=el.getBoundingClientRect();return Array.from(el.querySelectorAll('.n-radio-button')).map(button=>{const b=button.getBoundingClientRect(),style=getComputedStyle(button);return {inside:b.bottom<=g.bottom+1&&b.right<=g.right+1,height:b.height,radius:style.borderRadius,stateRadius:getComputedStyle(button.querySelector('.n-radio-button__state-border')!).borderRadius}})})
  for(const button of geometry){expect(button.inside).toBe(true);expect(button.height).toBeGreaterThanOrEqual(44);expect(button.radius).toBe('7px');expect(button.stateRadius).toBe('7px')}
 }
 if(info.project.name==='iphone-14-pro-max'){
  await expect.poll(()=>group.evaluate(el=>el.getAnimations({subtree:true}).filter(animation=>animation.playState==='running').length)).toBe(0)
  await page.locator('.bar').screenshot({path:info.outputPath('container-toolbar.png')})
 }
 for(const theme of ['light','dark']){
  await page.evaluate(value=>localStorage.setItem('lmcwhm.theme',value),theme);await page.reload()
  const all=group.getByRole('radio',{name:'All 4',exact:true});await all.focus();await all.press('ArrowRight')
  await expect(group.getByRole('radio',{name:'Running 1',exact:true})).toBeChecked()
  await expect(group.locator('.n-radio-button--focus .n-radio-button__state-border')).toBeVisible()
 }
 expect(mutations).toBe(0)
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1)
})
