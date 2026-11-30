<script setup lang="ts">
import { NButton, NPopover } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import { Icon } from './icons'

withDefaults(defineProps<{ text?: string }>(), { text: '' })
const { t } = useI18n()
</script>

<template>
  <n-popover trigger="click" placement="bottom" class="hint-popover" style="max-width: min(400px, calc(100vw - 32px))">
    <template #trigger>
      <n-button quaternary circle size="tiny" class="hint-icon" :aria-label="t('common.detail')" :title="t('common.detail')">
        <Icon name="info" :size="17" />
      </n-button>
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
  margin-inline: 2px;
  padding: 0 !important;
  border: 0;
  background: transparent;
  color: var(--lm-text-muted);
  vertical-align: middle;
}
.hint-icon:hover,
.hint-icon:focus-visible {
  background: rgba(32, 165, 58, 0.08);
  color: var(--lm-primary);
}
.hint-content {
  max-width: 376px;
  color: var(--lm-text);
  font-size: 13px;
  line-height: 1.6;
  overflow-wrap: anywhere;
}
.hint-content :deep(p),
.hint-content :deep(ul) {
  margin: 0;
  font-size: inherit;
}
.hint-content :deep(* + *) {
  margin-top: 8px;
}
:global(.mobile-ui .hint-icon) {
  width: 36px;
  min-width: 36px;
  height: 36px;
  min-height: 36px !important;
}
:global(.mobile-ui .hint-content) {
  font-size: 15px;
}
</style>
