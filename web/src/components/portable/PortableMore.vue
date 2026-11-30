<script setup lang="ts">
import { NButton, NPopover } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import ThemeSwitch from '../ThemeSwitch.vue'
import LangSwitch from '../LangSwitch.vue'
import MaintenanceBar from '../MaintenanceBar.vue'
import { useSession } from '../../stores/session'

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
    <template #trigger><n-button quaternary size="small" :aria-label="t('common.actions')">⋯</n-button></template>
    <div class="more-content">
      <div class="ip-list">
        <n-button v-if="ips.ipv4" quaternary size="small" @click="emit('copy', ips.ipv4)">IPv4 {{ ips.ipv4 }}</n-button>
        <n-button v-if="ips.ipv6" quaternary size="small" @click="emit('copy', ips.ipv6)">IPv6 {{ ips.ipv6 }}</n-button>
      </div>
      <ThemeSwitch />
      <LangSwitch />
      <pre v-if="diagnostic" class="diagnostic">{{ diagnostic }}</pre>
      <MaintenanceBar v-if="session.user?.is_admin" compact />
      <n-button quaternary size="small" @click="logout">{{ t('menu.logout') }}</n-button>
    </div>
  </n-popover>
</template>

<style scoped>
.more-content {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 10px;
  min-width: min(280px, calc(100vw - 56px));
}
.ip-list {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 4px;
}
.ip-list :deep(.n-button__content) {
  white-space: normal;
  overflow-wrap: anywhere;
}
.diagnostic {
  margin: 0;
  font: 12px/1.5 ui-monospace, SFMono-Regular, Menlo, monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  opacity: 0.75;
}
</style>
