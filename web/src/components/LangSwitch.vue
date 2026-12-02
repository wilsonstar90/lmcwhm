<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { NSelect } from 'naive-ui'
import { LANGUAGES, setLang, type Lang } from '../i18n'

const props = defineProps<{ block?: boolean }>()
const { locale, t } = useI18n()
const options = LANGUAGES.map((l) => ({ label: l.label, value: l.value }))
</script>

<template>
  <n-select
    :value="locale"
    :aria-label="t('common.language')"
    :options="options"
    size="small"
    :style="{ width: props.block ? '100%' : '170px' }"
    @update:value="(v: Lang) => setLang(v)"
  />
</template>
