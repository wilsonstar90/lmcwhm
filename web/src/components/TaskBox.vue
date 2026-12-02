<script setup lang="ts">
import { atBottom, follow } from '../composables/stickScroll'
// 消息盒子 (like aaPanel): a badge with the number of running tasks; the
// window lists them, the finished ones and a task's log.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { NBadge, NButton, NCard, NDataTable, NEmpty, NModal, NPagination, NPopconfirm, NTag, type DataTableColumns } from 'naive-ui'
import { get, post } from '../api/client'
import { datetime } from '../format'
import type { AlertEvent } from '../api/types'
import AlertDetail from './AlertDetail.vue'
import { Icon } from './icons'

interface Running { id: string; name: string; kind: 'task' | 'cron'; started: number; job_id?: number }
interface Row { id: string; name: string; status: 'success' | 'failed' | 'running' | 'queued' | 'cancelled'; error?: string; started: number; finished: number; log?: string }

const { t, te, locale } = useI18n()
const router = useRouter()
const show = ref(false)
const tab = ref<'running' | 'alerts' | 'history' | 'log'>('running')
const running = ref<Running[]>([])
const history = ref<Row[]>([])
const total = ref(0)
const page = ref(1)
const alerts = ref<AlertEvent[]>([])
const alertsTotal = ref(0)
const alertsPage = ref(1)
const alertDetail = ref<AlertEvent | null>(null)
const size = 10
const sel = ref<{ id: string; live: boolean } | null>(null)
const log = ref('')
const logEl = ref<HTMLElement | null>(null)
let timer: number | undefined

// "app.install:redis 7.4" → "安裝 redis 7.4"
function label(name: string) {
  const i = name.indexOf(':')
  const kind = i < 0 ? name : name.slice(0, i)
  const key = `tbx.names.${kind.replace(/\./g, '_')}`
  return (te(key) ? t(key) : kind) + (i < 0 ? '' : ' ' + name.slice(i + 1))
}
const took = (a: number, b: number) => {
  const s = Math.max(0, b - a)
  return s < 60 ? t('tbx.secs', { n: s }) : t('tbx.mins', { m: Math.floor(s / 60), s: s % 60 })
}
const now = ref(Math.floor(Date.now() / 1000))
const maintenanceFailure = ref('')
const maintenanceSeen = ref('')
const maintenanceUnread = computed(() => !!maintenanceFailure.value && maintenanceFailure.value !== maintenanceSeen.value)

async function loadRunning() {
  try {
    running.value = (await get<{ running: Running[] }>('/tasks')).running
  } catch {
    /* offline or restarting */
  }
}
async function loadMaintenance() {
  try {
    const m = await get<{ running: boolean; exit: number; version: string; log: string }>('/system/maintenance')
    const header = m.log.split('\n')[0] ?? ''
    maintenanceFailure.value = !m.running && m.exit > 0 ? `${m.version}:${m.exit}:${header}` : ''
    if (maintenanceUnread.value && show.value && tab.value === 'alerts') await loadAlerts()
  } catch {
    /* older backend or transient error */
  }
}
async function loadHistory() {
  const r = await get<{ items: Row[]; total: number }>(`/tasks/history?page=${page.value}&size=${size}`)
  history.value = r.items
  total.value = r.total
}
async function loadAlerts() {
  try {
    const r = await get<{ items: AlertEvent[]; total: number }>(`/alerts/events?limit=${size}&offset=${(alertsPage.value - 1) * size}`)
    alerts.value = r.items
    alertsTotal.value = r.total
  } catch {
    alerts.value = []
  }
}
async function loadLog() {
  if (!sel.value) return
  const stick = atBottom(logEl.value)
  try {
    if (sel.value.live) {
      const r = await get<{ status: string; log: string[] }>(`/tasks/${sel.value.id}`)
      log.value = r.log.join('\n')
      if (r.status !== 'running' && r.status !== 'queued') sel.value.live = false
    } else {
      log.value = (await get<Row>(`/tasks/history/${sel.value.id}`)).log ?? ''
    }
  } catch {
    // A finished task leaves memory for the history.
    if (sel.value.live) sel.value.live = false
  }
  requestAnimationFrame(() => follow(logEl.value, stick))
}
function openLog(id: string, live: boolean) {
  sel.value = { id, live }
  tab.value = 'log'
  log.value = ''
  loadLog()
}
function openTab(v: typeof tab.value) {
  tab.value = v
  if (v === 'history') loadHistory()
  if (v === 'alerts') {
    maintenanceSeen.value = maintenanceFailure.value
    loadAlerts()
  }
  if (v === 'log' && !sel.value) {
    const r = running.value.find((x) => x.kind === 'task')
    if (r) openLog(r.id, true)
    else if (history.value[0]) openLog(history.value[0].id, false)
  }
}
async function clearHistory() {
  await post('/tasks/history/clear')
  page.value = 1
  loadHistory()
}
async function cancelTask(r: Running) {
  await post(`/tasks/${r.id}/cancel`)
  loadRunning()
}

