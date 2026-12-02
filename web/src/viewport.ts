export type LayoutKind = 'desktop' | 'tablet' | 'mobile'

export function currentLayoutKind(): LayoutKind {
  const width = window.innerWidth
  // iPad mini has a 744px portrait viewport. Its landscape viewport can exceed
  // desktop breakpoints; keep touch navigation and targets in either orientation.
  const touch = window.matchMedia('(pointer: coarse)').matches
  const shortSide = Math.min(window.screen.width, window.screen.height)
  if (touch && shortSide >= 600 && width >= 600) return 'tablet'
  if (touch && shortSide < 600 && width < 1024) return 'mobile'
  if (width < 768) return 'mobile'
  if (width < 1024) return 'tablet'
  return 'desktop'
}
