<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NButton, NMenu, NScrollbar } from 'naive-ui'
import { RouterLink } from 'vue-router'
import BrandLogo from '../components/BrandLogo.vue'
import TaskBox from '../components/TaskBox.vue'
import LangSwitch from '../components/LangSwitch.vue'
import ThemeSwitch from '../components/ThemeSwitch.vue'
import MaintenanceBar from '../components/MaintenanceBar.vue'
import PortableMore from '../components/portable/PortableMore.vue'
import PortableNavDrawer from '../components/portable/PortableNavDrawer.vue'
import { usePortableLayout } from '../components/portable/usePortableLayout'
import { Icon, menuIcon } from '../components/icons'
import { currentLayoutKind } from '../viewport'

const { t, route, session, menu, pageTitle, drawerOpen, drawerWidth, ips, refreshing, copyIP, refreshPWA, logout } = usePortableLayout()
const maintenance = ref<InstanceType<typeof MaintenanceBar> | null>(null)
const kind = ref(currentLayoutKind())
const collapsed = ref(false)
const main = ref<HTMLElement | null>(null)
const online = ref(navigator.onLine)
const quick = computed(() => ['home', 'website', 'files', 'security', 'alerts', 'settings'].filter((key) => menu.value.some((item) => item.key === key)))
const filesPage = computed(() => route.name === 'files')
const terminalPage = computed(() => route.name === 'terminal')
function resize() {
  kind.value = currentLayoutKind()
  if (kind.value === 'desktop') drawerOpen.value = false
}
function connectivity() { online.value = navigator.onLine }
function toggleMenu() {
  if (kind.value === 'desktop') collapsed.value = !collapsed.value
  else drawerOpen.value = !drawerOpen.value
}
watch(() => route.fullPath, async () => {
  drawerOpen.value = false
  await nextTick()
  main.value?.scrollTo({ top: 0 })
})
watch(pageTitle, (title) => { document.title = title + ' · ' + session.alias }, { immediate: true })
onMounted(() => {
  window.addEventListener('resize', resize, { passive: true })
  window.addEventListener('online', connectivity)
  window.addEventListener('offline', connectivity)
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', resize)
  window.removeEventListener('online', connectivity)
  window.removeEventListener('offline', connectivity)
})
</script>

<template>
  <a class="skip-link" href="#main-content">{{ t('common.skip_content') }}</a>
  <div class="panel-shell" :class="[kind, { 'sidebar-collapsed': collapsed }]">
    <header class="panel-header">
      <div class="header-leading">
        <n-button quaternary class="icon-button" :aria-label="t('common.navigation')" :aria-expanded="kind === 'desktop' ? !collapsed : drawerOpen" aria-controls="panel-navigation" @click="toggleMenu"><Icon name="menu" :size="21" /></n-button>
        <RouterLink to="/" class="brand-link" :aria-label="session.alias + ' · ' + t('menu.home')"><BrandLogo /></RouterLink>
        <span v-if="session.version" class="version">{{ session.version }}</span>
      </div>
      <div class="header-actions">
        <div v-if="kind === 'desktop' && session.user?.is_admin" class="server-ips">
          <n-button v-if="ips.ipv4" quaternary size="tiny" :title="t('common.copy')" @click="copyIP(ips.ipv4)">{{ ips.ipv4 }}</n-button>
        </div>
        <TaskBox v-if="session.user?.is_admin" />
        <n-button quaternary class="icon-button" :loading="refreshing" :aria-label="t('common.refresh_app')" :title="t('common.refresh_app')" @click="refreshPWA"><Icon name="refresh" :size="19" /></n-button>
        <MaintenanceBar v-if="session.user?.is_admin" ref="maintenance" compact :hide-controls="kind !== 'desktop'" />
        <template v-if="kind === 'desktop'">
          <ThemeSwitch /><LangSwitch />
          <n-button quaternary size="small" @click="logout">{{ t('menu.logout') }}</n-button>
        </template>
        <PortableMore v-else :ips="ips" :maintenance="maintenance" @copy="copyIP" />
      </div>
    </header>
    <div v-if="!online" class="connection-banner" role="status">{{ t('common.offline_hint') }}</div>
    <div class="panel-body">
      <nav v-if="kind === 'desktop' && !collapsed" id="panel-navigation" class="panel-sidebar" :aria-label="t('common.navigation')">
        <div class="sidebar-menu"><n-scrollbar trigger="none" content-style="padding-right: 10px"><n-menu :value="String(route.name)" :options="menu" /></n-scrollbar></div>
        <div class="sidebar-account"><Icon name="user" :size="17" /><span>{{ session.user?.username }}</span></div>
      </nav>
      <nav v-else-if="kind === 'tablet'" class="quick-nav" :aria-label="t('common.shortcuts')">
        <RouterLink v-for="key in quick" :key="key" :to="{ name: key }" class="quick-link" :aria-current="route.name === key ? 'page' : undefined"><Icon :name="menuIcon[key]" :size="21" /><span>{{ t('menu.' + key) }}</span></RouterLink>
      </nav>
      <!-- Keep this element and router-view mounted across every breakpoint.
           Rotating a tablet or resizing a PWA must not discard in-progress edits. -->
      <main id="main-content" ref="main" class="panel-content" :class="{ 'files-content': filesPage, 'terminal-content': terminalPage }" tabindex="-1">
        <div class="page-heading"><h1>{{ pageTitle }}</h1></div>
        <div class="page-container" :class="{ 'files-container': filesPage, 'terminal-container': terminalPage }"><router-view /></div>
      </main>
    </div>
  </div>
  <PortableNavDrawer v-if="kind !== 'desktop'" :show="drawerOpen" :width="drawerWidth" :active="String(route.name)" :menu="menu" @close="drawerOpen = false" />
