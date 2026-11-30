<script setup lang="ts">
import { NButton } from 'naive-ui'
import { RouterLink } from 'vue-router'
import BrandLogo from '../components/BrandLogo.vue'
import TaskBox from '../components/TaskBox.vue'
import PortableActions from '../components/portable/PortableActions.vue'
import PortableNavDrawer from '../components/portable/PortableNavDrawer.vue'
import { usePortableLayout } from '../components/portable/usePortableLayout'

const { t, route, session, menu, drawerOpen, drawerWidth, ips, viewportDiagnostic, copyIP, refreshPWA, logout } = usePortableLayout()
const quick = ['home', 'website', 'security', 'sitemonitor', 'alerts', 'settings']
</script>

<template>
  <div class="tablet-shell">
    <header class="tablet-header">
      <div class="tablet-leading">
        <n-button quaternary class="menu-button" aria-label="Menu" @click="drawerOpen = true">☰</n-button>
        <BrandLogo />
        <span v-if="session.version" class="version">{{ session.version }}</span>
      </div>
      <div class="tablet-trailing">
        <TaskBox v-if="session.user?.is_admin" />
        <PortableActions :ips="ips" :diagnostic="viewportDiagnostic" :refresh="refreshPWA" @copy="copyIP" />
        <n-button quaternary size="small" @click="logout">{{ t('menu.logout') }}</n-button>
      </div>
    </header>
    <div class="tablet-body">
      <nav class="quick-nav" :aria-label="t('menu.home')">
        <RouterLink v-for="key in quick" :key="key" :to="{ name: key }" class="quick-link" :aria-current="route.name === key ? 'page' : undefined">
          {{ t(`menu.${key}`) }}
        </RouterLink>
      </nav>
      <main class="tablet-content">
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
}
.tablet-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  flex: none;
  gap: 12px;
  min-height: 72px;
  padding: 8px 16px;
  padding-top: max(8px, env(safe-area-inset-top, 0px));
  padding-left: max(16px, env(safe-area-inset-left, 0px));
  padding-right: max(16px, env(safe-area-inset-right, 0px));
  border-bottom: 1px solid rgba(128, 128, 128, 0.2);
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
.version {
  font-size: 13px;
  opacity: 0.7;
  white-space: nowrap;
}
.menu-button {
  min-width: 44px;
  min-height: 44px;
  font-size: 24px;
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
  gap: 4px;
  width: 116px;
  padding: 12px 8px;
  overflow-y: auto;
  border-right: 1px solid rgba(128, 128, 128, 0.2);
}
.quick-link {
  display: flex;
  align-items: center;
  min-height: 48px;
  padding: 8px 10px;
  border-left: 3px solid transparent;
  border-radius: 6px;
  color: inherit;
  font-size: 14px;
  line-height: 1.35;
  text-decoration: none;
  opacity: 0.75;
}
.quick-link:hover,
.quick-link:focus-visible {
  background: rgba(128, 128, 128, 0.12);
  opacity: 1;
}
.quick-link[aria-current='page'] {
  border-left-color: #20a53a;
  background: rgba(32, 165, 58, 0.12);
  color: #36b84d;
  opacity: 1;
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
</style>
