<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import {
  NAlert, NButton, NCard, NDataTable, NDatePicker, NEmpty, NGi, NGrid, NSelect, NSpace, NSpin,
  NTabPane, NTabs, NTag, type DataTableColumns,
} from 'naive-ui'
import { get, ApiError } from '../api/client'
import { bytes, durationMs } from '../format'
import { countryName, flag } from '../geo'
import LineChart from '../components/LineChart.vue'
import DatePeriodPicker from '../components/DatePeriodPicker.vue'
import DateTime from '../components/DateTime.vue'
import IpGeo from '../components/IpGeo.vue'
import IPStatusTags from '../components/IPStatusTags.vue'
import { useIPStatuses } from '../composables/useIPStatuses'
import DetailDrawer, { type DetailRow } from '../components/DetailDrawer.vue'
import IpActivity from '../components/IpActivity.vue'
import RequestActivity from '../components/RequestActivity.vue'

interface Site { id: number; domain: string; type: string; stopped: boolean; passthrough: boolean; log_available: boolean }
interface Point {
  t: number; requests: number; uv: number; bytes: number; s2xx: number; s3xx: number; s4xx: number; s5xx: number
  spider: number; blocked: number; fake_spider: number; duration_us: number; max_duration_us: number; avg_ms: number; max_ms: number
}
interface Top { key: string; hits: number; bytes: number; errors: number; avg_ms: number; country?: string; asn?: number; org?: string }
interface Bot { name: string; ip: string; hits: number; fake_hits: number; verified_hits: number; unverified_hits: number }
interface Report {
  domain: string; from: number; to: number; daily: boolean; total: Point; ips: number; avg_qps: number; live_qps: number
  availability: number; error_rate: number; series: Point[]; top: Record<string, Top[]>; countries: Top[]; bots: Bot[]
}
interface Live { at: number; steps: number[]; qps: number[]; bps: number[] }
interface Access { time: number; ip: string; host: string; site?: string; method: string; path: string; status: number; bytes: number; duration: number; ua: string; block?: string }
interface PathDetail { path: string; sites: Top[]; requests: Access[]; site_types: Record<string, string> }

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const sites = ref<Site[]>([])
const domain = ref(typeof route.query.domain === 'string' ? route.query.domain : '')
const routeDate = (key: string) => {
  const value = route.query[key]
  return typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value) ? value : ''
}
const timestamp = (value: string) => new Date(`${value}T00:00:00`).getTime()
const initialFrom = routeDate('from'), initialTo = routeDate('to')
const initialRange: [number, number] | null = initialFrom && initialTo ? [timestamp(initialFrom), timestamp(initialTo)] : null
const days = ref(initialRange ? 0 : typeof route.query.days === 'string' && [1, 2, 7, 30].includes(Number(route.query.days)) ? Number(route.query.days) : 1)
const dateRange = ref<[number, number] | null>(initialRange)
const period = ref<string | number>(initialRange ? 'custom' : days.value)
const rep = ref<Report | null>(null)
const live = ref<Live | null>(null)
const recent = ref<Access[]>([])
const loading = ref(false)
const error = ref('')
const tab = ref('url')
const selectedIP = ref('')
const selectedPath = ref('')
const pathDetail = ref<PathDetail | null>(null)
const pathLoading = ref(false)
const pathError = ref('')
const { statuses: ipStatuses, loading: ipStatusLoading, enabled: showIPStatus } = useIPStatuses(() => [...(rep.value?.top.ip ?? []).map(item => item.key), ...(rep.value?.bots ?? []).map(item => item.ip), ...recent.value.map(item => item.ip), ...(selectedPath.value ? pathDetail.value?.requests ?? [] : []).map(item => item.ip)])
let timer: number | undefined
let reportRequest = 0
let liveRequest = 0
let pathRequest = 0
let liveDomain = domain.value
const num = (n: number) => n.toLocaleString(locale.value)
const ms = (n: number) => n > 0 ? durationMs(n) : '—'
const fail = (e: unknown) => { error.value = e instanceof ApiError ? e.text : String(e) }
const midnight = (ts: number) => { const d = new Date(ts); d.setHours(0, 0, 0, 0); return d.getTime() }
const dateDisabled = (ts: number) => ts > Date.now() || midnight(ts) < midnight(Date.now()) - 29 * 86400000
const dateStamp = (ts: number) => {
  const d = new Date(ts)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

const siteOptions = computed(() => [
  { label: t('smon.all_sites'), value: '', disabled: false },
  ...sites.value.map((s) => ({ label: s.passthrough ? `${s.domain} · ${t('smon.tcp_only')}` : s.domain, value: s.domain, disabled: s.passthrough })),
])
const liveNow = computed(() => {
  const l = live.value
  if (!l?.qps.length) return { qps: 0, bps: 0 }
  return { qps: l.qps[l.qps.length - 1], bps: l.bps[l.bps.length - 1] }
})
const cards = computed(() => {
  const r = rep.value
  if (!r) return []
  return [
    { key: 'requests', label: t('smon.requests'), value: num(r.total.requests), sub: `PV / ${t('smon.requests')}`, tone: '' },
    { key: 'uv', label: 'UV / IP', value: `${num(r.total.uv)} / ${num(r.ips)}`, sub: t('smon.uv_hint'), tone: '' },
    { key: 'bytes', label: t('stats.traffic'), value: bytes(r.total.bytes), sub: `${bytes(liveNow.value.bps)}/s`, tone: '' },
    { key: 'qps', label: 'QPS', value: liveNow.value.qps.toFixed(2), sub: `${t('smon.avg_qps')}: ${r.avg_qps.toFixed(3)}`, tone: '' },
    { key: 'errors', label: t('stats.errors'), value: num(r.total.s4xx + r.total.s5xx), sub: `${r.error_rate.toFixed(2)}%`, tone: r.error_rate >= 5 ? 'bad' : '' },
    { key: 'availability', label: t('smon.availability'), value: r.total.requests ? `${r.availability.toFixed(2)}%` : '—', sub: t('smon.availability_hint'), tone: r.total.requests && r.availability < 99 ? 'bad' : '' },
    { key: 'response', label: t('smon.avg_response'), value: ms(r.total.avg_ms), sub: `${t('smon.max_response')}: ${ms(r.total.max_ms)}`, tone: '' },
    { key: 'bots', label: t('smon.bots'), value: num(r.total.spider), sub: `${t('smon.fake_bots')}: ${num(r.total.fake_spider)}`, tone: r.total.fake_spider ? 'bad' : '' },
  ]
})

async function load() {
  const request = ++reportRequest
  const site = domain.value
  const selectedDays = days.value
  rep.value = null
  recent.value = []
  selectedIP.value = ''
  selectedPath.value = ''
  pathDetail.value = null
  activity.value = null
  ++pathRequest
  if (liveDomain !== site) live.value = null
  liveDomain = site
  void poll()
  loading.value = true
  error.value = ''
  try {
    const range = dateRange.value
    const from = range ? dateStamp(range[0]) : ''
    const to = range ? dateStamp(range[1]) : ''
    const query = range
      ? `domain=${encodeURIComponent(site)}&from=${from}&to=${to}`
      : `domain=${encodeURIComponent(site)}&days=${selectedDays}`
    const [r, logs] = await Promise.all([
      get<Report>(`/sitemonitor?${query}`),
      get<{ items: Access[] }>(`/sitemonitor/logs?domain=${encodeURIComponent(site)}`),
    ])
    if (request !== reportRequest || site !== domain.value) return
    rep.value = r
    recent.value = logs.items
    router.replace({ query: {
      ...(site ? { domain: site } : {}),
      ...(range ? { from, to } : selectedDays !== 1 ? { days: String(selectedDays) } : {}),
    } }).catch(() => {})
  } catch (e) {
    if (request === reportRequest) fail(e)
  } finally {
    if (request === reportRequest) loading.value = false
  }
}
function selectPeriod(value: string | number) {
  period.value = value
  if (value === 'custom') return
  if (value === 'yesterday') {
    const date = new Date()
    date.setDate(date.getDate() - 1)
    date.setHours(0, 0, 0, 0)
    dateRange.value = [date.getTime(), date.getTime()]
    days.value = 0
    void load()
  } else if ([1, 2, 7, 30].includes(Number(value))) selectDays(Number(value))
}
function selectDays(value: number) {
  days.value = value
  dateRange.value = null
  void load()
}
function selectRange(value: [number, number] | null) {
  dateRange.value = value
  days.value = value ? 0 : 1
  period.value = value ? 'custom' : 1
  void load()
}
async function openPath(path: string) {
  const request = ++pathRequest
  const site = domain.value
  selectedPath.value = path
  pathDetail.value = null
  pathError.value = ''
  pathLoading.value = true
  try {
    const range = dateRange.value
    const period = range ? `from=${dateStamp(range[0])}&to=${dateStamp(range[1])}` : `days=${days.value}`
    const detail = await get<PathDetail>(`/sitemonitor/path?domain=${encodeURIComponent(site)}&path=${encodeURIComponent(path)}&${period}`)
    if (request === pathRequest && site === domain.value && selectedPath.value === path) pathDetail.value = detail
  } catch (e) {
    if (request === pathRequest) pathError.value = e instanceof ApiError ? e.text : String(e)
  } finally {
    if (request === pathRequest) pathLoading.value = false
  }
}
function openPathIP(ip: string) {
  selectedPath.value = ''
  selectedIP.value = ip
}
const activity = ref<{ kind: 'country' | 'status' | 'spider' | 'ref'; key: string } | null>(null)
const activityTitle = computed(() => {
  if (!activity.value) return ''
  if (activity.value.kind === 'spider') return t('stats.spider') + ' · ' + activity.value.key
  if (activity.value.kind === 'ref') return t('stats.referrer') + ' · ' + activity.value.key
  return activity.value.kind === 'status' ? `${t('common.status')} ${activity.value.key}` : activity.value.key === '??' ? t('stats.unknown') : `${flag(activity.value.key)} ${countryName(activity.value.key, locale.value)}`
})
function openActivityIP(ip: string) {
  activity.value = null
  selectedIP.value = ip
}
async function poll() {
  const request = ++liveRequest
  const site = domain.value
  try {
    const sample = await get<Live>(`/sitemonitor/live?domain=${encodeURIComponent(site)}`)
    if (request === liveRequest && site === domain.value) live.value = sample
  } catch {
    /* keep the last live sample */
  }
}
onMounted(async () => {
  try {
    sites.value = (await get<{ items: Site[] }>('/sitemonitor/sites')).items
    if (domain.value && sites.value.some((s) => s.domain === domain.value && s.passthrough)) domain.value = ''
  } catch (e) {
    fail(e)
  }
  await load()
  timer = window.setInterval(poll, 5000)
})
onUnmounted(() => {
  clearInterval(timer)
  ++reportRequest
  ++liveRequest
  ++pathRequest
})

const urlCols = computed<DataTableColumns<Top>>(() => [
  { title: () => t('stats.url'), key: 'key', minWidth: 220, ellipsis: { tooltip: true } },
  { title: () => t('stats.hits'), key: 'hits', width: 100, align: 'right', render: (x) => num(x.hits) },
  { title: () => t('stats.errors'), key: 'errors', width: 100, align: 'right', render: (x) => h(NTag, { size: 'small', type: x.errors ? 'error' : 'default' }, () => num(x.errors)) },
  { title: () => t('smon.avg_response'), key: 'avg_ms', width: 120, align: 'right', render: (x) => ms(x.avg_ms) },
  { title: () => t('stats.traffic'), key: 'bytes', width: 110, align: 'right', render: (x) => bytes(x.bytes) },
])
const ipCols = computed<DataTableColumns<Top>>(() => [
  { title: () => t('common.ip'), key: 'key', minWidth: 230, render: (x) => h(IpGeo, { ip: x.key }) },
  ...(showIPStatus.value ? [{ title: () => t('ip_policy.column'), key: 'ip_policy', minWidth: 220, render: (x: Top) => h(IPStatusTags, { status: ipStatuses.value[x.key], loading: ipStatusLoading.value }) }] : []),
  { title: () => t('stats.hits'), key: 'hits', width: 100, align: 'right', render: (x) => num(x.hits) },
  { title: () => t('stats.errors'), key: 'errors', width: 100, align: 'right', render: (x) => num(x.errors) },
  { title: () => t('smon.avg_response'), key: 'avg_ms', width: 120, align: 'right', render: (x) => ms(x.avg_ms) },
  { title: () => t('stats.traffic'), key: 'bytes', width: 110, align: 'right', render: (x) => bytes(x.bytes) },
])
const countryCols = computed<DataTableColumns<Top>>(() => [
  { title: () => t('stats.country'), key: 'key', minWidth: 180, render: (x) => x.key === '??' ? t('stats.unknown') : `${flag(x.key)} ${countryName(x.key, locale.value)}` },
  { title: () => t('stats.hits'), key: 'hits', width: 110, align: 'right', render: (x) => num(x.hits) },
])
const simpleCols = computed<DataTableColumns<Top>>(() => [
  { title: () => tab.value === 'status' ? t('common.status') : tab.value === 'ref' ? t('stats.referrer') : t('stats.spider'), key: 'key', minWidth: 180, render: (x) => ['status', 'spider', 'ref'].includes(tab.value) ? h(NButton, { text: true, type: 'primary', 'aria-label': t('common.detail') + ' ' + x.key, onClick: () => (activity.value = { kind: tab.value as 'status' | 'spider' | 'ref', key: x.key }) }, () => x.key) : x.key },
  { title: () => t('stats.hits'), key: 'hits', width: 110, align: 'right', render: (x) => num(x.hits) },
  { title: () => t('stats.traffic'), key: 'bytes', width: 110, align: 'right', render: (x) => bytes(x.bytes) },
])
const botCols = computed<DataTableColumns<Bot>>(() => [
  { title: () => t('stats.spider'), key: 'name', width: 160 },
  { title: () => t('common.ip'), key: 'ip', minWidth: 230, render: (x) => h(IpGeo, { ip: x.ip }) },
  ...(showIPStatus.value ? [{ title: () => t('ip_policy.column'), key: 'ip_policy', minWidth: 220, render: (x: Bot) => h(IPStatusTags, { status: ipStatuses.value[x.ip], loading: ipStatusLoading.value }) }] : []),
  { title: () => t('smon.verification'), key: 'trust', width: 150, render: (x) => h(NTag, { size: 'small', type: x.fake_hits ? 'error' : x.verified_hits ? 'success' : 'default' }, () => x.fake_hits ? t('smon.fake') : x.verified_hits ? t('smon.verified') : t('smon.unverified')) },
  { title: () => t('stats.hits'), key: 'hits', width: 100, align: 'right', render: (x) => num(x.hits) },
  { title: () => t('smon.fake_hits'), key: 'fake_hits', width: 110, align: 'right', render: (x) => num(x.fake_hits) },
])
const requestCols = computed<DataTableColumns<Access>>(() => [
  { title: () => t('common.time'), key: 'time', width: 165, render: (x) => h(DateTime, { unix: x.time }) },
  { title: () => t('common.ip'), key: 'ip', minWidth: 220, render: (x) => h(IpGeo, { ip: x.ip }) },
  ...(showIPStatus.value ? [{ title: () => t('ip_policy.column'), key: 'ip_policy', minWidth: 220, render: (x: Access) => h(IPStatusTags, { status: ipStatuses.value[x.ip], loading: ipStatusLoading.value }) }] : []),
  { title: () => t('smon.request'), key: 'path', minWidth: 280, ellipsis: { tooltip: true }, render: (x) => `${x.method} ${x.host}${x.path}` },
  { title: () => t('common.status'), key: 'status', width: 100, render: (x) => h(NTag, { size: 'small', type: x.status >= 500 ? 'error' : x.status >= 400 ? 'warning' : 'success' }, () => x.status) },
  { title: () => t('smon.response_time'), key: 'duration', width: 110, align: 'right', render: (x) => x.duration ? durationMs(x.duration * 1000) : '—' },
  { title: () => t('stats.traffic'), key: 'bytes', width: 100, align: 'right', render: (x) => bytes(x.bytes) },
])
function siteTypeLabel(site?: string) {
  if (!site) return '—'
  const type = pathDetail.value?.site_types[site] ?? sites.value.find((s) => s.domain === site)?.type ?? ''
  if (!type) return site
  const label = type === 'static' ? t('site.static') : type === 'proxy' ? t('site.proxy') : ['node', 'python', 'java', 'tomcat'].includes(type) ? `Docker · ${type}` : type.toUpperCase()
  return `${site} · ${label}`
}
const pathSiteCols = computed<DataTableColumns<Top>>(() => [
  { title: () => t('smon.path_site'), key: 'key', minWidth: 280, render: (x) => siteTypeLabel(x.key) },
  { title: () => t('stats.hits'), key: 'hits', width: 100, align: 'right', render: (x) => num(x.hits) },
  { title: () => t('stats.errors'), key: 'errors', width: 100, align: 'right', render: (x) => num(x.errors) },
  { title: () => t('smon.avg_response'), key: 'avg_ms', width: 120, align: 'right', render: (x) => ms(x.avg_ms) },
  { title: () => t('stats.traffic'), key: 'bytes', width: 110, align: 'right', render: (x) => bytes(x.bytes) },
])
const pathRequestCols = computed<DataTableColumns<Access>>(() => [
  { title: () => t('common.time'), key: 'time', width: 165, render: (x) => h(DateTime, { unix: x.time }) },
  { title: () => t('common.ip'), key: 'ip', minWidth: 260, render: (x) => h(IpGeo, { ip: x.ip }) },
  ...(showIPStatus.value ? [{ title: () => t('ip_policy.column'), key: 'ip_policy', minWidth: 220, render: (x: Access) => h(IPStatusTags, { status: ipStatuses.value[x.ip], loading: ipStatusLoading.value }) }] : []),
  { title: () => t('smon.path_site'), key: 'site', minWidth: 280, render: (x) => siteTypeLabel(x.site) },
  { title: () => t('smon.request'), key: 'path', minWidth: 280, ellipsis: { tooltip: true }, render: (x) => `${x.method} ${x.host}${x.path}` },
  { title: () => t('common.status'), key: 'status', width: 100, render: (x) => h(NTag, { size: 'small', type: x.status >= 500 ? 'error' : x.status >= 400 ? 'warning' : 'success' }, () => x.status) },
  { title: () => t('smon.response_time'), key: 'duration', width: 110, align: 'right', render: (x) => x.duration ? durationMs(x.duration * 1000) : '—' },
  { title: () => t('stats.traffic'), key: 'bytes', width: 100, align: 'right', render: (x) => bytes(x.bytes) },
])
const pathRows = computed<DetailRow[]>(() => selectedPath.value ? [{ label: t('stats.url'), value: selectedPath.value, mono: true }] : [])
const ipRows = computed<DetailRow[]>(() => selectedIP.value ? [{ label: t('common.ip'), value: () => h(IpGeo, { ip: selectedIP.value }) }] : [])
const rowClick = (key: string) => { selectedIP.value = key }
const botRowClick = (x: Bot) => { selectedIP.value = x.ip }
</script>

<template>
  <n-card size="small">
    <template #header><HintLabel :text="t('smon.intro')">{{ t('smon.title') }}</HintLabel></template>
    <template #header-extra>
      <n-space :size="8">
        <n-button size="small" quaternary @click="router.push({ name: 'security', query: { tab: 'overview' } })">{{ t('smon.firewall') }}</n-button>
        <n-button size="small" quaternary @click="router.push({ name: 'uptime' })">{{ t('menu.uptime') }}</n-button>
      </n-space>
    </template>
    <n-space vertical :size="12">
      <n-space align="center" :size="8" style="flex-wrap: wrap">
        <n-select v-model:value="domain" :options="siteOptions" filterable size="small" style="min-width: 240px" @update:value="load" />
        <DatePeriodPicker :model-value="period" :presets="[{ value: 1, label: t('stats.today') }, { value: 'yesterday', label: t('tr.yesterday') }, ...[2, 7, 30].map((n) => ({ value: n, label: t('stats.days', { n }) }))]" @update:model-value="selectPeriod">
          <n-date-picker
            :value="dateRange" type="daterange" size="small" clearable class="dates"
            :is-date-disabled="dateDisabled" :start-placeholder="t('smon.date_start')" :end-placeholder="t('smon.date_end')"
            @update:value="selectRange"
          />
        </DatePeriodPicker>
        <n-button size="small" :loading="loading" @click="load">{{ t('common.refresh') }}</n-button>
      </n-space>
      <n-alert v-if="error" type="error" :show-icon="false">{{ error }}</n-alert>
      <n-spin :show="loading && !rep">
        <template v-if="rep">
          <div class="metrics">
            <div v-for="c in cards" :key="c.key" class="metric" :class="c.tone"><span>{{ c.label }}</span><b>{{ c.value }}</b><small>{{ c.sub }}</small></div>
          </div>
          <n-grid cols="1 l:2" responsive="screen" :x-gap="12" :y-gap="12" style="margin-top: 12px">
            <n-gi><n-card size="small" :title="rep.daily ? t('stats.per_day') : t('stats.per_hour')"><LineChart :times="rep.series.map((x) => x.t)" :series="[{ name: 'PV', values: rep.series.map((x) => x.requests) }, { name: 'UV', values: rep.series.map((x) => x.uv) }]" :format="(v: number) => num(Math.round(v))" :height="220" /></n-card></n-gi>
            <n-gi><n-card size="small" :title="t('smon.live_qps')"><LineChart v-if="live" :times="live.steps" :series="[{ name: 'QPS', values: live.qps }]" :format="(v: number) => `${v.toFixed(2)}/s`" :height="220" seconds /></n-card></n-gi>
          </n-grid>
          <n-grid cols="1 l:2" responsive="screen" :x-gap="12" :y-gap="12" style="margin-top: 12px">
            <n-gi><n-card size="small" :title="t('smon.response_trend')"><LineChart :times="rep.series.map((x) => x.t)" :series="[{ name: t('smon.avg_response'), values: rep.series.map((x) => x.avg_ms) }]" :format="(v: number) => ms(v)" :height="200" /></n-card></n-gi>
            <n-gi><n-card size="small" :title="t('smon.live_bandwidth')"><LineChart v-if="live" :times="live.steps" :series="[{ name: t('stats.traffic'), values: live.bps }]" :format="(v: number) => `${bytes(v)}/s`" :height="200" seconds /></n-card></n-gi>
          </n-grid>
          <n-card size="small" style="margin-top: 12px">
            <n-tabs v-model:value="tab" type="line" size="small">
              <n-tab-pane name="url" :tab="t('stats.top_urls')"><n-data-table size="small" :columns="urlCols" :data="rep.top.url ?? []" :scroll-x="800" :row-props="(x: Top) => ({ style: 'cursor:pointer', onClick: () => openPath(x.key) })" /></n-tab-pane>
              <n-tab-pane name="ip" :tab="t('stats.top_ips')"><n-data-table size="small" :columns="ipCols" :data="rep.top.ip ?? []" :scroll-x="1020" :row-props="(x: Top) => ({ style: 'cursor:pointer', onClick: () => rowClick(x.key) })" /></n-tab-pane>
              <n-tab-pane name="country" :tab="t('stats.countries')"><n-data-table size="small" :columns="countryCols" :data="rep.countries" :row-props="(x: Top) => ({ style: 'cursor:pointer', onClick: () => (activity = { kind: 'country', key: x.key }) })" /></n-tab-pane>
              <n-tab-pane name="status" :tab="t('stats.status')"><n-data-table size="small" :columns="simpleCols" :data="rep.top.status ?? []" :row-props="(x: Top) => ({ style: 'cursor:pointer', onClick: () => (activity = { kind: 'status', key: x.key }) })" /></n-tab-pane>
              <n-tab-pane name="ref" :tab="t('stats.referrers')"><n-data-table size="small" :columns="simpleCols" :data="rep.top.ref ?? []" :row-props="(x: Top) => ({ style: 'cursor:pointer', onClick: () => (activity = { kind: 'ref', key: x.key }) })" /></n-tab-pane>
              <n-tab-pane name="spider" :tab="t('stats.spiders')"><n-data-table size="small" :columns="simpleCols" :data="rep.top.spider ?? []" :row-props="(x: Top) => ({ style: 'cursor:pointer', onClick: () => (activity = { kind: 'spider', key: x.key }) })" /></n-tab-pane>
              <n-tab-pane name="bots" :tab="t('smon.bot_ips')"><n-data-table size="small" :columns="botCols" :data="rep.bots" :scroll-x="1120" :row-props="(x: Bot) => ({ style: 'cursor:pointer', onClick: () => botRowClick(x) })" /></n-tab-pane>
              <n-tab-pane name="requests" :tab="t('smon.recent_requests')"><n-data-table size="small" :columns="requestCols" :data="recent" :scroll-x="1100" :row-props="(x: Access) => ({ style: 'cursor:pointer', onClick: () => rowClick(x.ip) })" /></n-tab-pane>
            </n-tabs>
            <n-empty v-if="!rep.total.requests && !recent.length" :description="t('smon.no_data')" />
          </n-card>
        </template>
        <n-empty v-else-if="!loading" :description="t('smon.no_data')" />
      </n-spin>
    </n-space>
  </n-card>
  <DetailDrawer :show="!!selectedPath" :title="t('smon.path_detail')" :rows="pathRows" :width="960" @close="selectedPath = ''">
    <n-space vertical :size="16" class="path-detail">
      <HintLabel :text="t('smon.path_raw_hint')">{{ t('smon.path_requests') }}</HintLabel>
      <n-alert v-if="pathError" type="error" :show-icon="false">{{ pathError }}</n-alert>
      <n-spin :show="pathLoading">
        <template v-if="pathDetail">
          <h3>{{ t('smon.path_sites') }}</h3>
          <n-data-table size="small" :columns="pathSiteCols" :data="pathDetail.sites" :scroll-x="800" />
          <n-empty v-if="!pathDetail.sites.length" :description="t('smon.no_data')" />
          <h3>{{ t('smon.path_requests') }}</h3>
          <n-data-table
            size="small" :columns="pathRequestCols" :data="pathDetail.requests" :scroll-x="1540"
            :row-props="(x: Access) => ({ style: 'cursor:pointer', onClick: () => openPathIP(x.ip) })"
          />
          <n-empty v-if="!pathDetail.requests.length" :description="t('smon.path_no_raw')" />
        </template>
      </n-spin>
    </n-space>
  </DetailDrawer>
  <DetailDrawer :show="!!activity" :title="activityTitle" :rows="[]" :width="960" @close="activity = null">
    <RequestActivity
      v-if="activity" :kind="activity.kind" :value="activity.key" endpoint="/sitemonitor/activity" :domain="domain" :days="days"
      :from="dateRange ? dateStamp(dateRange[0]) : ''" :to="dateRange ? dateStamp(dateRange[1]) : ''" @ip="openActivityIP"
    />
  </DetailDrawer>
  <DetailDrawer :show="!!selectedIP" :title="selectedIP" :rows="ipRows" :width="760" @close="selectedIP = ''">
    <IpActivity v-if="selectedIP" :ip="selectedIP" endpoint="/sitemonitor/ip" :domain="domain" />
  </DetailDrawer>
</template>

<style scoped>
.dates { width: 260px; max-width: 100%; }
.path-detail { margin-top: 18px; }
.path-detail h3 { margin: 0; font-size: 18px; }
.metrics { display: grid; grid-template-columns: repeat(auto-fit, minmax(165px, 1fr)); gap: 10px; }
.metric { padding: 12px 14px; border: 1px solid rgba(128,128,128,.18); border-radius: 8px; box-shadow: inset 3px 0 #2a78d6; min-width: 0; }
.metric.bad { box-shadow: inset 3px 0 #d03050; }
.metric span, .metric small { display: block; opacity: .65; }
.metric span { font-size: 13px; }
.metric b { display: block; margin: 5px 0; font-size: 24px; overflow-wrap: anywhere; }
.metric small { font-size: 11px; }
:global(.mobile-ui .metrics) { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
:global(.mobile-ui .metric) { min-height: 128px; padding: 14px; }
:global(.mobile-ui .metric span) { font-size: 14px; }
:global(.mobile-ui .metric b) { margin: 7px 0; font-size: 30px; line-height: 1.25; }
:global(.mobile-ui .metric small) { font-size: 13px; line-height: 1.4; }
</style>
