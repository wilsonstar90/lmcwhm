export {}

declare module 'vue' {
  interface GlobalComponents {
    HintIcon: typeof import('./components/HintIcon.vue')['default']
    HintLabel: typeof import('./components/HintLabel.vue')['default']
  }
}
