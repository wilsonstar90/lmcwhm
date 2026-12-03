<script setup lang="ts">
import { computed, h, onMounted, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NAlert, NButton, NCard, NDataTable, NInput, NPagination, NPopconfirm, NSpace, NTag, useMessage, type DataTableColumns } from 'naive-ui'
import { get, post, ApiError } from '../api/client'
import { datetime } from '../format'
import FirewallMigration from './FirewallMigration.vue'

const props = defineProps<{ section: 'status' | 'decisions' }>()
interface Decision { id: number; ip: string; site: string; scope: string; mode: string; source: string; reason: string; created_at: number; expires_at: number }
interface State { state: string; desired: number; applied: number; attempted_at?: number; error?: string }
interface Target { provider: string; name: string; state: string; desired_hash: string; actual_hash?: string; checked_at: number; error?: string }
interface Check { state: string; desired_hash?: string; actual_hash?: string; checked_at: number; error?: string }
interface Policy { checks?: Record<string, Check>; decisions: Decision[]; total: number; apply: Record<string, State>; cloud?: { targets?: Target[]; at: number } }
interface History { id: number; ip: string; site: string; event: string; detail: string; created_at: number }
const { t, locale } = useI18n()
const msg = useMessage()
const value = ref<Policy | null>(null)
const page = ref(1)
const loading = ref(false)
const history = ref<History[]>([])
const historyPage = ref(1)
const historyIP = ref('')
const fail = (e: unknown) => msg.error(e instanceof ApiError ? e.text : String(e))
let timer: ReturnType<typeof setTimeout> | undefined
let closed = false
async function load() {
  clearTimeout(timer)
  loading.value = true
  try { value.value = await get<Policy>(`/firewall/policy?offset=${(page.value - 1) * 50}`) }
  catch (e) { fail(e) }
  finally {
    loading.value = false
    if (!closed && props.section === 'status') timer = setTimeout(load, 10000)
  }
}
async function loadHistory(reset = false) {
  if (reset) historyPage.value = 1
  try { history.value = (await get<{ items: History[] }>(`/firewall/history?${new URLSearchParams({ ip: historyIP.value.trim(), offset: String((historyPage.value - 1) * 50) })}`)).items }
  catch (e) { fail(e) }
}
onMounted(() => { load(); if (props.section === 'decisions') loadHistory() })
onBeforeUnmount(() => { closed = true; clearTimeout(timer) })
async function remove(id: number) {
  try { await post(`/firewall/decisions/${id}/delete`); await load(); await loadHistory() } catch (e) { fail(e) }
}
const decisionCols = computed<DataTableColumns<Decision>>(() => [
  { title: 'IP', key: 'ip', minWidth: 150 },
  { title: t('policy.scope'), key: 'site', minWidth: 180, render: x => x.site || t('policy.global') },
  { title: t('policy.mode'), key: 'mode', minWidth: 120, render: x => t(`policy.${x.mode}`) },
  { title: t('policy.reason'), key: 'reason', minWidth: 240 },
  { title: t('policy.expires'), key: 'expires_at', minWidth: 180, render: x => datetime(x.expires_at, locale.value) },
  { title: '', key: 'actions', width: 90, render: x => h(NPopconfirm, { onPositiveClick: () => remove(x.id) }, { trigger: () => h(NButton, { size: 'small' }, () => t('common.delete')), default: () => t('policy.remove_hint') }) },
])
const historyCols = computed<DataTableColumns<History>>(() => [
  { title: t('common.time'), key: 'created_at', minWidth: 170, render: x => datetime(x.created_at, locale.value) },
  { title: 'IP', key: 'ip', minWidth: 150 },
  { title: t('policy.scope'), key: 'site', minWidth: 160, render: x => x.site || t('policy.global') },
  { title: t('unified.event'), key: 'event', minWidth: 130, render: x => t(`unified.events.${x.event}`) },
  { title: t('policy.reason'), key: 'detail', minWidth: 240 },
])
</script>

