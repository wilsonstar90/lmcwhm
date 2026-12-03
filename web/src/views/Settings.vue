<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import QRCode from 'qrcode'
import {
  NTabs, NTabPane, NCard, NForm, NFormItem, NInput, NInputNumber, NSwitch, NButton, NSelect,
  NRadioGroup, NRadio, NSpace, NAlert, NDescriptions, NDescriptionsItem, NTag, useMessage,
} from 'naive-ui'
import { get, post, put, ApiError } from '../api/client'
import type { CertInfo, PanelSettings, SSLMode } from '../api/types'
import { LANGUAGES, setLang, type Lang } from '../i18n'
import { useSession } from '../stores/session'
import SettingsUsers from '../components/SettingsUsers.vue'
import SettingsApi from '../components/SettingsApi.vue'
import SettingsMenu from '../components/SettingsMenu.vue'
import SettingsLogo from '../components/SettingsLogo.vue'
import SettingsSystem from '../components/SettingsSystem.vue'
import AlertsView from './Alerts.vue'
import MaintenanceBar from '../components/MaintenanceBar.vue'
import PathInput from '../components/PathInput.vue'
import { knownZones, tzOffset, zoneLabel, zoneOptions } from '../tz'
import { useRoute } from 'vue-router'

const { t } = useI18n()
const msg = useMessage()
const session = useSession()

const form = ref<PanelSettings | null>(null)
const ipsText = ref('')
const saving = ref(false)

const fail = (e: unknown) => msg.error(e instanceof ApiError ? e.text : String(e))

async function load() {
  if (!session.user?.is_admin) return // sub-users only manage their own account
  form.value = await get<PanelSettings>('/settings')
  ipsText.value = (form.value.allowed_ips ?? []).join('\n')
  loadSSL()
}
onMounted(load)

// Time zone: the panel's (schedules, statistics, task logs) and, for a
// warning when they differ, the server's own (面板設定 → 系統).
const hostZone = ref('')
const hostZones = ref<string[]>([])
async function loadHostZone() {
  try {
    const r = await get<{ timezone: string; timezones?: string[] }>('/toolbox/system?zones=1')
    hostZone.value = r.timezone
    hostZones.value = r.timezones ?? []
  } catch {
    /* no toolbox access */
  }
}
onMounted(loadHostZone)
const tzOptions = computed(() => zoneOptions(knownZones(hostZones.value), [form.value?.timezone ?? '', hostZone.value]))
const tzMismatch = computed(() => {
  const panel = form.value?.timezone ?? ''
  if (!panel || !hostZone.value || panel === hostZone.value) return false
  const a = tzOffset(panel), b = tzOffset(hostZone.value)
  return Number.isNaN(a) || Number.isNaN(b) || a !== b
})
const posixHost = computed(() => hostZone.value.startsWith('Etc/GMT'))

/** After a port / SSL change the listener restarts: send the browser to the new origin. */
function followRestart(s: Pick<PanelSettings, 'panel_port' | 'ssl_mode' | 'security_entry'>) {
  msg.loading(t('settings.restarting'), { duration: 3000 })
  const scheme = s.ssl_mode === 'off' ? 'http:' : 'https:'
  const target = `${scheme}//${location.hostname}:${s.panel_port}${s.security_entry || '/'}`
  setTimeout(() => location.assign(target), 2000)
}

async function save() {
  if (!form.value) return
  saving.value = true
  try {
    const body = {
      ...form.value,
      allowed_ips: ipsText.value.split('\n').map((s) => s.trim()).filter(Boolean),
    }
    const r = await put<{ settings: PanelSettings; restart: boolean }>('/settings', body)
    msg.success(t('common.saved'))
    session.alias = r.settings.panel_alias
    if (r.settings.language !== form.value.language) await setLang(r.settings.language as Lang)
    form.value = r.settings
    if (r.restart) followRestart(r.settings)
  } catch (e) {
    fail(e)
  } finally {
    saving.value = false
  }
}

// ---- 2FA ----
const qr = ref('')
const secret = ref('')
const code = ref('')
const disablePw = ref('')

async function begin2fa() {
  try {
    const r = await post<{ secret: string; url: string }>('/settings/2fa/begin')
    secret.value = r.secret
    qr.value = await QRCode.toDataURL(r.url, { margin: 1, width: 200 })
  } catch (e) {
    fail(e)
  }
}
async function enable2fa() {
  try {
    await post('/settings/2fa/enable', { code: code.value })
    msg.success(t('common.saved'))
    qr.value = secret.value = code.value = ''
    await session.restore()
  } catch (e) {
    fail(e)
  }
}
async function disable2fa() {
  try {
    await post('/settings/2fa/disable', { password: disablePw.value })
    msg.success(t('common.saved'))
    disablePw.value = ''
    await session.restore()
  } catch (e) {
    fail(e)
  }
}

