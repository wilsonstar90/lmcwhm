import type { Site } from '../api/types'

export interface SiteStopDraft {
  mode: '404' | 'page' | 'custom'
  page: number | null
  ips: string
  html: string
}
export const stopDraft = (site?: Site | null): SiteStopDraft => ({
  mode: site?.stop_mode ?? '404', page: site?.stop_page || null,
  ips: (site?.stop_allow_ips ?? []).join('\n'), html: site?.stop_html ?? '',
})
export const stopInput = (draft: SiteStopDraft) => ({
  stop_mode: draft.mode, stop_page: draft.mode === 'page' ? draft.page ?? 0 : 0,
  stop_allow_ips: [...new Set(draft.ips.split(/[\s,]+/).filter(Boolean))], stop_html: draft.html,
})
export const validStopDraft = (draft: SiteStopDraft) =>
  (draft.mode !== 'page' || !!draft.page) && (draft.mode !== 'custom' || !!draft.html.trim())
