import { test, expect } from '@playwright/test'
import { user, reviewSite, wordpressInfo, fixtures } from './fixtures.mjs'

test.beforeEach(async ({ page }, info) => {
  await page.addInitScript((pwa) => {
    if (!localStorage.getItem('lmcwhm.lang')) localStorage.setItem('lmcwhm.lang', 'en')
    // Safari standalone and a portrait screen with a resizable CSS viewport.
    if (pwa) Object.defineProperty(navigator, 'standalone', {value:true})
  }, ['pwa-small','iphone-14-pro-max','ipad-mini'].includes(info.project.name))
})

const routes = ['/', '/website', '/domains', '/database', '/docker', '/appstore', '/files', '/ftp', '/terminal', '/cron', '/backup', '/security', '/monitor', '/site-monitor', '/alerts', '/logs', '/mail', '/toolbox', '/ai', '/settings', '/api-docs']
for (const route of routes) test('page fits and renders: '+route, async ({page}) => {
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  await page.goto(route)
  await expect(page.locator('#main-content')).toBeVisible()
  await expect(page.locator('h1')).not.toBeEmpty()
  await expect(page.locator('#boot')).toHaveCount(0)
  await page.waitForTimeout(200)
  expect(errors).toEqual([])
  const overflow = await page.locator('#main-content').evaluate(el => ({width:el.clientWidth,scroll:el.scrollWidth}))
  expect(overflow.scroll).toBeLessThanOrEqual(overflow.width + 1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width + 1)
})

test.describe('sign-in transport', () => {
  // Playwright cannot intercept requests handled by a Service Worker.
  test.use({ serviceWorkers: 'block' })
test('login submits once and labels support keyboard/autofill', async ({page}) => {
  let signedIn = false, count = 0
  await page.route('**/api/v1/auth/me', route => route.fulfill({status:signedIn?200:401,json:signedIn?{user,csrf:'fixture'}:{code:'auth.no_session'}}))
  await page.route('**/api/v1/auth/login', async route => { count++; await new Promise(r=>setTimeout(r,150)); signedIn=true; await route.fulfill({json:{user,csrf:'fixture'}}) })
  await page.goto('/login')
  await page.getByLabel('Username', {exact:true}).fill('reviewer')
  await page.getByLabel('Password', {exact:true}).fill('synthetic-test-password')
  await page.getByRole('button',{name:'Sign in',exact:true}).click()
  await expect(page.locator('#main-content')).toBeVisible()
  expect(count).toBe(1)
})

})

test('viewport changes preserve an in-progress settings form', async ({page}) => {
  await page.goto('/settings')
  const input=page.locator('input').filter({visible:true}).first()
  await expect(input).toBeVisible()
  await input.fill('Unsaved review label')
  for (const width of [390,834,1280,768,767]) {
    await page.setViewportSize({width,height:900})
    await expect(page.locator('input').filter({visible:true}).first()).toHaveValue('Unsaved review label')
  }
})

test('tablet shortcuts respect permissions and hidden menu entries', async ({page}) => {
  await page.setViewportSize({width:834,height:1112})
  await page.addInitScript(() => { Object.defineProperty(screen, 'width', {value:834}); Object.defineProperty(screen, 'height', {value:1112}) })
  await page.route('**/api/v1/auth/me',route=>route.fulfill({json:{user:{...user,is_admin:false,perms:['files']},csrf:'fixture'}}))
  await page.goto('/files')
  await expect(page.locator('.quick-nav a[href="/files"]')).toBeVisible()
  await expect(page.locator('.quick-nav a[href="/security"]')).toHaveCount(0)
  await expect(page.locator('.quick-nav a[href="/website"]')).toHaveCount(0)
})

test('touch files open in one tap and row actions allow rename', async ({page}, info) => {
  test.skip(!['mobile','pwa-small','iphone-14-pro-max','ipad-mini'].includes(info.project.name))
  await page.goto('/files')
  await expect(page.getByRole('button',{name:'Open public',exact:true})).toBeVisible()
  await page.getByRole('button',{name:'Open public',exact:true}).tap()
  await expect(page).toHaveURL(/path=.*public/)
  await page.getByRole('button',{name:'Actions for index.php',exact:true}).tap()
  await page.locator('.n-dropdown-option-body').filter({hasText:/^Rename$/}).click()
  const modal=page.locator('.n-modal')
  await expect(modal).toBeVisible()
  await expect(modal.locator('input')).toHaveValue('index.php')
  await modal.getByRole('button',{name:'Cancel',exact:true}).click()
  await page.getByRole('button',{name:'Open index.php',exact:true}).tap()
  await expect(page.locator('.win')).toBeVisible()
  await expect(page.locator('.win .tree')).toHaveCount(0)
  await expect(page.locator('.cm-content')).toContainText('Review fixture')
  const box=await page.locator('.win').boundingBox()
  expect(box!.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  expect(box!.height).toBeLessThanOrEqual(page.viewportSize()!.height + 1)
})

test('mobile selection is independent of opening and keeps actions visible', async ({page},info) => {
  test.skip(!['mobile','pwa-small','iphone-14-pro-max','ipad-mini'].includes(info.project.name))
  await page.goto('/files')
  await page.getByRole('button',{name:'Select files',exact:true}).tap()
  await page.getByRole('checkbox',{name:'Select index.php',exact:true}).check()
  await expect(page.locator('.is-selected .file-name')).toHaveText('index.php')
  await expect(page.locator('.win')).toHaveCount(0)
  const list = await page.locator('.mobile-files').boundingBox()
  expect(list!.height).toBeGreaterThan(100)
  expect(list!.y+list!.height).toBeLessThanOrEqual(page.viewportSize()!.height + 1)
})

test('PWA refresh preserves registration and push subscription', async ({page}) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator,'serviceWorker',{value:{getRegistrations:async()=>[{update:async()=>localStorage.setItem('review.updated','yes'),unregister:async()=>localStorage.setItem('review.unregistered','yes')}],register:async()=>({})},configurable:true})
  })
  await page.goto('/files')
  await page.getByRole('button',{name:'Refresh app',exact:true}).click()
  // A successful refresh destroys the old JS context; retry in the new page.
  await expect.poll(()=>page.evaluate(()=>[localStorage.getItem('review.updated'),localStorage.getItem('review.unregistered')]).catch(()=>[])).toEqual(['yes',null])
})

