<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { NLayout, NLayoutSider, NLayoutHeader, NLayoutContent, NMenu, NButton, NSpace, useMessage, type MenuOption } from 'naive-ui'
import { useSession } from '../stores/session'
import LangSwitch from '../components/LangSwitch.vue'
import ThemeSwitch from '../components/ThemeSwitch.vue'
import BrandLogo from '../components/BrandLogo.vue'
import TaskBox from '../components/TaskBox.vue'
import MaintenanceBar from '../components/MaintenanceBar.vue'
import { arrange, loadMenu, menuConfig } from '../menu'
import { get } from '../api/client'
import { icon, menuIcon } from '../components/icons'

const { t, te } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()
const msg = useMessage()
const collapsed = ref(false)

const items = ['home', 'website', 'domains', 'database', 'docker', 'appstore', 'files', 'ftp', 'terminal', 'cron', 'backup', 'security', 'monitor', 'sitemonitor', 'alerts', 'logs', 'mail', 'toolbox', 'ai', 'settings']
const can = (key: string) => {
  const u = session.user
  if (!u || u.is_admin || key === 'home' || key === 'settings') return true
  const perms = u.perms ?? []
  if (key === 'toolbox') return ['toolbox', 'processes', 'uptime'].some((p) => perms.includes(p))
  return perms.includes(key)
}
const ips = ref({ ipv4: '', ipv6: '' })
onMounted(() => {
  loadMenu()
  session.loadMeta().catch(() => {})
  if (session.user?.is_admin) {
    get<{ ipv4: string; ipv6: string }>('/web/ips').then((r) => { ips.value = r }).catch(() => {})
  }
})
const menu = computed<MenuOption[]>(() =>
  arrange(items, menuConfig.value).filter((k) => can(k) && !menuConfig.value.hidden.includes(k)).map((key) => ({
    key,
    icon: icon(menuIcon[key]),
    label: () => h(RouterLink, { to: { name: key } }, { default: () => t(`menu.${key}`) }),
  })),
)
const pageTitle = computed(() => {
  const key = `menu.${String(route.name)}`
  return te(key) ? t(key) : session.alias
})

async function copyIP(ip: string) {
  try {
    await navigator.clipboard.writeText(ip)
    msg.success(t('common.copied'))
  } catch (e) {
    msg.error(String(e))
  }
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
      :width="232"
      :collapsed="collapsed"
      show-trigger="bar"
      @collapse="collapsed = true"
      @expand="collapsed = false"
    >
      <div class="brand">
        <div class="brand-copy"><BrandLogo /><span v-if="session.version" class="version">{{ session.version }}</span></div>
        <TaskBox v-if="session.user?.is_admin" />
      </div>
      <n-menu :value="(route.name as string)" :options="menu" />
    </n-layout-sider>
    <n-layout>
      <n-layout-header bordered class="header">
        <div class="left">
          <BrandLogo v-if="collapsed" />
          <TaskBox v-if="collapsed && session.user?.is_admin" />
          <div class="page-heading">
            <h1>{{ pageTitle }}</h1>
            <span class="user">{{ session.user?.username }}</span>
          </div>
        </div>
        <n-space :size="6" align="center" :wrap="false" class="header-actions">
          <div v-if="session.user?.is_admin" class="ips">
            <n-button v-if="ips.ipv4" size="tiny" quaternary class="server-ip" :title="`${t('common.copy')}: ${ips.ipv4}`" @click="copyIP(ips.ipv4)">IPv4 {{ ips.ipv4 }}</n-button>
            <n-button v-if="ips.ipv6" size="tiny" quaternary class="server-ip v6" :title="`${t('common.copy')}: ${ips.ipv6}`" @click="copyIP(ips.ipv6)">IPv6 {{ ips.ipv6 }}</n-button>
          </div>
          <MaintenanceBar v-if="session.user?.is_admin" compact />
          <ThemeSwitch />
          <LangSwitch />
          <n-button size="small" quaternary class="logout" @click="logout">{{ t('menu.logout') }}</n-button>
        </n-space>
      </n-layout-header>
      <n-layout-content :native-scrollbar="false" class="content">
        <div class="page-container"><router-view /></div>
      </n-layout-content>
    </n-layout>
  </n-layout>
</template>

<style scoped>
.shell {
  height: 100vh;
  height: 100dvh;
  background: var(--lm-bg);
}
.desktop-sider {
  background: var(--lm-surface);
  border-right-color: var(--lm-border) !important;
}
.brand {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 72px;
  padding: 12px 16px 12px 20px;
  border-bottom: 1px solid var(--lm-border);
}
.brand-copy {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}
.brand-copy :deep(.logo-text) {
  font-size: 21px;
  letter-spacing: -0.03em;
}
.version {
  color: var(--lm-text-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.desktop-sider :deep(.n-menu) {
  padding: 12px 10px;
}
.desktop-sider :deep(.n-menu-item) {
  margin-bottom: 3px;
}
.desktop-sider :deep(.n-menu-item-content) {
  border-radius: 8px;
}
.desktop-sider :deep(.n-menu-item-content--selected) {
  font-weight: 600;
}
.header {
  position: relative;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  height: 64px;
  padding: 0 20px 0 24px;
  background: var(--lm-surface);
  border-bottom-color: var(--lm-border) !important;
}
.left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.page-heading {
  min-width: 0;
  line-height: 1.25;
}
.page-heading h1 {
  overflow: hidden;
  margin: 0;
  font-size: 19px;
  font-weight: 650;
  letter-spacing: -0.025em;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.user {
  display: block;
  margin-top: 3px;
  color: var(--lm-text-muted);
  font-size: 12px;
}
.header-actions {
  flex: none;
  min-width: 0;
}
.ips {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-right: 4px;
}
.server-ip {
  color: var(--lm-text-muted);
  font-family: var(--lm-font-mono);
  font-size: 11px;
}
:deep(.v6 .n-button__content) {
  overflow: visible;
  white-space: nowrap;
}
.content {
  height: calc(100vh - 64px);
  height: calc(100dvh - 64px);
  background: var(--lm-bg);
}
.page-container {
  width: 100%;
  max-width: 1800px;
  min-width: 0;
  margin: 0 auto;
  padding: 24px;
}
@media (max-width: 1500px) {
  .v6 {
    display: none;
  }
}
@media (max-width: 1180px) {
  .ips {
    display: none;
  }
  .page-container {
    padding: 20px;
  }
}
</style>
