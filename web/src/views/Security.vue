<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { NButton } from 'naive-ui'
import { Icon, type IconName } from '../components/icons'
import { get } from '../api/client'
import { datetime } from '../format'
import SecTraffic from '../components/SecTraffic.vue'
import SecFirewall from '../components/SecFirewall.vue'
import SecIPs from '../components/SecIPs.vue'
import SecLists from '../components/SecLists.vue'
import SecCustomRules from '../components/SecCustomRules.vue'
import SecCloud from '../components/SecCloud.vue'
import SecWAF from '../components/SecWAF.vue'
import SecProtect from '../components/SecProtect.vue'
import SecCrowdSec from '../components/SecCrowdSec.vue'
import SecBlockLog from '../components/SecBlockLog.vue'
import SecScan from '../components/SecScan.vue'
import SecMalware from '../components/SecMalware.vue'
import SecTamper from '../components/SecTamper.vue'

// Keep status cards on the overview and show one group of security tools at a time.
interface Overview {
  firewall: { available: boolean; enabled: boolean; policy: string; rules: number; pending: boolean }
  ips: { block: number; allow: number; bans: number; patterns: number }
  lists: { trusted: number; blocking: number; enabled: number }
  cloud: { linode: boolean; cf: boolean; syncing: boolean; last_sync: number; errors: number }
  waf: { enabled: boolean; blocked: number }
  crowdsec: { installed: boolean; state: string; bans: number }
  scan: { score: number; at: number }
  malware: { at: number; state: string; findings: number; files: number }
  tamper: { rules: number; enabled: number; events: number }
}

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const sections = ['overview', 'firewall', 'ips', 'lists', 'custom', 'cloud', 'protect', 'events', 'waf', 'crowdsec', 'scan', 'malware', 'tamper'] as const
type Section = (typeof sections)[number]
const groups: { key: string; items: Section[] }[] = [
  { key: 'overview', items: ['overview'] },
  { key: 'network', items: ['firewall', 'ips', 'lists', 'custom', 'cloud'] },
  { key: 'intrusion', items: ['protect', 'events', 'waf', 'crowdsec'] },
  { key: 'checks', items: ['scan', 'malware', 'tamper'] },
]
// ?tab=rules (before the WAF page had tabs) opens the WAF's dedicated rules.
if (route.query.tab === 'rules') router.replace({ query: { ...route.query, tab: 'waf', sub: 'rules' } })
// The block log was a WAF tab before it got its own page.
if (route.query.tab === 'waf' && route.query.sub === 'events') router.replace({ query: { tab: 'events' } })
const fromRoute = () => {
  const q = route.query.tab === 'rules' ? 'waf' : route.query.tab === 'waf' && route.query.sub === 'events' ? 'events' : route.query.tab
  return sections.includes(q as Section) ? (q as Section) : 'overview'
}
const tab = ref<Section>(fromRoute())
watch(tab, (v) => {
  if (route.query.tab !== v) router.replace({ query: { tab: v } })
})
// Links between sections change the query.
watch(() => route.query.tab, () => (tab.value = fromRoute()))

const o = ref<Overview | null>(null)
async function loadOverview() {
  try {
    o.value = await get<Overview>('/security/overview')
  } catch {
    o.value = null
  }
}
onMounted(loadOverview)
watch(tab, loadOverview)