function tick() {
  if (document.hidden) return
  now.value = Math.floor(Date.now() / 1000)
  loadRunning()
  loadMaintenance()
  if (show.value && tab.value === 'log' && sel.value?.live) loadLog()
}
onMounted(() => {
  loadRunning()
  loadMaintenance()
  timer = window.setInterval(tick, 3000)
})
onBeforeUnmount(() => clearInterval(timer))
watch(show, (v) => {
  if (v) {
    loadRunning()
    loadHistory()
    loadAlerts()
  }
})

const cols = computed<DataTableColumns<Row>>(() => [
  { title: t('tbx.name'), key: 'name', minWidth: 180, ellipsis: { tooltip: true }, render: (r) => label(r.name) },
  { title: t('tbx.created'), key: 'started', width: 160, render: (r) => datetime(r.started, locale.value) },
  { title: t('tbx.took'), key: 'took', width: 90, render: (r) => took(r.started, r.finished) },
  { title: t('tbx.result'), key: 'status', width: 90, render: (r) => (r.status === 'success' ? t('task.success') : r.status === 'cancelled' ? t('common.cancel') : t('task.failed')) },
])
const rowProps = (r: Row) => ({ style: 'cursor: pointer', onClick: () => openLog(r.id, false) })
const alertCols = computed<DataTableColumns<AlertEvent>>(() => [
  { title: t('tbx.created'), key: 'created_at', width: 160, render: (e) => datetime(e.created_at, locale.value) },
  { title: t('alert.severity'), key: 'severity', width: 90, render: (e) => t(`alert.sev.${e.severity}`) },
  { title: t('alert.message'), key: 'title', minWidth: 220, ellipsis: { tooltip: true } },
])
const alertRowProps = (e: AlertEvent) => ({ style: 'cursor: pointer', onClick: () => { alertDetail.value = e } })
</script>

<template>
  <n-badge class="box-badge" :value="running.length + (maintenanceUnread ? 1 : 0)" :color="maintenanceUnread ? '#d03050' : running.length ? '#20a53a' : '#a0a0a0'" :max="99">
    <n-button size="tiny" quaternary class="box-btn" :aria-label="t('tbx.title')" @click="show = true"><Icon name="bell" :size="18" /></n-button>
  </n-badge>

  <n-modal v-model:show="show">
    <n-card class="box task-box" :title="t('tbx.title')" closable content-style="padding: 0" @close="show = false">
      <div class="layout">
        <nav class="side">
          <button :class="{ on: tab === 'running' }" @click="openTab('running')">{{ t('tbx.running') }} ({{ running.length }})</button>
          <button :class="{ on: tab === 'alerts' }" @click="openTab('alerts')">{{ t('tbx.alerts') }} ({{ alertsTotal }})</button>
          <button :class="{ on: tab === 'history' }" @click="openTab('history')">{{ t('tbx.history') }} ({{ total }})</button>
          <button :class="{ on: tab === 'log' }" @click="openTab('log')">{{ t('tbx.log') }}</button>
        </nav>
        <section class="main">
          <template v-if="tab === 'running'">
            <n-empty v-if="!running.length" :description="t('tbx.none')" style="margin: 48px 0" />
            <div v-for="r in running" :key="r.id" class="run" @click="r.kind === 'task' ? openLog(r.id, true) : (router.push({ name: 'cron' }), (show = false))">
              <n-tag size="small" :type="r.kind === 'cron' ? 'info' : 'success'">{{ r.kind === 'cron' ? t('tbx.cron') : t('task.running') }}</n-tag>
              <span class="name">{{ label(r.name) }}</span>
              <span class="when">{{ r.started ? took(r.started, now) : '' }}</span>
              <n-button v-if="r.kind === 'task'" size="tiny" quaternary @click.stop="cancelTask(r)">{{ t('common.cancel') }}</n-button>
            </div>
          </template>
          <template v-else-if="tab === 'alerts'">
            <n-data-table :columns="alertCols" :data="alerts" :row-props="alertRowProps" size="small" :scroll-x="520" />
            <n-pagination v-if="alertsTotal > size" v-model:page="alertsPage" :page-size="size" :item-count="alertsTotal" style="margin-top: 10px; justify-content: flex-end" @update:page="loadAlerts" />
          </template>
          <template v-else-if="tab === 'history'">
            <div class="hist-head">
              <span v-if="history.some((h) => h.status === 'failed')" class="fail-note">{{ t('tbx.failed_note') }}</span>
              <n-popconfirm v-if="total" @positive-click="clearHistory">
                <template #trigger><n-button size="small" quaternary>{{ t('tbx.clear') }}</n-button></template>
                {{ t('tbx.clear_confirm') }}
              </n-popconfirm>
            </div>
            <n-data-table :columns="cols" :data="history" :row-props="rowProps" size="small" :scroll-x="560" :row-class-name="(r: Row) => (r.status === 'failed' ? 'failed' : '')" />
            <n-pagination v-if="total > size" v-model:page="page" :page-size="size" :item-count="total" style="margin-top: 10px; justify-content: flex-end" @update:page="loadHistory" />
          </template>
          <template v-else>
            <n-empty v-if="!sel" :description="t('tbx.no_log')" style="margin: 48px 0" />
            <pre v-else ref="logEl" class="log">{{ log || '…' }}</pre>
          </template>
        </section>
      </div>
    </n-card>
  </n-modal>
  <AlertDetail :show="!!alertDetail" :event="alertDetail" @update:show="(v: boolean) => { if (!v) alertDetail = null }" />
