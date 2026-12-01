<script setup lang="ts">
import { NButton } from 'naive-ui'
import BrandLogo from '../components/BrandLogo.vue'
import TaskBox from '../components/TaskBox.vue'
import PortableActions from '../components/portable/PortableActions.vue'
import PortableMore from '../components/portable/PortableMore.vue'
import PortableNavDrawer from '../components/portable/PortableNavDrawer.vue'
import { usePortableLayout } from '../components/portable/usePortableLayout'
import { Icon } from '../components/icons'

const { route, session, menu, pageTitle, drawerOpen, drawerWidth, ips, viewportDiagnostic, copyIP, refreshPWA } = usePortableLayout()
function openMenu(ev: MouseEvent) {
  if (ev.detail > 0) (ev.currentTarget as HTMLButtonElement).blur()
  drawerOpen.value = true
}
</script>

<template>
  <div class="mobile-shell">
    <header class="mobile-header">
      <div class="leading">
        <n-button quaternary class="menu-button" aria-label="Menu" @click="openMenu"><Icon name="menu" :size="23" /></n-button>
        <div class="identity">
          <BrandLogo />
          <span v-if="session.version" class="version">{{ session.version }}</span>
        </div>
      </div>
      <div class="trailing">
        <TaskBox v-if="session.user?.is_admin" />
        <PortableActions compact :ips="ips" :diagnostic="viewportDiagnostic" :refresh="refreshPWA" @copy="copyIP" />
        <PortableMore :ips="ips" :diagnostic="viewportDiagnostic" @copy="copyIP" />
      </div>
    </header>
    <main class="mobile-content">
      <div class="page-heading"><h1>{{ pageTitle }}</h1></div>
      <router-view />
    </main>
  </div>
  <PortableNavDrawer :show="drawerOpen" :width="drawerWidth" :active="String(route.name)" :menu="menu" @close="drawerOpen = false" />
</template>

<style scoped>
.mobile-shell {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100vh;
  height: 100dvh;
  background: var(--lm-bg);
}
.mobile-header {
  position: relative;
  z-index: 3;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: nowrap;
  flex: none;
  gap: 6px;
  min-height: 64px;
  padding-top: env(safe-area-inset-top, 0px);
  padding-left: max(8px, env(safe-area-inset-left, 0px));
  padding-right: max(8px, env(safe-area-inset-right, 0px));
  background: var(--lm-surface);
  border-bottom: 1px solid var(--lm-border);
}
.leading,
.trailing {
  display: flex;
  align-items: center;
  gap: 4px;
}
.leading {
  flex: 1 1 auto;
  min-width: 0;
  gap: 0;
  overflow: hidden;
}
.trailing {
  flex: none;
}
.identity {
  display: flex;
  flex: 0 1 auto;
  flex-direction: column;
  justify-content: center;
  min-width: 0;
  max-width: 96px;
  line-height: 1.2;
}
.identity :deep(.logo-text),
.identity :deep(.logo-img) {
  max-width: 96px;
}
.identity :deep(.logo-text) {
  display: block;
  font-size: 20px;
  letter-spacing: -0.03em;
}
.version {
  overflow: hidden;
  margin-top: 2px;
  color: var(--lm-text-muted);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.menu-button {
  flex: 0 0 44px;
  width: 44px;
  min-width: 44px;
  min-height: 44px;
  margin-right: 8px;
  padding: 0;
}
.menu-button:focus-visible {
  outline-offset: -3px;
  box-shadow: 0 0 0 2px rgba(32, 165, 58, 0.2);
}
.mobile-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  max-width: 100%;
  overflow: auto;
  padding: 18px 16px;
  padding-bottom: max(20px, env(safe-area-inset-bottom, 0px));
  container: mobile-content / inline-size;
  overflow-wrap: break-word;
  overscroll-behavior-y: contain;
}
.page-heading {
  display: flex;
  align-items: center;
  min-height: 32px;
  margin: 0 2px 16px;
}
.page-heading h1 {
  margin: 0;
  font-size: 24px;
  font-weight: 650;
  line-height: 1.25;
  letter-spacing: -0.035em;
}
@media (max-width: 359px) {
  .mobile-content {
    padding-inline: 12px;
  }
  .identity {
    max-width: 82px;
  }
}
</style>
