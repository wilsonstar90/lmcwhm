import { test, expect, type Page } from '@playwright/test'
const rule=(id:string,action='block',page=0)=>({id,revision:1,name:'Rule '+id,description:'',enabled:true,sites:['a.test'],mode:'observe',action,status:403,page_id:page,expires_at:0,when:{field:'path',op:'prefix',values:['/'+id]}})
const metadata=()=>({ruleset:{rules:[rule('one','block',1),rule('two','block',2)],lists:[{id:'partners',name:'Partners',ips:['203.0.113.0/24','2001:db8::/32']}]},version:'fixture-v1',sources:[{id:'crowdsec',name:'CrowdSec',applied:true,count:12}],stats:{one:{hits:12345,last:1796184000}},sites:[{domain:'a.test'},{domain:'b.test'}],pages:[{id:1,name:'Page one',html:'<h1>Page one</h1>'},{id:2,name:'Page two',html:'<h1>Page two</h1>'}],installed:false})
test.use({serviceWorkers:'block'})
test.beforeEach(async({page})=>{await page.addInitScript(()=>localStorage.setItem('lmcwhm.lang','en'))})
const field=(page:Page,label:string)=>page.locator('.custom-rule-editor .n-form-item').filter({has:page.getByText(label,{exact:true})})
async function choose(page:Page,label:string,option:string){await field(page,label).locator('.n-select').first().click();await page.locator('.n-base-select-option').filter({hasText:new RegExp('^'+option+'$')}).click()}

test('custom rules keep different pages for the same status through reviewed save',async({page})=>{
 let current=metadata(),putBody:any,previewed=false
 await page.route('**/api/v1/customrules',async route=>{if(route.request().method()==='PUT'){putBody=route.request().postDataJSON();expect(previewed).toBe(true);current={...current,ruleset:putBody.ruleset,version:'fixture-v2'};await route.fulfill({json:{ruleset:current.ruleset,version:current.version,applied:false,saved:true}})}else await route.fulfill({json:current})})
 await page.route('**/api/v1/customrules/preview',async route=>{previewed=true;await route.fulfill({json:{version:current.version,before:current.ruleset,after:route.request().postDataJSON().ruleset,applied:false}})})
 await page.goto('/security?tab=custom')
 await expect(page.locator('#security-section-custom')).toBeVisible()
 await expect(page.locator('.custom-rule-card').first()).toContainText('12,345')
 await page.locator('.custom-rule-card').first().getByRole('button',{name:'Edit',exact:true}).click()
 await expect(field(page,'Error page for this rule')).toContainText('Page one')
 await page.getByRole('button',{name:'Preview page',exact:true}).click()
 await expect(page.frameLocator('iframe').getByRole('heading',{name:'Page one'})).toBeVisible()
 await page.keyboard.press('Escape')
 await page.getByRole('button',{name:'Keep in draft',exact:true}).click()
 await page.getByRole('button',{name:'Review changes',exact:true}).click()
 await expect(page.locator('.custom-rule-editor')).toContainText('Page one')
 await expect(page.locator('.custom-rule-editor')).toContainText('Page two')
 await page.getByRole('button',{name:'Save and apply',exact:true}).click()
 await expect.poll(()=>putBody?.ruleset.rules.length).toBe(2)
 expect(putBody.ruleset.rules.map((r:any)=>[r.status,r.page_id])).toEqual([[403,1],[403,2]])
 await expect(page.getByText('Draft changes are not active.',{exact:false})).toHaveCount(0)
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1)
})

