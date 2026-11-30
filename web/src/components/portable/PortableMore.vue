<script setup lang="ts">
import { NButton, NPopover } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import ThemeSwitch from '../ThemeSwitch.vue'
import LangSwitch from '../LangSwitch.vue'
import MaintenanceBar from '../MaintenanceBar.vue'
import { useSession } from '../../stores/session'
import { Icon } from '../icons'

defineProps<{ ips: { ipv4: string; ipv6: string }; diagnostic: string }>()
const emit = defineEmits<{ copy: [ip: string] }>()
const { t } = useI18n()
const session = useSession()
const router = useRouter()

async function logout() {
  await session.logout()
  router.push({ name: 'login' })
}
</script>

<template>
  <n-popover trigger="click" placement="bottom-end" class="more-menu" style="max-width: calc(100vw - 24px)">
    <template #trigger><n-button quaternary size="small" class="more-button" :aria-label="t('common.actions')"><Icon name="more" :size="22" /></n-button></template>
    <div class="more-content">
      <div class="account">
        <span class="avatar"><Icon name="user" :size="18" /></span>
        <div><b>{{ session.user?.username }}</b><span>{{ session.version }}</span></div>
      </div>
      <div v-if="ips.ipv4 || ips.ipv6" class="ip-list">
        <n-button v-if="ips.ipv4" quaternary size="small" @click="emit('copy', ips.ipv4)">IPv4 {{ ips.ipv4 }}</n-button>
        <n-button v-if="ips.ipv6" quaternary size="small" @click="emit('copy', ips.ipv6)">IPv6 {{ ips.ipv6 }}</n-button>
      </div>
      <div class="settings-row"><ThemeSwitch /><LangSwitch /></div>
      <details v-if="diagnostic" class="diagnostics"><summary>Viewport</summary><pre class="diagnostic">{{ diagnostic }}</pre></details>
      <MaintenanceBar v-if="session.user?.is_admin" compact />
      <n-button quaternary size="small" class="logout" @click="logout"><Icon name="logout" :size="17" />{{ t('menu.logout') }}</n-button>
    </div>
  </n-popover>
</template>

<style scoped>
.more-button {
  min-width: 42px;
  min-height: 44px;
}
.more-content {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 8px;
  min-width: min(292px, calc(100vw - 56px));
}
.account {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 4px 4px 10px;
  border-bottom: 1px solid var(--lm-border);
}
.avatar {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: rgba(32, 165, 58, 0.12);
  color: var(--lm-primary);
}
.account div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.account span:not(.avatar) {
  color: var(--lm-text-muted);
  font-size: 12px;
}
.ip-list {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 3px;
}
.ip-list :deep(.n-button__content) {
  white-space: normal;
  overflow-wrap: anywhere;
}
.settings-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-block: 4px;
}
.diagnostics {
  color: var(--lm-text-muted);
  font-size: 12px;
}
.diagnostics summary {
  min-height: 32px;
  cursor: pointer;
}
.diagnostic {
  margin: 6px 0 0;
  font: 11px/1.5 var(--lm-font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.logout {
  justify-content: flex-start;
  border-top: 1px solid var(--lm-border);
}
</style>
