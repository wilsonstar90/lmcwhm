<script setup lang="ts">
import { NButton } from 'naive-ui'
import { useI18n } from 'vue-i18n'

withDefaults(defineProps<{ modelValue: string | number; presets: { value: string | number; label: string }[]; customValue?: string }>(), { customValue: 'custom' })
const emit = defineEmits<{ 'update:modelValue': [value: string | number] }>()
const { t } = useI18n()
</script>

<template>
  <div class="date-period-picker">
    <div class="period-presets" role="group" :aria-label="t('common.date_period')">
      <n-button v-for="preset in presets" :key="preset.value" size="small" :type="modelValue === preset.value ? 'primary' : 'default'" :aria-pressed="modelValue === preset.value" @click="emit('update:modelValue', preset.value)">{{ preset.label }}</n-button>
      <n-button size="small" :type="modelValue === customValue ? 'primary' : 'default'" :aria-pressed="modelValue === customValue" @click="emit('update:modelValue', customValue)">{{ t('common.custom_date') }}</n-button>
    </div>
    <div v-if="modelValue === customValue" class="period-custom"><slot /></div>
  </div>
</template>

<style scoped>
.date-period-picker { display: flex; flex-direction: column; gap: 8px; min-width: 0; max-width: 100%; }
.period-presets { display: flex; flex-wrap: wrap; gap: 4px; }
.period-presets :deep(.n-button) { min-height: 36px; }
.period-custom { min-width: 0; max-width: 100%; }
.period-custom :deep(.n-date-picker) { width: min(320px, 100%); max-width: 100%; }
@media (pointer: coarse) { .period-presets :deep(.n-button) { min-height: 44px; } }
</style>
