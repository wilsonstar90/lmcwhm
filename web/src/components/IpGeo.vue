<script setup lang="ts">
// An IP address with its country flag, location and network (DB-IP Lite).
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { NTooltip } from 'naive-ui'
import { flag, geo, geoLabel } from '../geo'

const props = defineProps<{ ip: string; compact?: boolean; detailed?: boolean }>()
const { t, locale } = useI18n()
const info = computed(() => geo(props.ip))
const label = computed(() => geoLabel(info.value, locale.value, t('geo.lan')))
const net = computed(() => (info.value?.asn ? `AS${info.value.asn} ${info.value.org ?? ''}` : ''))
</script>

<template>
  <div v-if="detailed" class="ipgeo-detail">
    <div class="ipgeo">
      <code>{{ ip }}</code>
      <span v-if="label" class="loc">{{ flag(info?.country) }} {{ label }}</span>
    </div>
    <div v-if="net" class="net">{{ net }}</div>
    <div class="credit">IP data © DB-IP.com (CC BY 4.0)</div>
  </div>
  <n-tooltip v-else :disabled="!net && !label">
    <template #trigger>
      <span class="ipgeo">
        <code>{{ ip }}</code>
        <span v-if="label" class="loc">{{ flag(info?.country) }} {{ compact ? info?.country : label }}</span>
      </span>
    </template>
    <div>{{ label }}</div>
    <div v-if="net" style="opacity: 0.8">{{ net }}</div>
    <div style="opacity: 0.5; font-size: 11px">IP data © DB-IP.com (CC BY 4.0)</div>
  </n-tooltip>
</template>

<style scoped>
.ipgeo {
  display: inline-flex;
  column-gap: 6px;
  row-gap: 2px;
  align-items: baseline;
  flex-wrap: wrap;
  min-width: 0;
  max-width: 100%;
  white-space: normal;
}
.ipgeo code {
  min-width: 0;
  max-width: 100%;
  white-space: normal;
  overflow-wrap: anywhere;
}
.ipgeo-detail {
  display: grid;
  gap: 5px;
}
.ipgeo-detail .ipgeo {
  flex-wrap: wrap;
  white-space: normal;
}
.net {
  color: var(--lm-text-muted);
  overflow-wrap: anywhere;
}
.credit {
  color: var(--lm-text-muted);
  font-size: 11px;
}
.loc {
  max-width: 100%;
  overflow-wrap: anywhere;
  font-size: 12px;
  opacity: 0.75;
}
</style>
