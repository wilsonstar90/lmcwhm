<script setup lang="ts">
import { computed, h } from 'vue'
import { useI18n } from 'vue-i18n'
import { NButton, NPopselect } from 'naive-ui'
import { setTheme, themeMode, type ThemeMode } from '../theme'
import { Icon, type IconName } from './icons'

const { t } = useI18n()
const icons: Record<ThemeMode, IconName> = { auto: 'monitor', light: 'sun', dark: 'moon' }
const options = computed(() =>
  (['auto', 'light', 'dark'] as const).map((m) => ({
    value: m,
    label: () => h('span', { class: 'option' }, [h(Icon, { name: icons[m], size: 16 }), h('span', t(`theme.${m}`))]),
  })),
)
</script>

<template>
  <n-popselect :value="themeMode" :options="options" trigger="click" @update:value="(m: ThemeMode) => setTheme(m)">
    <n-button size="small" quaternary :title="t('theme.title')"><template #icon><Icon :name="icons[themeMode]" /></template>{{ t(`theme.${themeMode}`) }}</n-button>
  </n-popselect>
</template>

<style scoped>
.option {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
</style>
