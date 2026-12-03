<script setup lang="ts">
// 網站防護 (as aaPanel's site protection): per website, the checks the edge
// runs before a request reaches it, and how many requests it refused.
import { computed, h, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  NAlert, NButton, NCard, NCheckbox, NDataTable, NDrawer, NDrawerContent, NDynamicTags, NInput, NInputNumber, NModal, NPopconfirm, NSelect, NSpace, NSwitch, NTag, NTooltip,
  useMessage, type DataTableColumns,
} from 'naive-ui'
import { get, patch, put, post, ApiError } from '../api/client'
import SecEvents from './SecEvents.vue'
import TaskModal from './TaskModal.vue'
import CdnHeaderList, { type CdnHeader } from './CdnHeaderList.vue'
import { Icon } from './icons'
import { datetime } from '../format'

interface Prot { on: boolean; observe: boolean; fake_spider: boolean; cdn: boolean; cdn_headers?: CdnHeader[] | null; idc: boolean; crawler: boolean; cc: number }
interface Row { domain: string; aliases: string[]; type: string; supported: boolean; proxied: boolean; protect: Prot; blocked: number; blocked_24h: number }
interface Info { rules_on: boolean; spiders: string[]; has_asn: boolean }
interface Settings { rules_on: boolean; crawlers: string[]; idc: { number: number; name: string }[] }

const emit = defineEmits<{ changed: [] }>()
const { t, locale } = useI18n()
const msg = useMessage()
const fail = (e: unknown) => msg.error(e instanceof ApiError ? e.text : String(e))
const rows = ref<Row[]>([])
const info = ref<Info>({ rules_on: false, spiders: [], has_asn: false })
const loading = ref(false)
const q = ref('')
const checked = ref<string[]>([])
const batch = ref<string | null>(null)
const saving = ref(false)

async function load() {
  loading.value = true
  try {
    const r = await get<{ sites: Row[]; info: Info }>('/protect/sites')
    rows.value = r.sites
    info.value = { ...r.info, spiders: r.info.spiders ?? [] }
  } catch (e) {
    fail(e)
  } finally {
    loading.value = false
  }
}
onMounted(() => { load(); loadWAF() })

async function apply(items: Record<string, Prot>, version: string) {
  if (saving.value) return
  saving.value = true
  try {
    const r = await put<{ task_id?: string }>('/protect/sites', { items, version })
    if (r.task_id) task.value = { id: r.task_id, title: Object.keys(items).join(', ') }
    else await load()
    emit('changed')
  } catch (e) {
    fail(e)
    load()
  } finally {
    saving.value = false
  }
}
const preview = ref<{ version: string; items: Record<string, Prot>; changes: { site: string; before: Prot; after: Prot }[] } | null>(null)
const modes = computed(() => [{ label: t('policy.observe'), value: 'observe' }, { label: t('policy.enforce'), value: 'enforce' }])
function differences(change: { before: Prot; after: Prot }) {
  return (Object.keys(change.after) as (keyof Prot)[]).filter(key => JSON.stringify(change.before[key]) !== JSON.stringify(change.after[key])).map(key => ({
    key: key === 'observe' ? t('policy.mode') : key === 'on' ? t('common.status') : key === 'cdn_headers' ? t('prot.cdn_headers') : t(`prot.cols.${key}`),
    before: display(key, change.before[key]), after: display(key, change.after[key]),
  }))
}
function display(key: keyof Prot, value: Prot[keyof Prot]) {
  if (key === 'observe') return t(value ? 'policy.observe' : 'policy.enforce')
  if (typeof value === 'boolean') return t(value ? 'sec.on' : 'sec.off')
  if (Array.isArray(value)) return value.map(x => x.name).join(', ')
  return String(value ?? '—')
}
async function save(items: Record<string, Prot>) {
  if (saving.value) return
  saving.value = true
  try {
    const r = await post<{ version: string; changes: { site: string; before: Prot; after: Prot }[] }>('/protect/sites/preview', { items })
    preview.value = { items, changes: r.changes, version: r.version }
  } catch (e) { fail(e) } finally { saving.value = false }
}
async function confirmPreview() {
  if (!preview.value) return
  const { items, version } = preview.value
  preview.value = null
  await apply(items, version)
}
interface Snapshot { id: number; created_at: number; before: Record<string, Prot>; after: Record<string, Prot> }
const history = ref<Snapshot[]>([])
const historyVisible = ref(false)
const historyPage = ref(1)
async function rollback() {
  try {
    history.value = (await get<{ items: Snapshot[] }>(`/protect/sites/history?offset=${(historyPage.value - 1) * 50}`)).items
    historyVisible.value = true
  } catch (e) { fail(e) }
}
async function restore(snapshot: Snapshot) {
  historyVisible.value = false
  await save(snapshot.before)
}

