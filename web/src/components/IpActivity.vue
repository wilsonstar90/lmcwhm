<script setup lang="ts">
import { computed, h, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { NAlert, NDataTable, NEmpty, NSpin, NTabPane, NTabs, type DataTableColumns } from 'naive-ui'
import { get, ApiError } from '../api/client'
import { bytes, durationMs } from '../format'
import DateTime from './DateTime.vue'
import IpGeo from './IpGeo.vue'
import IPStatusTags from './IPStatusTags.vue'
import { useIPStatuses } from '../composables/useIPStatuses'

interface Access { time: number; ip: string; host: string; method: string; path: string; status: number; bytes: number; duration: number; ua: string; block?: string }
interface SecEvent { time: number; site: string; host: string; method: string; uri: string; action: string; source: string; rule: string; status: number }
interface Activity {
  summary: { hits: number; bytes: number; errors: number; avg_ms: number }
  requests: Access[]
}
interface Response { activity: Activity; events: SecEvent[] }

const props = defineProps<{ ip: string; endpoint: string; domain?: string }>()
const { statuses: ipStatuses, loading: ipStatusLoading, enabled: showIPStatus } = useIPStatuses(() => [props.ip])
const { t, te, locale } = useI18n()
const loading = ref(false)
const data = ref<Response | null>(null)
const error = ref('')
let requestID = 0

async function load() {
  const request = ++requestID
  data.value = null
  if (!props.ip) return
  loading.value = true
  error.value = ''
  try {
    const domain = props.domain ? `&domain=${encodeURIComponent(props.domain)}` : ''
    const result = await get<Response>(`${props.endpoint}?ip=${encodeURIComponent(props.ip)}${domain}`)
    if (request === requestID) data.value = result
  } catch (e) {
    if (request === requestID) error.value = e instanceof ApiError ? e.text : String(e)
  } finally {
    if (request === requestID) loading.value = false
  }
}
watch(() => [props.ip, props.endpoint, props.domain], load, { immediate: true })

function reason(source: string, rule = '') {
  const key = 'evt.sources.' + source
  return (te(key) ? t(key) : source) + (rule ? ' · ' + rule : '')
}
const requestCols = computed<DataTableColumns<Access>>(() => [
  { title: () => t('common.time'), key: 'time', width: 150, render: (x) => h(DateTime, { unix: x.time }) },
  { title: () => t('smon.request'), key: 'path', minWidth: 240, ellipsis: { tooltip: true }, render: (x) => `${x.method} ${x.host}${x.path}` },
  { title: () => t('common.status'), key: 'status', width: 80, render: (x) => x.status },
  { title: () => t('evt.reason'), key: 'block', minWidth: 180, render: (x) => x.block ? reason(x.block.split(':')[0], x.block.split(':').slice(1).join(':')) : '—' },
  { title: () => t('smon.response_time'), key: 'duration', width: 100, render: (x) => x.duration > 0 ? durationMs(x.duration * 1000) : '—' },
])
const eventCols = computed<DataTableColumns<SecEvent>>(() => [
  { title: () => t('common.time'), key: 'time', width: 150, render: (x) => h(DateTime, { unix: x.time }) },
  { title: () => t('smon.behaviour'), key: 'uri', minWidth: 220, ellipsis: { tooltip: true }, render: (x) => `${x.method} ${x.site || x.host}${x.uri}` },
  { title: () => t('evt.reason'), key: 'rule', minWidth: 130, render: (x) => `${x.source}${x.rule ? ` · ${x.rule}` : ''}` },
  { title: () => t('evt.action'), key: 'action', width: 100, render: (x) => hTag(x.action, x.status) },
])
function hTag(action: string, status: number) {
  return `${t(`evt.actions.${action}`)} ${status}`
}
</script>

<template>
  <div class="activity ip-activity">
    <n-spin :show="loading">
      <n-alert v-if="error" type="error" :show-icon="false">{{ error }}</n-alert>
      <template v-else-if="data">
        <div class="ip"><IpGeo :ip="ip" detailed /></div>
        <div v-if="showIPStatus" class="policy-summary"><IPStatusTags :status="ipStatuses[ip]" :loading="ipStatusLoading" /><p>{{ t('ip_policy.note') }}</p></div>
        <div class="stats">
          <div><span>{{ t('smon.requests') }}</span><b>{{ data.activity.summary.hits.toLocaleString(locale) }}</b></div>
          <div><span>{{ t('stats.traffic') }}</span><b>{{ bytes(data.activity.summary.bytes) }}</b></div>
          <div><span>{{ t('stats.errors') }}</span><b>{{ data.activity.summary.errors.toLocaleString(locale) }}</b></div>
          <div><span>{{ t('smon.avg_response') }}</span><b>{{ data.activity.summary.avg_ms ? durationMs(data.activity.summary.avg_ms) : '—' }}</b></div>
        </div>
        <n-tabs type="segment" size="small">
          <n-tab-pane name="requests" :tab="`${t('smon.recent_requests')} (${data.activity.requests.length})`">
            <n-data-table v-if="data.activity.requests.length" :scroll-x="850" size="small" :columns="requestCols" :data="data.activity.requests" :max-height="360" />
            <n-empty v-if="!data.activity.requests.length" :description="t('smon.no_records')" />
          </n-tab-pane>
          <n-tab-pane name="events" :tab="`${t('smon.security_events')} (${data.events.length})`">
            <n-data-table v-if="data.events.length" :scroll-x="800" size="small" :columns="eventCols" :data="data.events" :max-height="360" />
            <n-empty v-if="!data.events.length" :description="t('smon.no_records')" />
          </n-tab-pane>
        </n-tabs>
      </template>
    </n-spin>
  </div>
</template>

<style scoped>
.policy-summary { display: grid; gap: 6px; margin-bottom: 12px; }
.policy-summary p { margin: 0; color: var(--lm-text-muted); font-size: 12px; line-height: 1.5; }

.activity { margin-top: 18px; }
.ip { margin-bottom: 12px; }
.stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; margin-bottom: 12px; }
.stats div { padding: 10px; border: 1px solid rgba(128,128,128,.16); border-radius: 8px; }
.stats span { display: block; font-size: 12px; opacity: .65; }
.stats b { display: block; margin-top: 4px; font-size: 18px; }
:global(.mobile-ui .ip-activity .stats) { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
:global(.mobile-ui .ip-activity .stats div) { padding: 12px; }
:global(.mobile-ui .ip-activity .stats span) { font-size: 14px; }
:global(.mobile-ui .ip-activity .stats b) { margin-top: 5px; font-size: 20px; }
</style>
