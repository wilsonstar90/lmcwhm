// Describe familiar cron forms without changing their execution semantics.
// Unsupported expressions stay explicitly custom; in particular DOM and DOW
// restrictions must not be described as an AND when the scheduler uses OR.
type Translate = (key: string, values?: Record<string, string | number>) => string
const aliases: Record<string,string> = {'@hourly':'0 * * * *','@daily':'0 0 * * *','@midnight':'0 0 * * *','@weekly':'0 0 * * 0','@monthly':'0 0 1 * *','@yearly':'0 0 1 1 *','@annually':'0 0 1 1 *'}
const pad = (n: number) => String(n).padStart(2,'0')
function single(field: string, min: number, max: number): number | null {
  if (!/^\d+$/.test(field)) return null
  const value = Number(field)
  return Number.isSafeInteger(value) && value >= min && value <= max ? value : null
}
function steps(field: string, limit: number): number[] | null {
  if (field === '*') return Array.from({length:limit},(_,i)=>i)
  const match = field.match(/^\*\/(\d+)$/)
  const n = match && single(match[1],1,limit)
  return n ? Array.from({length:Math.ceil(limit/n)},(_,i)=>i*n) : null
}
export function describeSchedule(expression: string, locale: string, t: Translate): string | null {
  let raw = expression.trim().replace(/\s+/g,' '), zone = ''
  const prefix = raw.match(/^(?:CRON_)?TZ=(\S+) (.+)$/)
  if (prefix) { zone=prefix[1]; raw=prefix[2] }
  raw = aliases[raw] ?? raw
  const fields = raw.split(' ')
  const list = (values: string[]) => values.join(/^(zh|ja)/.test(locale)?'、':', ')
  const text = (key: string, values?: Record<string,string|number>) => {
    const value=t('cron.period.'+key,values)
    return zone?t('cron.period.zone',{schedule:value,zone}):value
  }
  if (fields.length === 6) {
    const seconds=fields.shift()!
    if (seconds !== '0') {
      if (!fields.every(field=>field==='*')) return null
      const values=steps(seconds,60)
      if (!values) return null
      if (values.length===60) return text('every_second')
      const n=Number(seconds.slice(2))
      return 60%n===0?text('seconds',{n}):text('seconds_at',{values:list(values.map(String))})
    }
  }
  if (fields.length!==5) return null
  const [minute,hour,dom,month,dow]=fields as [string,string,string,string,string]
  const daily=dom==='*'&&month==='*'&&dow==='*'
  if (daily&&hour==='*') {
    const values=steps(minute,60)
    if (values) {
      if (values.length===60) return text('every_minute')
      const n=Number(minute.slice(2))
      return 60%n===0?text('minutes',{n}):text('minutes_at',{values:list(values.map(String))})
    }
  }
  const mi=single(minute,0,59)
  if (mi===null) return null
  if (daily&&hour==='*') return text('hourly',{minute:mi})
  if (daily&&hour.startsWith('*/')) {
    const hours=steps(hour,24)
    return hours?text('daily',{time:list(hours.map(hr=>`${pad(hr)}:${pad(mi)}`))}):null
  }
  const hr=single(hour,0,23)
  if (hr===null) return null
  const time=`${pad(hr)}:${pad(mi)}`
  if (daily) return text('daily',{time})
  if (dom==='*'&&month==='*') {
    const weekdayNames=['SUN','MON','TUE','WED','THU','FRI','SAT']
    const named=weekdayNames.indexOf(dow.toUpperCase())
    const day=named>=0?named:single(dow,0,6)
    if (day!==null) {
      const weekday=new Intl.DateTimeFormat(locale,{weekday:'long',timeZone:'UTC'}).format(new Date(Date.UTC(2026,0,4+day)))
      return text('weekly',{day:weekday,time})
    }
  }
  const day=single(dom,1,31)
  if (day!==null&&dow==='*') {
    if (month==='*') return text('monthly',{day,time})
    const mon=single(month,1,12)
    if (mon!==null) return text('yearly',{month:mon,day,time})
  }
  return null
}