test('editor offers five actions and retains IP list references in nested conditions',async({page})=>{
 const current=metadata();current.ruleset.rules[0].when={all:[{field:'path',op:'prefix',values:['/checkout']},{not:{field:'ip_list',op:'in',values:['named:partners']}}]} as any
 let draft:any
 await page.route('**/api/v1/customrules',route=>route.fulfill({json:current}))
 await page.route('**/api/v1/customrules/preview',async route=>{draft=route.request().postDataJSON();await route.fulfill({json:{version:current.version,applied:false}})})
 await page.goto('/security?tab=custom')
 await page.locator('.custom-rule-card').first().getByRole('button',{name:'Edit',exact:true}).click()
 await expect(page.locator('.custom-rule-editor')).toContainText('Partners')
 await field(page,'Action').locator('.n-select').click()
 for(const option of ['Pass','Block','Log only','Skip selected protection','Redirect'])await expect(page.locator('.n-base-select-option').filter({hasText:new RegExp('^'+option+'$')})).toBeVisible()
 await page.locator('.n-base-select-option').filter({hasText:/^Redirect$/}).click()
 await field(page,'Destination URL').locator('input').fill('https://destination.example/maintenance')
 await choose(page,'Mode','Enforce')
 await page.getByRole('button',{name:'Keep in draft',exact:true}).click()
 await page.getByRole('button',{name:'Review changes',exact:true}).click()
 await expect.poll(()=>draft?.ruleset.rules[0].action).toBe('redirect')
 expect(draft.ruleset.rules[0].redirect).toBe('https://destination.example/maintenance')
 expect(draft.ruleset.rules[0].when.all[1].not.values).toEqual(['named:partners'])
 expect(draft.ruleset.rules[0].status).toBe(302);expect(draft.ruleset.rules[0].page_id).toBe(0)
})

test('reordering and history stay drafts and concurrent updates remain visible',async({page})=>{
 const current=metadata();let writes=0
 await page.route('**/api/v1/customrules',route=>{if(route.request().method()==='PUT'){writes++;return route.fulfill({status:409,json:{code:'customrules.changed'}})}return route.fulfill({json:current})})
 await page.route('**/api/v1/customrules/history',route=>route.fulfill({json:{items:[{id:1,at:1796184000,before:{rules:[],lists:[]},after:current.ruleset}]}}))
 await page.route('**/api/v1/customrules/preview',route=>route.fulfill({json:{version:current.version,applied:false}}))
 await page.goto('/security?tab=custom')
 await page.locator('.custom-rule-card').first().getByRole('button',{name:'Move down',exact:true}).click()
 await expect(page.locator('.custom-rule-card').first()).toContainText('Rule two')
 await page.getByRole('button',{name:'Review changes',exact:true}).click();await page.getByRole('button',{name:'Save and apply',exact:true}).click()
 await expect(page.getByText('Rules changed since the preview. Reload and review again.',{exact:true})).toBeVisible()
 expect(writes).toBe(1)
 await page.getByRole('button',{name:'Version history',exact:true}).click()
 await page.getByRole('button',{name:'Load previous version into draft',exact:true}).click()
 await expect(page.locator('.custom-rule-card')).toHaveCount(0);expect(writes).toBe(1)
 await expect(page.getByText('Draft changes are not active.',{exact:false})).toBeVisible()
})


test('IP list chooser searches individual crawler providers IDC companies and countries',async({page})=>{
 const current=metadata()
 current.sources=[
  {id:'feed:googlebot',name:'Googlebot',applied:true,count:12,group:'crawler',available:true},
  {id:'idc:16509',name:'Amazon AWS',applied:false,count:0,group:'idc',available:true},
  {id:'country:HK',name:'HK',applied:false,count:0,group:'country',available:true},
  {id:'country:US',name:'US',applied:false,count:0,group:'country',available:false},
 ] as any
 current.ruleset.rules[0].when={field:'ip_list',op:'in',values:['feed:googlebot']} as any
 let draft:any
 await page.route('**/api/v1/customrules',route=>route.fulfill({json:current}))
 await page.route('**/api/v1/customrules/preview',async route=>{draft=route.request().postDataJSON();await route.fulfill({json:{version:current.version,applied:false}})})
 await page.goto('/security?tab=custom')
 await page.locator('.custom-rule-card').first().getByRole('button',{name:'Edit',exact:true}).click()
 const select=page.locator('.custom-rule-editor .rule-expression > .n-select').last()
 await select.click()
 await select.locator('input').fill('Amazon')
 await page.locator('.n-base-select-option').filter({hasText:'Amazon AWS'}).click()
 await select.locator('input').fill('Hong Kong')
 await page.locator('.n-base-select-option').filter({hasText:'Hong Kong'}).click()
 await page.keyboard.press('Escape')
 await page.getByRole('button',{name:'Keep in draft',exact:true}).click()
 await page.getByRole('button',{name:'Review changes',exact:true}).click()
 await expect.poll(()=>draft?.ruleset.rules[0].when.values.length).toBe(3)
 expect(draft.ruleset.rules[0].when.values).toEqual(['feed:googlebot','idc:16509','country:HK'])
})


