<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  NConfigProvider, NMessageProvider, NDialogProvider, NGlobalStyle, darkTheme,
  zhCN, zhTW, enUS, jaJP, dateZhCN, dateZhTW, dateEnUS, dateJaJP,
  type GlobalThemeOverrides,
} from 'naive-ui'
import { useDark } from './theme'
import { currentLayoutKind } from './viewport'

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

const kind = ref(currentLayoutKind())
const syncMobileClass = () => {
  kind.value = currentLayoutKind()
  document.documentElement.classList.toggle('mobile-ui', kind.value === 'mobile')
  document.documentElement.classList.toggle('tablet-ui', kind.value === 'tablet')
  document.documentElement.classList.toggle('desktop-ui', kind.value === 'desktop')
}
syncMobileClass()
onMounted(() => window.addEventListener('resize', syncMobileClass, { passive: true }))
onBeforeUnmount(() => {
  window.removeEventListener('resize', syncMobileClass)
  document.documentElement.classList.remove('mobile-ui', 'tablet-ui', 'desktop-ui')
})

const overrides = computed<GlobalThemeOverrides>(() => {
  const common = { primaryColor: '#20a53a', primaryColorHover: '#36b84d', primaryColorPressed: '#178a2e', primaryColorSuppl: '#36b84d' }
  if (kind.value === 'desktop') return { common }
  const phone = kind.value === 'mobile'
  return {
    common: {
      ...common,
      fontSize: phone ? '17px' : '16px', fontSizeMini: phone ? '14px' : '13px', fontSizeTiny: phone ? '15px' : '14px',
      fontSizeSmall: phone ? '15px' : '14px', fontSizeMedium: phone ? '17px' : '16px', fontSizeLarge: phone ? '20px' : '18px',
      heightTiny: '32px', heightSmall: '44px', heightMedium: '42px', heightLarge: '48px',
    },
    Card: { fontSizeSmall: phone ? '17px' : '16px', fontSizeMedium: phone ? '17px' : '16px', titleFontSizeSmall: phone ? '22px' : '20px', titleFontSizeMedium: phone ? '24px' : '22px', paddingSmall: '18px', paddingMedium: '20px' },
    Button: { fontSizeTiny: phone ? '15px' : '14px', fontSizeSmall: phone ? '16px' : '14px', fontSizeMedium: phone ? '17px' : '16px', heightTiny: '36px', heightSmall: '44px', heightMedium: '44px' },
    DataTable: { fontSizeSmall: phone ? '15px' : '14px', fontSizeMedium: phone ? '17px' : '16px', thPaddingSmall: '12px 14px', tdPaddingSmall: '12px 14px' },
    Menu: { fontSize: phone ? '17px' : '16px', itemHeight: '48px' },
    Tabs: { tabFontSizeSmall: phone ? '17px' : '16px', tabFontSizeMedium: phone ? '17px' : '16px', tabPaddingSmallLine: '12px 0', tabPaddingMediumLine: '12px 0' },
    Tag: { fontSizeSmall: phone ? '15px' : '14px', fontSizeMedium: phone ? '16px' : '15px', heightSmall: '28px', heightMedium: '32px' },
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
}
*,
*::before,
*::after {
  box-sizing: border-box;
}
html:is(.mobile-ui, .tablet-ui) body {
  -webkit-text-size-adjust: 100%;
}
html:is(.mobile-ui, .tablet-ui) .n-tabs {
  max-width: 100%;
}
html:is(.mobile-ui, .tablet-ui) .n-tabs:not(.n-tabs--left) .n-tabs-nav {
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: thin;
}
html:is(.mobile-ui, .tablet-ui) .n-tabs:not(.n-tabs--left) .n-tab {
  flex-shrink: 0;
  white-space: nowrap;
}
html:is(.mobile-ui, .tablet-ui) .n-modal .n-card {
  max-width: calc(100vw - 24px);
}
html:is(.mobile-ui, .tablet-ui) .n-data-table-wrapper,
html:is(.mobile-ui, .tablet-ui) .n-space {
  min-width: 0;
  max-width: 100%;
}
html:is(.mobile-ui, .tablet-ui) img,
html:is(.mobile-ui, .tablet-ui) video {
  max-width: 100%;
  height: auto;
}
</style>
