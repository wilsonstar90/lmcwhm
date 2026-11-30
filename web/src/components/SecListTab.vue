<script setup lang="ts">
// One tab of 黑白名單: IP, User-Agent or URL entries of the allow or block
// list, added by hand (import / export / clear like aaPanel's WAF lists).
import { computed, h, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  NButton, NDataTable, NEmpty, NForm, NFormItem, NInput, NModal, NCard, NPopconfirm, NPagination, NSelect, NSpace, NSwitch, NTag, useMessage, type DataTableColumns,
} from 'naive-ui'
import { get, post, put, ApiError } from '../api/client'
import type { FirewallIP } from '../api/types'
import { datetime } from '../format'
import IpGeo from './IpGeo.vue'
import RemarkCell from './RemarkCell.vue'
import TaskModal from './TaskModal.vue'

interface Pattern { id: number; kind: 'ua' | 'url'; list: 'allow' | 'block'; match: 'contains' | 'prefix' | 'regex'; value: string; remark: string; enabled: boolean; created_at: number }
type Row = { id: number; value: string; match?: Pattern['match']; remark: string; enabled: boolean; created_at: number; expires_at?: number; raw: Pattern | FirewallIP }

const props = defineProps<{ kind: 'ip' | 'ua' | 'url'; list: 'allow' | 'block' }>()
const emit = defineEmits<{ changed: [] }>()
const { t, locale } = useI18n()
const msg = useMessage()
const fail = (e: unknown) => msg.error(e instanceof ApiError ? e.text : String(e))

const rows = ref<Row[]>([])
const loading = ref(false)
const q = ref('')
const page = ref(1)
const value = ref('')
const match = ref<Pattern['match']>(props.kind === 'url' ? 'prefix' : 'contains')
const minutes = ref(0)
const remark = ref('')
const importing = ref(false)
const importText = ref('')
const task = ref<{ id: string; title: string } | null>(null)