const set = (r: Row, patch: Partial<Prot>) => save({ [r.domain]: { ...r.protect, ...patch } })

const batchOptions = computed(() =>
  ['on', 'off', 'fake_on', 'fake_off', 'crawler_on', 'crawler_off', 'idc_on', 'idc_off'].map((k) => ({ label: t(`prot.batch.${k}`), value: k })),
)
function applyBatch() {
  const k = batch.value
  if (!k || !checked.value.length) return
  const [what, state] = k.includes('_') ? (k.split('_') as [string, string]) : ['on', k]
  const on = state === 'on'
  const key = ({ on: 'on', fake: 'fake_spider', crawler: 'crawler', idc: 'idc' } as Record<string, keyof Prot>)[what]
  const items: Record<string, Prot> = {}
  for (const r of rows.value.filter((x) => checked.value.includes(x.domain))) items[r.domain] = { ...r.protect, [key]: on }
  save(items)
}

// ---- refused requests of one site ----
const logSite = ref<string | null>(null)
const openLog = (d: string) => (logSite.value = d)

// ---- WAF (OWASP) per site ----
interface SiteWAF { id: number; domain: string; waf_off: boolean; waf_exclude: string[] }
const waf = ref<Record<string, SiteWAF>>({})
const wafOn = ref(false)
async function loadWAF() {
  try {
    const r = await get<{ settings: { enabled: boolean }; sites: (Omit<SiteWAF, 'waf_exclude'> & { waf_exclude: string[] | null })[] }>('/waf')
    wafOn.value = r.settings.enabled
    waf.value = Object.fromEntries(r.sites.map((x) => [x.domain, { ...x, waf_exclude: x.waf_exclude ?? [] }]))
  } catch {
    waf.value = {}
  }
}
const task = ref<{ id: string; title: string } | null>(null)
async function saveWAF(x: SiteWAF) {
  try {
    const r = await patch<{ task_id: string }>(`/sites/${x.id}`, { waf_off: x.waf_off, waf_exclude: x.waf_exclude })
    task.value = { id: r.task_id, title: `WAF · ${x.domain}` }
  } catch (e) {
    fail(e)
  }
}
const exclEdit = ref<SiteWAF | null>(null)

// ---- panel-wide settings ----
const settingsOpen = ref(false)
const crawlers = ref('')
const idc = ref('')
const idcRanges = ref(0)
const cur = ref<Settings | null>(null)
async function openSettings() {
  try {
    const r = await get<{ settings: Settings; idc_ranges: number }>('/protect/settings')
    cur.value = r.settings
    crawlers.value = r.settings.crawlers.join('\n')
    idc.value = r.settings.idc.map((a) => `${a.number} ${a.name}`).join('\n')
    idcRanges.value = r.idc_ranges
    settingsOpen.value = true
  } catch (e) {
    fail(e)
  }
}
async function saveSettings() {
  const asns = idc.value.split('\n').map((l) => l.trim()).filter(Boolean).map((l) => {
    const m = l.match(/^(?:AS)?(\d+)\s*(.*)$/i)
    return m ? { number: Number(m[1]), name: m[2].trim() } : null
  })
  if (asns.some((a) => !a)) return msg.error(t('prot.bad_asn'))
  try {
    const r = await put<{ task_id?: string }>('/protect/settings', { ...cur.value, crawlers: crawlers.value.split('\n'), idc: asns })
    msg.success(t('common.saved'))
    settingsOpen.value = false
    if (r.task_id) task.value = { id: r.task_id, title: t('prot.settings') }
    else load()
  } catch (e) {
    fail(e)
  }
}

const shown = computed(() => {
  const s = q.value.trim().toLowerCase()
  return s ? rows.value.filter((r) => r.domain.includes(s) || r.aliases.some((a) => a.includes(s))) : rows.value
})
const usesFake = computed(() => rows.value.some((r) => r.protect.on && r.protect.fake_spider))
const usesIDC = computed(() => rows.value.some((r) => r.protect.on && r.protect.idc))
// CDN (like aaPanel): the site is reached through a CDN; the visitor's
// address comes from the first of its headers that holds one.
const DEFAULT_CDN_HEADERS = ['CF-Connecting-IP', 'True-Client-IP', 'Ali-Cdn-Real-Ip', 'Cdn-Src-Ip', 'Cdn-Real-Ip', 'X-Real-IP',
  'X-Forwarded-For', 'X-Client-IP', 'Client-IP', 'Forwarded-For', 'X-Forwarded', 'Forwarded']
