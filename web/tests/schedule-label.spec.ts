import {test,expect} from '@playwright/test'
import {describeSchedule} from '../src/lib/schedule'
import {readFileSync} from 'node:fs'
const en=JSON.parse(readFileSync(new URL('../src/locales/en.json',import.meta.url),'utf8'))
const hk=JSON.parse(readFileSync(new URL('../src/locales/zh-HK.json',import.meta.url),'utf8'))

test.use({serviceWorkers:'block'})
const examples=[['7 */6 * * *','每日 00:07、06:07、12:07、18:07'],['17 4 * * *','每日 04:17'],['10 3 * * *','每日 03:10'],['40 4 * * *','每日 04:40'],['20 5 * * *','每日 05:20'],['30 3 * * 1','每逢星期一 03:30'],['30 2 * * 0','每逢星期日 02:30'],['25 5 * * *','每日 05:25'],['5 0 * * *','每日 00:05']] as const
const job=(schedule:string,index:number)=>({id:index+1,name:'Synthetic job '+index,remark:'',type:'shell',schedule,command:'synthetic',enabled:true,timeout:60,next:0,running:false})
function translate(messages:typeof en.cron.period){return (key:string,values?:Record<string,string|number>)=>(messages[key.slice('cron.period.'.length) as keyof typeof messages]??key).replace(/\{(\w+)\}/g,(_,name)=>String(values?.[name]??''))}
test('schedule descriptions preserve clock alignment and avoid guessing custom day logic',async({},info)=>{
 test.skip(info.project.name!=='desktop')
 const t=translate(hk.cron.period)
 for(const [expression,expected] of examples)expect(describeSchedule(expression,'zh-HK',t)).toBe(expected)
 expect(describeSchedule('0 17 4 * * *','zh-HK',t)).toBe('每日 04:17')
 expect(describeSchedule('*/5 * * * *','zh-HK',t)).toBe('每 5 分鐘')
 expect(describeSchedule('*/7 * * * *','zh-HK',t)).toBe('每小時第 0、7、14、21、28、35、42、49、56 分鐘')
 expect(describeSchedule('*/10 * * * * *','zh-HK',t)).toBe('每 10 秒')
 expect(describeSchedule('*/7 * * * * *','zh-HK',t)).toBe('每分鐘第 0、7、14、21、28、35、42、49、56 秒')
 expect(describeSchedule('5 * * * *','zh-HK',t)).toBe('每小時第 5 分鐘')
 expect(describeSchedule('5 3 15 * *','zh-HK',t)).toBe('每月 15 日 03:05')
 expect(describeSchedule('@yearly','zh-HK',t)).toBe('每年 1 月 1 日 00:00')
 expect(describeSchedule('CRON_TZ=Asia/Hong_Kong 5 3 * * *','zh-HK',t)).toBe('每日 03:05（Asia/Hong_Kong）')
 expect(describeSchedule('30 3 * * MON','en',translate(en.cron.period))).toBe('Every Monday at 03:30')
 for(const expression of ['0 3 1 * 1','5,10 3 * * *','@every 90m','invalid','60 3 * * *','0 24 * * *','*/0 * * * *','30 3 * * 7'])expect(describeSchedule(expression,'zh-HK',t)).toBeNull()
})
test('cron list explains periods while edits retain the original schedule',async({page})=>{
 let mutations=0
 page.on('request',r=>{if(r.url().includes('/api/')&&['POST','PUT','DELETE','PATCH'].includes(r.method()))mutations++})
 await page.addInitScript(()=>localStorage.setItem('lmcwhm.lang','zh-HK'))
 await page.route('**/api/v1/cron',r=>r.fulfill({json:{items:[...examples.map(([schedule],i)=>job(schedule,i)),job('0 3 1 * 1',9)]}}))
 await page.route('**/api/v1/cron/preview?**',r=>r.fulfill({json:{next:[],tz:'Asia/Hong_Kong'}}))
 await page.goto('/cron')
 const labels=page.locator('.schedule-label')
 await expect(labels).toHaveCount(10)
 for(let i=0;i<examples.length;i++){
  await expect(labels.nth(i)).toHaveText(examples[i][1]);await expect(labels.nth(i)).toHaveAttribute('title',examples[i][0])
 }
 await expect(labels.nth(9)).toContainText('自訂週期');await expect(labels.nth(9).locator('code')).toHaveText('0 3 1 * 1')
 await page.locator('tbody tr').first().getByRole('button',{name:'編輯',exact:true}).click()
 await expect(page.locator('.n-modal .sched .preview code')).toHaveText(examples[0][0])
 expect(mutations).toBe(0)
})
test('backup plans use the same translated schedule descriptions',async({page})=>{
 await page.addInitScript(()=>!localStorage.getItem('lmcwhm.lang')&&localStorage.setItem('lmcwhm.lang','en'))
 await page.route('**/api/v1/cron',r=>r.fulfill({json:{items:[{...job('17 4 * * *',0),type:'backup',command:JSON.stringify({kind:'panel',target:'',dests:['local'],keep:7})}]}}))
 await page.goto('/backup');await page.locator('.n-tabs-tab[data-name="plans"]').click()
 await expect(page.locator('.schedule-label')).toHaveText('Daily at 04:17')
 for(const language of ['zh-HK','zh-TW','zh-CN','ja']){
  await page.evaluate(lang=>localStorage.setItem('lmcwhm.lang',lang),language);await page.reload()
  await page.locator('.n-tabs-tab[data-name="plans"]').click()
  await expect(page.locator('.schedule-label')).toContainText('04:17')
  await expect(page.locator('.schedule-label')).not.toContainText('cron.period')
 }
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1)
})
