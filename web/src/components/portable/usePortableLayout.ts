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
  const viewportDiagnostic = ref('')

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
      /* Reload even when Cache Storage or service workers are unavailable. */
    }
    const url = new URL(window.location.href)
    url.searchParams.set('_pwa_refresh', Date.now().toString())
    window.setTimeout(() => window.location.replace(url), 200)
  }

  async function logout() {
    await session.logout()
    router.push({ name: 'login' })
  }

  const drawerWidth = computed(() => Math.min(320, viewportWidth.value - 48))

  return { t, route, session, menu, pageTitle, drawerOpen, drawerWidth, ips, viewportDiagnostic, copyIP, refreshPWA, logout }
}
