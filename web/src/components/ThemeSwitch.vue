<script setup lang="ts">
import { computed, h } from 'vue'
import { useI18n } from 'vue-i18n'
import { NButton, NPopselect, NRadioGroup, NRadioButton } from 'naive-ui'
import { setTheme, themeMode, type ThemeMode } from '../theme'
import { Icon, type IconName } from './icons'

const props = defineProps<{ inline?: boolean }>()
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
  <n-radio-group v-if="props.inline" :value="themeMode" class="theme-options" :aria-label="t('theme.title')" @update:value="(m: ThemeMode) => setTheme(m)">
    <n-radio-button v-for="mode in (['auto', 'light', 'dark'] as const)" :key="mode" :value="mode"><Icon :name="icons[mode]" :size="17" />{{ t('theme.' + mode) }}</n-radio-button>
  </n-radio-group>
  <n-popselect v-else :value="themeMode" :options="options" trigger="click" @update:value="(m: ThemeMode) => setTheme(m)">
    <n-button size="small" quaternary :title="t('theme.title')"><template #icon><Icon :name="icons[themeMode]" /></template>{{ t(`theme.${themeMode}`) }}</n-button>
  </n-popselect>
</template>

<style scoped>
.option {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.theme-options { display: flex; width: 100%; }
.theme-options :deep(.n-radio-button) { flex: 1; min-height: 44px; text-align: center; }
.theme-options :deep(.n-radio__label) { display: flex; align-items: center; justify-content: center; gap: 6px; }
</style>
