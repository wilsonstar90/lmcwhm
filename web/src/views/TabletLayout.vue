<script setup lang="ts">
import { NButton } from 'naive-ui'
import { RouterLink } from 'vue-router'
import BrandLogo from '../components/BrandLogo.vue'
import TaskBox from '../components/TaskBox.vue'
import PortableActions from '../components/portable/PortableActions.vue'
import PortableMore from '../components/portable/PortableMore.vue'
import PortableNavDrawer from '../components/portable/PortableNavDrawer.vue'
import { usePortableLayout } from '../components/portable/usePortableLayout'
import { Icon, menuIcon } from '../components/icons'

const { t, route, session, menu, pageTitle, drawerOpen, drawerWidth, ips, viewportDiagnostic, copyIP, refreshPWA } = usePortableLayout()
const quick = ['home', 'website', 'security', 'sitemonitor', 'alerts', 'settings']
</script>

<template>
  <div class="tablet-shell">
    <header class="tablet-header">
      <div class="tablet-leading">
        <n-button quaternary class="menu-button" aria-label="Menu" @click="drawerOpen = true"><Icon name="menu" :size="23" /></n-button>
        <div class="identity"><BrandLogo /><span v-if="session.version" class="version">{{ session.version }}</span></div>
      </div>
      <div class="tablet-trailing">
        <TaskBox v-if="session.user?.is_admin" />
        <PortableActions compact :ips="ips" :diagnostic="viewportDiagnostic" :refresh="refreshPWA" @copy="copyIP" />
        <PortableMore :ips="ips" :diagnostic="viewportDiagnostic" @copy="copyIP" />
      </div>
    </header>
    <div class="tablet-body">
      <nav class="quick-nav" :aria-label="t('menu.home')">
        <RouterLink v-for="key in quick" :key="key" :to="{ name: key }" class="quick-link" :aria-current="route.name === key ? 'page' : undefined">
          <Icon :name="menuIcon[key]" :size="20" />
          <span>{{ t(`menu.${key}`) }}</span>
        </RouterLink>
      </nav>
      <main class="tablet-content">
        <div class="page-heading"><h1>{{ pageTitle }}</h1></div>
        <router-view />
      </main>
    </div>
  </div>
  <PortableNavDrawer :show="drawerOpen" :width="drawerWidth" :active="String(route.name)" :menu="menu" @close="drawerOpen = false" />
</template>

<style scoped>
.tablet-shell {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100vh;
  height: 100dvh;
  background: var(--lm-bg);
}
.tablet-header {
  position: relative;
  z-index: 3;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: nowrap;
  flex: none;
  gap: 12px;
  min-height: 68px;
  padding: 8px 16px;
  padding-top: max(8px, env(safe-area-inset-top, 0px));
  padding-left: max(12px, env(safe-area-inset-left, 0px));
  padding-right: max(16px, env(safe-area-inset-right, 0px));
  background: var(--lm-surface);
  border-bottom: 1px solid var(--lm-border);
}
.tablet-leading,
.tablet-trailing {
  display: flex;
  align-items: center;
  gap: 8px;
}
.tablet-leading {
  min-width: 0;
}
.tablet-trailing {
  flex: none;
}
.identity {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.identity :deep(.logo-text) {
  font-size: 22px;
  letter-spacing: -0.03em;
}
.version {
  color: var(--lm-text-muted);
  font-size: 12px;
  white-space: nowrap;
}
.menu-button {
  min-width: 44px;
  min-height: 44px;
  padding: 0 10px;
}
.tablet-body {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
}
.quick-nav {
  display: flex;
  flex-direction: column;
  flex: none;
  gap: 6px;
  width: 104px;
  padding: 16px 10px;
  overflow-y: auto;
  background: var(--lm-surface);
  border-right: 1px solid var(--lm-border);
}
.quick-link {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 70px;
  padding: 10px 4px;
  border: 1px solid transparent;
  border-radius: 10px;
  color: var(--lm-text-muted);
  font-size: 12px;
  line-height: 1.3;
  text-align: center;
  text-decoration: none;
  transition: background-color 150ms ease, color 150ms ease;
}
.quick-link:hover,
.quick-link:focus-visible {
  background: var(--lm-surface-subtle);
  color: var(--lm-text);
}
.quick-link[aria-current='page'] {
  border-color: rgba(32, 165, 58, 0.16);
  background: rgba(32, 165, 58, 0.1);
  color: var(--lm-primary);
  font-weight: 600;
}
.tablet-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  max-width: 100%;
  overflow: auto;
  padding: 24px;
  padding-bottom: max(24px, env(safe-area-inset-bottom, 0px));
  container: tablet-content / inline-size;
  overflow-wrap: break-word;
}
.page-heading {
  margin: 0 0 20px;
}
.page-heading h1 {
  margin: 0;
  font-size: 26px;
  font-weight: 650;
  line-height: 1.25;
  letter-spacing: -0.035em;
}
</style>