<template>
  <n-card size="small" :title="t(`policy.${section}`)" style="margin-top: 16px">
    <template #header-extra><n-button size="small" :loading="loading" @click="load">{{ t('common.refresh') }}</n-button></template>
    <template v-if="section === 'status' && value">
      <p>{{ t('unified.status_hint') }}</p>
      <n-space vertical>
        <div v-for="(s, layer) in value.apply" :key="layer">
          <n-space align="center"><b>{{ t(`policy.${layer}`) }}</b><n-tag :type="s.state === 'error' ? 'error' : s.state === 'applied' ? 'success' : 'default'">{{ t(`policy.${s.state}`) }}</n-tag><span>{{ s.applied }} / {{ s.desired }}</span><span v-if="s.attempted_at">{{ datetime(s.attempted_at, locale) }}</span></n-space>
          <n-alert v-if="s.error" type="error" style="margin-top: 6px">{{ s.error }}</n-alert>
        </div>
        <n-card v-for="(check, layer) in value.checks ?? {}" :key="`check:${layer}`" size="small" :title="`${t(`policy.${layer}`)} · ${t('unified.verification')}`">
          <n-space><n-tag :type="check.state === 'error' ? 'error' : check.state === 'applied' ? 'success' : 'default'">{{ t(`policy.${check.state}`) }}</n-tag><span v-if="check.checked_at">{{ datetime(check.checked_at, locale) }}</span></n-space>
          <p>{{ t(`unified.verify_${layer}`) }}</p>
          <p class="hash">{{ t('unified.desired') }}: {{ check.desired_hash || '—' }}<br>{{ t('unified.actual') }}: {{ check.actual_hash || '—' }}</p>
          <n-alert v-if="check.error" type="error">{{ check.error }}</n-alert>
        </n-card>
        <n-card v-for="target in value.cloud?.targets ?? []" :key="`${target.provider}:${target.name}`" size="small" :title="`${target.provider} · ${target.name}`">
          <n-space><n-tag :type="target.state === 'applied' ? 'success' : 'error'">{{ t(`policy.${target.state}`) }}</n-tag><span>{{ datetime(target.checked_at, locale) }}</span></n-space>
          <p class="hash">{{ t('unified.desired') }}: {{ target.desired_hash || '—' }}<br>{{ t('unified.actual') }}: {{ target.actual_hash || '—' }}</p>
          <n-alert v-if="target.error" type="error">{{ target.error }}</n-alert>
        </n-card>
        <n-alert type="info">{{ t('unified.cloud_hint') }}</n-alert>
      </n-space>
      <FirewallMigration />
    </template>
    <template v-if="section === 'decisions'">
      <p>{{ t('policy.decisions_hint') }}</p>
      <n-data-table :columns="decisionCols" :data="value?.decisions ?? []" :scroll-x="950" :loading="loading" />
      <n-pagination v-model:page="page" :item-count="value?.total ?? 0" :page-size="50" :page-slot="5" style="margin-top: 12px" @update:page="load" />
      <h3>{{ t('unified.history') }}</h3><p>{{ t('unified.history_hint') }}</p>
      <n-space style="margin-bottom: 12px"><n-input v-model:value="historyIP" placeholder="IP" aria-label="IP" clearable @keyup.enter="loadHistory(true)" @clear="loadHistory(true)" /><n-button @click="loadHistory(true)">{{ t('common.refresh') }}</n-button></n-space>
      <n-data-table :columns="historyCols" :data="history" :scroll-x="850" />
      <n-space style="margin-top: 12px"><n-button :disabled="historyPage === 1" @click="historyPage--; loadHistory()">{{ t('unified.previous') }}</n-button><n-button :disabled="history.length < 50" @click="historyPage++; loadHistory()">{{ t('unified.next') }}</n-button></n-space>
    </template>
  </n-card>
</template>
<style scoped>.hash { overflow-wrap: anywhere; font-size: 12px; }</style>
