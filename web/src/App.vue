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
const syncLayoutClass = () => {
  kind.value = currentLayoutKind()
  document.documentElement.classList.toggle('mobile-ui', kind.value === 'mobile')
  document.documentElement.classList.toggle('tablet-ui', kind.value === 'tablet')
  document.documentElement.classList.toggle('desktop-ui', kind.value === 'desktop')
}
syncLayoutClass()
onMounted(() => window.addEventListener('resize', syncLayoutClass, { passive: true }))
onBeforeUnmount(() => {
  window.removeEventListener('resize', syncLayoutClass)
  document.documentElement.classList.remove('mobile-ui', 'tablet-ui', 'desktop-ui')
})

const overrides = computed<GlobalThemeOverrides>(() => {
  const phone = kind.value === 'mobile'
  const portable = kind.value !== 'desktop'
  const common = {
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang HK", "PingFang TC", "Microsoft JhengHei", sans-serif',
    fontFamilyMono: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace',
    primaryColor: '#20a53a', primaryColorHover: '#36b84d', primaryColorPressed: '#178a2e', primaryColorSuppl: '#36b84d',
    successColor: '#20a53a', successColorHover: '#36b84d', successColorPressed: '#178a2e',
    infoColor: '#3b82f6', warningColor: '#d99016', errorColor: '#d44a5d',
    bodyColor: dark.value ? '#101311' : '#f5f7f6',
    cardColor: dark.value ? '#181c1a' : '#ffffff',
    modalColor: dark.value ? '#1c211e' : '#ffffff',
    popoverColor: dark.value ? '#232925' : '#ffffff',
    tableColor: dark.value ? '#181c1a' : '#ffffff',
    tableHeaderColor: dark.value ? '#202522' : '#f0f3f1',
    inputColor: dark.value ? '#202522' : '#ffffff',
    actionColor: dark.value ? '#181c1a' : '#ffffff',
    hoverColor: dark.value ? 'rgba(255,255,255,0.055)' : 'rgba(20,32,24,0.045)',
    borderColor: dark.value ? '#333b35' : '#d8dfda',
    dividerColor: dark.value ? '#2c332e' : '#e2e7e3',
    textColorBase: dark.value ? '#e8ede9' : '#202522',
    textColor1: dark.value ? '#e8ede9' : '#202522',
    textColor2: dark.value ? '#c6cec8' : '#414a44',
    textColor3: dark.value ? '#9aa69e' : '#68716b',
    borderRadius: '10px', borderRadiusSmall: '7px',
    fontSize: phone ? '16px' : portable ? '16px' : '14px',
    fontSizeMini: phone ? '13px' : '12px', fontSizeTiny: phone ? '14px' : '13px',
    fontSizeSmall: phone ? '14px' : '14px', fontSizeMedium: phone ? '16px' : portable ? '16px' : '14px',
    fontSizeLarge: phone ? '20px' : '18px',
    heightTiny: portable ? '36px' : '28px', heightSmall: portable ? '42px' : '32px',
    heightMedium: portable ? '44px' : '34px', heightLarge: portable ? '48px' : '40px',
  }
  return {
    common,
    Card: {
      borderRadius: '12px',
      fontSizeSmall: common.fontSizeMedium, fontSizeMedium: common.fontSizeMedium,
      titleFontSizeSmall: phone ? '20px' : portable ? '19px' : '16px',
      titleFontSizeMedium: phone ? '22px' : portable ? '21px' : '18px',
      paddingSmall: portable ? '16px' : '16px', paddingMedium: portable ? '20px' : '20px',
    },
    Button: {
      fontSizeTiny: phone ? '14px' : '13px', fontSizeSmall: common.fontSizeSmall, fontSizeMedium: common.fontSizeMedium,
      heightTiny: common.heightTiny, heightSmall: common.heightSmall, heightMedium: common.heightMedium,
    },
    DataTable: {
      fontSizeSmall: phone ? '14px' : '14px', fontSizeMedium: common.fontSizeMedium,
      thPaddingSmall: portable ? '12px 14px' : '10px 12px', tdPaddingSmall: portable ? '12px 14px' : '10px 12px',
    },
    Menu: { fontSize: common.fontSizeMedium, itemHeight: portable ? '48px' : '42px', borderRadius: '8px' },
    Tabs: {
      tabFontSizeSmall: common.fontSizeMedium, tabFontSizeMedium: common.fontSizeMedium,
      tabPaddingSmallLine: portable ? '12px 0' : '10px 0', tabPaddingMediumLine: portable ? '12px 0' : '12px 0',
    },
    Tag: {
      fontSizeSmall: common.fontSizeSmall, fontSizeMedium: common.fontSizeMedium,
      heightSmall: portable ? '28px' : '24px', heightMedium: portable ? '32px' : '28px',
    },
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
