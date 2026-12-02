import { computed, onActivated, onBeforeUnmount, ref, watch } from 'vue'
import { get } from '../api/client'
import { useSession } from '../stores/session'

export interface IPMatch { ip: string; list: string; source: string; source_name: string; remark: string; expires_at: number; effective: boolean }
export interface IPStatus { status: 'block' | 'allow' | 'none'; reason: string; firewall_enabled: boolean; matches: IPMatch[] }

export function useIPStatuses(addresses: () => string[]) {
  const session = useSession()
  const enabled = computed(() => !!session.user && (session.user.is_admin || (session.user.perms ?? []).includes('security')))
  const statuses = ref<Record<string, IPStatus>>({})
  const loading = ref(false)
  let sequence = 0
  const current = () => ({ addresses: [...new Set(addresses().filter(ip => !!ip && ip !== '(other)'))], enabled: enabled.value })
  const load = async (value: ReturnType<typeof current>) => {
    const request = ++sequence
    if (!value.enabled || !value.addresses.length) { statuses.value = {}; loading.value = false; return }
    loading.value = true
    try {
      const chunks: string[][] = []
      for (let i = 0; i < value.addresses.length; i += 50) chunks.push(value.addresses.slice(i, i + 50))
      const responses = await Promise.all(chunks.map(ips => get<{ items: Record<string, IPStatus> }>('/security/ip-status?ips=' + encodeURIComponent(ips.join(',')))))
      if (request === sequence) statuses.value = Object.assign({}, ...responses.map(response => response.items))
    } catch {
      if (request === sequence) statuses.value = {}
    } finally {
      if (request === sequence) loading.value = false
    }
  }
  watch(current, load, { immediate: true })
  onActivated(() => { void load(current()) })
  onBeforeUnmount(() => { sequence++ })
  return { statuses, loading, enabled }
}
