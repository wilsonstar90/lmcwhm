export function bytes(n: number): string {
  if (!n) return '0 B'
  const u = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const i = Math.max(0, Math.min(Math.floor(Math.log(n) / Math.log(1024)), u.length - 1))
  return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${u[i]}`
}

export function datetime(unix: number, locale: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'medium' }).format(unix * 1000)
}

// Counts use comma grouping consistently across the panel's supported languages.
const countFormat = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 })
export function count(n: number | null | undefined): string {
  return n == null ? '0' : Number.isFinite(n) ? countFormat.format(n) : '—'
}

export function durationMs(milliseconds: number): string {
  if (!Number.isFinite(milliseconds) || milliseconds < 0) return '—'
  const units = [{ size: 1, label: 'ms' }, { size: 1000, label: 's' }, { size: 60000, label: 'min' }, { size: 3600000, label: 'h' }, { size: 86400000, label: 'd' }]
  let index = 0
  while (index < units.length - 1 && Math.round(milliseconds / units[index].size * 10) / 10 >= units[index + 1].size / units[index].size) index++
  return `${(milliseconds / units[index].size).toFixed(1)} ${units[index].label}`
}
