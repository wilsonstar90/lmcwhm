<script setup lang="ts">
import { computed, h, onMounted, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NAlert, NButton, NCard, NDataTable, NInput, NInputNumber, NPagination, NPopconfirm, NSelect, NSpace, NTag, useMessage, type DataTableColumns } from 'naive-ui'
import { get, post, ApiError } from '../api/client'
import { datetime } from '../format'

const props = defineProps<{ section: 'status' | 'exemptions' | 'decisions' }>()
interface Exemption { id: number; ip: string; scope: string; remark: string; expires_at: number }
interface Decision { id: number; ip: string; site: string; scope: string; mode: string; source: string; reason: string; created_at: number; expires_at: number }
interface State { state: string; desired: number; applied: number; error?: string }
interface Policy { exemptions: Exemption[]; decisions: Decision[]; total: number; limit: number; apply: Record<string, State> }
const { t, locale } = useI18n()
const msg = useMessage()
const value = ref<Policy | null>(null)
const page = ref(1)
const loading = ref(false)
const draft = ref({ ip: '', scope: 'autoban', remark: '' })
const minutes = ref<number | null>(60)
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
onMounted(load)
onBeforeUnmount(() => { closed = true; clearTimeout(timer) })
async function add() {
  try {
    await post('/firewall/exemptions', { ...draft.value, expires_at: minutes.value ? Math.floor(Date.now() / 1000) + minutes.value * 60 : 0 })
    draft.value.ip = ''; draft.value.remark = ''; await load()
  } catch (e) { fail(e) }
}
async function remove(kind: string, id: number) {
  try { await post(`/firewall/${kind}/${id}/delete`); await load() } catch (e) { fail(e) }
}
const action = (kind: string, id: number) => h(NPopconfirm, { onPositiveClick: () => remove(kind, id) }, {
  trigger: () => h(NButton, { size: 'small' }, () => t('common.delete')),
  default: () => t('policy.remove_hint'),
})
const exemptionCols = computed<DataTableColumns<Exemption>>(() => [
  { title: 'IP / CIDR', key: 'ip', minWidth: 160 },
  { title: t('policy.scope'), key: 'scope', minWidth: 150, render: x => t(`policy.${x.scope}`) },
  { title: t('policy.reason'), key: 'remark', minWidth: 180 },
  { title: t('policy.expires'), key: 'expires_at', minWidth: 180, render: x => x.expires_at ? datetime(x.expires_at, locale.value) : t('policy.permanent') },
  { title: '', key: 'actions', width: 90, render: x => action('exemptions', x.id) },
])
const decisionCols = computed<DataTableColumns<Decision>>(() => [
  { title: 'IP', key: 'ip', minWidth: 150 },
  { title: t('policy.scope'), key: 'site', minWidth: 180, render: x => x.site || t('policy.global') },
  { title: t('policy.mode'), key: 'mode', minWidth: 120, render: x => t(`policy.${x.mode}`) },
  { title: t('policy.reason'), key: 'reason', minWidth: 240 },
  { title: t('policy.expires'), key: 'expires_at', minWidth: 180, render: x => datetime(x.expires_at, locale.value) },
  { title: '', key: 'actions', width: 90, render: x => action('decisions', x.id) },
])
</script>

<template>
  <n-card size="small" :title="t(`policy.${section}`)" style="margin-top: 16px">
    <template #header-extra><n-button size="small" :loading="loading" @click="load">{{ t('common.refresh') }}</n-button></template>
    <template v-if="section === 'status' && value">
      <p>{{ t('policy.status_hint') }}</p>
      <n-space vertical>
        <div v-for="(s, layer) in value.apply" :key="layer">
          <n-space align="center"><b>{{ t(`policy.${layer}`) }}</b><n-tag :type="s.state === 'error' ? 'error' : s.state === 'applied' ? 'success' : 'default'">{{ t(`policy.${s.state}`) }}</n-tag><span>{{ s.applied }} / {{ s.desired }}</span></n-space>
          <n-alert v-if="s.error" type="error" style="margin-top: 6px">{{ s.error }}</n-alert>
        </div>
      </n-space>
    </template>
    <template v-if="section === 'exemptions'">
      <p>{{ t('policy.exemption_hint') }}</p>
      <n-space align="center" style="margin-bottom: 12px">
        <n-input v-model:value="draft.ip" placeholder="IP / CIDR" aria-label="IP / CIDR" style="width: 190px" />
        <n-select v-model:value="draft.scope" :aria-label="t('policy.scope')" :options="['autoban', 'web', 'waf'].map(value => ({ value, label: t(`policy.${value}`) }))" style="width: 170px" />
        <n-input v-model:value="draft.remark" :placeholder="t('policy.reason')" :aria-label="t('policy.reason')" style="width: 190px" />
        <n-input-number v-model:value="minutes" :min="0" :max="525600" :aria-label="t('policy.ttl')" style="width: 190px"><template #suffix>{{ t('policy.ttl') }}</template></n-input-number>
        <n-button :disabled="!draft.ip.trim()" @click="add">{{ t('common.create') }}</n-button>
      </n-space>
      <n-data-table :columns="exemptionCols" :data="value?.exemptions ?? []" :pagination="{ pageSize: 10 }" :scroll-x="800" :loading="loading" />
    </template>
    <template v-if="section === 'decisions'">
      <p>{{ t('policy.decisions_hint') }}</p>
      <n-data-table :columns="decisionCols" :data="value?.decisions ?? []" :scroll-x="950" :loading="loading" />
      <n-pagination v-model:page="page" :item-count="value?.total ?? 0" :page-size="50" :page-slot="5" style="margin-top: 12px" @update:page="load" />
    </template>
  </n-card>
</template>
