<script setup lang="ts">
import { NButton, NPopover } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import ThemeSwitch from '../ThemeSwitch.vue'
import LangSwitch from '../LangSwitch.vue'
import MaintenanceBar from '../MaintenanceBar.vue'
import { useSession } from '../../stores/session'
import { Icon } from '../icons'

const props = withDefaults(defineProps<{ ips: { ipv4: string; ipv6: string }; diagnostic: string; refresh: () => void; compact?: boolean }>(), { compact: false })
const emit = defineEmits<{ copy: [ip: string] }>()
const { t } = useI18n()
const session = useSession()
</script>

<template>
  <div class="portable-actions">
    <n-button quaternary size="small" :title="t('common.refresh_app')" :aria-label="t('common.refresh_app')" @click="refresh"><Icon name="refresh" :size="18" /></n-button>
    <n-popover v-if="!props.compact && session.user?.is_admin" trigger="click" placement="bottom-end" style="max-width: calc(100vw - 24px)">
      <template #trigger><n-button quaternary size="small" aria-label="Server IP">IP</n-button></template>
      <div class="ip-list">
        <n-button v-if="ips.ipv4" quaternary size="small" @click="emit('copy', ips.ipv4)">IPv4 {{ ips.ipv4 }}</n-button>
        <n-button v-if="ips.ipv6" quaternary size="small" @click="emit('copy', ips.ipv6)">IPv6 {{ ips.ipv6 }}</n-button>
        <span v-if="!ips.ipv4 && !ips.ipv6">—</span>
      </div>
    </n-popover>
    <n-popover v-if="!props.compact" trigger="click" placement="bottom-end" style="max-width: calc(100vw - 24px)">
      <template #trigger><n-button quaternary size="small" :aria-label="`${t('theme.title')} / ${t('common.language')}`">Aa</n-button></template>
      <div class="display-settings">
        <ThemeSwitch /><LangSwitch />
        <pre v-if="diagnostic" class="diagnostic">{{ diagnostic }}</pre>
      </div>
    </n-popover>
    <MaintenanceBar v-if="!props.compact && session.user?.is_admin" compact />
  </div>
</template>

<style scoped>
.portable-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-wrap: nowrap;
}
.portable-actions :deep(.n-button) {
  min-width: 40px;
  min-height: 44px;
  padding: 0 8px;
  white-space: nowrap;
}
.ip-list,
.display-settings {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 10px;
  min-width: 220px;
}
.ip-list :deep(.n-button__content) {
  white-space: normal;
  overflow-wrap: anywhere;
}
.diagnostic {
  margin: 0;
  font: 12px/1.5 var(--lm-font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--lm-text-muted);
}
</style>
