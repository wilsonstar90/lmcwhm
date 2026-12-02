import { test, expect, type Locator } from '@playwright/test'

const maria = {id:9,app:'mariadb',name:'MariaDB',kind:'database',version:'11.4',full_version:'11.4.14',image:'mariadb:11.4',port:3306,container:'lmcwhm-mariadb114',state:'running',has_config:true,databases:true,created_at:1}
test.use({serviceWorkers:'block'})
test.beforeEach(async({page})=>{
  await page.addInitScript(()=>{localStorage.setItem('lmcwhm.lang','en');localStorage.setItem('lmcwhm.theme','dark')})
})

async function closeGeometry(surface: Locator, close: Locator, portable: boolean, title?: Locator) {
  await expect(surface).toBeVisible()
  await expect(close).toBeVisible()
  await expect.poll(()=>surface.evaluate(el=>{let n:Element|null=el;let count=0;while(n){count+=n.getAnimations().filter(a=>a.playState==='running').length;count+=Array.from(n.classList).filter(c=>/(?:enter|leave)-(?:from|active|to)$/.test(c)).length;n=n.parentElement}return count})).toBe(0)
  const rect=await surface.boundingBox(), button=await close.boundingBox()
  expect(rect).not.toBeNull();expect(button).not.toBeNull()
  expect(button!.x).toBeGreaterThanOrEqual(rect!.x)
  expect(button!.y).toBeGreaterThanOrEqual(rect!.y)
  expect(button!.x+button!.width).toBeLessThanOrEqual(rect!.x+rect!.width+1)
  expect(rect!.x+rect!.width-button!.x-button!.width).toBeLessThanOrEqual(32)
  expect(button!.y-rect!.y).toBeLessThanOrEqual(32)
  if(portable){expect(button!.width).toBeGreaterThanOrEqual(44);expect(button!.height).toBeGreaterThanOrEqual(44)}
  if(title){
    const text=await title.evaluate(el=>{const r=document.createRange();r.selectNodeContents(el);const b=r.getBoundingClientRect();return {x:b.x,y:b.y,width:b.width,height:b.height}})
    if(text && text.y < button!.y+button!.height && button!.y < text.y+text.height) expect(text.x+text.width).toBeLessThanOrEqual(button!.x+1)
  }
  await expect.poll(()=>close.evaluate(el=>{const r=el.getBoundingClientRect();const hit=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);return !!hit && el.contains(hit)})).toBe(true)
}

for(const long of [false,true])test(`app settings close stays in the upper-right corner${long?' with a long title':''}`,async({page},info)=>{
  const app={...maria,name:long?'MariaDB-'+ 'long-name-'.repeat(15):maria.name}
  await page.route('**/api/v1/apps',r=>r.fulfill({json:{items:[app]}}))
  await page.route('**/api/v1/apps/catalog',r=>r.fulfill({json:{items:[],source:{}}}))
  await page.route('**/api/v1/apps/9/service',r=>r.fulfill({json:{...app,oom_protect:false,data_size:1.8e9,started:1}}))
  await page.goto('/appstore')
  await page.getByRole('button',{name:'Settings',exact:true}).click()
  const modal=page.locator('.n-modal.n-card'),close=modal.locator('.n-card-header__close')
  await closeGeometry(modal,close,info.project.name!=='desktop',modal.locator('.n-card-header__main'))
  if(info.project.name==='iphone-14-pro-max'&&!long) await page.screenshot({path:info.outputPath('mariadb-popup.png')})
  await close.click();await expect(modal).toBeHidden()
})

test('task history popup close stays at the corner',async({page},info)=>{
  await page.goto('/files');await page.getByRole('button',{name:'Messages',exact:true}).click()
  const modal=page.locator('.task-box'),close=modal.locator('.n-card-header__close')
  await closeGeometry(modal,close,info.project.name!=='desktop',modal.locator('.n-card-header__main'))
  await close.click();await expect(modal).toBeHidden()
})

test('upload popup close stays at the corner with a wrapped directory title',async({page},info)=>{
  await page.goto('/files?path='+encodeURIComponent('/www/'+ 'long-directory-name/'.repeat(8)))
  if(info.project.name==='desktop'){await page.getByRole('button',{name:'Upload / download',exact:true}).click();await page.locator('.n-dropdown-option-body').filter({hasText:/^Upload files or folders$/}).click()}else await page.getByRole('button',{name:'Upload',exact:true}).first().click()
  const modal=page.locator('.n-modal.n-card'),close=modal.locator('.n-card-header__close')
  await closeGeometry(modal,close,info.project.name!=='desktop',modal.locator('.n-card-header__main'))
  await close.click();await expect(modal).toBeHidden()
})

test('confirmation dialog and editor close controls stay inside their windows',async({page},info)=>{
  await page.goto('/files')
  await expect(page.locator('.fname, .file-open').first()).toBeVisible()
  const compact=page.getByRole('button',{name:'Open index.php',exact:true})
  if(await compact.count())await compact.click();else await page.getByRole('button',{name:'index.php',exact:true}).click()
  const editor=page.locator('.win'),close=editor.locator('.titlebar').getByRole('button',{name:'Close',exact:true})
  await closeGeometry(editor,close,info.project.name!=='desktop')
  await editor.locator('.cm-content').fill('Unsaved synthetic edit')
  await close.click()
  const dialog=page.locator('.n-dialog'),dismiss=dialog.locator('.n-dialog__close')
  await closeGeometry(dialog,dismiss,info.project.name!=='desktop',dialog.locator('.n-dialog__title'))
  await dismiss.click();await expect(dialog).toBeHidden();await expect(editor).toBeVisible()
})

test('account drawer close remains inside its header',async({page},info)=>{
  test.skip(info.project.name==='desktop')
  await page.goto('/files');await page.getByRole('button',{name:'Account and preferences',exact:true}).click()
  const drawer=page.locator('.account-drawer'),close=drawer.locator('.n-drawer-header__close')
  await closeGeometry(drawer,close,true)
  await close.click();await expect(drawer).toBeHidden()
})