test('file upload stays on screen and sends the selected file', async ({page},info) => {
  test.skip(!['mobile','pwa-small','iphone-14-pro-max','ipad-mini'].includes(info.project.name))
  await page.goto('/files')
  await page.getByRole('button',{name:'Upload',exact:true}).click()
  const modal=page.locator('.n-modal').filter({has:page.locator('input[type=file]')})
  await modal.locator('input[type=file]:not([webkitdirectory])').setInputFiles({name:'mobile-upload.txt',mimeType:'text/plain',buffer:Buffer.from('review upload')})
  await expect(modal.locator('.q')).toContainText('mobile-upload.txt')
  const box=await modal.boundingBox()
  expect(box!.x).toBeGreaterThanOrEqual(0)
  expect(box!.x+box!.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  const upload=page.waitForResponse(res=>res.url().includes('/api/v1/files/upload')&&res.request().method()==='POST')
  await modal.getByRole('button',{name:'Start upload',exact:true}).click()
  expect((await (await upload).json()).size).toBe(Buffer.byteLength('review upload'))
  await expect(modal).toHaveCount(0)
})

test('offline PWA reload offers a usable sign-in screen without caching API data', async ({page,context}) => {
  await page.goto('/files')
  await expect(page.locator('.files')).toBeVisible()
  await page.evaluate(async()=>{ await navigator.serviceWorker.ready })
  await expect.poll(()=>page.evaluate(()=>!!navigator.serviceWorker.controller)).toBeTruthy()
  // Populate the file chunk and wait until service-worker cache writes finish.
  await expect.poll(()=>page.evaluate(async()=>{const c=await caches.open('lmcwhm-shell-v7');return (await c.keys()).some(r=>r.url.includes('/assets/Files-'))})).toBeTruthy()
  const apiEntries=await page.evaluate(async()=>{const c=await caches.open('lmcwhm-shell-v7');return (await c.keys()).filter(r=>r.url.includes('/api/')).length})
  expect(apiEntries).toBe(0)
  await context.setOffline(true)
  await page.reload()
  await expect(page.getByLabel('Username',{exact:true})).toBeVisible()
  await expect(page.getByRole('button',{name:'Sign in',exact:true})).toBeDisabled()
  await expect(page.locator('.n-alert')).toContainText('offline')
})


test('target devices keep touch navigation after rotation', async ({page}, info) => {
  test.skip(!['iphone-14-pro-max','ipad-mini'].includes(info.project.name))
  await page.goto('/settings')
  const tablet = info.project.name === 'ipad-mini'
  const kind = tablet ? 'tablet' : 'mobile'
  await expect(page.locator('.panel-shell')).toHaveClass(new RegExp(kind))
  const input = page.locator('input').filter({visible:true}).first()
  await input.fill('Keep this draft on rotation')
  const size = page.viewportSize()!
  await page.setViewportSize({width:size.height,height:size.width})
  await expect(page.locator('.panel-shell')).toHaveClass(new RegExp(kind))
  await expect(page.locator('input').filter({visible:true}).first()).toHaveValue('Keep this draft on rotation')
  expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(size.height)
})


test('account drawer keeps preferences and maintenance usable without nested menus', async ({page}, info) => {
  test.skip(info.project.name === 'desktop')
  const mutations: string[] = []
  page.on('request', req => { if (req.method() === 'POST' && /\/system\/(repair|restart|reboot|update)/.test(req.url())) mutations.push(req.url()) })
  await page.goto('/')
  const trigger = page.getByRole('button', {name:'Account and preferences',exact:true})
  await trigger.click()
  const drawer=page.locator('.account-drawer')
  await expect(drawer).toBeVisible()
  await expect(drawer).not.toContainText('Viewport')
  await drawer.locator('.n-radio-button').filter({hasText:/^Dark$/}).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme','dark')
  await drawer.locator('.n-radio-button').filter({hasText:/^Light$/}).click()
  await expect.poll(async()=>{ const box=await drawer.boundingBox(); return box ? box.x+box.width : Infinity }).toBeLessThanOrEqual(page.viewportSize()!.width+1)
  expect((await drawer.boundingBox())!.x).toBeGreaterThanOrEqual(0)
  await drawer.getByRole('button',{name:'Repair',exact:true}).click()
  await expect(drawer).toBeHidden()
  const modal=page.locator('.n-modal')
  await expect(modal).toBeVisible()
  await modal.getByRole('button',{name:'Cancel',exact:true}).click()
  await expect(modal).toHaveCount(0)
  expect(mutations).toEqual([])
})

test('security categories preserve all tools and hide overview clutter on detail pages', async ({page}) => {
  const errors: string[]=[]
  page.on('pageerror', e=>errors.push(e.message))
  await page.goto('/security')
  await expect(page.locator('.security-tile')).toHaveCount(4)
  await page.getByRole('button',{name:'All statuses',exact:true}).click()
  await expect(page.locator('.security-tile')).toHaveCount(9)
  for(const section of ['firewall','ips','lists','cloud','protect','events','waf','crowdsec','scan','malware','tamper']) {
    await page.goto('/security?tab='+section)
    await expect(page.locator('.security-status')).toHaveCount(0)
    await expect(page.locator('#security-section-'+section)).toBeVisible()
    await expect(page.locator('.security-sections button[aria-current=page]')).toHaveCount(1)
    await page.waitForTimeout(100)
    expect(await page.locator('#main-content').evaluate(el=>el.scrollWidth-el.clientWidth)).toBeLessThanOrEqual(1)
  }
  expect(errors).toEqual([])
})

test('security event details wrap long requests and remain scrollable on touch screens', async ({page}) => {
  await page.goto('/security?tab=events')
  await page.getByRole('button',{name:/^Detail GET /}).click()
  const drawer=page.locator('.detail-drawer')
  await expect(drawer).toBeVisible()
  await expect(drawer).toContainText('Synthetic detection fixture')
  await expect(drawer).toContainText('request-data-')
  const body=drawer.locator('.n-drawer-body-content-wrapper')
  expect(await body.evaluate(el=>el.scrollWidth-el.clientWidth)).toBeLessThanOrEqual(1)
  await expect.poll(async()=>{ const box=await drawer.boundingBox(); return box ? box.x+box.width : Infinity }).toBeLessThanOrEqual(page.viewportSize()!.width+1)
  expect((await drawer.boundingBox())!.x).toBeGreaterThanOrEqual(0)
  await drawer.locator('.n-drawer-header__close').click()
  await expect(drawer).toBeHidden()
})

test('task popup keeps its navigation and close control reachable', async ({page},info) => {
  await page.goto('/files')
  await page.getByRole('button',{name:'Messages',exact:true}).click()
  const modal=page.locator('.task-box')
  await expect(modal).toBeVisible()
  await modal.locator('.side button').filter({hasText:'History'}).click()
  const box=await modal.boundingBox()
  expect(box!.x).toBeGreaterThanOrEqual(0)
  expect(box!.y).toBeGreaterThanOrEqual(0)
  expect(box!.x+box!.width).toBeLessThanOrEqual(page.viewportSize()!.width+1)
  expect(box!.y+box!.height).toBeLessThanOrEqual(page.viewportSize()!.height+1)
  const close=modal.locator('.n-card-header__close')
  if(info.project.name !== 'desktop') { const target=await close.boundingBox(); expect(target!.width).toBeGreaterThanOrEqual(44); expect(target!.height).toBeGreaterThanOrEqual(44) }
  await close.click()
  await expect(modal).toHaveCount(0)
})

test.describe('update popup transport', () => {
  test.use({serviceWorkers:'block'})
  for (const exit of [0,7]) test(`update popup survives resizing and shows ${exit === 0 ? 'completion' : 'failure'} with long logs`, async ({page},info) => {
    let submitted = 0, polls = 0
    await page.route('**/api/v1/system/update**', async route => {
      if(route.request().method() === 'POST') {
        submitted++
        expect(route.request().postDataJSON().password).toBe('synthetic-test-password')
        await route.fulfill({json:{}})
      } else await route.fulfill({json:{current:'v0.28.3',latest:'v0.29.0',newer:true,notes:'Synthetic update',url:'',published_at:'',rollback:''}})
    })
    await page.route('**/api/v1/system/maintenance', route => {
      polls++
      return route.fulfill({json:{running:polls<2,exit:polls<2?-1:exit,version:exit===0?'v0.29.0':'v0.28.3',log:'Synthetic update output\n'+'very-long-log-line-'.repeat(200)+'\n'+Array.from({length:60},(_,i)=>'Step '+i).join('\n')}})
    })
    await page.goto('/files')
    if(info.project.name !== 'desktop') await page.getByRole('button',{name:'Account and preferences',exact:true}).click()
    await page.getByRole('button',{name:'Update',exact:true}).click()
    const confirm=page.locator('.n-modal').filter({has:page.locator('input[type=password]')})
    await expect(confirm).toBeVisible()
    await expect(confirm.getByRole('button',{name:'Confirm',exact:true})).toBeDisabled()
    await confirm.getByLabel('Panel password',{exact:true}).press('Enter')
    expect(submitted).toBe(0)
    await confirm.getByLabel('Panel password',{exact:true}).fill('synthetic-test-password')
    await confirm.getByRole('button',{name:'Confirm',exact:true}).click()
    const progress=page.locator('.n-modal').filter({has:page.locator('.maintenance-log')})
    await expect(progress).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(progress).toBeVisible()
    // The maintenance host stays mounted even when desktop controls change.
    await page.setViewportSize({width:info.project.name==='desktop'?430:932,height:info.project.name==='desktop'?932:430})
    await expect(progress).toBeVisible()
    await expect(progress).toContainText(exit===0?'Finished: now running v0.29.0.':'Failed (exit 7)',{timeout:10000})
    await expect(progress.getByRole('button',{name:'Reload page',exact:true})).toBeInViewport()
    const log=progress.locator('.maintenance-log')
    expect(await log.evaluate(el=>el.scrollWidth-el.clientWidth)).toBeLessThanOrEqual(1)
    expect(submitted).toBe(1)
    await progress.locator('.n-card-header__close').click()
    await expect(progress).toHaveCount(0)
  })
})


test('short-window navigation scrolls to the final item without moving page content', async ({page},info) => {
  const desktop=info.project.name==='desktop'
  await page.setViewportSize({width:desktop?1440:page.viewportSize()!.width,height:420})
  await page.goto('/')
  await expect(page.locator('#boot')).toHaveCount(0)
  if(!desktop) await page.getByRole('button',{name:'Navigation',exact:true}).click()
  const nav=page.locator('#panel-navigation')
  const settings=nav.locator('a[href="/settings"]')
  await expect(settings).not.toBeInViewport()
  const mainTop=await page.locator('#main-content').evaluate(el=>el.scrollTop)
  if(desktop) {
    await expect(nav.locator('.n-scrollbar-rail__scrollbar')).toBeVisible()
    const box=await nav.boundingBox()
    await page.mouse.move(box!.x+100,box!.y+100)
    await page.mouse.wheel(0,2500)
    await expect(settings).toBeInViewport()
    await expect(page.locator('.sidebar-account')).toBeInViewport()
    // The thumb remains visible after the pointer leaves the sidebar.
    await page.mouse.move(1400,30)
    await expect(nav.locator('.n-scrollbar-rail__scrollbar')).toBeVisible()
  } else {
    const scroll=nav.locator('.n-drawer-body .n-scrollbar-container')
    await scroll.evaluate(el=>{el.scrollTop=el.scrollHeight})
    await expect(settings).toBeInViewport()
  }
  expect(await page.locator('#main-content').evaluate(el=>el.scrollTop)).toBe(mainTop)
  await settings.click()
  await expect(page).toHaveURL(/\/settings$/)
})

test.describe('localized table layouts',()=>{
  test.use({serviceWorkers:'block'})
test('incomplete directory responses preserve the current tab and allow retry', async ({page}) => {
  const errors:string[]=[]
  page.on('pageerror',error=>errors.push(error.message))
  await page.goto('/files')
  await expect(page.locator('.file-timestamp').first()).toBeVisible()
  await page.route('**/api/v1/files/list?**',route=>route.fulfill({json:{}}),{times:1})
  await page.getByRole('button',{name:'Refresh',exact:true}).click()
  await expect(page.locator('.n-message').first()).toBeVisible()
  await expect(page.getByRole('tab',{selected:true})).toContainText('wwwroot')
  expect(await page.evaluate(()=>localStorage.getItem('lmcwhm.files.tabs') ?? '')).not.toContain('undefined')
  const response=page.waitForResponse(res=>res.url().includes('/files/list?'))
  await page.getByRole('button',{name:'Refresh',exact:true}).click()
  expect(new URL((await response).url()).searchParams.get('path')).toBe('/www/wwwroot')
  await expect(page.locator('.file-timestamp').first()).toBeVisible()
  expect(errors).toEqual([])
})

test('scheduled task next last and history dates use two lines while retaining status',async({page})=>{
  await page.addInitScript(()=>localStorage.setItem('lmcwhm.lang','zh-HK'))
  let mutations=0
  page.on('request',req=>{if(req.method()==='POST'&&req.url().includes('/cron'))mutations++})
  const run={id:10,job_id:1,started_at:1796195999,duration_ms:123,status:'success',exit_code:0,output:'Synthetic output',manual:false}
  const job={id:1,name:'Synthetic schedule',remark:'',type:'shell',schedule:'0 3 * * *',command:'',enabled:true,timeout:60,next:1796282399,running:false,last:run}
  await page.route('**/api/v1/cron',route=>route.fulfill({json:{items:[job,{...job,id:2,name:'Disabled schedule',enabled:false,last:null}]}}))
  await page.route('**/api/v1/cron/1/runs?**',route=>route.fulfill({json:{items:[run]}}))
  await page.goto('/cron')
  const row=page.locator('.n-data-table tbody tr').first()
  const stamps=[row.locator('td[data-col-key="next"] .date-time'),row.locator('td[data-col-key="last"] .date-time')]
  await expect(row.locator('td[data-col-key="last"] .n-tag')).toHaveText('成功')
  for(const stamp of stamps){
    await expect(stamp).toBeVisible()
    const expected=await stamp.evaluate(el=>{const d=new Date(el.getAttribute('datetime')!);return[new Intl.DateTimeFormat('zh-HK',{dateStyle:'short'}).format(d),new Intl.DateTimeFormat('zh-HK',{timeStyle:'medium'}).format(d)]})
    await expect(stamp.locator('.timestamp-date')).toHaveText(expected[0])
    await expect(stamp.locator('.timestamp-time')).toHaveText(expected[1])
    const date=await stamp.locator('.timestamp-date').boundingBox(),time=await stamp.locator('.timestamp-time').boundingBox()
    expect(time!.y).toBeGreaterThanOrEqual(date!.y+date!.height)
  }
  const disabled=page.locator('.n-data-table tbody tr').nth(1)
  await expect(disabled.locator('td[data-col-key="next"]')).toHaveText('—')
  await expect(disabled.locator('td[data-col-key="last"]')).toHaveText('—')
  await row.getByRole('button',{name:'記錄',exact:true}).click()
  await expect(page.locator('.n-drawer td[data-col-key="started_at"] .date-time')).toBeVisible()
  expect(mutations).toBe(0)
})

test('file dates and times stay on separate lines in every language', async ({page}) => {
  await page.goto('/files')
  await expect(page.locator('.file-timestamp').first()).toBeVisible()
  for(const locale of ['zh-HK','zh-TW','zh-CN','en','ja']) {
    await page.evaluate(lang=>localStorage.setItem('lmcwhm.lang',lang),locale)
    await page.reload({waitUntil:'domcontentloaded'})
    const stamp=page.locator('.file-timestamp').first()
    await expect(stamp).toBeVisible()
    const iso=await stamp.getAttribute('datetime')
    const expected=await page.evaluate(([value,lang])=>{
      const date=new Date(value!)
      return [new Intl.DateTimeFormat(lang!,{dateStyle:'short'}).format(date),new Intl.DateTimeFormat(lang!,{timeStyle:'medium'}).format(date)]
    },[iso,locale])
    await expect(stamp.locator('.timestamp-date')).toHaveText(expected[0])
    await expect(stamp.locator('.timestamp-time')).toHaveText(expected[1])
    const date=await stamp.locator('.timestamp-date').boundingBox()
    const time=await stamp.locator('.timestamp-time').boundingBox()
    expect(time!.y).toBeGreaterThanOrEqual(date!.y+date!.height)
    expect(time!.x).toBe(date!.x)
  }
})

test('file remarks and row actions remain visible without hovering', async ({page},info) => {
  test.skip(!['desktop','tablet','ipad-mini'].includes(info.project.name))
  await page.setViewportSize({width:info.project.name==='desktop'?1600:1133,height:800})
  await page.goto('/files')
  await expect(page.locator('#boot')).toHaveCount(0)
  await page.mouse.move(0,0)
  const rows=page.locator('.list tbody tr')
  for(const index of [0,1,2]) {
    await expect(rows.nth(index).locator('.remark-cell.empty')).toHaveCSS('opacity','1')
    await expect(rows.nth(index).locator('.ops')).toHaveCSS('visibility','visible')
    await expect(rows.nth(index).locator('.ops button').first()).toBeVisible()
  }
  await rows.nth(1).locator('.remark-cell').press('Enter')
  await expect(rows.nth(1).getByRole('textbox',{name:'Remark',exact:true})).toBeVisible()
  await rows.nth(1).getByRole('textbox',{name:'Remark',exact:true}).press('Escape')
  await expect(rows.nth(1).locator('.remark-cell.empty')).toHaveCSS('opacity','1')
})

test('website SSL heading fits on one line in every language', async ({page}) => {
  await page.goto('/website')
  await expect(page.locator('.website-table th[data-col-key="ssl"]')).toBeAttached()
  for(const locale of ['zh-HK','zh-TW','zh-CN','en','ja']) {
    await page.evaluate(lang=>localStorage.setItem('lmcwhm.lang',lang),locale)
    await page.reload({waitUntil:'domcontentloaded'})
    const header=page.locator('.website-table th[data-col-key="ssl"]')
    await expect(header).toBeAttached()
    const fits=await header.evaluate(el=>{
      const title=el.querySelector('.n-data-table-th__title')!
      const range=document.createRange();range.selectNodeContents(title.querySelector('span')!)
      return {lines:range.getClientRects().length,width:el.clientWidth,scroll:el.scrollWidth}
    })
    expect(fits.lines).toBe(1)
    expect(fits.scroll).toBeLessThanOrEqual(fits.width+1)
  }
})


})

async function openWebsiteFixture(page: import('@playwright/test').Page,site=reviewSite) {
  await page.route('**/api/v1/sites',route=>route.fulfill({json:{items:[site]}}))
  await page.goto('/website')
  await expect(page.locator('#boot')).toHaveCount(0)
}
async function openWordpressFixture(page: import('@playwright/test').Page) {
  await openWebsiteFixture(page)
  await page.locator('.website-table .ops a').filter({hasText:/^Settings$/}).click()
  const select=page.locator('.win .menu-select')
  if(await select.count()) {
    await select.click()
    // Options are virtualized: scroll the chooser so its final item exists.
    await page.locator('.n-base-select-menu .n-virtual-list').evaluate(el=>{el.scrollTop=el.scrollHeight})
    await page.locator('.n-base-select-option__content').filter({hasText:/^Other$/}).click()
  } else await page.locator('.win .menu button').filter({hasText:/^Other$/}).click()
}

test.describe('website popup transport',()=>{
  test.use({serviceWorkers:'block'})
  test('settings section dropdown and its options stay inside the modal and viewport',async({page})=>{
    const size=page.viewportSize()!
    await page.setViewportSize({width:Math.min(size.width,744),height:size.height})
    await openWebsiteFixture(page,{...reviewSite,domain:'a-long-website-name-for-mobile-settings.review.example.test'})
    await page.locator('.website-table .ops a').filter({hasText:/^Settings$/}).click()
    const modal=page.locator('.win'),select=modal.locator('.menu-select')
    await expect(select).toBeVisible()
    // Measure both rectangles in the same frame after the modal scales in.
    await expect.poll(()=>select.evaluate(el=>{const control=el.getBoundingClientRect(),box=el.closest('.win')!.getBoundingClientRect();return control.left>=box.left+8&&control.right<=box.right-8})).toBeTruthy()
    await select.click()
    const menu=page.locator('.n-base-select-menu')
    await expect(menu).toBeVisible()
    await expect(menu.locator('.n-scrollbar-rail__scrollbar')).toBeVisible()
    await expect.poll(async()=>{const b=await menu.boundingBox();return !!b&&b.x>=0&&b.x+b.width<=page.viewportSize()!.width+1&&b.y>=0&&b.y+b.height<=page.viewportSize()!.height+1}).toBeTruthy()
    await menu.locator('.n-virtual-list').evaluate(el=>{el.scrollTop=el.scrollHeight})
    await menu.locator('.n-base-select-option__content').filter({hasText:/^Other$/}).click()
    await expect(select).toContainText('Other')
    await expect(modal.locator('.pane')).toContainText('WordPress')
    await expect(menu).toBeHidden()
    const keyboardTarget=select.locator('.n-base-selection-label[tabindex="0"]')
    await keyboardTarget.focus()
    await expect(keyboardTarget).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(menu).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(menu).toBeHidden()
    expect(await modal.locator('.body').evaluate(el=>el.scrollWidth-el.clientWidth)).toBeLessThanOrEqual(1)
    await modal.locator('.n-card-header__close').click()
    await expect(modal).toHaveCount(0)
  })
  test('settings chooser preserves the selected section and unsaved edits across rotation',async({page})=>{
    let mutations=0
    page.on('request',req=>{if(req.method()!=='GET'&&req.url().includes('/api/v1/sites'))mutations++})
    await page.setViewportSize({width:430,height:932})
    await openWebsiteFixture(page)
    await page.locator('.website-table .ops a').filter({hasText:/^Settings$/}).click()
    const modal=page.locator('.win')
    await modal.locator('.menu-select').click()
    await page.locator('.n-base-select-option__content').filter({hasText:/^Index files$/}).click()
    const draft=modal.locator('.pane textarea')
    await draft.fill('draft-index.php\nindex.html')
    await modal.locator('.menu-select').click()
    await expect(page.locator('.n-base-select-menu')).toBeVisible()
    for(const [width,height] of [[932,430],[744,1133],[1133,744],[320,568],[767,680],[768,680]]){
      await page.setViewportSize({width,height})
      if(width<768)await expect(modal.locator('.menu-select')).toContainText('Index files')
      else await expect(modal.locator('.menu button.on')).toHaveText('Index files')
      await expect(draft).toHaveValue('draft-index.php\nindex.html')
      await expect(modal.locator('.n-card-header__close')).toBeInViewport()
      await expect.poll(async()=>{const b=await modal.boundingBox();return !!b&&b.x>=0&&b.x+b.width<=width+1&&b.y>=0&&b.y+b.height<=height+1}).toBeTruthy()
      expect(await modal.locator('.body').evaluate(el=>el.scrollWidth-el.clientWidth)).toBeLessThanOrEqual(1)
    }
    await expect(page.locator('.n-base-select-menu:visible')).toHaveCount(0)
    expect(mutations).toBe(0)
  })
  test('WordPress fallback notes use one icon and expand on demand',async({page})=>{
    let mutations=0
    page.on('request',req=>{if(req.method()==='POST'&&req.url().includes('/wordpress'))mutations++})
    await page.route('**/api/v1/wordpress',route=>route.fulfill({json:{items:[{site_id:7}]}}))
    await page.route('**/api/v1/wordpress/7',route=>route.fulfill({json:wordpressInfo}))
    await openWordpressFixture(page)
    const panel=page.locator('.wordpress-panel')
    await expect(panel.locator('.n-alert')).toHaveCount(0)
    await expect(panel.getByRole('button',{name:'WordPress notes (2)',exact:true})).toBeVisible()
    await expect(page.locator('.wordpress-warning-notes')).toHaveCount(0)
    await panel.getByRole('button',{name:'WordPress notes (2)',exact:true}).click()
    await expect(page.locator('.wordpress-warning-notes li')).toHaveCount(2)
    await expect(page.locator('.wordpress-warning-notes')).toContainText('Plugin names and versions were read from files')
    await expect(page.locator('.wordpress-warning-notes')).toContainText('Theme names and versions were read from files')
    expect(mutations).toBe(0)
  })
  test('WordPress load failure is visible and can be retried',async({page})=>{
    let attempts=0
    await page.route('**/api/v1/wordpress',route=>route.fulfill({json:{items:[{site_id:7}]}}))
    await page.route('**/api/v1/wordpress/7',route=>{
      attempts++
      return attempts===1?route.fulfill({status:503,json:{code:'synthetic.wordpress_unavailable'}}):route.fulfill({json:{...wordpressInfo,warnings:[]}})
    })
    await openWordpressFixture(page)
    const panel=page.locator('.wordpress-panel')
    await expect(panel.locator('.wordpress-load-error')).toBeVisible()
    await panel.getByRole('button',{name:'Refresh',exact:true}).click()
    await expect(panel.locator('.wordpress-load-error')).toHaveCount(0)
    await expect(panel).toContainText('6.9')
    await expect(panel.locator('.wordpress-warning')).toHaveCount(0)
    expect(attempts).toBe(2)
  })
  test('website statistics popup scrolls long tables while its header remains reachable',async({page},info)=>{
    const urls=Array.from({length:40},(_,i)=>({key:i===39?'/preview-final-entry':'/page-'+i,hits:1,bytes:100}))
    await page.route('**/api/v1/sitestats?**',route=>route.fulfill({json:{total:{t:0,pv:40,uv:1,bytes:4000,s2xx:40,s3xx:0,s4xx:0,s5xx:0,spider:0},series:[],daily:false,top:{url:urls,ip:[],ref:[],spider:[],status:[]},countries:[]}}))
    await page.setViewportSize({width:page.viewportSize()!.width,height:540})
    await openWebsiteFixture(page)
    await page.locator('.website-table .ops a').filter({hasText:/^Stats$/}).click()
    const modal=page.locator('.site-stats-modal')
    await expect(modal).toBeVisible()
    const scroll=modal.locator('.n-card-content > .n-scrollbar > .n-scrollbar-container')
    await expect(modal.getByText('/preview-final-entry',{exact:true})).not.toBeInViewport()
    if(info.project.name==='desktop') {
      await expect(modal.locator('.n-card-content > .n-scrollbar > .n-scrollbar-rail--vertical > .n-scrollbar-rail__scrollbar')).toBeVisible()
      const box=await scroll.boundingBox();await page.mouse.move(box!.x+100,box!.y+100);await page.mouse.wheel(0,5000)
    } else await scroll.evaluate(el=>{el.scrollTop=el.scrollHeight})
    await expect(modal.getByText('/preview-final-entry',{exact:true})).toBeInViewport()
    await expect(modal.locator('.n-card-header__close')).toBeInViewport()
    await modal.locator('.n-card-header__close').click()
    await expect(modal).toHaveCount(0)
  })
})

async function openReviewEditor(page: import('@playwright/test').Page) {
  await page.goto('/files')
  await expect(page.locator('.fname, .file-open').first()).toBeVisible()
  const compact=page.getByRole('button',{name:'Open index.php',exact:true})
  if(await compact.count()) await compact.click()
  else await page.getByRole('button',{name:'index.php',exact:true}).click()
  await expect(page.locator('.win .cm-content')).toBeVisible()
}
async function editorTheme(page: import('@playwright/test').Page, mode:string) {
  await page.locator('.win .tools').getByRole('button',{name:'Theme',exact:true}).click()
  await page.locator('.n-dropdown-option-body').filter({hasText:new RegExp('^'+mode+'$')}).click()
}
async function editorPalette(page: import('@playwright/test').Page, light:boolean) {
  await expect.poll(()=>page.locator('.win').evaluate((win,light)=>{
    const brightness=(color:string)=>{const c=color.match(/[\d.]+/g)!.map(Number);return (c[0]+c[1]+c[2])/765}
    const background=(el:Element):string=>{let node:Element|null=el;while(node){const color=getComputedStyle(node).backgroundColor;const c=color.match(/[\d.]+/g)?.map(Number)??[];if(c.length===3||c.length===4&&c[3]>0)return color;node=node.parentElement}return 'rgb(255,255,255)'}
    return ['.titlebar','.tools','.tree','.tabs','.status','.cm-editor'].every(selector=>{const el=win.querySelector(selector);return !el||(brightness(background(el))>.45)===light})
  },light)).toBeTruthy()
  const tree=page.locator('.win .n-tree-node-content__text').first()
  if(await tree.count()) {
    await expect.poll(async()=>{const brightness=await tree.evaluate(el=>{const c=getComputedStyle(el).color.match(/[\d.]+/g)!.map(Number);return(c[0]+c[1]+c[2])/765});return light?brightness<.5:brightness>.5}).toBeTruthy()
  }
}

test.describe('theme and monitor interactions',()=>{
  test.use({serviceWorkers:'block'})
  test('complete editor theme follows the panel and supports light and dark without losing edits',async({page})=>{
    await page.emulateMedia({colorScheme:'dark'})
    await page.addInitScript(()=>localStorage.setItem('lmcwhm.theme','auto'))
    await openReviewEditor(page)
    await expect(page.locator('.win')).not.toHaveClass(/light/)
    await page.locator('.win .cm-content').fill('Keep this theme draft')
    if(!await page.locator('.win .tree').count()) await page.locator('.win .toggle').click()
    await editorPalette(page,false)
    await editorTheme(page,'Light')
    await expect(page.locator('html')).toHaveAttribute('data-theme','dark')
    await editorPalette(page,true)
    await editorTheme(page,'Dark')
    await editorPalette(page,false)
    await editorTheme(page,'Auto')
    await page.emulateMedia({colorScheme:'light'})
    await editorPalette(page,true)
    await expect(page.locator('.win .cm-content')).toContainText('Keep this theme draft')
  })
  test('existing explicit editor preferences survive the theme migration',async({page})=>{
    await page.addInitScript(()=>{localStorage.setItem('lmcwhm.theme','dark');if(!localStorage.getItem('lmcwhm.editor'))localStorage.setItem('lmcwhm.editor',JSON.stringify({v:2,theme:'light',font:17,tree:true}))})
    await openReviewEditor(page)
    await expect(page.locator('.win')).toHaveClass(/light/)
    await expect(page.locator('.win .cm-editor')).toHaveCSS('font-size','17px')
    await editorTheme(page,'Dark')
    await page.locator('.win .titlebar').getByRole('button',{name:'Close',exact:true}).click()
    await page.reload()
    await openReviewEditor(page)
    await expect(page.locator('.win')).not.toHaveClass(/light/)
    const prefs=await page.evaluate(()=>JSON.parse(localStorage.getItem('lmcwhm.editor')!))
    expect(prefs).toMatchObject({v:3,theme:'dark',font:17,tree:true})
  })
  test('both date pickers share Today Yesterday Custom and retain monitor multi-day ranges',async({page})=>{
    await page.goto('/security')
    let request=page.waitForRequest(r=>r.url().includes('/security/traffic?day=1'))
    await page.locator('.date-period-picker').getByRole('button',{name:'Yesterday',exact:true}).click()
    await request
    await page.locator('.date-period-picker').getByRole('button',{name:'Custom',exact:true}).click()
    await expect(page.locator('.period-custom .n-date-picker')).toBeVisible()
    await page.goto('/site-monitor')
    const period=page.locator('.date-period-picker')
    await expect(period.getByRole('button',{name:'Today',exact:true})).toHaveAttribute('aria-pressed','true')
    request=page.waitForRequest(r=>r.url().includes('/sitemonitor?')&&new URL(r.url()).searchParams.has('from'))
    await period.getByRole('button',{name:'Yesterday',exact:true}).click()
    const yesterday=new URL((await request).url()).searchParams
    expect(yesterday.get('from')).toBe(yesterday.get('to'))
    request=page.waitForRequest(r=>r.url().includes('/sitemonitor?')&&new URL(r.url()).searchParams.get('days')==='7')
    await period.getByRole('button',{name:'7 days',exact:true}).click();await request
    await period.getByRole('button',{name:'Custom',exact:true}).click()
    await expect(period.locator('.period-custom .n-date-picker')).toBeVisible()
    expect(await page.locator('#main-content').evaluate(el=>el.scrollWidth-el.clientWidth)).toBeLessThanOrEqual(1)
  })
  test('seven digit PIDs do not wrap',async({page})=>{
    await page.route('**/api/v1/monitor/processes?**',route=>route.fulfill({json:{items:[{pid:3744481,name:'review-process',user:'root',cpu:10,rss:1024,cmdline:'synthetic process'}]}}))
    await page.goto('/monitor')
    const cell=page.locator('td.pid-cell').first()
    await expect(cell).toHaveText('3744481')
    expect(await cell.evaluate(el=>{const r=document.createRange();r.selectNodeContents(el);return r.getClientRects().length})).toBe(1)
  })
  test('panel terminal logs have a separate entry from SSH and keep the category query',async({page})=>{
    await page.route('**/api/v1/logs/operation?**',route=>{
      const selected=new URL(route.request().url()).searchParams.get('category')==='terminal'
      return route.fulfill({json:{items:selected?[{id:1,username:'reviewer',ip:'203.0.113.1',category:'terminal',action:'terminal.open',detail:'host',created_at:1796184000}]:[],total:selected?1:0}})
    })
    await page.goto('/logs')
    await page.locator('.n-tabs-tab[data-name="ssh"]').click()
    const request=page.waitForRequest(r=>r.url().includes('/logs/operation?category=terminal&limit=20&offset=0'))
    await page.getByRole('button',{name:'Panel terminals',exact:true}).click();await request
    await expect(page.locator('.n-tabs-tab[data-name="terminal"]')).toHaveClass(/n-tabs-tab--active/)
    await expect(page.getByText('Terminal opened',{exact:true})).toBeVisible()
  })
})

function reportFixture() {
  const report=structuredClone(fixtures['/sitemonitor'])
  report.total.requests=3
  report.top={url:[],ip:[{key:'203.0.113.1',hits:1,bytes:100,errors:0,avg_ms:1}],status:[{key:'101',hits:1,bytes:100}],ref:[{key:'search.example',hits:1,bytes:100}],spider:[{key:'Google',hits:1,bytes:100}]}
  return report
}
const activityGroup={ip:'203.0.113.1',host:'review.example.test',path:'/switch',method:'GET',status:101,hits:1,blocked:0,last:1796184000}

test.describe('monitor request and policy details',()=>{
  test.use({serviceWorkers:'block'})
  test('path requests contain full IPv6 and policy tags with separate date and time lines',async({page},info)=>{
    await page.addInitScript(()=>localStorage.setItem('lmcwhm.lang','zh-HK'))
    const ipv6='2001:db8:1234:5678:90ab:cdef:1234:5678',ipv4='198.51.100.24'
    const report=reportFixture()
    report.top.url=[{key:'/path-review',hits:2,bytes:200,errors:0,avg_ms:1}]
    const requests=[ipv6,ipv4].map(ip=>({time:1796195999,ip,host:'review.example.test',site:'review.example.test',method:'GET',path:'/path-review',status:200,bytes:100,duration:.001,ua:'Synthetic browser'}))
    const states={
      [ipv6]:{status:'block',firewall_enabled:true,matches:[{ip:ipv6,list:'block',source:'crowdsec',source_name:'CrowdSec',effective:true},{ip:'2001:db8::/32',list:'block',source:'feed:path-review',source_name:'Path review feed',effective:true}]},
      [ipv4]:{status:'allow',firewall_enabled:true,matches:[{ip:ipv4,list:'allow',source:'manual',source_name:'manual',effective:true}]},
    }
    const lookedUp=new Set<string>()
    await page.route('**/api/v1/sitemonitor?**',route=>route.fulfill({json:report}))
    await page.route('**/api/v1/sitemonitor/path?**',route=>route.fulfill({json:{path:'/path-review',sites:[{key:'review.example.test',hits:2,bytes:200,errors:0,avg_ms:1}],requests,site_types:{'review.example.test':'php'}}}))
    await page.route('**/api/v1/security/ip-status?**',route=>{
      const ips=new URL(route.request().url()).searchParams.get('ips')!.split(',')
      ips.forEach(ip=>lookedUp.add(ip))
      return route.fulfill({json:{items:Object.fromEntries(ips.map(ip=>[ip,states[ip]??{status:'none',firewall_enabled:true,matches:[]}]))}})
    })
    await page.route('**/api/v1/geoip/lookup',route=>route.fulfill({json:Object.fromEntries(route.request().postDataJSON().ips.map((ip:string)=>[ip,{ip,country:'HK',city:{en:'Synthetic district with a long location name'},asn:64500,org:'Synthetic network'}]))}))
    await page.route('**/api/v1/sitemonitor/ip?**',route=>route.fulfill({json:{activity:{summary:{hits:2,bytes:200,errors:0,avg_ms:1},requests},events:[]}}))
    await page.route('**/api/v1/sitemonitor/activity?**',route=>route.fulfill({json:{items:[{...activityGroup,ip:ipv6}]}}))
    await page.goto('/site-monitor')
    await page.getByText('/path-review',{exact:true}).click()
    const table=page.locator('.path-detail .n-data-table').nth(1)
    await expect(table).toBeVisible()
    await expect.poll(()=>lookedUp.has(ipv6)&&lookedUp.has(ipv4)).toBeTruthy()
    await expect(table.locator('th[data-col-key="ip_policy"]')).toContainText('IP 清單狀態')
    await expect(table).toContainText('封鎖 · CrowdSec')
    await expect(table).toContainText('白名單 · 手動')
    const cell=table.locator('td[data-col-key="ip"]').first()
    await expect(cell.locator('code')).toHaveText(ipv6)
    await expect(cell.locator('.loc')).toContainText('Synthetic district')
    expect(await cell.evaluate(el=>{
      const box=el.getBoundingClientRect()
      return ['code','.loc'].every(selector=>{const range=document.createRange();range.selectNodeContents(el.querySelector(selector)!);return [...range.getClientRects()].every(r=>r.left>=box.left&&r.right<=box.right&&r.top>=box.top&&r.bottom<=box.bottom)})
    })).toBeTruthy()
    const stamp=table.locator('td[data-col-key="time"] .date-time').first()
    await expect(stamp).toBeVisible()
    const expected=await page.evaluate(()=>{const d=new Date(1796195999*1000);return[new Intl.DateTimeFormat('zh-HK',{dateStyle:'short'}).format(d),new Intl.DateTimeFormat('zh-HK',{timeStyle:'medium'}).format(d)]})
    await expect(stamp.locator('.timestamp-date')).toHaveText(expected[0])
    await expect(stamp.locator('.timestamp-time')).toHaveText(expected[1])
    const date=await stamp.locator('.timestamp-date').boundingBox(),time=await stamp.locator('.timestamp-time').boundingBox()
    expect(time!.y).toBeGreaterThanOrEqual(date!.y+date!.height)
    const more=table.locator('.more-tags')
    await more.scrollIntoViewIfNeeded()
    if(info.project.name==='desktop')await more.hover();else await more.click()
    await expect(page.locator('.extra-tags')).toContainText('Path review feed')
    await cell.locator('code').click()
    await expect(page.locator('.ip-activity .ipgeo-detail code')).toHaveText(ipv6)
    await expect(page.locator('.ip-activity .date-time').first()).toBeVisible()
    expect(await page.locator('.ip-activity').evaluate(el=>{const body=el.closest('.n-drawer-body-content-wrapper')!;return body.scrollWidth-body.clientWidth})).toBeLessThanOrEqual(1)
    await page.locator('.detail-drawer').filter({has:page.locator('.ip-activity')}).locator('.n-drawer-header__close').click()
    await expect(page.locator('.detail-drawer:visible')).toHaveCount(0)
    await page.locator('.n-tabs-tab[data-name="status"]').click()
    await page.getByRole('button',{name:'詳情 101',exact:true}).click()
    if(page.viewportSize()!.width<768){
      const card=page.locator('.activity-cards article').first()
      await expect(card.locator('.loc')).toContainText('Synthetic district')
      expect(await card.evaluate(el=>el.scrollWidth-el.clientWidth)).toBeLessThanOrEqual(1)
      await expect(card.locator('.date-time')).toBeVisible()
    }else{
      const cell=page.locator('.activity-table td[data-col-key="ip"]').first()
      await expect(cell.locator('.loc')).toContainText('Synthetic district')
      expect(await cell.evaluate(el=>{const box=el.getBoundingClientRect();const range=document.createRange();range.selectNodeContents(el.querySelector('.ipgeo')!);return [...range.getClientRects()].every(r=>r.left>=box.left&&r.right<=box.right)})).toBeTruthy()
    }

  })
  test('status crawler and referrer details retain their period and open IP details',async({page})=>{
    await page.route('**/api/v1/sitemonitor?**',route=>route.fulfill({json:reportFixture()}))
    await page.route('**/api/v1/sitemonitor/activity?**',route=>route.fulfill({json:{items:[activityGroup]}}))
    await page.route('**/api/v1/sitemonitor/ip?**',route=>route.fulfill({json:{activity:{summary:{hits:1,bytes:100,errors:0,avg_ms:1},requests:[]},events:[]}}))
    await page.goto('/site-monitor')
    await page.locator('.n-tabs-tab[data-name="status"]').click()
    let request=page.waitForRequest(r=>r.url().includes('/sitemonitor/activity?'))
    await page.getByRole('button',{name:'Detail 101',exact:true}).click()
    let query=new URL((await request).url()).searchParams
    expect(query.get('status')).toBe('101');expect(query.get('days')).toBe('1');expect(query.has('day')).toBe(false)
    await expect(page.locator('.detail-drawer').getByText('review.example.test/switch',{exact:false}).filter({visible:true})).toBeVisible()
    const article=page.locator('.detail-drawer .activity-cards article')
    if(page.viewportSize()!.width<768) await article.first().press('Enter')
    else await page.locator('.detail-drawer').getByRole('button',{name:'Detail 203.0.113.1',exact:true}).click()
    await expect(page.locator('.detail-drawer .ipgeo-detail code')).toHaveText('203.0.113.1')
    await page.locator('.detail-drawer:visible .n-drawer-header__close').last().click()
    await expect(page.locator('.detail-drawer:visible')).toHaveCount(0)
    await page.locator('.date-period-picker').getByRole('button',{name:'7 days',exact:true}).click()
    for(const [tab,label,key] of [['Crawlers','Google','spider'],['Referrers','search.example','ref']]) {
      await page.locator('.n-tabs-tab[data-name="'+(tab==='Crawlers'?'spider':'ref')+'"]').click()
      request=page.waitForRequest(r=>r.url().includes('/sitemonitor/activity?'))
      await page.getByRole('button',{name:'Detail '+label,exact:true}).click()
      query=new URL((await request).url()).searchParams
      expect(query.get(key)).toBe(label);expect(query.get('days')).toBe('7')
      await expect(page.locator('.detail-drawer')).toContainText('203.0.113.1')
      await page.locator('.detail-drawer .n-drawer-header__close').click()
      await expect(page.locator('.detail-drawer:visible')).toHaveCount(0)
    }
  })
  test('empty filtered activity has one accurate explanation rather than an IP message',async({page})=>{
    await page.route('**/api/v1/sitemonitor?**',route=>route.fulfill({json:reportFixture()}))
    await page.route('**/api/v1/sitemonitor/activity?**',route=>route.fulfill({json:{items:[]}}))
    await page.goto('/site-monitor')
    await page.locator('.n-tabs-tab[data-name="status"]').click()
    await page.getByRole('button',{name:'Detail 101',exact:true}).click()
    const drawer=page.locator('.detail-drawer')
    await expect(drawer.locator('.n-empty')).toHaveCount(1)
    await expect(drawer).toContainText('filter and period')
    await expect(drawer.locator('.n-data-table')).toHaveCount(0)
  })
  test('IP lists show source tags and collapse additional memberships behind a hover or tap counter',async({page},info)=>{
    const states={
      '203.0.113.1':{status:'block',reason:'automatic',firewall_enabled:true,matches:[{ip:'203.0.113.1',list:'block',source:'crowdsec',source_name:'CrowdSec',remark:'Synthetic policy',expires_at:0,effective:true},{ip:'203.0.113.0/24',list:'block',source:'feed:review',source_name:'Review blocklist',remark:'',expires_at:0,effective:true}]},
      '203.0.113.2':{status:'allow',reason:'manual',firewall_enabled:true,matches:[{ip:'203.0.113.2',list:'allow',source:'manual',source_name:'manual',remark:'',expires_at:0,effective:true}]},
      '203.0.113.3':{status:'none',reason:'',firewall_enabled:true,matches:[]},
    }
    await page.route('**/api/v1/security/ip-status?**',route=>route.fulfill({json:{items:Object.fromEntries(new URL(route.request().url()).searchParams.get('ips')!.split(',').map(ip=>[ip,states[ip as keyof typeof states]]))}}))
    const events=fixtures['/security/events']
    await page.route('**/api/v1/security/events?**',route=>route.fulfill({json:{...events,items:Object.keys(states).map(ip=>({...events.items[0],ip})),total:3}}))
    await page.goto('/security?tab=events')
    await expect(page.locator('.events')).toContainText('Blocked · CrowdSec')
    await expect(page.locator('.events')).toContainText('Allow list · Manual')
    await expect(page.locator('.events')).toContainText('Not listed')
    const counter=page.locator('.events').getByRole('button',{name:'1 more IP tags',exact:true})
    await counter.scrollIntoViewIfNeeded()
    if(info.project.name==='desktop') await counter.hover();else await counter.click()
    await expect(page.locator('.extra-tags')).toContainText('Blocked · Review blocklist')
    await page.keyboard.press('Escape')
    const report=reportFixture()
    report.top.ip=Object.keys(states).map(ip=>({key:ip,hits:1,bytes:100,errors:0,avg_ms:1}))
    await page.route('**/api/v1/sitemonitor?**',route=>route.fulfill({json:report}))
    await page.goto('/site-monitor')
    await page.locator('.n-tabs-tab[data-name="ip"]').click()
    await expect(page.locator('#main-content')).toContainText('Blocked · CrowdSec')
    await expect(page.locator('#main-content')).toContainText('Allow list · Manual')
  })
})

test('navigation button focus stays clear of the logo in compact headers',async({page})=>{
  await page.goto('/')
  await page.keyboard.press('Tab')
  const navigation=page.getByRole('button',{name:'Navigation',exact:true})
  await navigation.focus()
  const button=await navigation.boundingBox(),logo=await page.locator('.brand-link').boundingBox()
  const ring=await navigation.evaluate(el=>{const css=getComputedStyle(el);return Math.max(0,parseFloat(css.outlineWidth)+parseFloat(css.outlineOffset))})
  expect(button!.x+button!.width+ring).toBeLessThanOrEqual(logo!.x)
  expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width)
})
