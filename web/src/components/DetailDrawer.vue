<script setup lang="ts">
import { NDescriptions, NDescriptionsItem, NDrawer, NDrawerContent, NSpace } from 'naive-ui'
import { ref, onBeforeUnmount, type VNodeChild } from 'vue'

// The details of one row (an IP, a list, an alert, a finding…), opened by
// clicking it. Values may be text or rendered nodes; actions go in the footer.
export interface DetailRow { label: string; value: string | number | (() => VNodeChild) | null | undefined; mono?: boolean }

defineProps<{ show: boolean; title: string; rows: DetailRow[]; width?: number }>()
const emit = defineEmits<{ close: [] }>()
const narrowQuery = window.matchMedia('(max-width: 560px)')
const narrow = ref(narrowQuery.matches)
const resize = (event: MediaQueryListEvent) => { narrow.value = event.matches }
narrowQuery.addEventListener('change', resize)
onBeforeUnmount(() => narrowQuery.removeEventListener('change', resize))
</script>

<template>
  <n-drawer :aria-label="title" :show="show" :width="width ?? 520" placement="right" style="max-width: 100vw" @update:show="(v: boolean) => !v && emit('close')">
    <n-drawer-content :title="title" closable class="detail-drawer" :native-scrollbar="false">
      <div class="detail-content" tabindex="0">
      <n-descriptions :column="1" :label-placement="narrow ? 'top' : 'left'" bordered size="small" :label-style="narrow ? undefined : 'width: 120px'">
        <n-descriptions-item v-for="r in rows" :key="r.label" :label="r.label">
          <component :is="r.value" v-if="typeof r.value === 'function'" />
          <span v-else class="detail-value" :class="{ mono: r.mono }">{{ r.value === '' || r.value == null ? '—' : r.value }}</span>
        </n-descriptions-item>
      </n-descriptions>
      <slot />
      </div>
      <template v-if="$slots.actions" #footer>
        <n-space justify="end" class="detail-actions"><slot name="actions" /></n-space>
      </template>
    </n-drawer-content>
  </n-drawer>
</template>

<style scoped>
.detail-value { overflow-wrap: anywhere; white-space: pre-wrap; }
.mono { font-family: var(--lm-font-mono); font-size: 13px; line-height: 1.6; }
:deep(.n-descriptions-table) { table-layout: fixed; }
:deep(.n-descriptions-table-content), :deep(.n-descriptions-table-header) { overflow-wrap: anywhere; }
@media (max-width: 560px) { .mono { font-size: 14px; } .detail-actions { width: 100%; } }
</style>
