<script setup lang="ts">
import { computed, ref } from 'vue'
import { NButton, NDrawer, NDrawerContent, NTag } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import ThemeSwitch from '../ThemeSwitch.vue'
import LangSwitch from '../LangSwitch.vue'
import type MaintenanceBar from '../MaintenanceBar.vue'
import { useSession } from '../../stores/session'
import { Icon } from '../icons'

const props = defineProps<{ ips: { ipv4: string; ipv6: string }; maintenance: InstanceType<typeof MaintenanceBar> | null }>()
const emit = defineEmits<{ copy: [ip: string] }>()
const { t } = useI18n()
const session = useSession()
const router = useRouter()
const show = ref(false)
const release = computed(() => props.maintenance?.release)
type MaintenanceAction = 'update' | 'repair' | 'restart'
const pending = ref<MaintenanceAction | null>(null)
function openAction(action: MaintenanceAction) {
  pending.value = action
  show.value = false
}
function afterClose() {
  if (pending.value) props.maintenance?.open(pending.value)
  pending.value = null
}
async function logout() {
  show.value = false
  await session.logout()
  router.push({ name: 'login' })
}
</script>

<template>
  <n-button quaternary size="small" class="more-button" :aria-label="t('common.account')" :aria-expanded="show" aria-controls="account-drawer" @click="show = true"><Icon name="more" :size="22" /></n-button>
  <n-drawer id="account-drawer" :aria-label="t('common.account')" v-model:show="show" placement="right" :width="384" style="max-width: 100vw" @after-leave="afterClose">
    <n-drawer-content :title="t('common.account')" closable class="account-drawer" :native-scrollbar="false">
      <div class="account">
        <span class="avatar"><Icon name="user" :size="22" /></span>
        <div class="identity"><strong>{{ session.user?.username }}</strong><span>{{ session.version }}</span></div>
      </div>
      <section class="section">
        <h2>{{ t('theme.title') }}</h2>
        <ThemeSwitch inline />
        <h2>{{ t('common.language') }}</h2>
        <LangSwitch block />
      </section>
      <section v-if="ips.ipv4 || ips.ipv6" class="section">
        <h2>{{ t('web.server_ip') }}</h2>
        <button v-for="[label, ip] in [['IPv4', ips.ipv4], ['IPv6', ips.ipv6]].filter((item) => item[1])" :key="label" type="button" class="ip-row" :aria-label="t('common.copy') + ' ' + label + ' ' + ip" @click="emit('copy', ip)">
          <span class="ip-copy"><span>{{ label + ' ' }}</span><code>{{ ip }}</code></span><Icon name="copy" :size="18" />
        </button>
      </section>
      <section v-if="session.user?.is_admin" class="section maintenance-actions">
        <div class="section-heading"><h2>{{ t('common.maintenance') }}</h2><n-button size="small" quaternary :loading="maintenance?.checking" @click="maintenance?.check(true)">{{ t('maint.check') }}</n-button></div>
        <p v-if="release?.latest" class="release-status"><n-tag :type="release.newer ? 'warning' : 'success'" size="small">{{ release.newer ? t('maint.available', { v: release.latest }) : t('maint.latest') }}</n-tag></p>
        <p v-else-if="release?.error" class="release-status">{{ t('maint.check_failed') }}</p>
        <n-button quaternary block class="action-row" :disabled="!release?.newer" @click="openAction('update')"><template #icon><Icon name="refresh" /></template>{{ t('maint.update') }}</n-button>
        <n-button quaternary block class="action-row" @click="openAction('repair')"><template #icon><Icon name="wrench" /></template>{{ t('maint.repair') }}</n-button>
        <n-button quaternary block class="action-row" @click="openAction('restart')"><template #icon><Icon name="power" /></template>{{ t('maint.restart') }}</n-button>
      </section>
      <template #footer><n-button block quaternary class="action-row" @click="logout"><template #icon><Icon name="logout" /></template>{{ t('menu.logout') }}</n-button></template>
    </n-drawer-content>
  </n-drawer>
</template>

<style scoped>
.more-button { min-width: 44px; min-height: 44px; }
.account { display: flex; align-items: center; gap: 12px; padding-bottom: 20px; }
.avatar { display: grid; place-items: center; flex: none; width: 44px; height: 44px; border-radius: 12px; background: var(--lm-primary-muted); color: var(--lm-primary); }
.identity { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.identity strong { font-size: 17px; overflow-wrap: anywhere; }
.identity > span { color: var(--lm-text-muted); font: 12px var(--lm-font-mono); }
.section { padding: 20px 0; border-top: 1px solid var(--lm-border); }
.section h2 { margin: 0 0 12px; font-size: 13px; font-weight: 600; color: var(--lm-text-muted); }
.section h2:not(:first-child) { margin-top: 20px; }
.ip-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; width: 100%; min-height: 56px; padding: 10px 0; border: 0; background: transparent; color: var(--lm-text); font: inherit; text-align: left; }
.ip-row > .lm-icon { flex: none; color: var(--lm-text-muted); }
.ip-copy { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.ip-copy > span { color: var(--lm-text-muted); font-size: 12px; }
.ip-copy code { font: 13px/1.5 var(--lm-font-mono); overflow-wrap: anywhere; }
.section-heading { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.section-heading h2 { margin: 0; }
.release-status { margin: 8px 0 12px; font-size: 13px; color: var(--lm-text-muted); }
.action-row { justify-content: flex-start; min-height: 48px; }
</style>