type Tone = 'ok' | 'warn' | 'bad' | 'off'
interface Tile { key: Section; tone: Tone; status: string; value: string; sub: string }
const n = (x: number) => x.toLocaleString()
const tiles = computed<Tile[]>(() => {
  const v = o.value
  if (!v) return []
  const on = t('sec.on'), off = t('sec.off')
  const ago = (at: number) => (at ? datetime(at, locale.value) : t('sec.never'))
  return [
    {
      key: 'firewall', tone: !v.firewall.available ? 'bad' : v.firewall.pending ? 'warn' : v.firewall.enabled ? 'ok' : 'off',
      status: v.firewall.enabled ? on : off, value: v.firewall.enabled ? t(`sec.policy.${v.firewall.policy}`) : '—', sub: t('sec.ov.rules', { n: v.firewall.rules }),
    },
    { key: 'ips', tone: 'ok', status: t('sec.ov.manual'), value: n(v.ips.block), sub: t('sec.ov.ips', { allow: n(v.ips.allow), patterns: n(v.ips.patterns) }) },
    {
      key: 'lists', tone: v.lists.enabled ? 'ok' : 'off', status: v.lists.enabled ? t('sec.ov.lists_on', { n: v.lists.enabled }) : off,
      value: n(v.lists.blocking), sub: t('sec.ov.trusted', { n: n(v.lists.trusted) }),
    },
    {
      key: 'cloud', tone: v.cloud.errors ? 'bad' : v.cloud.syncing ? 'ok' : 'off', status: v.cloud.syncing ? on : off,
      value: [v.cloud.linode && 'Linode', v.cloud.cf && 'Cloudflare'].filter(Boolean).join(' · ') || '—', sub: t('sec.ov.synced', { at: ago(v.cloud.last_sync) }),
    },
    { key: 'waf', tone: v.waf.enabled ? 'ok' : 'off', status: v.waf.enabled ? on : off, value: n(v.waf.blocked), sub: t('sec.ov.blocked_24h') },
    {
      key: 'crowdsec', tone: !v.crowdsec.installed ? 'off' : v.crowdsec.state === 'running' ? 'ok' : 'bad',
      status: v.crowdsec.installed ? v.crowdsec.state || '—' : t('sec.not_installed'), value: v.crowdsec.installed ? n(v.crowdsec.bans) : '—', sub: t('sec.ov.bans'),
    },
    {
      key: 'scan', tone: !v.scan.at ? 'off' : v.scan.score >= 80 ? 'ok' : v.scan.score >= 60 ? 'warn' : 'bad',
      status: v.scan.at ? t('sec.ov.score') : t('sec.never'), value: v.scan.at ? String(v.scan.score) : '—', sub: ago(v.scan.at),
    },
    {
      key: 'malware', tone: !v.malware.at ? 'off' : v.malware.findings ? 'bad' : 'ok',
      status: v.malware.at ? t('sec.ov.suspicious') : t('sec.never'), value: v.malware.at ? n(v.malware.findings) : '—', sub: ago(v.malware.at),
    },
    {
      key: 'tamper', tone: v.tamper.enabled ? (v.tamper.events ? 'warn' : 'ok') : 'off', status: v.tamper.enabled ? on : off,
      value: n(v.tamper.enabled), sub: t('sec.ov.tamper', { n: v.tamper.events }),
    },
  ]
})

const activeGroup = computed(() => groups.find((group) => group.items.includes(tab.value)) ?? groups[0])
const groupIcons: Record<string, IconName> = { overview: 'grid', network: 'globe', intrusion: 'shield', checks: 'check' }
const showAllStatus = ref(false)
const overviewTiles = computed(() => showAllStatus.value ? tiles.value : tiles.value.filter((tile) => ['firewall', 'waf', 'scan', 'malware'].includes(tile.key) || tile.tone === 'bad' || tile.tone === 'warn'))
const comps = { overview: SecTraffic, firewall: SecFirewall, ips: SecIPs, lists: SecLists, custom: SecCustomRules, cloud: SecCloud, protect: SecProtect, events: SecBlockLog, waf: SecWAF, crowdsec: SecCrowdSec, scan: SecScan, malware: SecMalware, tamper: SecTamper }
</script>

