<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NAlert, NBadge, NButton, NCard, NCheckbox, NCode, NDropdown, NInput, NModal, NRadio, NRadioGroup, NSelect, NSpace, NSpin, NTag, NText, useMessage } from 'naive-ui'
import { get, post, ApiError } from '../api/client'
import { Icon } from './icons'

// compact: the header's version, 更新, 修復 and 重啟 (a menu on narrow screens);
// otherwise the full bar in 面板設定 with the channel and rollback.
const props = defineProps<{ compact?: boolean; hideControls?: boolean }>()

interface Release { current: string; latest: string; newer: boolean; notes: string; url: string; published_at: string; error?: string; rollback?: string }
interface Status { running: boolean; log: string; exit: number; version: string }

const { t } = useI18n()
const msg = useMessage()
const rel = ref<Release | null>(null)
const checking = ref(false)
const confirm = ref<{ action: 'update' | 'repair' | 'rollback'; password: string; rebuild: boolean; withData: boolean } | null>(null)
const readChannel = () => {
  try {
    return localStorage.getItem('lmcwhm.channel') === 'beta' ? 'beta' : 'stable'
  } catch {
    return 'stable'
  }
}
const channel = ref<'stable' | 'beta'>(readChannel())
function setChannel(v: 'stable' | 'beta') {
  channel.value = v
  try {
    localStorage.setItem('lmcwhm.channel', v)
  } catch {
    /* private mode */
  }
  check(true)
}
const busy = ref(false)
const progress = ref<Status | null>(null)
const startedVersion = ref('')
let timer: number | undefined

async function check(force = false) {
  checking.value = true
  try {
    rel.value = await get<Release>(`/system/update?channel=${channel.value}${force ? '&force=1' : ''}`)
  } catch {
    /* offline: the bar still offers repair */
  } finally {
    checking.value = false
  }
}
onMounted(() => check())
onBeforeUnmount(() => clearInterval(timer))

async function run() {
  const c = confirm.value
  if (!c?.password.trim() || busy.value) return
  busy.value = true
  try {
    await post(`/system/${c.action}`, { password: c.password, rebuild: c.rebuild, channel: channel.value, with_data: c.withData })
    startedVersion.value = rel.value?.current ?? ''
    confirm.value = null
    progress.value = { running: true, log: '', exit: -1, version: startedVersion.value }
    timer = window.setInterval(poll, 2000)
  } catch (e) {
    msg.error(e instanceof ApiError ? e.text : String(e))
  } finally {
    busy.value = false
  }
}

// The panel restarts during the run, so failed polls are expected.
async function poll() {
  try {
    const s = await get<Status>('/system/maintenance')
    progress.value = s
    if (!s.running && s.exit >= 0) clearInterval(timer)
  } catch {
    /* restarting */
  }
}
// ---- restart: the panel, or the whole server (重啟面板 / 重啟伺服器) ----
const restartDlg = ref<{ kind: 'panel' | 'server'; password: string; busy: boolean } | null>(null)
const restarting = ref<'panel' | 'server' | null>(null)
function restart() {
  restartDlg.value = { kind: 'panel', password: '', busy: false }
}
async function doRestart() {
  const d = restartDlg.value!
  d.busy = true
  try {
    if (d.kind === 'server') await post('/system/reboot', { password: d.password })
    else await post('/system/restart')
  } catch (e) {
    msg.error(e instanceof ApiError ? e.text : String(e))
    d.busy = false
    return
  }
  restartDlg.value = null
  restarting.value = d.kind
  // Wait for the panel to go away and come back (a server reboot takes minutes).
  const t0 = Date.now()
  const first = d.kind === 'server' ? 20000 : 3000
  const limit = d.kind === 'server' ? 15 * 60000 : 120000
  const wait = async () => {
    if (Date.now() - t0 > first) {
      try {
        await get('/public/meta')
        window.location.reload()
        return
      } catch {
        /* still restarting */
      }
    }
    if (Date.now() - t0 < limit) setTimeout(wait, 2000)
    else restarting.value = null
  }
  setTimeout(wait, 1500)
}
const mq = window.matchMedia('(max-width: 1279px)')
const narrow = ref(mq.matches)
const syncNarrow = (e: MediaQueryListEvent) => { narrow.value = e.matches }
mq.addEventListener?.('change', syncNarrow)
onBeforeUnmount(() => mq.removeEventListener?.('change', syncNarrow))
const menu = computed(() => [
  { key: 'update', label: rel.value?.newer ? t('maint.available', { v: rel.value.latest }) : t('maint.update'), disabled: !rel.value?.newer },
  { key: 'repair', label: t('maint.repair') },
  { key: 'restart', label: t('maint.restart') },
])
function pick(k: string) {
  if (k === 'restart') restart()
  else confirm.value = { action: k as 'update' | 'repair', password: '', rebuild: false, withData: false }
}