const cdnEdit = ref<{ row: Row; headers: CdnHeader[] } | null>(null)
function openCDN(r: Row) {
  cdnEdit.value = { row: r, headers: r.protect.cdn_headers?.length ? r.protect.cdn_headers.map((x) => ({ ...x })) : DEFAULT_CDN_HEADERS.map((name) => ({ name })) }
}
async function saveCDN() {
  const e = cdnEdit.value!
  const same = e.headers.length === DEFAULT_CDN_HEADERS.length && e.headers.every((x, i) => x.name === DEFAULT_CDN_HEADERS[i] && !x.remark)
  await set(e.row, { cdn_headers: same ? [] : e.headers })
  cdnEdit.value = null
}
const cdnCell = (r: Row) =>
  h(NSpace, { size: 4, align: 'center', wrap: false }, () => [
    h(NCheckbox, { checked: r.protect.cdn, disabled: !r.supported || saving.value, 'onUpdate:checked': (v: boolean) => set(r, { cdn: v }) }),
    r.protect.cdn ? h(NButton, { size: 'tiny', quaternary: true, title: t('prot.cdn_headers'), onClick: () => openCDN(r) }, () => 'Headers') : null,
  ])

const box = (r: Row, key: 'fake_spider' | 'idc' | 'crawler') =>
  h(NCheckbox, { checked: r.protect[key], disabled: !r.supported || !r.protect.on || saving.value, 'onUpdate:checked': (v: boolean) => set(r, { [key]: v }) })
const head = (key: string) => () => h(NTooltip, null, { trigger: () => h('span', { style: 'border-bottom: 1px dashed; cursor: help' }, t(`prot.cols.${key}`)), default: () => t(`prot.tips.${key}`) })
const columns = computed<DataTableColumns<Row>>(() => [
  { type: 'selection' },
  {
    title: () => t('prot.cols.site'),
    key: 'domain',
    minWidth: 200,
    render: (r) =>
      h(NSpace, { size: 4, align: 'center' }, () => [
        h('span', r.domain),
        r.aliases.length ? h(NTag, { size: 'tiny', bordered: false }, () => `+${r.aliases.length}`) : null,
        r.proxied ? h(NTag, { size: 'tiny', type: 'warning', bordered: false }, () => ['Cloudflare ', h(Icon, { name: 'cloud' })]) : null,
        !r.supported ? h(NTag, { size: 'tiny', bordered: false }, () => t('prot.passthrough')) : null,
      ]),
  },
  {
    title: () => t('prot.cols.blocked'),
    key: 'blocked',
    width: 110,
    sorter: (a, b) => a.blocked - b.blocked,
    render: (r) => h(NTooltip, null, { trigger: () => h('span', { style: r.blocked ? 'color: #d03050' : '' }, r.blocked.toLocaleString()), default: () => t('prot.blocked_24h', { n: r.blocked_24h.toLocaleString() }) }),
  },
  { title: t('policy.mode'), key: 'observe', width: 155, render: r => h(NSelect, { size: 'small', value: r.protect.observe ? 'observe' : 'enforce', options: modes.value, disabled: !r.supported || saving.value, 'onUpdate:value': (v: string) => set(r, { observe: v === 'observe' }) }) },
  { title: head('fake_spider'), key: 'fake_spider', width: 90, render: (r) => box(r, 'fake_spider') },
  { title: head('cdn'), key: 'cdn', width: 120, render: cdnCell },
  { title: head('idc'), key: 'idc', width: 80, render: (r) => box(r, 'idc') },
  { title: head('crawler'), key: 'crawler', width: 90, render: (r) => box(r, 'crawler') },
  {
    title: head('cc'),
    key: 'cc',
    width: 150,
    render: (r) =>
      h(NInputNumber, {
        size: 'tiny', min: 0, max: 100000, step: 10, value: r.protect.cc, disabled: !r.supported || !r.protect.on || saving.value, placeholder: t('prot.off'), style: 'width: 110px',
        'onUpdate:value': (v: number | null) => (r.protect.cc = v ?? 0),
        onBlur: () => set(r, { cc: r.protect.cc }),
      }),
  },
  {
    title: head('waf'),
    key: 'waf',
    width: 140,
    render: (r) => {
      const x = waf.value[r.domain]
      if (!x || !r.supported) return '—'
      return h(NSpace, { size: 6, align: 'center', wrap: false }, () => [
        h(NSwitch, { size: 'small', value: !x.waf_off, disabled: !wafOn.value, 'onUpdate:value': (on: boolean) => { x.waf_off = !on; saveWAF(x) } }),
        h(NButton, { size: 'tiny', quaternary: true, onClick: () => (exclEdit.value = { ...x, waf_exclude: [...x.waf_exclude] }) }, () => t('prot.excluded', { n: x.waf_exclude.length })),
      ])
    },
  },
  { title: () => t('common.status'), key: 'on', width: 80, render: (r) => h(NSwitch, { size: 'small', value: r.protect.on, disabled: !r.supported || saving.value, 'onUpdate:value': (v: boolean) => set(r, { on: v }) }) },
  { title: '', key: 'log', width: 100, render: (r) => h(NButton, { size: 'tiny', onClick: () => openLog(r.domain) }, () => t('prot.log')) },
])
</script>

