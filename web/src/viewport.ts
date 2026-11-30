export type LayoutKind = 'desktop' | 'tablet' | 'mobile'

const standalone = window.matchMedia('(display-mode: standalone)').matches || (navigator as Navigator & { standalone?: boolean }).standalone === true

export function currentLayoutKind(): LayoutKind {
  const width = standalone ? Math.min(window.innerWidth, window.screen.width) : window.innerWidth
  if (width < 768) return 'mobile'
  if (width < 1024) return 'tablet'
  return 'desktop'
}
