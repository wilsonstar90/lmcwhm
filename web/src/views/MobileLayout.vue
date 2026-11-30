<script setup lang="ts">
import { NButton } from 'naive-ui'
import BrandLogo from '../components/BrandLogo.vue'
import TaskBox from '../components/TaskBox.vue'
import PortableActions from '../components/portable/PortableActions.vue'
import PortableMore from '../components/portable/PortableMore.vue'
import PortableNavDrawer from '../components/portable/PortableNavDrawer.vue'
import { usePortableLayout } from '../components/portable/usePortableLayout'

const { route, session, menu, drawerOpen, drawerWidth, ips, viewportDiagnostic, copyIP, refreshPWA } = usePortableLayout()
</script>

<template>
  <div class="mobile-shell">
    <header class="mobile-header">
      <div class="leading">
        <n-button quaternary class="menu-button" aria-label="Menu" @click="drawerOpen = true">☰</n-button>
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
}
.mobile-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: nowrap;
  flex: none;
  gap: 4px;
  min-height: 64px;
  padding-top: env(safe-area-inset-top, 0px);
  padding-left: max(8px, env(safe-area-inset-left, 0px));
  padding-right: max(8px, env(safe-area-inset-right, 0px));
  border-bottom: 1px solid rgba(128, 128, 128, 0.2);
}
.leading,
.trailing {
  display: flex;
  align-items: center;
  gap: 4px;
}
.leading {
  min-width: 0;
}
.trailing {
  flex: none;
}
.identity {
  display: flex;
  flex-direction: column;
  justify-content: center;
  min-width: 0;
  max-width: 86px;
  line-height: 1.2;
}
.identity :deep(.logo-text),
.identity :deep(.logo-img) {
  max-width: 86px;
}
.identity :deep(.logo-text) {
  font-size: 20px;
}
.version {
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 12px;
  opacity: 0.7;
  white-space: nowrap;
}
.menu-button {
  min-width: 44px;
  min-height: 44px;
  font-size: 24px;
}
.mobile-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  max-width: 100%;
  overflow: auto;
  padding: 16px;
  padding-bottom: max(16px, env(safe-area-inset-bottom, 0px));
  container: mobile-content / inline-size;
  overflow-wrap: break-word;
}
</style>
