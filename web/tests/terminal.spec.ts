import {test,expect,type Page} from '@playwright/test'

test.use({serviceWorkers:'block'})
test.beforeEach(async({page})=>{await page.addInitScript(()=>localStorage.setItem('lmcwhm.lang','en'))})
async function mockConnections(page:Page){
 const requests:Record<string,unknown>[]=[],sessions:{input:string[];closed:boolean}[]=[]
 await page.route('**/api/v1/terminal/ticket',r=>{requests.push(r.request().postDataJSON());return r.fulfill({json:{ticket:'synthetic-'+requests.length}})})
 await page.routeWebSocket('**/api/v1/terminal/ws?**',socket=>{
  const session={input:[] as string[],closed:false};sessions.push(session)
  socket.onMessage(message=>{const frame=JSON.parse(String(message));if(frame.t==='i')session.input.push(frame.d)})
  socket.onClose(()=>{session.closed=true});socket.send('Synthetic terminal '+sessions.length+'\r\n')
 })
 return {requests,sessions}
}
async function connect(page:Page){
 const pane=page.getByRole('tabpanel')
 await pane.getByRole('textbox',{name:'Panel password',exact:true}).fill('synthetic-panel-password')
 await pane.getByRole('button',{name:'Connect',exact:true}).click()
 await expect(pane.locator('.xterm-screen')).toBeVisible()
}
test('terminal tabs retain separate live sessions and close only their own connection',async({page})=>{
 const {requests,sessions}=await mockConnections(page)
 await page.goto('/terminal?cwd='+encodeURIComponent('/www/example'))
 await connect(page);await expect.poll(()=>sessions.length).toBe(1)
 await expect.poll(()=>sessions[0].input.join('')).toContain("cd -- '/www/example'")
 await page.getByRole('button',{name:'New local tab',exact:true}).click()
 await connect(page);await expect.poll(()=>sessions.length).toBe(2)
 const visible=page.getByRole('tabpanel')
 await visible.locator('.xterm-helper-textarea').press('a');await expect.poll(()=>sessions[1].input.join('')).toBe('a')
 await page.getByRole('tab',{name:/Local terminal 1$/}).click()
 await visible.locator('.xterm-helper-textarea').press('b');await expect.poll(()=>sessions[0].input.join('')).toContain('clear\rb')
 expect(sessions[0].closed).toBe(false);expect(sessions[1].closed).toBe(false)
 await page.getByRole('button',{name:'Close and disconnect Local terminal 2',exact:true}).click()
 await expect.poll(()=>sessions[1].closed).toBe(true);expect(sessions[0].closed).toBe(false);expect(requests.length).toBe(2)
 const box=await visible.locator('.term').boundingBox()
 expect(box!.height).toBeGreaterThan(120);expect(box!.y+box!.height).toBeLessThanOrEqual(page.viewportSize()!.height+1)
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1)
 await page.goto('/files');await expect.poll(()=>sessions[0].closed).toBe(true)
})
test('remote SSH tab requests its own target and keeps credentials out of browser storage',async({page})=>{
 const {requests,sessions}=await mockConnections(page)
 await page.goto('/terminal?cwd=/www/local')
 await page.getByRole('button',{name:'Remote SSH',exact:true}).click()
 await page.getByLabel('SSH host / IP',{exact:true}).fill('2001:db8::7')
 await page.getByLabel('SSH username',{exact:true}).fill('deploy')
 await page.getByLabel('SSH port',{exact:true}).fill('2222')
 await page.getByRole('button',{name:'Add tab',exact:true}).click();await expect(page.locator('.n-modal')).toBeHidden()
 await expect(page.getByRole('tabpanel')).toContainText('SSH starts from the panel server')
 await connect(page);await expect.poll(()=>sessions.length).toBe(1)
 expect(requests[0].ssh).toEqual({host:'2001:db8::7',user:'deploy',port:2222})
 await page.getByRole('tabpanel').locator('.xterm-helper-textarea').pressSequentially('synthetic-remote-password')
 await expect.poll(()=>sessions[0].input.join('')).toBe('synthetic-remote-password')
 expect(await page.evaluate(()=>JSON.stringify({...localStorage,...sessionStorage}))).not.toMatch(/synthetic-(?:panel|remote)-password|2001:db8::7/)
 await page.reload();await expect.poll(()=>sessions[0].closed).toBe(true)
 await expect(page.getByRole('tab',{name:/deploy@/})).toHaveCount(0)
})
test('closing a tab while its ticket is pending never opens a socket',async({page})=>{
 let release!:()=>void
 const pending=new Promise<void>(resolve=>{release=resolve});let socketCount=0
 await page.route('**/api/v1/terminal/ticket',async r=>{await pending;await r.fulfill({json:{ticket:'synthetic-pending'}})})
 await page.routeWebSocket('**/api/v1/terminal/ws?**',()=>{socketCount++})
 await page.goto('/terminal')
 await page.getByRole('textbox',{name:'Panel password',exact:true}).fill('synthetic-panel-password')
 const request=page.waitForRequest('**/api/v1/terminal/ticket')
 await page.getByRole('button',{name:'Connect',exact:true}).click();await request
 await page.getByRole('button',{name:'Close and disconnect Local terminal 1',exact:true}).click()
 const response=page.waitForResponse('**/api/v1/terminal/ticket');release();await response
 await page.getByRole('button',{name:'New local tab',exact:true}).click()
 await expect(page.getByRole('textbox',{name:'Panel password',exact:true})).toHaveValue('');expect(socketCount).toBe(0)
})
test('rejected panel authentication leaves the tab retryable',async({page})=>{
 await page.route('**/api/v1/terminal/ticket',r=>r.fulfill({status:400,json:{code:'auth.bad_password'}}))
 await page.goto('/terminal')
 await page.getByRole('textbox',{name:'Panel password',exact:true}).fill('synthetic-wrong')
 await page.getByRole('button',{name:'Connect',exact:true}).click()
 await expect(page.getByRole('tabpanel').getByRole('alert')).toBeVisible()
 await expect(page.getByRole('button',{name:'Connect',exact:true})).toBeEnabled();await expect(page.locator('.xterm')).toHaveCount(0)
})
