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

const mobileQuery = window.matchMedia('(max-width: 900px)')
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
      fontSize: '17px', fontSizeMini: '14px', fontSizeTiny: '15px', fontSizeSmall: '16px', fontSizeMedium: '17px', fontSizeLarge: '19px',
      heightTiny: '36px', heightSmall: '44px', heightMedium: '46px', heightLarge: '50px',
    },
    Card: { fontSizeSmall: '17px', fontSizeMedium: '17px', titleFontSizeSmall: '20px', titleFontSizeMedium: '22px', paddingSmall: '18px', paddingMedium: '20px' },
    Button: { fontSizeTiny: '15px', fontSizeSmall: '16px', fontSizeMedium: '17px', heightTiny: '36px', heightSmall: '44px', heightMedium: '46px' },
    DataTable: { fontSizeSmall: '16px', fontSizeMedium: '17px', thPaddingSmall: '12px 14px', tdPaddingSmall: '12px 14px' },
    Menu: { fontSize: '17px', itemHeight: '48px' },
    Tabs: { tabFontSizeSmall: '17px', tabFontSizeMedium: '17px', tabPaddingSmallLine: '12px 0', tabPaddingMediumLine: '12px 0' },
    Tag: { fontSizeSmall: '15px', fontSizeMedium: '16px', heightSmall: '28px', heightMedium: '32px' },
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
html.mobile-ui,
html.mobile-ui body {
  font-size: 17px !important;
  -webkit-text-size-adjust: 100%;
}
html.mobile-ui .n-card,
html.mobile-ui .n-alert,
html.mobile-ui .n-descriptions,
html.mobile-ui .n-descriptions-item,
html.mobile-ui .n-descriptions-item-content,
html.mobile-ui .n-descriptions-item-label,
html.mobile-ui .n-form-item,
html.mobile-ui .n-drawer,
html.mobile-ui .n-popover,
html.mobile-ui .n-dialog,
html.mobile-ui .n-message,
html.mobile-ui .n-collapse,
html.mobile-ui .n-radio,
html.mobile-ui .n-checkbox,
html.mobile-ui .n-modal .n-card {
  font-size: 17px !important;
}
html.mobile-ui .n-card-header__main {
  font-size: 20px !important;
  line-height: 1.4;
}
html.mobile-ui .n-card__content,
html.mobile-ui .n-alert__content,
html.mobile-ui p,
html.mobile-ui li {
  line-height: 1.55;
}
html.mobile-ui .n-button {
  min-height: 44px !important;
  font-size: 17px !important;
}
html.mobile-ui .n-data-table,
html.mobile-ui .n-data-table-th,
html.mobile-ui .n-data-table-td,
html.mobile-ui .n-pagination,
html.mobile-ui .n-empty {
  font-size: 16px !important;
}
html.mobile-ui .n-form-item-label,
html.mobile-ui .n-tabs .n-tab,
html.mobile-ui .n-menu .n-menu-item-content {
  font-size: 17px !important;
}
html.mobile-ui .n-tag {
  font-size: 15px !important;
}
html.mobile-ui .n-input,
html.mobile-ui .n-input-number,
html.mobile-ui .n-base-selection {
  min-height: 46px !important;
}
html.mobile-ui input,
html.mobile-ui textarea,
html.mobile-ui .n-base-selection-label {
  font-size: 17px !important;
}
html.mobile-ui .n-base-selection-option,
html.mobile-ui .n-dropdown-option {
  min-height: 44px;
  font-size: 17px !important;
}
html.mobile-ui .n-radio,
html.mobile-ui .n-checkbox {
  min-height: 44px;
}
html.mobile-ui .n-collapse-item__header {
  min-height: 48px;
}
html.mobile-ui small {
  font-size: 15px;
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