<template>
  <n-modal v-model:show="historyVisible" preset="card" :title="t('unified.versions')" style="width: min(700px, 94vw)">
    <p>{{ t('unified.restore_hint') }}</p>
    <n-space vertical><n-card v-for="snapshot in history" :key="snapshot.id" size="small" :title="datetime(snapshot.created_at, locale)">
      <p style="overflow-wrap: anywhere">#{{ snapshot.id }} · {{ Object.keys(snapshot.before).join(', ') }}</p>
      <n-button @click="restore(snapshot)">{{ t('policy.preview') }}</n-button>
    </n-card>
    <n-space><n-button :disabled="historyPage === 1" @click="historyPage--; rollback()">{{ t('unified.previous') }}</n-button><n-button :disabled="history.length < 50" @click="historyPage++; rollback()">{{ t('unified.next') }}</n-button></n-space></n-space>
  </n-modal>

  <n-space justify="space-between" align="center" style="margin-bottom: 12px">
    <n-space align="center" :size="8">
      <n-tag :type="info.rules_on ? 'success' : 'default'" size="small" :bordered="false">{{ t('prot.rules_state', { s: info.rules_on ? t('sec.on') : t('sec.off') }) }}</n-tag>
      <n-tag size="small" :bordered="false">{{ t('prot.spiders', { n: info.spiders.length }) }}</n-tag>
    </n-space>
    <n-space :size="8">
      <n-input v-model:value="q" size="small" clearable :placeholder="t('prot.search')" style="width: 200px" />
      <n-button size="small" :disabled="saving" @click="historyPage = 1; rollback()">{{ t('unified.versions') }}</n-button>
      <n-button size="small" @click="openSettings">{{ t('prot.settings') }}</n-button>
      <n-button size="small" @click="load">{{ t('common.refresh') }}</n-button>
    </n-space>
  </n-space>
  <n-alert v-if="usesFake && !info.spiders.length" type="warning" :show-icon="false" style="margin-bottom: 12px">{{ t('prot.no_spiders') }}</n-alert>
  <n-alert v-if="usesIDC && !info.has_asn" type="warning" :show-icon="false" style="margin-bottom: 12px">{{ t('prot.no_asn') }}</n-alert>

  <n-data-table
    v-model:checked-row-keys="checked" size="small" :columns="columns" :data="shown" :loading="loading"
    :row-key="(r: Row) => r.domain" :pagination="{ pageSize: 20 }" :scroll-x="1100"
  />
  <n-space align="center" :size="8" style="margin-top: 10px">
    <n-select v-model:value="batch" :options="batchOptions" size="small" :placeholder="t('prot.batch_pick')" style="width: 200px" />
    <n-button size="small" type="primary" :disabled="saving || !batch || !checked.length" @click="applyBatch">{{ t('prot.batch_apply', { n: checked.length }) }}</n-button>
    <HintIcon><ul class="notes"><li>{{ t('prot.note_order') }}</li><li>{{ t('prot.note_cdn') }}</li><li>{{ t('prot.note_count') }}</li></ul></HintIcon>
  </n-space>

  <n-modal :show="!!preview" @update:show="(v: boolean) => !v && (preview = null)">
    <n-card v-if="preview" :title="t('policy.preview')" closable style="width: min(720px, calc(100vw - 32px)); max-height: 85dvh; overflow: auto" @close="preview = null">
      <p>{{ t('policy.preview_hint') }}</p>
      <div v-for="change in preview.changes" :key="change.site" style="margin-bottom: 16px">
        <b>{{ change.site }}</b>
        <p v-for="delta in differences(change)" :key="delta.key">{{ delta.key }}: {{ delta.before }} → {{ delta.after }}</p>
      </div>
      <template #footer><n-space justify="end"><n-button @click="preview = null; load()">{{ t('common.cancel') }}</n-button><n-button type="primary" :loading="saving" @click="confirmPreview">{{ t('common.confirm') }}</n-button></n-space></template>
    </n-card>
  </n-modal>
  <n-alert type="info" :show-icon="false" style="margin: 12px 0">{{ t('policy.observe_hint') }}</n-alert>
  <n-drawer :show="!!logSite" :width="1000" style="max-width: 100vw" @update:show="(v: boolean) => !v && (logSite = null)">
    <n-drawer-content :title="t('prot.log_title', { domain: logSite })" closable>
      <SecEvents v-if="logSite" :site="logSite" @task="(id: string, title: string) => (task = { id, title })" @changed="load" />
    </n-drawer-content>
  </n-drawer>
  <n-modal :show="!!exclEdit" @update:show="(v: boolean) => !v && (exclEdit = null)">
    <n-card v-if="exclEdit" style="width: min(520px, calc(100vw - 32px))" closable @close="exclEdit = null">
      <template #header><HintLabel :text="t('prot.excl_hint')">{{ t('prot.excl_title', { domain: exclEdit.domain }) }}</HintLabel></template>
      <n-dynamic-tags v-model:value="exclEdit.waf_exclude" />
      <template #footer>
        <n-space justify="end">
          <n-button @click="exclEdit = null">{{ t('common.cancel') }}</n-button>
          <n-button type="primary" @click="saveWAF({ ...exclEdit!, waf_exclude: exclEdit!.waf_exclude.filter((id) => /^\d{1,7}$/.test(id)) }); exclEdit = null; loadWAF()">{{ t('common.save') }}</n-button>
        </n-space>
      </template>
    </n-card>
  </n-modal>
  <TaskModal :task-id="task?.id ?? null" :title="task?.title ?? ''" @close="task = null; load(); loadWAF()" @done="load(); loadWAF()" />

  <n-modal :show="settingsOpen" @update:show="(v: boolean) => (settingsOpen = v)">
    <n-card :title="t('prot.settings')" style="width: min(640px, calc(100vw - 32px))" closable @close="settingsOpen = false">
      <n-space vertical :size="12">
        <div>
          <b>{{ t('prot.cols.crawler') }} <HintIcon :text="t('prot.crawlers_hint')" /></b>
          <n-input v-model:value="crawlers" type="textarea" :autosize="{ minRows: 5, maxRows: 12 }" />
        </div>
        <div>
          <b>{{ t('prot.cols.idc') }} <HintIcon :text="t('prot.idc_hint', { n: idcRanges.toLocaleString() })" /></b>
          <n-input v-model:value="idc" type="textarea" :autosize="{ minRows: 5, maxRows: 12 }" placeholder="16509 Amazon AWS" />
        </div>
      </n-space>
      <template #footer>
        <n-space justify="end">
          <n-button @click="settingsOpen = false">{{ t('common.cancel') }}</n-button>
          <n-button type="primary" @click="saveSettings">{{ t('common.save') }}</n-button>
        </n-space>
      </template>
    </n-card>
  </n-modal>

  <n-modal :show="!!cdnEdit" @update:show="(v: boolean) => !v && (cdnEdit = null)">
    <n-card v-if="cdnEdit" style="width: min(640px, calc(100vw - 32px))" closable @close="cdnEdit = null">
      <template #header><HintLabel :text="t('prot.cdn_risk')">{{ t('prot.cdn_headers_of', { site: cdnEdit.row.domain }) }}</HintLabel></template>
      <CdnHeaderList v-model="cdnEdit.headers" :defaults="DEFAULT_CDN_HEADERS" />
      <template #footer>
        <n-space justify="end">
          <n-button @click="cdnEdit = null">{{ t('common.cancel') }}</n-button>
          <n-button type="primary" @click="saveCDN">{{ t('common.save') }}</n-button>
        </n-space>
      </template>
    </n-card>
  </n-modal>
</template>

<style scoped>
.notes {
  font-size: 12px;
  opacity: 0.65;
  margin: 10px 0 0;
  padding-left: 18px;
}
.hint {
  font-size: 12px;
  opacity: 0.65;
  margin: 2px 0 6px;
}
</style>
