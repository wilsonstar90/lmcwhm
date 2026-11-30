<script setup lang="ts">
import { NButton, NPopover } from 'naive-ui'
import { useI18n } from 'vue-i18n'

withDefaults(defineProps<{ text?: string }>(), { text: '' })
const { t } = useI18n()
</script>

<template>
  <n-popover trigger="click" placement="bottom" class="hint-popover" style="max-width: min(440px, calc(100vw - 32px))">
    <template #trigger>
      <n-button quaternary circle size="tiny" class="hint-icon" :aria-label="t('common.detail')" :title="t('common.detail')">!</n-button>
    </template>
    <div class="hint-content"><slot>{{ text }}</slot></div>
  </n-popover>
</template>

<style scoped>
.hint-icon {
  width: 28px;
  min-width: 28px;
  height: 28px;
  min-height: 28px !important;
  padding: 0 !important;
  border: 1px solid rgba(128, 128, 128, 0.45);
  background: rgba(128, 128, 128, 0.12);
  font-size: 16px !important;
  font-weight: 700;
  vertical-align: middle;
}
.hint-content {
  max-width: 420px;
  font-size: 14px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}
.hint-content :deep(p),
.hint-content :deep(ul) {
  margin: 0;
  font-size: inherit;
}
  :global(.mobile-ui .hint-content) {
    font-size: 16px;
  }
  :global(.mobile-ui .hint-icon) {
    width: 44px;
    min-width: 44px;
    height: 44px;
    min-height: 44px !important;
  }
</style>