</template>

<style scoped>
.box-btn {
  min-width: 40px;
  min-height: 40px;
  padding: 0 8px;
}
:global(.mobile-ui .box-badge :deep(.n-badge-sup)) {
    top: 8px;
    left: 2px;
    right: auto;
    transform: scale(0.8);
    transform-origin: top left;
  }
.box {
  width: min(760px, calc(100vw - 24px));
}
.layout {
  display: flex;
  min-height: min(520px, 70dvh);
  max-height: 75vh;
  max-height: 75dvh;
}
.side {
  display: flex;
  flex-direction: column;
  width: 128px;
  flex: none;
  background: rgba(128, 128, 128, 0.08);
  padding: 8px 0;
}
.side button {
  all: unset;
  cursor: pointer;
  padding: 10px 16px;
  font-size: 13px;
}
.side button.on {
  background: var(--n-color, rgba(255, 255, 255, 0.9));
  color: var(--lm-primary);
  font-weight: 600;
}
.main {
  flex: 1;
  min-width: 0;
  padding: 12px 16px;
  overflow: auto;
}
.run {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 4px;
  border-bottom: 1px solid rgba(128, 128, 128, 0.15);
  cursor: pointer;
}
.run .name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.run .when {
  font-size: 12px;
  opacity: 0.7;
  font-variant-numeric: tabular-nums;
}
.hist-head {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.fail-note {
  flex: 1;
  font-size: 12px;
  color: #d03050;
}
.log {
  margin: 0;
  background: #111;
  color: #ddd;
  border-radius: 8px;
  padding: 12px;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  height: 100%;
  min-height: 300px;
  max-height: 65vh;
  max-height: 65dvh;
  overflow: auto;
}
:deep(.failed td) {
  color: #d03050;
}
:global(.mobile-ui .task-box) {
    width: calc(100vw - 16px);
  }
:global(.mobile-ui .task-box .run) {
    min-height: 56px;
    font-size: 17px;
  }
:global(.mobile-ui .task-box .run .when),
  :global(.mobile-ui .task-box .fail-note) {
    font-size: 15px;
  }
:global(.mobile-ui .task-box .log) {
    padding: 14px;
    font-size: 15px;
  }
@media (max-width: 560px) {
  .layout {
    flex-direction: column;
  }
  .side {
    flex-direction: row;
    width: auto;
    overflow-x: auto;
    padding: 0;
  }
  .side button {
    white-space: nowrap;
  }
}
@media (max-width: 900px) {
  .layout { flex-direction: column; min-height: 0; max-height: 70dvh; }
  .side { flex-direction: row; gap: 4px; width: 100%; overflow-x: auto; padding: 4px; border-bottom: 1px solid var(--lm-border); }
  .side button { flex: none; min-height: 44px; padding: 8px 12px; font-size: 14px; white-space: nowrap; }
  .main { padding: 12px; min-height: 180px; }
}
</style>
