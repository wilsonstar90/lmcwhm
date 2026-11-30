<script setup lang="ts">
import { computed, h, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { NLayout, NLayoutSider, NLayoutHeader, NLayoutContent, NMenu, NButton, NSpace, NDrawer, NDrawerContent, NPopover, useMessage, type MenuOption } from 'naive-ui'
import { useSession } from '../stores/session'
import LangSwitch from '../components/LangSwitch.vue'
import ThemeSwitch from '../components/ThemeSwitch.vue'
import BrandLogo from '../components/BrandLogo.vue'
import TaskBox from '../components/TaskBox.vue'
import MaintenanceBar from '../components/MaintenanceBar.vue'
import { arrange, loadMenu, menuConfig } from '../menu'
import { get } from '../api/client'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()
const msg = useMessage()
const viewportWidth = ref(window.innerWidth)
const viewportDiagnostic = ref('')
const isMobile = computed(() => viewportWidth.value < 768)
const collapsed = ref(isMobile.value)
const mobileOpen = ref(false)
const resize = () => {
  viewportWidth.value = window.innerWidth
  const visual = window.visualViewport
  const overflow = Array.from(document.querySelectorAll('body *')).filter((el) => {
    const r = el.getBoundingClientRect()
    return r.width > 0 && (r.width > window.innerWidth + 1 || r.right > window.innerWidth + 1 || r.left < -1)
  }).slice(0, 3).map((el) => el.tagName.toLowerCase() + (el.className && typeof el.className === 'string' ? '.' + el.className.trim().split(/\s+/).slice(0, 2).join('.') : '')).join(', ') || 'none'
  viewportDiagnostic.value = [
    `inner=${window.innerWidth}×${window.innerHeight}; screen=${window.screen.width}×${window.screen.height}; DPR=${window.devicePixelRatio}`,
    `visual=${visual?.width ?? '—'} @ ${visual?.scale ?? '—'}`,
    `scrollWidth=${document.documentElement.scrollWidth}; overflow=${overflow}`,
  ].join('\n')
}
watch(isMobile, (mobile) => {
  collapsed.value = mobile
  if (!mobile) mobileOpen.value = false
})

const items = ['home', 'website', 'domains', 'database', 'docker', 'appstore', 'files', 'ftp', 'terminal', 'cron', 'processes', 'backup', 'security', 'monitor', 'sitemonitor', 'uptime', 'alerts', 'logs', 'mail', 'toolbox', 'ai', 'settings']
// Sub-users see the modules they were granted (the API enforces it too).
const can = (key: string) => {
  const u = session.user
  if (!u || u.is_admin || key === 'home') return true
  if (key === 'settings') return true // the account tab
  return (u.perms ?? []).includes(key)
}
const ips = ref({ ipv4: '', ipv6: '' })
onMounted(() => {
  loadMenu()
  session.loadMeta().catch(() => {})
  resize()
  window.addEventListener('resize', resize, { passive: true })
  window.visualViewport?.addEventListener('resize', resize, { passive: true })
  if (session.user?.is_admin) {
    get<{ ipv4: string; ipv6: string }>('/web/ips').then((r) => { ips.value = r }).catch(() => {})
  }
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', resize)
  window.visualViewport?.removeEventListener('resize', resize)
})
const menu = computed<MenuOption[]>(() =>
  arrange(items, menuConfig.value).filter((k) => can(k) && !menuConfig.value.hidden.includes(k)).map((key) => ({
    key,
    label: () => h(RouterLink, { to: { name: key }, onClick: () => { mobileOpen.value = false } }, { default: () => t(`menu.${key}`) }),
  })),
)

async function copyIP(ip: string) {
  try {
    await navigator.clipboard.writeText(ip)
    msg.success(t('common.copied'))
  } catch (e) {
    msg.error(String(e))
  }
}
async function refreshPWA() {
  msg.loading(t('common.refreshing_app'), { duration: 1200 })
  try {
    if ('caches' in window) {
      const keys = await caches.keys()
      await Promise.all(keys.filter((key) => key.startsWith('lmcwhm-')).map((key) => caches.delete(key)))
    }
    if ('serviceWorker' in navigator) {
      const registrations = await navigator.serviceWorker.getRegistrations()
      await Promise.all(registrations.map((registration) => registration.unregister()))
    }
  } catch {
    /* Reload even if this browser blocks Cache Storage or service workers. */
  }
  const url = new URL(window.location.href)
  url.searchParams.set('_pwa_refresh', Date.now().toString())
  window.setTimeout(() => window.location.replace(url), 200)
}
async function logout() {
  await session.logout()
  router.push({ name: 'login' })
}
</script>

<template>
  <n-layout has-sider class="shell">
    <n-layout-sider
      class="desktop-sider"
      bordered
      collapse-mode="width"
      :collapsed-width="0"
      :width="200"
      :collapsed="collapsed"
      show-trigger="bar"
      @collapse="collapsed = true"
      @expand="collapsed = false"
    >
      <div class="brand"><BrandLogo /><TaskBox v-if="session.user?.is_admin" /></div>
      <n-menu :value="(route.name as string)" :options="menu" />
    </n-layout-sider>
    <n-layout>
      <n-layout-header bordered class="header">
        <div class="left">
          <n-button v-if="isMobile" quaternary class="menu-button" aria-label="Menu" @click="mobileOpen = true">☰</n-button>
          <!-- Mobile navigation uses the drawer below. -->
          <template v-if="collapsed">
            <div v-if="isMobile" class="mobile-brand">
              <BrandLogo />
              <span v-if="session.version" class="mobile-version">{{ session.version }}</span>
            </div>
            <BrandLogo v-else />
            <TaskBox v-if="session.user?.is_admin" />
          </template>
          <template v-else>
            <span class="user">{{ session.user?.username }}</span>
            <div v-if="session.user?.is_admin" class="ips">
              <n-button v-if="ips.ipv4" size="tiny" quaternary class="server-ip" :title="`${t('common.copy')}: ${ips.ipv4}`" @click="copyIP(ips.ipv4)">IPv4 {{ ips.ipv4 }}</n-button>
              <n-button v-if="ips.ipv6" size="tiny" quaternary class="server-ip v6" :title="`${t('common.copy')}: ${ips.ipv6}`" @click="copyIP(ips.ipv6)">IPv6 {{ ips.ipv6 }}</n-button>
            </div>
          </template>
        </div>
        <n-space :size="8" align="center" :wrap="false">
          <n-button v-if="isMobile" size="small" quaternary :title="t('common.refresh_app')" :aria-label="t('common.refresh_app')" @click="refreshPWA">⟳</n-button>
          <n-popover v-if="isMobile && session.user?.is_admin" trigger="click" placement="bottom-end" style="max-width: calc(100vw - 24px)">
            <template #trigger><n-button size="small" quaternary aria-label="Server IP">IP</n-button></template>
            <div class="mobile-ips">
              <n-button v-if="ips.ipv4" size="small" quaternary :title="`${t('common.copy')}: ${ips.ipv4}`" @click="copyIP(ips.ipv4)">IPv4 {{ ips.ipv4 }}</n-button>
              <n-button v-if="ips.ipv6" size="small" quaternary :title="`${t('common.copy')}: ${ips.ipv6}`" @click="copyIP(ips.ipv6)">IPv6 {{ ips.ipv6 }}</n-button>
              <span v-if="!ips.ipv4 && !ips.ipv6">—</span>
            </div>
          </n-popover>
          <n-popover v-if="isMobile" trigger="click" placement="bottom-end" style="max-width: calc(100vw - 24px)" @update:show="(v: boolean) => v && resize()">
            <template #trigger><n-button size="small" quaternary :aria-label="`${t('theme.title')} / ${t('common.language')}`">Aa</n-button></template>
            <div class="mobile-display">
              <ThemeSwitch /><LangSwitch />
              <pre v-if="viewportDiagnostic" class="viewport-diagnostic">{{ viewportDiagnostic }}</pre>
            </div>
          </n-popover>
          <MaintenanceBar v-if="session.user?.is_admin" compact />
          <ThemeSwitch v-if="!isMobile" />
          <LangSwitch v-if="!isMobile" />
          <n-button size="small" quaternary @click="logout">{{ t('menu.logout') }}</n-button>
        </n-space>
      </n-layout-header>
      <n-layout-content content-style="padding: 16px;" :native-scrollbar="false" class="content">
        <router-view />
      </n-layout-content>
    </n-layout>
  </n-layout>
  <n-drawer :show="mobileOpen" placement="left" :width="isMobile ? Math.min(320, viewportWidth - 48) : 280" @update:show="(v: boolean) => { mobileOpen = v }">
    <n-drawer-content body-content-style="padding: 0;" class="mobile-menu">
      <div class="brand"><BrandLogo /><TaskBox v-if="session.user?.is_admin" /></div>
      <n-menu :value="(route.name as string)" :options="menu" />
    </n-drawer-content>
  </n-drawer>
</template>

<style scoped>
/* dvh follows the iOS address bar; vh is the fallback. */
.shell {
  height: 100vh;
  height: 100dvh;
}
.content {
  height: calc(100vh - 53px);
  height: calc(100dvh - 53px);
}
.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px 16px 14px 20px;
  min-height: 32px;
}
.left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.mobile-version {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 13px;
  line-height: 1.2;
  opacity: 0.7;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
.header {
  height: 53px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 0 16px;
}
.user {
  opacity: 0.75;
}
.ips {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-left: 4px;
}
.server-ip {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  opacity: 0.65;
}
:deep(.v6 .n-button__content) {
  overflow: visible;
  white-space: nowrap;
}
@media (max-width: 1200px) {
  .ips {
    display: none;
  }
}

.menu-button {
  font-size: 24px;
  min-width: 44px;
  min-height: 44px;
}
.mobile-menu :deep(.n-menu-item-content) {
  min-height: 48px;
}
  :global(.mobile-ui .desktop-sider) {
    display: none;
  }
  :global(.mobile-ui .header) {
    height: 64px;
    padding-left: max(8px, env(safe-area-inset-left));
    padding-right: max(8px, env(safe-area-inset-right));
  }
  :global(.mobile-ui .content) {
    height: calc(100vh - 64px);
    height: calc(100dvh - 64px);
  }
  :global(.mobile-ui .left) {
    gap: 6px;
  }
  .left,
  :global(.mobile-ui .header > .n-space) {
    min-width: 0;
  }
  :global(.mobile-ui .header > .n-space) {
    flex-shrink: 0;
    gap: 4px !important;
  }
  :global(.mobile-ui .mobile-brand) {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    justify-content: center;
    max-width: 86px;
    line-height: 1.2;
  }
  .mobile-brand :deep(.logo-text),
  :global(.mobile-ui .mobile-brand :deep(.logo-img)) {
    max-width: 86px;
  }
  :global(.mobile-ui .mobile-brand :deep(.logo-text)) {
    font-size: 20px;
  }
  :global(.mobile-ui .header :deep(.n-button)) {
    min-width: 40px;
    min-height: 44px;
    padding: 0 8px;
    font-size: 17px !important;
    white-space: nowrap;
  }
  :global(.mobile-ui .header :deep(.menu-button)) {
    min-width: 44px;
    font-size: 24px !important;
  }

.mobile-ips {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  max-width: calc(100vw - 64px);
}
.mobile-ips :deep(.n-button__content) {
  white-space: normal;
  overflow-wrap: anywhere;
}
.mobile-display {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 10px;
  min-width: 220px;
}
.viewport-diagnostic {
  margin: 0;
  font: 12px/1.5 ui-monospace, SFMono-Regular, Menlo, monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  opacity: 0.75;
}
  :global(.mobile-ui .content :deep(.n-layout-scroll-container)) {
    padding: 16px !important;
  }
</style>