// ---- SSL ----
const sslMode = ref<SSLMode>('selfsigned')
const cert = ref<CertInfo | null>(null)
const certPem = ref('')
const keyPem = ref('')
async function loadSSL() {
  const r = await get<{ mode: SSLMode; cert?: CertInfo }>('/settings/ssl')
  sslMode.value = r.mode
  cert.value = r.cert ?? null
}
async function applySSL() {
  try {
    await post('/settings/ssl', { mode: sslMode.value, cert: certPem.value, key: keyPem.value })
    msg.success(t('common.saved'))
    followRestart({ ...form.value!, ssl_mode: sslMode.value })
  } catch (e) {
    fail(e)
  }
}

// ---- account ----
const newUsername = ref('')
const usernamePw = ref('')
const oldPw = ref('')
const newPw = ref('')
async function changeUsername() {
  try {
    await post('/settings/username', { username: newUsername.value, password: usernamePw.value })
    msg.success(t('common.saved'))
    newUsername.value = usernamePw.value = ''
    await session.restore()
  } catch (e) {
    fail(e)
  }
}
async function changePassword() {
  try {
    await post('/settings/password', { old: oldPw.value, new: newPw.value })
    msg.success(t('common.saved'))
    location.assign('/login') // all sessions were revoked
  } catch (e) {
    fail(e)
  }
}

const langOptions = LANGUAGES.map((l) => ({ label: l.label, value: l.value }))
// 未認證響應狀態: 0 is the default 404.
const unauthOptions = [404, 403, 401, 400, 408, 416, 444].map((c) => ({ label: t(`settings.unauth.${c}`), value: c === 404 ? 0 : c }))
</script>

