<script setup lang="ts">
import { computed, h, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { NAlert, NButton, NDataTable, NEmpty, NSpin, NTag, type DataTableColumns } from 'naive-ui'
import { get, ApiError } from '../api/client'
import { datetime } from '../format'
import IpGeo from './IpGeo.vue'
import IPStatusTags from './IPStatusTags.vue'
import { useIPStatuses } from '../composables/useIPStatuses'

interface Group { method?: string; ip: string; host: string; path: string; status: number; hits: number; blocked: number; last: number }
const props = withDefaults(defineProps<{ kind: 'country' | 'status' | 'spider' | 'ref'; value: string; endpoint: string; domain?: string; day?: number; days?: number; from?: string; to?: string }>(), { domain: '', day: 0, from: '', to: '' })
const emit = defineEmits<{ ip: [ip: string] }>()
const { t, locale } = useI18n()
const items = ref<Group[]>([])
const { statuses: ipStatuses, loading: ipStatusLoading, enabled: showIPStatus } = useIPStatuses(() => items.value.map(item => item.ip))
const loading = ref(false)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    const period = props.from && props.to ? `from=${encodeURIComponent(props.from)}&to=${encodeURIComponent(props.to)}` : props.days !== undefined ? `days=${props.days}` : `day=${props.day}`
    items.value = (await get<{ items: Group[] }>(`${props.endpoint}?${props.kind}=${encodeURIComponent(props.value)}&domain=${encodeURIComponent(props.domain)}&${period}`)).items
  } catch (e) {
    error.value = e instanceof ApiError ? e.text : String(e)
  } finally {
    loading.value = false
  }
}
watch(() => [props.kind, props.value, props.domain, props.day, props.days, props.from, props.to], load, { immediate: true })
const num = (n: number) => n.toLocaleString(locale.value)
const cols = computed<DataTableColumns<Group>>(() => [
  { title: () => t('common.ip'), key: 'ip', minWidth: 320, render: (x) => h(NButton, { text: true, type: 'primary', 'aria-label': t('common.detail') + ' ' + x.ip, onClick: (event: MouseEvent) => { event.stopPropagation(); emit('ip', x.ip) } }, () => h(IpGeo, { ip: x.ip })) },
  ...(showIPStatus.value ? [{ title: () => t('ip_policy.column'), key: 'ip_policy', minWidth: 220, render: (x: Group) => h(IPStatusTags, { status: ipStatuses.value[x.ip], loading: ipStatusLoading.value }) }] : []),
  { title: () => t('smon.request'), key: 'path', minWidth: 250, ellipsis: { tooltip: true }, render: (x) => `${x.method ? x.method + ' ' : ''}${x.host}${x.path}` },
  { title: () => t('common.status'), key: 'status', width: 80, render: (x) => h(NTag, { size: 'small', type: x.status >= 400 ? 'warning' : 'success' }, () => x.status) },
  { title: () => t('stats.hits'), key: 'hits', width: 90, align: 'right', render: (x) => num(x.hits) },
  { title: () => t('tr.blocked_n'), key: 'blocked', width: 100, align: 'right', render: (x) => h(NTag, { size: 'small', type: x.blocked ? 'error' : 'default' }, () => num(x.blocked)) },
  { title: () => t('common.time'), key: 'last', width: 165, render: (x) => datetime(x.last, locale.value) },
])
const rowProps = (x: Group) => ({ style: 'cursor: pointer', onClick: () => emit('ip', x.ip) })
</script>

<template>
  <n-spin :show="loading">
    <n-alert v-if="error" type="error" :show-icon="false">{{ error }}</n-alert>
    <template v-else>
      <n-data-table v-if="items.length" class="activity-table" size="small" :columns="cols" :data="items" :row-props="rowProps" :scroll-x="1320" :max-height="480" />
      <div class="activity-cards">
        <article v-for="x in items" :key="`${x.ip}|${x.host}|${x.method}|${x.path}|${x.status}`" role="button" tabindex="0" @click="emit('ip', x.ip)" @keydown.enter.self.stop.prevent="emit('ip', x.ip)" @keydown.space.self.stop.prevent="emit('ip', x.ip)">
          <div class="card-head"><IpGeo :ip="x.ip" /><n-tag size="small" :type="x.status >= 400 ? 'warning' : 'success'">{{ x.status }}</n-tag></div>
          <IPStatusTags v-if="showIPStatus" :status="ipStatuses[x.ip]" :loading="ipStatusLoading" />
          <code class="path">{{ x.method ? x.method + ' ' : '' }}{{ x.host }}{{ x.path }}</code>
          <div class="card-stats">
            <span>{{ t('stats.hits') }}<b>{{ num(x.hits) }}</b></span>
            <span>{{ t('tr.blocked_n') }}<b :class="{ blocked: x.blocked }">{{ num(x.blocked) }}</b></span>
          </div>
          <small>{{ datetime(x.last, locale) }}</small>
        </article>
      </div>
      <n-empty v-if="!loading && !items.length" :description="t('smon.no_matching_requests')" />
    </template>
  </n-spin>
</template>

<style scoped>
.activity-cards {
  display: none;
}
@media (max-width: 767px) {
  .activity-table {
    display: none;
  }
  .activity-cards {
    display: grid;
    gap: 10px;
  }
  .activity-cards article {
    display: grid;
    gap: 10px;
    min-width: 0;
    padding: 12px;
    border: 1px solid var(--lm-border);
    border-radius: 10px;
    background: var(--lm-surface);
    cursor: pointer;
  }
  .card-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 8px;
    min-width: 0;
  }
  .card-head :deep(.ipgeo) {
    flex-wrap: wrap;
    white-space: normal;
  }
  .path {
    overflow-wrap: anywhere;
    white-space: normal;
  }
  .card-stats {
    display: flex;
    gap: 20px;
  }
  .card-stats span {
    color: var(--lm-text-muted);
  }
  .card-stats b {
    margin-left: 6px;
    color: var(--lm-text);
  }
  .card-stats b.blocked {
    color: #d03050;
  }
}
</style>
