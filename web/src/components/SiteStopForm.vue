<script setup lang="ts">
import { onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { NForm, NFormItem, NInput, NRadio, NRadioGroup, NSelect, NSpace } from 'naive-ui'
import { get } from '../api/client'
import type { SiteStopDraft } from './site-stop'

const props = defineProps<{ modelValue: SiteStopDraft }>()
const emit = defineEmits<{ 'update:modelValue': [value: SiteStopDraft] }>()
const { t } = useI18n()
const pages = ref<{ id: number; code: string; name: string }[]>([])
const id = useId()
const update = <K extends keyof SiteStopDraft>(key: K, value: SiteStopDraft[K]) =>
  emit('update:modelValue', { ...props.modelValue, [key]: value })
onMounted(async () => {
  pages.value = (await get<{ pages: typeof pages.value }>('/errpages').catch(() => ({ pages: [] }))).pages
})
</script>

<template>
  <n-form label-placement="top" class="site-stop-form">
    <n-form-item :label="t('ws.stop_hint')">
      <n-radio-group :value="modelValue.mode" :aria-label="t('ws.stop_hint')" @update:value="v => update('mode', v as SiteStopDraft['mode'])">
        <n-space vertical>
          <n-radio value="404">{{ t('ws.stop_404') }}</n-radio>
          <n-radio value="page">{{ t('ws.stop_page') }}</n-radio>
          <n-radio value="custom">{{ t('ws.stop_custom') }}</n-radio>
        </n-space>
      </n-radio-group>
    </n-form-item>
    <n-form-item v-if="modelValue.mode === 'page'" :label="t('ws.stop_page')">
      <n-select :value="modelValue.page" :options="pages.map(p => ({ label: p.code ? t(`ep.builtin.${p.code}`) : p.name, value: p.id }))" :placeholder="t('ws.pick_page')" @update:value="v => update('page', v)" />
    </n-form-item>
    <p v-if="modelValue.mode === 'page'" class="hint">{{ t('ws.stop_page_hint') }} <router-link to="/security?tab=waf&amp;sub=pages">{{ t('ws.edit_pages') }}</router-link></p>
    <n-form-item v-if="modelValue.mode === 'custom'" :label="t('ws.stop_html')" :label-for="id + '-html'">
      <n-input :value="modelValue.html" type="textarea" :input-props="{ id: id + '-html', 'aria-label': t('ws.stop_html') }" :autosize="{ minRows: 6, maxRows: 12 }" :placeholder="t('ws.stop_html_placeholder')" @update:value="v => update('html', v)" />
    </n-form-item>
    <n-form-item :label="t('ws.stop_ips')" :label-for="id + '-ips'">
      <n-input :value="modelValue.ips" type="textarea" :input-props="{ id: id + '-ips', 'aria-label': t('ws.stop_ips') }" :autosize="{ minRows: 3, maxRows: 6 }" :placeholder="t('ws.stop_ips_placeholder')" @update:value="v => update('ips', v)" />
    </n-form-item>
    <p class="hint">{{ t('ws.stop_ips_hint') }}</p>
    <p v-if="modelValue.mode === 'custom'" class="hint">{{ t('ws.stop_html_hint') }}</p>
  </n-form>
</template>

<style scoped>
.hint { color: var(--text-muted); font-size: 13px; margin: 0 0 12px; }
</style>