<template>
  <n-tabs type="line" animated :default-value="(session.user?.is_admin && (useRoute().query.tab as string)) || (session.user?.is_admin ? 'panel' : 'account')">
    <n-tab-pane v-if="form" name="panel" :tab="t('settings.tab_panel')">
      <MaintenanceBar />
      <n-card size="small">
        <n-form label-placement="top" style="max-width: 560px">
          <n-form-item :label="t('settings.alias')">
            <n-input v-model:value="form.panel_alias" />
          </n-form-item>
          <n-form-item>
            <template #label><HintLabel :text="t('settings.port_hint')">{{ t('settings.port') }}</HintLabel></template>
            <n-input-number v-model:value="form.panel_port" :min="1" :max="65535" style="width: 200px" />
          </n-form-item>
          <n-form-item :label="t('settings.ipv6')">
            <n-switch v-model:value="form.listen_ipv6" />
          </n-form-item>
          <n-form-item :label="t('common.language')">
            <n-select v-model:value="form.language" :options="langOptions" style="width: 240px" />
          </n-form-item>
          <n-form-item :label="t('settings.timezone')">
            <div class="tz">
              <n-select v-model:value="form.timezone" filterable :options="tzOptions" style="width: min(340px, 100%)" />
              <HintIcon><span class="tz-hint">{{ t('settings.timezone_hint') }}</span></HintIcon>
              <span v-if="tzMismatch" class="tz-warn">
                {{ t('settings.timezone_host', { zone: zoneLabel(hostZone) }) }}
                <router-link to="/settings?tab=system">{{ t('settings.timezone_fix') }}</router-link>
                <HintIcon v-if="posixHost" :text="t('settings.timezone_posix')" />
              </span>
            </div>
          </n-form-item>
          <n-form-item :label="t('settings.session_timeout')">
            <n-input-number v-model:value="form.session_timeout" :min="300" :step="3600" style="width: 200px" />
          </n-form-item>
          <n-form-item>
            <template #label><HintLabel :text="t('settings.site_root_hint')">{{ t('settings.site_root') }}</HintLabel></template>
            <PathInput v-model:value="form.site_root" placeholder="/www/wwwroot" />
          </n-form-item>
          <n-form-item>
            <template #label><HintLabel :text="t('settings.backup_dir_hint')">{{ t('settings.backup_dir') }}</HintLabel></template>
            <PathInput v-model:value="form.backup_dir" placeholder="/opt/lmcwhm/backup" />
          </n-form-item>
          <n-form-item>
            <template #label><HintLabel :text="t('grpc.setting_hint')">{{ t('grpc.setting') }}</HintLabel></template>
            <n-switch v-model:value="form.site_grpc" />
          </n-form-item>
          <details class="grpc-impact">
            <summary>{{ t('grpc.impact_title') }}</summary>
            <ul>
              <li v-for="k in ['network', 'ip', 'lists', 'protect', 'cc', 'rules', 'waf', 'other', 'tls', 'passthrough']" :key="k">{{ t(`grpc.impact.${k}`) }}</li>
            </ul>
          </details>
          <n-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</n-button>
        </n-form>
      </n-card>
    </n-tab-pane>

    <n-tab-pane v-if="form" name="security" :tab="t('settings.tab_security')">
      <n-space vertical :size="16">
        <n-card size="small">
          <n-form label-placement="top" style="max-width: 560px">
            <n-form-item>
              <template #label><HintLabel :text="t('settings.entry_hint')">{{ t('settings.entry') }}</HintLabel></template>
              <n-input v-model:value="form.security_entry" placeholder="/console" />
            </n-form-item>
            <n-form-item>
              <template #label><HintLabel :text="t('settings.unauth_hint')">{{ t('settings.unauth_status') }}</HintLabel></template>
              <n-select v-model:value="form.unauth_status" :options="unauthOptions" style="max-width: 320px" />
            </n-form-item>
            <n-form-item>
              <template #label><HintLabel :text="t('settings.bind_domain_hint')">{{ t('settings.bind_domain') }}</HintLabel></template>
              <n-input v-model:value="form.bind_domain" placeholder="panel.example.com" />
            </n-form-item>
            <n-form-item>
              <template #label><HintLabel :text="t('settings.allowed_ips_hint')">{{ t('settings.allowed_ips') }}</HintLabel></template>
              <n-input v-model:value="ipsText" type="textarea" :rows="4" placeholder="203.0.113.10&#10;2001:db8::/32" />
            </n-form-item>
            <n-form-item :label="t('settings.basic_auth_user')">
              <n-input v-model:value="form.basic_auth_user" />
            </n-form-item>
            <n-form-item v-if="form.basic_auth_user" :label="t('settings.basic_auth_pass')">
              <n-input v-model:value="form.basic_auth_password" type="password" show-password-on="click" />
            </n-form-item>
            <n-space>
              <n-form-item :label="t('policy.login_scope')">
                <n-select v-model:value="form.login_scope" :options="['account_ip', 'ip'].map(value => ({ value, label: t(`policy.login_${value}`) }))" style="width: 280px" />
              </n-form-item>
              <n-form-item v-if="form.login_scope === 'account_ip'" :label="t('policy.login_total')">
                <n-input-number v-model:value="form.login_ip_max_fails" :min="form.login_max_fails" :max="10000" style="width: 140px" />
              </n-form-item>
              <n-form-item :label="t('settings.login_max_fails')">
                <n-input-number v-model:value="form.login_max_fails" :min="1" style="width: 140px" />
              </n-form-item>
              <n-form-item :label="t('settings.login_lock_mins')">
                <n-input-number v-model:value="form.login_lock_mins" :min="1" style="width: 140px" />
              </n-form-item>
            </n-space>
            <n-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</n-button>
          </n-form>
        </n-card>

        <n-card size="small" :title="t('settings.twofa')">
          <template #header-extra>
            <n-tag :type="session.user?.totp_enabled ? 'success' : 'default'" size="small">
              {{ session.user?.totp_enabled ? t('common.enabled') : t('common.disabled') }}
            </n-tag>
          </template>
          <div v-if="!session.user?.totp_enabled">
            <n-button v-if="!qr" @click="begin2fa">{{ t('settings.twofa_setup') }}</n-button>
            <div v-else style="max-width: 360px">
              <p>{{ t('settings.twofa_scan') }}</p>
              <img :src="qr" alt="2FA QR code" width="200" height="200" />
              <p><code style="word-break: break-all">{{ secret }}</code></p>
              <n-space>
                <n-input v-model:value="code" maxlength="6" :placeholder="t('login.totp')" style="width: 160px" />
                <n-button type="primary" @click="enable2fa">{{ t('common.confirm') }}</n-button>
              </n-space>
            </div>
          </div>
          <n-space v-else>
            <n-input v-model:value="disablePw" type="password" :placeholder="t('settings.current_password')" style="width: 220px" />
            <n-button type="error" ghost @click="disable2fa">{{ t('settings.twofa_disable') }}</n-button>
          </n-space>
        </n-card>
      </n-space>
    </n-tab-pane>

    <n-tab-pane v-if="form" name="ssl" :tab="t('settings.tab_ssl')">
      <n-card size="small">
        <n-form label-placement="top" style="max-width: 640px">
          <n-form-item>
            <template #label><HintLabel :text="t('settings.ssl_acme_note')">{{ t('settings.ssl_mode') }}</HintLabel></template>
            <n-radio-group v-model:value="sslMode">
              <n-space>
                <n-radio value="selfsigned">{{ t('settings.ssl_selfsigned') }}</n-radio>
                <n-radio value="custom">{{ t('settings.ssl_custom') }}</n-radio>
                <n-radio value="off">{{ t('settings.ssl_off') }}</n-radio>
              </n-space>
            </n-radio-group>
          </n-form-item>
          <template v-if="sslMode === 'custom'">
            <n-form-item :label="t('settings.ssl_cert')">
              <n-input v-model:value="certPem" type="textarea" :rows="6" placeholder="-----BEGIN CERTIFICATE-----" />
            </n-form-item>
            <n-form-item :label="t('settings.ssl_key')">
              <n-input v-model:value="keyPem" type="textarea" :rows="6" placeholder="-----BEGIN PRIVATE KEY-----" />
            </n-form-item>
          </template>
          <n-button type="primary" @click="applySSL">
            {{ sslMode === 'selfsigned' ? t('settings.ssl_regen') : t('settings.apply_ssl') }}
          </n-button>
        </n-form>
        <n-descriptions v-if="cert" :title="t('settings.ssl_current')" :column="1" label-placement="left" size="small" style="margin-top: 24px">
          <n-descriptions-item label="Subject">{{ cert.subject }}</n-descriptions-item>
          <n-descriptions-item label="Issuer">{{ cert.issuer }}</n-descriptions-item>
          <n-descriptions-item label="SAN">{{ cert.dns_names.join(', ') }}</n-descriptions-item>
          <n-descriptions-item :label="t('settings.ssl_expires')">{{ new Date(cert.not_after).toLocaleString() }}</n-descriptions-item>
        </n-descriptions>
      </n-card>
    </n-tab-pane>

    <n-tab-pane v-if="session.user?.is_admin" name="system" :tab="t('tb.system')" display-directive="show:lazy"><SettingsSystem /></n-tab-pane>
    <n-tab-pane v-if="session.user?.is_admin" name="alerts" :tab="t('alert.tab_settings')" display-directive="show:lazy"><AlertsView settings-only /></n-tab-pane>
    <n-tab-pane v-if="session.user?.is_admin" name="api" :tab="t('apis.tab')" display-directive="show:lazy"><SettingsApi /></n-tab-pane>
    <n-tab-pane v-if="session.user?.is_admin" name="interface" :tab="t('menucfg.tab')" display-directive="show:lazy"><SettingsLogo /><SettingsMenu /></n-tab-pane>
    <n-tab-pane name="account" :tab="t('settings.tab_account')">
      <n-space vertical :size="16" style="max-width: 560px">
        <n-card size="small" :title="t('settings.change_username')">
          <n-form label-placement="top">
            <n-form-item :label="t('settings.username')">
              <n-input v-model:value="newUsername" :placeholder="session.user?.username" />
            </n-form-item>
            <n-form-item :label="t('settings.current_password')">
              <n-input v-model:value="usernamePw" type="password" />
            </n-form-item>
            <n-button type="primary" @click="changeUsername">{{ t('common.save') }}</n-button>
          </n-form>
        </n-card>
        <n-card size="small" :title="t('settings.change_password')">
          <n-form label-placement="top">
            <n-form-item :label="t('settings.old_password')">
              <n-input v-model:value="oldPw" type="password" />
            </n-form-item>
            <n-form-item :label="t('settings.new_password')">
              <n-input v-model:value="newPw" type="password" show-password-on="click" />
            </n-form-item>
            <n-button type="primary" @click="changePassword">{{ t('common.save') }}</n-button>
          </n-form>
        </n-card>
      </n-space>
    </n-tab-pane>
    <n-tab-pane v-if="session.user?.is_admin" name="users" :tab="t('users.tab')" display-directive="show:lazy"><SettingsUsers /></n-tab-pane>
  </n-tabs>
</template>

<style scoped>
.tz {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 100%;
  min-width: 0;
}
.tz-hint {
  font-size: 12px;
  opacity: 0.6;
}
.tz-warn {
  font-size: 12px;
  color: #e88080;
}
.tz-warn a {
  color: var(--lm-primary);
  margin-left: 4px;
  text-decoration: underline;
}
.tz-posix {
  display: block;
  margin-top: 6px;
  color: #e8b080;
}
.grpc-impact {
  font-size: 12.5px;
  margin: 8px 0 18px;
}
.grpc-impact summary {
  cursor: pointer;
  opacity: 0.8;
}
.grpc-impact ul {
  margin: 6px 0 0;
  padding-left: 18px;
  line-height: 1.6;
  opacity: 0.85;
}
</style>