const isIP = props.kind === 'ip'
// The server's own addresses: always allowed, shown on the IP allow list.
const system = ref<string[]>([])
async function load() {
  loading.value = true
  try {
    if (isIP) {
      const r = await get<{ items: FirewallIP[]; system_allow?: string[] }>(`/firewall/ips?list=${props.list}&source=manual`)
      system.value = r.system_allow ?? []
      rows.value = r.items.map((x) => ({ id: x.id, value: x.ip, remark: x.remark, enabled: true, created_at: x.created_at, expires_at: x.expires_at, raw: x }))
    } else {
      const r = await get<{ items: Pattern[] }>(`/firewall/patterns?kind=${props.kind}&list=${props.list}`)
      rows.value = r.items.map((x) => ({ id: x.id, value: x.value, match: x.match, remark: x.remark, enabled: x.enabled, created_at: x.created_at, raw: x }))
    }
  } catch (e) {
    fail(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)
defineExpose({ load })

const done = () => {
  load()
  emit('changed')
}
const finish = (r?: { task_id?: string }) => {
  if (r?.task_id) task.value = { id: r.task_id, title: `${props.kind} · ${props.list}` }
  else done()
}
async function add() {
  const v = value.value.trim()
  if (!v) return
  try {
    let r: { task_id?: string } | undefined
    if (isIP) await post('/firewall/ips', { ip: v, list: props.list, minutes: minutes.value, remark: remark.value })
    else r = await post<{ task_id?: string }>('/firewall/patterns', { kind: props.kind, list: props.list, match: match.value, value: v, remark: remark.value, enabled: true })
    value.value = ''
    remark.value = ''
    msg.success(t('common.saved'))
    finish(r)
  } catch (e) {
    fail(e)
  }
}
async function remove(r: Row) {
  try {
    const result = await post<{ task_id?: string }>(isIP ? `/firewall/ips/${r.id}/delete` : `/firewall/patterns/${r.id}/delete`)
    finish(result)
  } catch (e) {
    fail(e)
  }
}
async function toggle(r: Row, on: boolean) {
  try {
    const result = await put<{ task_id?: string }>(`/firewall/patterns/${r.id}`, { ...(r.raw as Pattern), enabled: on })
    finish(result)
  } catch (e) {
    fail(e)
  }
}
// ---- edit ----
const editing = ref<{ row: Row; value: string; match: Pattern['match']; minutes: number; remark: string } | null>(null)
function edit(r: Row) {
  editing.value = { row: r, value: r.value, match: r.match ?? 'contains', minutes: r.expires_at ? -1 : 0, remark: r.remark }
}
const editDurations = computed(() => (editing.value?.row.expires_at ? [{ label: t('fwl.keep_expiry'), value: -1 }, ...durations.value] : durations.value))
async function saveEdit() {
  const e = editing.value!
  try {
    let r: { task_id?: string } | undefined
    if (isIP) await put(`/firewall/ips/${e.row.id}`, { ip: e.value.trim(), minutes: e.minutes, remark: e.remark })
    else r = await put<{ task_id?: string }>(`/firewall/patterns/${e.row.id}`, { ...(e.row.raw as Pattern), value: e.value.trim(), match: e.match, remark: e.remark })
    editing.value = null
    msg.success(t('common.saved'))
    finish(r)
  } catch (err) {
    fail(err)
  }
}
const saveRemark = (r: Row) => (v: string) =>
  put(isIP ? `/firewall/ips/${r.id}/remark` : `/firewall/patterns/${r.id}/remark`, { remark: v }).then(() => (r.remark = v))

async function doImport() {
  const values = importText.value.split(/\r?\n/).map((l) => l.trim()).filter((l) => l && !l.startsWith('#'))
  if (!values.length) return
  try {
    const r = isIP
      ? await post<{ added: number; skipped: number; task_id?: string }>('/firewall/ips/import', { list: props.list, ips: values, minutes: minutes.value, remark: remark.value })
      : await post<{ added: number; skipped: number; task_id?: string }>('/firewall/patterns/import', { kind: props.kind, list: props.list, match: match.value, values, remark: remark.value })
    msg.success(t('fwl.imported', { added: r.added, skipped: r.skipped }))
    importing.value = false
    importText.value = ''
    finish(r)
  } catch (e) {
    fail(e)
  }
}
function doExport() {
  const blob = new Blob([rows.value.map((r) => r.value).join('\n') + '\n'], { type: 'text/plain' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = `${props.kind}-${props.list}.txt`
  a.click()
  URL.revokeObjectURL(a.href)
}
async function clear() {
  try {
    const result = await post<{ task_id?: string }>(isIP ? '/firewall/ips/clear' : '/firewall/patterns/clear', isIP ? { list: props.list } : { kind: props.kind, list: props.list })
    finish(result)
  } catch (e) {
    fail(e)
  }
}

const shown = computed(() => {
  const s = q.value.trim().toLowerCase()
  return s ? rows.value.filter((r) => r.value.toLowerCase().includes(s) || r.remark.toLowerCase().includes(s)) : rows.value
})
const paged = computed(() => shown.value.slice((page.value - 1) * 20, page.value * 20))
watch(shown, () => { page.value = 1 })
const matches = computed(() => (['contains', 'prefix', 'regex'] as const).map((m) => ({ label: t(`fwl.match.${m}`), value: m })))
const durations = computed(() => [
  { label: t('fw.permanent'), value: 0 }, { label: t('fw.dur.h1'), value: 60 }, { label: t('fw.dur.h24'), value: 1440 },
  { label: t('fw.dur.d7'), value: 10080 }, { label: t('fw.dur.d30'), value: 43200 },
])
const placeholder = computed(() => t(`fwl.placeholder.${props.kind}.${props.kind === 'ip' ? 'any' : match.value}`))
const columns = computed<DataTableColumns<Row>>(() => [
  { title: () => t(`fwl.col.${props.kind}`), key: 'value', minWidth: 240, render: (r) => (isIP ? h(IpGeo, { ip: r.value }) : h('code', { style: 'word-break: break-all' }, r.value)) },
  ...(isIP
    ? [{ title: () => t('fw.expires'), key: 'expires_at', width: 170, render: (r: Row) => (r.expires_at ? datetime(r.expires_at, locale.value) : t('fw.permanent')) }]
    : [{ title: () => t('fwl.match_col'), key: 'match', width: 110, render: (r: Row) => h(NTag, { size: 'small', bordered: false }, () => t(`fwl.match.${r.match}`)) }]),
  { title: () => t('site.remark'), key: 'remark', minWidth: 160, render: (r) => h(RemarkCell, { value: r.remark, save: saveRemark(r) }) },
  { title: () => t('fw.added'), key: 'created_at', width: 170, render: (r) => datetime(r.created_at, locale.value) },
  ...(isIP ? [] : [{ title: () => t('cron.enabled'), key: 'enabled', width: 80, render: (r: Row) => h(NSwitch, { size: 'small', value: r.enabled, 'onUpdate:value': (on: boolean) => toggle(r, on) }) }]),
  {
    title: '',
    key: 'actions',
    width: 130,
    render: (r) =>
      h(NSpace, { size: 6, wrap: false }, () => [
        h(NButton, { size: 'tiny', onClick: () => edit(r) }, () => t('common.edit')),
        h(NPopconfirm, { onPositiveClick: () => remove(r) }, { trigger: () => h(NButton, { size: 'tiny', type: 'error', ghost: true }, () => t('common.delete')), default: () => t('fw.remove_confirm', { ip: r.value }) }),
      ]),
  },
])
</script>

<template>
  <section class="add-panel" :aria-label="t('fw.add')">
    <div class="panel-head">
      <strong>{{ t('fw.add') }}</strong>
      <div class="panel-hints">
        <HintIcon><div class="hint"><p>{{ t(`fwl.hint.${kind}_${list}`) }}</p><p v-if="kind === 'ip'">{{ t('fwl.precedence') }}</p></div></HintIcon>
      </div>
    </div>
    <div class="add-fields">
      <n-select v-if="!isIP" v-model:value="match" :options="matches" class="match-field" :aria-label="t('fwl.match_col')" />
      <n-input v-model:value="value" class="value-field" :placeholder="placeholder" @keyup.enter="add" />
      <n-select v-if="isIP" v-model:value="minutes" :options="durations" class="duration-field" :aria-label="t('fw.expires')" />
      <n-input v-model:value="remark" class="remark-field" :placeholder="t('site.remark')" />
      <n-button type="primary" class="add-button" :disabled="!value.trim()" @click="add">{{ t('fw.add') }}</n-button>
    </div>
  </section>

  <section class="manage-panel" :aria-label="t('common.actions')">
    <n-input v-model:value="q" class="search-field" clearable :placeholder="t('logs.filter_kw')" />
    <span class="count">{{ t('common.total', { n: shown.length }) }}</span>
    <div class="manage-actions">
      <n-button @click="importing = true">{{ t('fwl.import') }}</n-button>
      <n-button :disabled="!rows.length" @click="doExport">{{ t('fwl.export') }}</n-button>
      <n-popconfirm @positive-click="clear">
        <template #trigger><n-button :disabled="!rows.length">{{ t('fwl.clear') }}</n-button></template>
        {{ t('fwl.clear_confirm', { n: rows.length }) }}
      </n-popconfirm>
    </div>
  </section>

  <div v-if="kind === 'ip' && list === 'allow' && system.length" class="system">
    <div class="system-head"><span>{{ t('fwl.system_allow') }}</span><HintIcon :text="t('fwl.system_allow')" /></div>
    <div class="system-tags"><n-tag v-for="a in system" :key="a" size="small" :bordered="false" type="success">{{ a }}</n-tag></div>
  </div>

  <div class="desktop-list">
    <n-data-table size="small" :columns="columns" :data="shown" :loading="loading" :row-key="(r: Row) => r.id" :pagination="{ pageSize: 20 }" :scroll-x="880" />
  </div>
  <div class="mobile-list">
    <n-empty v-if="!loading && !shown.length" />
    <n-card v-for="r in paged" :key="r.id" size="small" class="entry-card">
      <div class="entry-main">
        <div class="entry-value"><IpGeo v-if="isIP" :ip="r.value" /><code v-else>{{ r.value }}</code></div>
        <n-tag v-if="!isIP" size="small" :bordered="false">{{ t(`fwl.match.${r.match}`) }}</n-tag>
      </div>
      <dl class="entry-details">
        <div v-if="isIP"><dt>{{ t('fw.expires') }}</dt><dd>{{ r.expires_at ? datetime(r.expires_at, locale) : t('fw.permanent') }}</dd></div>
        <div><dt>{{ t('fw.added') }}</dt><dd>{{ datetime(r.created_at, locale) }}</dd></div>
        <div><dt>{{ t('site.remark') }}</dt><dd><RemarkCell :value="r.remark" :save="saveRemark(r)" /></dd></div>
      </dl>
      <div class="entry-actions">
        <label v-if="!isIP" class="entry-enabled"><n-switch :value="r.enabled" @update:value="(on: boolean) => toggle(r, on)" /><span>{{ t('cron.enabled') }}</span></label>
        <span class="action-spacer" />
        <n-button size="small" @click="edit(r)">{{ t('common.edit') }}</n-button>
        <n-popconfirm @positive-click="remove(r)">
          <template #trigger><n-button size="small" type="error" ghost>{{ t('common.delete') }}</n-button></template>
          {{ t('fw.remove_confirm', { ip: r.value }) }}
        </n-popconfirm>
      </div>
    </n-card>
    <n-pagination v-if="shown.length > 20" v-model:page="page" :item-count="shown.length" :page-size="20" />
  </div>

  <n-modal :show="!!editing" @update:show="(v: boolean) => !v && (editing = null)">
    <n-card v-if="editing" :title="t('fwl.edit')" style="width: min(480px, calc(100vw - 32px))" closable @close="editing = null">
      <n-form label-placement="top" @submit.prevent="saveEdit">
        <n-form-item v-if="!isIP" :label="t('fwl.match_col')"><n-select v-model:value="editing.match" :options="matches" /></n-form-item>
        <n-form-item :label="t(`fwl.col.${kind}`)"><n-input v-model:value="editing.value" :placeholder="placeholder" @keyup.enter="saveEdit" /></n-form-item>
        <n-form-item v-if="isIP" :label="t('fw.expires')"><n-select v-model:value="editing.minutes" :options="editDurations" /></n-form-item>
        <n-form-item :label="t('site.remark')"><n-input v-model:value="editing.remark" maxlength="200" /></n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="editing = null">{{ t('common.cancel') }}</n-button>
          <n-button type="primary" :disabled="!editing.value.trim()" @click="saveEdit">{{ t('common.save') }}</n-button>
        </n-space>
      </template>
    </n-card>
  </n-modal>

  <n-modal :show="importing" @update:show="(v: boolean) => (importing = v)">
    <n-card :title="t('fwl.import')" style="width: min(560px, calc(100vw - 32px))" closable @close="importing = false">
      <n-space vertical>
        <n-space v-if="!isIP" align="center"><span>{{ t('fwl.match_col') }}</span><n-select v-model:value="match" :options="matches" size="small" style="width: 140px" /></n-space>
        <n-input v-model:value="importText" type="textarea" :autosize="{ minRows: 8, maxRows: 18 }" :placeholder="t('fwl.import_hint')" />
      </n-space>
      <template #footer>
        <n-space justify="end">
          <n-button @click="importing = false">{{ t('common.cancel') }}</n-button>
          <n-button type="primary" :disabled="!importText.trim()" @click="doImport">{{ t('fwl.import') }}</n-button>
        </n-space>
      </template>
    </n-card>
  </n-modal>
  <TaskModal :task-id="task?.id ?? null" :title="task?.title ?? ''" @close="task = null; done()" @done="done" />
</template>

<style scoped>
.add-panel {
  padding: 14px;
  border: 1px solid var(--lm-border);
  border-radius: var(--lm-radius);
  background: var(--lm-surface);
}
.panel-head,
.panel-hints,
.system-head {
  display: flex;
  align-items: center;
}
.panel-head {
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
}
.panel-head strong {
  font-size: 14px;
  font-weight: 600;
}
.panel-hints {
  gap: 2px;
}
.hint {
  margin: 0;
  color: var(--lm-text-muted);
  font-size: 13px;
}
.add-fields {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}
.value-field {
  flex: 1 1 280px;
}
.match-field,
.duration-field {
  flex: 0 0 132px;
}
.remark-field {
  flex: 1 1 170px;
}
.add-button {
  flex: none;
}
.manage-panel {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin: 16px 0 12px;
}
.search-field {
  flex: 1 1 240px;
  max-width: 360px;
}
.count {
  margin-left: auto;
  color: var(--lm-text-muted);
  font-size: 13px;
  white-space: nowrap;
}
.manage-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.system {
  margin-bottom: 12px;
  padding: 12px;
  border: 1px solid var(--lm-border);
  border-radius: 10px;
  background: var(--lm-surface-subtle);
}
.system-head {
  gap: 4px;
  margin-bottom: 8px;
  font-size: 13px;
  font-weight: 500;
}
.system-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.desktop-list {
  overflow: hidden;
  border: 1px solid var(--lm-border);
  border-radius: var(--lm-radius);
}
.mobile-list {
  display: none;
}
@media (max-width: 767px) {
  .add-panel {
    padding: 14px;
  }
  .add-fields {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }
  .add-fields > * {
    width: 100%;
  }
  .manage-panel {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }
  .search-field {
    max-width: none;
  }
  .count {
    margin-left: 2px;
  }
  .manage-actions {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .manage-actions :deep(.n-button) {
    width: 100%;
    padding-inline: 8px;
  }
  .desktop-list {
    display: none;
  }
  .mobile-list {
    display: block;
  }
  .entry-card {
    margin-bottom: 10px;
  }
  .entry-main {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 10px;
  }
  .entry-value {
    min-width: 0;
    font-size: 16px;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .entry-details {
    display: grid;
    gap: 8px;
    margin: 14px 0;
  }
  .entry-details > div {
    display: grid;
    grid-template-columns: 76px minmax(0, 1fr);
    gap: 10px;
  }
  .entry-details dt {
    color: var(--lm-text-muted);
  }
  .entry-details dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .entry-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    padding-top: 12px;
    border-top: 1px solid var(--lm-border);
  }
  .entry-enabled {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .action-spacer {
    flex: 1;
  }
  .mobile-list > .n-pagination {
    justify-content: center;
    margin-top: 12px;
  }
}
</style>
