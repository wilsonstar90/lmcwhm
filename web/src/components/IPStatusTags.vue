<script setup lang="ts">
import { computed, ref } from 'vue'
import { NPopover, NTag } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import { datetime } from '../format'
import type { IPStatus } from '../composables/useIPStatuses'

const props = defineProps<{ status?: IPStatus; loading?: boolean }>()
const { t, te, locale } = useI18n()
const showMore = ref(false)
const sources = computed(() => {
  const seen = new Set<string>()
  return [...(props.status?.matches ?? [])].sort((a, b) => Number(b.effective) - Number(a.effective)).filter(match => {
    const key = match.list + ':' + match.source
    if (seen.has(key)) return false
    seen.add(key)
    return true
  }).map(match => {
    const name = te('ip_policy.sources.' + match.source) ? t('ip_policy.sources.' + match.source) : match.source_name || match.source
    const label = match.list === 'block' ? t(match.effective && props.status?.firewall_enabled ? 'ip_policy.blocked' : 'ip_policy.block_list') : t('ip_policy.allowed')
    return { ...match, name, key: match.list + ':' + match.source, label: label + ' · ' + name + (match.effective ? '' : ' · ' + t('ip_policy.overridden')), type: match.list === 'block' ? 'error' as const : 'success' as const }
  })
})
const first = computed(() => sources.value[0])
const extra = computed(() => sources.value.slice(1))
const emptyLabel = computed(() => !props.status ? t(props.loading ? 'ip_policy.loading' : 'ip_policy.unavailable') : t('ip_policy.none'))
</script>

<template>
  <span class="ip-status-tags">
    <n-popover v-if="first" trigger="click" style="max-width: min(360px, calc(100vw - 32px))">
      <template #trigger><button type="button" class="policy-trigger" @click.stop @dblclick.stop><n-tag size="small" :type="first.type">{{ first.label }}</n-tag></button></template>
      <dl class="policy-detail"><dt>{{ t('ip_policy.source') }}</dt><dd>{{ first.name }}</dd><dt>IP / CIDR</dt><dd>{{ first.ip }}</dd><dt>{{ t('ip_policy.expires') }}</dt><dd>{{ first.expires_at ? datetime(first.expires_at, locale) : t('ip_policy.permanent') }}</dd><template v-if="first.remark"><dt>{{ t('common.detail') }}</dt><dd>{{ first.remark }}</dd></template></dl>
    </n-popover>
    <n-popover v-if="extra.length" v-model:show="showMore" trigger="hover" @clickoutside="showMore = false" style="max-width: min(380px, calc(100vw - 32px))">
      <template #trigger><button type="button" class="more-tags" :aria-label="t('ip_policy.more_tags', { n: extra.length })" :aria-expanded="showMore" @click.stop="showMore = true" @focus="showMore = true" @blur="showMore = false" @keydown.esc.stop.prevent="showMore = false"><n-tag size="small">+{{ extra.length }}</n-tag></button></template>
      <div class="extra-tags"><n-tag v-for="source in extra" :key="source.key" size="small" :type="source.type" :title="source.ip">{{ source.label }}</n-tag></div>
    </n-popover>
    <n-tag v-if="!first" size="small" type="default">{{ emptyLabel }}</n-tag>
  </span>
</template>

<style scoped>
.policy-trigger, .more-tags { display: inline-flex; align-items: center; min-height: 28px; padding: 0; border: 0; background: transparent; font: inherit; }
.policy-trigger { min-width: 0; max-width: 100%; }
.more-tags { flex: none; }
.policy-detail { display: grid; gap: 4px; margin: 0; }
.policy-detail dt { font-size: 12px; color: var(--lm-text-muted); }
.policy-detail dd { margin: 0 0 8px; overflow-wrap: anywhere; }
.ip-status-tags { display: inline-flex; align-items: center; gap: 4px; max-width: 100%; vertical-align: middle; }
.extra-tags { display: flex; flex-wrap: wrap; gap: 6px; }
.ip-status-tags :deep(.n-tag), .extra-tags :deep(.n-tag) { height: auto; min-height: 24px; max-width: 100%; padding-block: 3px; }
.ip-status-tags :deep(.n-tag__content), .extra-tags :deep(.n-tag__content) { white-space: normal; overflow-wrap: anywhere; line-height: 1.4; }
@media (pointer: coarse) { .policy-trigger, .more-tags { min-height: 44px; } }
</style>
