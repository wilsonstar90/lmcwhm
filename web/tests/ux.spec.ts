import { test, expect } from '@playwright/test'
import { user } from './fixtures.mjs'

test.beforeEach(async ({ page }, info) => {
  await page.addInitScript((pwa) => {
    localStorage.setItem('lmcwhm.lang', 'en')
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