test('URI and named-cookie conditions survive draft preview including existence',async({page})=>{
 const current=metadata();let draft:any
 await page.route('**/api/v1/customrules',route=>route.fulfill({json:current}))
 await page.route('**/api/v1/customrules/preview',async route=>{draft=route.request().postDataJSON();await route.fulfill({json:{version:current.version,applied:false}})})
 await page.goto('/security?tab=custom')
 await page.locator('.custom-rule-card').first().getByRole('button',{name:'Edit',exact:true}).click()
 let selector=page.locator('.custom-rule-editor .rule-expression > .n-select').nth(1)
 await selector.click();await selector.locator('input').fill('cookie')
 await page.locator('.n-base-select-option').filter({hasText:/^Named cookie$/}).click()
 await page.getByPlaceholder('Cookie name',{exact:true}).fill('__Host-session')
 await page.locator('.custom-rule-editor .rule-expression > .n-select').nth(2).click()
 await page.locator('.n-base-select-option').filter({hasText:/^Exists/}).click()
 await expect(page.locator('.custom-rule-editor .n-dynamic-tags')).toHaveCount(0)
 await page.getByRole('button',{name:'Keep in draft',exact:true}).click()
 await page.locator('.custom-rule-card').nth(1).getByRole('button',{name:'Edit',exact:true}).click()
 selector=page.locator('.custom-rule-editor .rule-expression > .n-select').nth(1)
 await selector.click();await selector.locator('input').fill('URI')
 await page.locator('.n-base-select-option').filter({hasText:/^URI \(path \+ query\)$/}).click()
 const tags=page.locator('.custom-rule-editor .n-dynamic-tags')
 await tags.getByRole('button').click()
 const input=page.getByPlaceholder('Enter a value, then press Enter',{exact:true})
 await input.fill('/cart/?item=123&from=mobile');await input.press('Enter')
 await page.getByRole('button',{name:'Keep in draft',exact:true}).click()
 await page.getByRole('button',{name:'Review changes',exact:true}).click()
 await expect.poll(()=>draft?.ruleset.rules[0].when.op).toBe('exists')
 expect(draft.ruleset.rules[0].when.cookie_name).toBe('__Host-session')
 expect(draft.ruleset.rules[0].when.values).toEqual([])
 expect(draft.ruleset.rules[1].when.field).toBe('uri')
 expect(draft.ruleset.rules[1].when.values).toEqual(['/cart/?item=123&from=mobile'])
})

test('literal syntax and direct negative operators preserve exact draft values',async({page})=>{
 const current=metadata();let draft:any
 current.ruleset.rules[0].when={field:'uri',op:'regex',values:[String.raw`r"^/api/\d+\.php$"`],value_syntax:'cloudflare'} as any
 current.ruleset.rules[1].when={field:'ip_list',op:'in',values:['named:partners']} as any
 await page.route('**/api/v1/customrules',route=>route.fulfill({json:current}))
 await page.route('**/api/v1/customrules/preview',async route=>{draft=route.request().postDataJSON();await route.fulfill({json:{version:current.version,applied:false}})})
 await page.goto('/security?tab=custom')
 await page.locator('.custom-rule-card').first().getByRole('button',{name:'Edit',exact:true}).click()
 await expect(page.locator('.custom-rule-editor .n-dynamic-tags')).toContainText(String.raw`r"^/api/\d+\.php$"`)
 await expect(page.locator('.custom-rule-editor .rule-expression')).toContainText('Cloudflare quoted / raw literal')
 await page.getByRole('button',{name:'Keep in draft',exact:true}).click()
 await page.locator('.custom-rule-card').nth(1).getByRole('button',{name:'Edit',exact:true}).click()
 await page.locator('.custom-rule-editor .rule-expression > .n-select').nth(2).click()
 await page.locator('.n-base-select-option').filter({hasText:/^Is not in any$/}).click()
 await page.getByRole('button',{name:'Keep in draft',exact:true}).click()
 await page.getByRole('button',{name:'Review changes',exact:true}).click()
 await expect.poll(()=>draft?.ruleset.rules[1].when.negate).toBe(true)
 expect(draft.ruleset.rules[0].when.values).toEqual([String.raw`r"^/api/\d+\.php$"`])
 expect(draft.ruleset.rules[0].when.value_syntax).toBe('cloudflare')
 expect(draft.ruleset.rules[1].when.op).toBe('in')
 expect(draft.ruleset.rules[1].when.values).toEqual(['named:partners'])
})
