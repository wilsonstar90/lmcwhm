<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import {describeSchedule} from '../lib/schedule'
const props=defineProps<{expression:string}>()
const {t,locale}=useI18n()
const description=computed(()=>describeSchedule(props.expression,locale.value,t))
</script>
<template>
  <div class="schedule-label" :title="expression">
    <span>{{ description ?? t('cron.period.custom') }}</span>
    <code v-if="!description">{{ expression }}</code>
  </div>
</template>
<style scoped>
.schedule-label { white-space:normal;line-height:1.5;font-variant-numeric:tabular-nums;overflow-wrap:anywhere; }
code { display:block;font-size:12px;opacity:.7; }
</style>
