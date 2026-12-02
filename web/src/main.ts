import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import './ui.css'
import { i18n, setLang, storedLang, type Lang } from './i18n'
import { router } from './router'
import { setUnauthorizedHandler } from './api/client'
import { useSession } from './stores/session'
import HintIcon from './components/HintIcon.vue'
import HintLabel from './components/HintLabel.vue'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia).use(i18n).use(router)
app.component('HintIcon', HintIcon)
app.component('HintLabel', HintLabel)

let authRedirecting = false
setUnauthorizedHandler((kind) => {
  const session = useSession(pinia)
  session.user = null
  const current = router.currentRoute.value
  if (current.name === 'login' && kind === 'panel') return
  const redirect = current.name !== 'login' && current.fullPath.startsWith('/') ? current.fullPath : '/'
  if (session.entry) {
    try { sessionStorage.setItem('lmcwhm.auth.return', redirect) } catch { /* private mode */ }
    if (!authRedirecting) {
      authRedirecting = true
      window.location.assign(session.entry)
    }
    return
  }
  if (kind === 'access') {
    if (!authRedirecting) {
      authRedirecting = true
      window.location.assign(`/login?redirect=${encodeURIComponent(redirect)}`)
    }
    return
  }
  router.push({ name: 'login', query: { redirect } }).catch(() => {})
})

function recoverSession() {
  const session = useSession(pinia)
  if (!document.hidden && session.user) session.restore().catch(() => {})
}
document.addEventListener('visibilitychange', recoverSession)
window.addEventListener('pageshow', recoverSession)
window.addEventListener('online', recoverSession)
window.setInterval(recoverSession, 60_000)

async function boot() {
  let lang: Lang = storedLang() ?? 'zh-HK'
  if (!storedLang()) {
    // First visit: follow the panel's configured language.
    try {
      const m = await useSession(pinia).loadMeta()
      lang = m.language as Lang
    } catch {
      /* keep default */
    }
  }
  await setLang(lang)
  await router.isReady()
  app.mount('#app')
  const url = new URL(window.location.href)
  if (url.searchParams.has('_pwa_refresh')) {
    url.searchParams.delete('_pwa_refresh')
    window.history.replaceState(null, '', url)
  }
  const splash = document.getElementById('boot')
  if (splash) {
    splash.classList.add('is-ready')
    window.setTimeout(() => splash.remove(), 250)
  }
  // Installable app (PWA). Browsers refuse service workers on untrusted
  // certificates (the self-signed panel SSL), which is harmless.
  if ('serviceWorker' in navigator && import.meta.env.PROD) {
    const warmShell = () => {
      const urls = performance.getEntriesByType('resource').map((entry) => entry.name).filter((value) => {
        const url = new URL(value)
        return url.origin === location.origin && url.pathname.startsWith('/assets/')
      })
      navigator.serviceWorker.controller?.postMessage({ type: 'CACHE_ASSETS', urls })
    }
    navigator.serviceWorker.register('/sw.js', { updateViaCache: 'none' }).then(async () => {
      await navigator.serviceWorker.ready
      if (navigator.serviceWorker.controller) warmShell()
      else navigator.serviceWorker.addEventListener('controllerchange', warmShell, { once: true })
    }).catch(() => {})
  }
}
boot()
