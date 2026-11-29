<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  NConfigProvider, NMessageProvider, NDialogProvider, NGlobalStyle, darkTheme,
  zhCN, zhTW, enUS, jaJP, dateZhCN, dateZhTW, dateEnUS, dateJaJP,
  type GlobalThemeOverrides,
} from 'naive-ui'
import { useDark } from './theme'

const { locale } = useI18n()
const dark = useDark()
const theme = computed(() => (dark.value ? darkTheme : null))

const naive = computed(() => {
  switch (locale.value) {
    case 'zh-CN': return [zhCN, dateZhCN] as const
    case 'zh-HK':
    case 'zh-TW': return [zhTW, dateZhTW] as const
    case 'ja': return [jaJP, dateJaJP] as const
    default: return [enUS, dateEnUS] as const
  }
})

const mobileQuery = window.matchMedia('(max-width: 767px)')
const mobile = ref(mobileQuery.matches)
const syncMobileClass = () => {
  mobile.value = mobileQuery.matches
  document.documentElement.classList.toggle('mobile-ui', mobile.value)
}
syncMobileClass()
onMounted(() => mobileQuery.addEventListener('change', syncMobileClass))
onBeforeUnmount(() => {
  mobileQuery.removeEventListener('change', syncMobileClass)
  document.documentElement.classList.remove('mobile-ui')
})

const overrides = computed<GlobalThemeOverrides>(() => {
  const common = { primaryColor: '#20a53a', primaryColorHover: '#36b84d', primaryColorPressed: '#178a2e', primaryColorSuppl: '#36b84d' }
  if (!mobile.value) return { common }
  return {
    common: {
      ...common,
      fontSize: '16px', fontSizeMini: '13px', fontSizeTiny: '14px', fontSizeSmall: '14px', fontSizeMedium: '16px', fontSizeLarge: '18px',
      heightTiny: '32px', heightSmall: '44px', heightMedium: '42px', heightLarge: '48px',
    },
    Card: { fontSizeSmall: '16px', fontSizeMedium: '16px', titleFontSizeSmall: '20px', titleFontSizeMedium: '22px', paddingSmall: '18px', paddingMedium: '20px' },
    Button: { fontSizeTiny: '14px', fontSizeSmall: '14px', fontSizeMedium: '16px', heightTiny: '36px', heightSmall: '44px', heightMedium: '44px' },
    DataTable: { fontSizeSmall: '14px', fontSizeMedium: '16px', thPaddingSmall: '12px 14px', tdPaddingSmall: '12px 14px' },
    Menu: { fontSize: '16px', itemHeight: '48px' },
    Tabs: { tabFontSizeSmall: '16px', tabFontSizeMedium: '16px', tabPaddingSmallLine: '12px 0', tabPaddingMediumLine: '12px 0' },
    Tag: { fontSizeSmall: '14px', fontSizeMedium: '15px', heightSmall: '28px', heightMedium: '32px' },
  }
})
</script>

<template>
  <n-config-provider :theme="theme" :theme-overrides="overrides" :locale="naive[0]" :date-locale="naive[1]">
    <n-global-style />
    <n-message-provider>
      <n-dialog-provider>
        <router-view />
      </n-dialog-provider>
    </n-message-provider>
  </n-config-provider>
</template>


<style>
html,
body,
#app {
  width: 100%;
  min-height: 100%;
  margin: 0;
  overflow-x: hidden;
}
*,
*::before,
*::after {
  box-sizing: border-box;
}
html.mobile-ui body {
  -webkit-text-size-adjust: 100%;
}
html.mobile-ui .n-tabs {
  max-width: 100%;
}
html.mobile-ui .n-tabs:not(.n-tabs--left) .n-tabs-nav {
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: thin;
}
html.mobile-ui .n-tabs:not(.n-tabs--left) .n-tab {
  flex-shrink: 0;
  white-space: nowrap;
}
html.mobile-ui .n-modal .n-card {
  max-width: calc(100vw - 24px);
}
</style>
