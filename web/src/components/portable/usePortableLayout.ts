import { computed, h, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useMessage, type MenuOption } from 'naive-ui'
import { useSession } from '../../stores/session'
import { arrange, loadMenu, menuConfig } from '../../menu'
import { get } from '../../api/client'
import { icon, menuIcon } from '../icons'

const modules = ['home', 'website', 'domains', 'database', 'docker', 'appstore', 'files', 'ftp', 'terminal', 'cron', 'backup', 'security', 'monitor', 'sitemonitor', 'alerts', 'logs', 'mail', 'toolbox', 'ai', 'settings']

export function usePortableLayout() {
  const { t, te } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const session = useSession()
  const msg = useMessage()
  const drawerOpen = ref(false)
  const ips = ref({ ipv4: '', ipv6: '' })
  const viewportWidth = ref(window.innerWidth)
  const refreshing = ref(false)

  const can = (key: string) => {
    const u = session.user
    if (!u || u.is_admin || key === 'home' || key === 'settings') return true
    const perms = u.perms ?? []
    if (key === 'toolbox') return ['toolbox', 'processes', 'uptime'].some((p) => perms.includes(p))
    return perms.includes(key)
  }
  const menu = computed<MenuOption[]>(() =>
    arrange(modules, menuConfig.value).filter((key) => can(key) && !menuConfig.value.hidden.includes(key)).map((key) => ({
      key,
      icon: icon(menuIcon[key]),
      label: () => h(RouterLink, { to: { name: key }, onClick: () => { drawerOpen.value = false } }, { default: () => t(`menu.${key}`) }),
    })),
  )
  const pageTitle = computed(() => {
    const key = `menu.${String(route.name)}`
    return te(key) ? t(key) : session.alias
  })

  function resize() {
    viewportWidth.value = window.innerWidth

  }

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

  async function copyIP(ip: string) {
    try {
      await navigator.clipboard.writeText(ip)
      msg.success(t('common.copied'))
    } catch (e) {
      msg.error(String(e))
    }
  }

  async function refreshPWA() {
    if (refreshing.value) return
    refreshing.value = true
    try {
      // Updating preserves the registration and its Web Push subscription.
      // Unregistering also revokes push on installed iOS PWAs.
      if ('serviceWorker' in navigator) {
        const registrations = await navigator.serviceWorker.getRegistrations()
        await Promise.all(registrations.map((registration) => registration.update()))
      }
      const url = new URL(window.location.href)
      url.searchParams.set('_pwa_refresh', Date.now().toString())
      window.location.replace(url)
    } catch {
      msg.error(t('common.refresh_failed'))
      refreshing.value = false
    }
  }

  async function logout() {
    await session.logout()
    router.push({ name: 'login' })
  }

  const drawerWidth = computed(() => Math.min(320, viewportWidth.value - 48))

  return { t, route, session, menu, pageTitle, drawerOpen, drawerWidth, ips, refreshing, can, copyIP, refreshPWA, logout }
}