</template>

<style scoped>
.panel-shell { display: flex; flex-direction: column; width: 100%; height: 100vh; height: 100dvh; overflow: hidden; background: var(--lm-bg); }
.panel-header { display: flex; align-items: center; justify-content: space-between; flex: none; gap: 12px; min-height: 64px; padding: 8px 20px; padding-top: max(8px, env(safe-area-inset-top, 0px)); padding-inline: max(12px, env(safe-area-inset-left, 0px)) max(16px, env(safe-area-inset-right, 0px)); border-bottom: 1px solid var(--lm-border); background: var(--lm-surface); }
.header-leading, .header-actions { display: flex; align-items: center; gap: 8px; min-width: 0; }
.header-leading { flex: 1; }
.header-actions { flex: none; }
.brand-link { min-width: 0; color: inherit; text-decoration: none; }
.brand-link :deep(.logo-text) { max-width: 180px; font-size: 21px; letter-spacing: -.025em; }
.version { color: var(--lm-text-muted); font: 12px var(--lm-font-mono); white-space: nowrap; }
.icon-button { flex: none; min-width: 44px; min-height: 44px; padding: 0 10px; }
.server-ips { font-family: var(--lm-font-mono); }
.panel-body { display: flex; flex: 1; min-width: 0; min-height: 0; }
.panel-sidebar { display: flex; flex-direction: column; flex: 0 0 232px; min-height: 0; overflow: hidden; padding: 12px 10px; border-right: 1px solid var(--lm-border); background: var(--lm-surface); }
.sidebar-menu { flex: 1; min-height: 0; overflow: hidden; }
.sidebar-menu :deep(.n-scrollbar-container) { overscroll-behavior: contain; }
.panel-sidebar :deep(.n-menu-item-content) { border-radius: 8px; }
.sidebar-account { display: flex; align-items: center; gap: 8px; flex: none; padding: 16px 14px 8px; color: var(--lm-text-muted); font-size: 13px; overflow-wrap: anywhere; }
.panel-content { display: flex; flex-direction: column; flex: 1; min-width: 0; min-height: 0; overflow: auto; padding: 24px; padding-bottom: max(24px, env(safe-area-inset-bottom, 0px)); container-type: inline-size; outline: none; }
.page-heading, .page-container { width: 100%; max-width: 1800px; margin-inline: auto; min-width: 0; }
.page-heading { flex: none; margin-bottom: 20px; }
.page-heading h1 { margin: 0; color: var(--lm-text); font-size: 24px; font-weight: 650; line-height: 1.3; letter-spacing: -.03em; overflow-wrap: anywhere; }
.files-content { overflow: hidden; }
.terminal-content { overflow: hidden; }
.terminal-container { display: flex; flex: 1; min-height: 0; }
.files-content .page-heading { margin-bottom: 12px; }
.files-container { display: flex; flex: 1; min-height: 0; }
.quick-nav { display: flex; flex-direction: column; flex: 0 0 88px; gap: 8px; padding: 12px 8px; overflow: auto; background: var(--lm-surface); border-right: 1px solid var(--lm-border); }
.quick-link { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 6px; min-height: 64px; padding: 8px 4px; border-radius: 8px; color: var(--lm-text-muted); font-size: 12px; line-height: 1.35; text-align: center; text-decoration: none; }
.quick-link:hover { background: var(--lm-surface-subtle); }
.quick-link[aria-current='page'] { background: var(--lm-primary-muted); color: var(--lm-primary); font-weight: 600; }
.connection-banner { flex: none; padding: 8px 16px; background: var(--lm-warning-muted); color: var(--lm-warning); text-align: center; font-size: 13px; }
.mobile .panel-header { gap: 4px; padding-inline: max(8px, env(safe-area-inset-left, 0px)) max(8px, env(safe-area-inset-right, 0px)); }
.mobile .header-leading { gap: 10px; }
.mobile .header-actions { gap: 2px; }
.mobile .brand-link :deep(.logo-text) { max-width: 112px; font-size: 19px; }
.mobile .version { display: none; }
.mobile .panel-content { padding: 16px 12px max(12px, env(safe-area-inset-bottom, 0px)); }
.mobile .page-heading { margin-bottom: 16px; }
.mobile .page-heading h1 { font-size: 22px; }
.mobile .files-content .page-heading { display: none; }
@media (max-width: 1279px) { .server-ips { display: none; } .desktop .version { display: none; } }
@media (max-width: 359px) { .mobile .brand-link :deep(.logo-text) { max-width: 88px; } }
</style>