<template>
  <div class="security-page">
    <nav class="security-categories" :aria-label="t('common.navigation')">
      <button v-for="group in groups" :key="group.key" type="button" :class="{ active: activeGroup.key === group.key }" :aria-current="activeGroup.key === group.key ? 'page' : undefined" @click="tab = group.items[0]">
        <Icon :name="groupIcons[group.key]" :size="18" />{{ t('sec.groups.' + group.key) }}
      </button>
    </nav>
    <nav v-if="activeGroup.key !== 'overview'" class="security-sections" :aria-label="t('sec.groups.' + activeGroup.key)">
      <button v-for="section in activeGroup.items" :key="section" type="button" :aria-current="tab === section ? 'page' : undefined" @click="tab = section">{{ t('sec.s.' + section + '.title') }}</button>
    </nav>
    <section v-if="tab === 'overview' && tiles.length" class="security-status">
      <div class="security-status-heading"><h2>{{ t('sec.status_title') }}</h2><n-button quaternary size="small" @click="showAllStatus = !showAllStatus">{{ t(showAllStatus ? 'sec.show_less_status' : 'sec.show_all_status') }}</n-button></div>
      <div class="security-tiles">
        <button v-for="tile in overviewTiles" :key="tile.key" type="button" class="security-tile" :class="tile.tone" @click="tab = tile.key">
          <span class="security-tile-name">{{ t('sec.s.' + tile.key + '.title') }}<Icon name="arrow-right" :size="16" /></span>
          <strong :title="tile.value">{{ tile.value }}</strong>
          <span class="security-tile-state"><i />{{ tile.status }}</span>
          <span class="security-tile-caption">{{ tile.sub }}</span>
        </button>
      </div>
    </section>
    <section class="security-content" :aria-labelledby="'security-section-' + tab">
      <header class="security-content-heading"><h2 :id="'security-section-' + tab">{{ t('sec.s.' + tab + '.title') }}</h2><HintIcon :text="t('sec.s.' + tab + '.desc')" /></header>
      <KeepAlive><component :is="comps[tab]" :key="tab" @changed="loadOverview" /></KeepAlive>
    </section>
  </div>
</template>

<style scoped>
.security-page { display: flex; flex-direction: column; gap: 20px; min-width: 0; }
.security-categories { display: flex; flex: none; gap: 4px; max-width: 100%; overflow-x: auto; padding: 4px; border: 1px solid var(--lm-border); border-radius: 10px; background: var(--lm-surface-subtle); scrollbar-width: thin; }
.security-categories button { display: flex; align-items: center; justify-content: center; gap: 8px; flex: 1 0 auto; min-height: 44px; padding: 8px 16px; border: 1px solid transparent; border-radius: 7px; background: transparent; color: var(--lm-text-muted); font: inherit; font-size: 14px; font-weight: 500; white-space: nowrap; }
.security-categories button.active { background: var(--lm-surface); color: var(--lm-primary); border-color: var(--lm-border); box-shadow: 0 1px 3px #00000008; }
.security-sections { display: flex; gap: 8px; max-width: 100%; overflow-x: auto; border-bottom: 1px solid var(--lm-border); scrollbar-width: thin; }
.security-sections button { flex: none; min-height: 44px; padding: 8px 12px; border: 0; border-bottom: 2px solid transparent; background: transparent; color: var(--lm-text-muted); font: inherit; font-size: 14px; white-space: nowrap; }
.security-sections button[aria-current='page'] { border-bottom-color: var(--lm-primary); color: var(--lm-primary); font-weight: 600; }
.security-status-heading, .security-content-heading { display: flex; align-items: center; gap: 8px; min-width: 0; margin-bottom: 12px; }
.security-status-heading { justify-content: space-between; }
.security-status-heading h2, .security-content-heading h2 { margin: 0; font-size: 18px; font-weight: 600; line-height: 1.4; }
.security-status-heading h2 { font-size: 15px; color: var(--lm-text-muted); }
.security-tiles { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
.security-tile { --tone: var(--lm-text-muted); display: flex; flex-direction: column; align-items: stretch; gap: 6px; min-width: 0; min-height: 142px; padding: 16px; border: 1px solid var(--lm-border); border-radius: 10px; background: var(--lm-surface); color: var(--lm-text); text-align: left; font: inherit; }
.security-tile:hover { border-color: var(--lm-border-strong); }
.security-tile.ok { --tone: var(--lm-primary); }
.security-tile.warn { --tone: #b45309; }
.security-tile.bad { --tone: #be123c; }
.security-tile-name { display: flex; align-items: center; justify-content: space-between; gap: 6px; font-size: 13px; font-weight: 600; overflow-wrap: anywhere; }
.security-tile strong { overflow: hidden; font-size: 25px; line-height: 1.3; text-overflow: ellipsis; white-space: nowrap; }
.security-tile-state { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--lm-text-muted); }
.security-tile-state i { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--tone); }
.security-tile-caption { color: var(--lm-text-muted); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.security-content { min-width: 0; }
@container (max-width: 900px) { .security-tiles { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 767px) {
  .security-page { gap: 16px; }
  .security-tiles { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
  .security-tile { padding: 12px; }
  .security-categories button { gap: 6px; padding-inline: 10px; }
  .security-status-heading { gap: 4px; }
}
</style>