const done = computed(() => !!progress.value && !progress.value.running && progress.value.exit >= 0)
const reload = () => window.location.reload()
const changed = computed(() => done.value && progress.value!.version !== startedVersion.value)

// Share the existing confirmation flows with the flat account drawer actions.
defineExpose({ open: pick, release: rel, checking, check })
</script>

<template>
  <div v-if="props.compact && !props.hideControls" class="compact">
    <span v-if="!narrow" class="ver" :title="rel?.newer ? t('maint.available', { v: rel.latest }) : ''">{{ rel?.current }}</span>
    <n-dropdown v-if="narrow" :options="menu" trigger="click" @select="pick">
      <n-badge dot :show="!!rel?.newer" :offset="[-4, 4]"><n-button size="small" quaternary :aria-label="t('maint.update')"><template #icon><Icon name="more" /></template></n-button></n-badge>
    </n-dropdown>
    <template v-else>
      <n-badge dot :show="!!rel?.newer" :offset="[-4, 4]">
        <n-button size="small" quaternary :disabled="!rel?.newer" @click="pick('update')"><template #icon><Icon name="refresh" /></template>{{ t('maint.update') }}</n-button>
      </n-badge>
      <n-button size="small" quaternary @click="pick('repair')"><template #icon><Icon name="wrench" /></template>{{ t('maint.repair') }}</n-button>
      <n-button size="small" quaternary @click="restart"><template #icon><Icon name="power" /></template>{{ t('maint.restart') }}</n-button>
    </template>
  </div>
  <n-card v-else-if="!props.hideControls" size="small" style="margin-bottom: 16px">
    <n-space justify="space-between" align="center">
      <n-space align="center" :size="8">
        <b>lmcwhm {{ rel?.current }}</b>
        <template v-if="rel?.latest">
          <n-tag v-if="rel.newer" type="warning" size="small">{{ t('maint.available', { v: rel.latest }) }}</n-tag>
          <n-tag v-else type="success" size="small">{{ t('maint.latest') }}</n-tag>
          <a v-if="rel.newer && rel.url" :href="rel.url" target="_blank" style="font-size: 12px">{{ t('maint.notes') }}</a>
        </template>
        <n-text v-else-if="rel?.error" depth="3" style="font-size: 12px">{{ t('maint.check_failed') }}</n-text>
      </n-space>
      <n-space :size="8" align="center">
        <n-select
          size="small"
          :value="channel"
          :options="[{ label: t('maint.stable'), value: 'stable' }, { label: t('maint.beta'), value: 'beta' }]"
          style="width: 110px"
          @update:value="setChannel"
        />
        <n-button size="small" quaternary :loading="checking" @click="check(true)">{{ t('maint.check') }}</n-button>
        <n-button size="small" type="primary" :disabled="!rel?.newer" @click="confirm = { action: 'update', password: '', rebuild: false, withData: false }">{{ t('maint.update') }}</n-button>
        <n-button size="small" @click="confirm = { action: 'repair', password: '', rebuild: false, withData: false }">{{ t('maint.repair') }}</n-button>
        <n-button v-if="rel?.rollback" size="small" quaternary type="warning" @click="confirm = { action: 'rollback', password: '', rebuild: false, withData: false }">
          {{ t('maint.rollback_to', { v: rel.rollback }) }}
        </n-button>
      </n-space>
    </n-space>
  </n-card>

  <n-modal :show="!!confirm" @update:show="(v: boolean) => !v && (confirm = null)">
    <n-card v-if="confirm" :title="t(`maint.${confirm.action}`)" style="width: min(520px, calc(100vw - 32px))" closable @close="confirm = null">
      <p v-if="confirm.action === 'update'">{{ t('maint.update_desc', { from: rel?.current, to: rel?.latest }) }}</p>
      <p v-else-if="confirm.action === 'rollback'">{{ t('maint.rollback_desc', { from: rel?.current, to: rel?.rollback }) }}</p>
      <p v-else>{{ t('maint.repair_desc') }}</p>
      <n-alert type="success" :show-icon="false" style="margin-bottom: 12px">{{ t('maint.kept') }}</n-alert>
      <n-checkbox v-if="confirm.action === 'rollback'" v-model:checked="confirm.withData" style="margin-bottom: 12px">{{ t('maint.with_data') }}</n-checkbox>
      <n-checkbox v-if="confirm.action === 'repair'" v-model:checked="confirm.rebuild" style="margin-bottom: 12px">{{ t('maint.rebuild') }}</n-checkbox>
      <n-input :input-props="{ 'aria-label': t('maint.password'), autocomplete: 'current-password' }" v-model:value="confirm.password" type="password" show-password-on="click" :placeholder="t('maint.password')" @keyup.enter="run" />
      <template #footer>
        <n-space justify="end">
          <n-button @click="confirm = null">{{ t('common.cancel') }}</n-button>
          <n-button type="primary" :loading="busy" :disabled="!confirm.password.trim()" @click="run">{{ t('common.confirm') }}</n-button>
        </n-space>
      </template>
    </n-card>
  </n-modal>

  <n-modal :show="!!restartDlg" @update:show="(v: boolean) => !v && (restartDlg = null)">
    <n-card v-if="restartDlg" :title="t('maint.restart')" style="width: min(460px, calc(100vw - 32px))" closable @close="restartDlg = null">
      <n-radio-group v-model:value="restartDlg.kind" class="kinds">
        <label class="kind" :class="{ on: restartDlg.kind === 'panel' }">
          <n-radio value="panel" />
          <div><b>{{ t('maint.restart_panel') }}</b><p>{{ t('maint.restart_desc') }}</p></div>
        </label>
        <label class="kind" :class="{ on: restartDlg.kind === 'server' }">
          <n-radio value="server" />
          <div><b>{{ t('maint.restart_server') }}</b><p>{{ t('maint.reboot_desc') }}</p></div>
        </label>
      </n-radio-group>
      <n-input
        v-if="restartDlg.kind === 'server'" v-model:value="restartDlg.password" type="password" show-password-on="click"
        :placeholder="t('maint.password')" style="margin-top: 12px" @keyup.enter="restartDlg.password && doRestart()"
      />
      <template #footer>
        <n-space justify="end">
          <n-button @click="restartDlg = null">{{ t('common.cancel') }}</n-button>
          <n-button
            :type="restartDlg.kind === 'server' ? 'error' : 'primary'" :loading="restartDlg.busy"
            :disabled="restartDlg.kind === 'server' && !restartDlg.password" @click="doRestart"
          >{{ restartDlg.kind === 'server' ? t('maint.restart_server') : t('maint.restart_panel') }}</n-button>
        </n-space>
      </template>
    </n-card>
  </n-modal>

  <n-modal :show="!!restarting" :mask-closable="false">
    <n-card style="width: min(380px, calc(100vw - 32px))">
      <n-space align="center"><n-spin size="small" /> {{ restarting === 'server' ? t('maint.rebooting') : t('maint.restarting') }}</n-space>
    </n-card>
  </n-modal>

  <n-modal :show="!!progress" :mask-closable="false" :close-on-esc="false">
    <n-card v-if="progress" :title="t('maint.progress')" style="width: min(760px, calc(100vw - 32px))" :closable="done" @close="progress = null">
      <n-alert v-if="!done" type="info" :show-icon="false" style="margin-bottom: 12px">{{ t('maint.wait') }}</n-alert>
      <n-alert v-else-if="progress.exit === 0" type="success" :show-icon="false" style="margin-bottom: 12px">
        {{ changed ? t('maint.done_version', { v: progress.version }) : t('maint.done') }}
      </n-alert>
      <n-alert v-else type="error" :show-icon="false" style="margin-bottom: 12px">{{ t('maint.failed', { code: progress.exit }) }}</n-alert>
      <div class="maintenance-log"><n-code :code="progress.log || '…'" word-wrap /></div>
      <template v-if="done" #footer>
        <n-space justify="end"><n-button type="primary" @click="reload">{{ t('maint.reload') }}</n-button></n-space>
      </template>
    </n-card>
  </n-modal>
</template>

<style scoped>
.compact {
  display: flex;
  align-items: center;
  gap: 2px;
}
.kinds {
  display: grid;
  gap: 8px;
  width: 100%;
}
.kind {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  border: 1px solid rgba(128, 128, 128, 0.25);
  border-radius: 8px;
  padding: 10px 12px;
  cursor: pointer;
}
.kind.on {
  border-color: #20a53a;
  background: rgba(32, 165, 58, 0.06);
}
.kind p {
  margin: 4px 0 0;
  font-size: 12px;
  opacity: 0.75;
}
.ver {
  font-size: 12px;
  color: var(--lm-text-muted);
  margin-right: 4px;
  font-variant-numeric: tabular-nums;
}
.maintenance-log { max-height: 50vh; max-height: 50dvh; overflow: auto; overscroll-behavior: contain; overflow-wrap: anywhere; }
</style>
