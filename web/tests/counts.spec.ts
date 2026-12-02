import {test,expect} from '@playwright/test'
import {fixtures} from './fixtures.mjs'
import {count,durationMs} from '../src/format'
test.use({serviceWorkers:'block'})
test('number formatting handles unit boundaries and unavailable values',async({},info)=>{
  test.skip(info.project.name!=='desktop')
  for(const [value,expected] of [[0,'0.0 ms'],[999,'999.0 ms'],[999.96,'1.0 s'],[50860.4,'50.9 s'],[59999,'1.0 min'],[3600000,'1.0 h'],[43502540,'12.1 h'],[86400000,'1.0 d'],[-1,'—'],[Infinity,'—']] as const) expect(durationMs(value)).toBe(expected)
  expect(count(63742)).toBe('63,742');expect(count(null)).toBe('0');expect(count(NaN)).toBe('—')
})
test('dashboard and Docker counts use comma grouping',async({page})=>{
  await page.addInitScript(()=>localStorage.setItem('lmcwhm.lang','en'))
  await page.route('**/api/v1/system/summary',route=>route.fulfill({json:{...fixtures['/system/summary'],sites:1234,blocked_ips:63742,databases:12345,containers:12345,running:1234,alerts_24h:5678}}))
  await page.goto('/')
  await expect(page.locator('.tile .value').filter({hasText:/^63,742$/})).toBeVisible()
  await expect(page.locator('.tile .value').filter({hasText:/^1,234 \/ 12,345$/})).toBeVisible()
  await page.route('**/api/v1/docker/status',route=>route.fulfill({json:{available:true,version:'synthetic'}}))
  await page.route('**/api/v1/docker/overview',route=>route.fulfill({json:{...fixtures['/docker/overview'],containers:{total:12345,running:1234,stopped:0,paused:0,size:'0B'},images:{total:63742,size:'0B'}}}))
  await page.goto('/docker')
  await expect(page.locator('.tile-value').filter({hasText:/^63,742$/})).toBeVisible()
  await expect(page.locator('.tile-value').filter({hasText:/^1,234 \/ 12,345$/})).toBeVisible()
})

test('response metrics choose readable time units',async({page})=>{
  await page.addInitScript(()=>localStorage.setItem('lmcwhm.lang','en'))
  const report=structuredClone(fixtures['/sitemonitor'])
  report.total.avg_ms=50860.4;report.total.max_ms=43502540
  await page.route('**/api/v1/sitemonitor?**',route=>route.fulfill({json:report}))
  await page.goto('/site-monitor')
  const card=page.locator('.metric').filter({hasText:'Average response'})
  await expect(card.locator('b')).toHaveText('50.9 s')
  await expect(card.locator('small')).toContainText('12.1 h')
})
