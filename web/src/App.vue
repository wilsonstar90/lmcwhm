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
    primaryColor: dark.value ? '#4ade80' : '#15803d', primaryColorHover: dark.value ? '#86efac' : '#166534', primaryColorPressed: dark.value ? '#22c55e' : '#14532d', primaryColorSuppl: dark.value ? '#86efac' : '#166534',
    successColor: dark.value ? '#4ade80' : '#15803d', successColorHover: dark.value ? '#86efac' : '#166534', successColorPressed: dark.value ? '#22c55e' : '#14532d',
    infoColor: '#3b82f6', warningColor: '#d99016', errorColor: '#d44a5d',
    bodyColor: dark.value ? '#020617' : '#f8fafc',
    cardColor: dark.value ? '#0f172a' : '#ffffff',
    modalColor: dark.value ? '#0f172a' : '#ffffff',
    popoverColor: dark.value ? '#1e293b' : '#ffffff',
    tableColor: dark.value ? '#0f172a' : '#ffffff',
    tableHeaderColor: dark.value ? '#1e293b' : '#f1f5f9',
    inputColor: dark.value ? '#1e293b' : '#ffffff',
    actionColor: dark.value ? '#0f172a' : '#ffffff',
    hoverColor: dark.value ? 'rgba(255,255,255,0.055)' : 'rgba(20,32,24,0.045)',
    borderColor: dark.value ? '#334155' : '#cbd5e1',
    dividerColor: dark.value ? '#1e293b' : '#e2e8f0',
    textColorBase: dark.value ? '#f8fafc' : '#1e293b',
    textColor1: dark.value ? '#f8fafc' : '#1e293b',
    textColor2: dark.value ? '#cbd5e1' : '#334155',
    textColor3: dark.value ? '#94a3b8' : '#475569',
    borderRadius: '10px', borderRadiusSmall: '7px',
    fontSize: phone ? '16px' : portable ? '16px' : '14px',
    fontSizeMini: phone ? '13px' : '12px', fontSizeTiny: phone ? '14px' : '13px',
    fontSizeSmall: phone ? '14px' : '14px', fontSizeMedium: phone ? '16px' : portable ? '16px' : '14px',
    fontSizeLarge: phone ? '20px' : '18px',
    heightTiny: portable ? '36px' : '28px', heightSmall: portable ? '42px' : '32px',
    heightMedium: portable ? '44px' : '34px', heightLarge: portable ? '48px' : '40px',
  }
  // Input sizes are independent of button/tag sizes on touch layouts.
  const inputSizes = {
    fontSizeTiny: portable ? '16px' : common.fontSizeTiny,
    fontSizeSmall: portable ? '16px' : common.fontSizeSmall,
    fontSizeMedium: common.fontSizeMedium,
    fontSizeLarge: common.fontSizeLarge,
  }
  return {
    common,
    Input: inputSizes,
    InternalSelection: inputSizes,
    Dialog: { closeSize: '44px', closeMargin: '12px 12px 0 0', closeMarginIconTop: '12px 12px 0 0' },
    Card: {
      borderRadius: '12px',
      fontSizeSmall: common.fontSizeMedium, fontSizeMedium: common.fontSizeMedium,
      titleFontSizeSmall: phone ? '20px' : portable ? '19px' : '16px',
      titleFontSizeMedium: phone ? '22px' : portable ? '21px' : '18px',
      paddingSmall: portable ? '16px' : '16px', paddingMedium: portable ? '20px' : '20px',
    },
    Button: {
      textColorPrimary: dark.value ? '#052e16' : '#ffffff',
      textColorHoverPrimary: dark.value ? '#052e16' : '#ffffff',
      textColorPressedPrimary: dark.value ? '#052e16' : '#ffffff',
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
