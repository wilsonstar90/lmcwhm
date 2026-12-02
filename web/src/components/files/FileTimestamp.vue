<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ unix: number }>()
const { locale } = useI18n()
const value = computed(() => new Date(props.unix * 1000))
const date = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'short' }).format(value.value))
const time = computed(() => new Intl.DateTimeFormat(locale.value, { timeStyle: 'medium' }).format(value.value))
</script>

<template>
  <time class="file-timestamp" :datetime="value.toISOString()" :title="date + ' ' + time"><span class="timestamp-date">{{ date }}</span><span class="timestamp-time">{{ time }}</span></time>
</template>

<style scoped>
.file-timestamp { display: inline-flex; flex-direction: column; gap: 2px; line-height: 1.4; font-variant-numeric: tabular-nums; vertical-align: top; }
.file-timestamp > span { display: block; white-space: nowrap; }
</style>
