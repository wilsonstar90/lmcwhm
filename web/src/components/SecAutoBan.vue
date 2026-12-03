<script setup lang="ts">
// Only verified refusals count; observation records a decision without blocking.
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NButton, NCheckbox, NCheckboxGroup, NInputNumber, NSelect, NSpace, NSwitch, useMessage } from 'naive-ui'
import { get, put, ApiError } from '../api/client'
import SecPolicy from './SecPolicy.vue'

interface Policy { mode: 'observe' | 'enforce'; enabled: boolean; window: number; threshold: number; ban_minutes: number; sources: string[] }

interface AutoBan extends Policy { scope: 'site' | 'global'; sites: Record<string, Policy> }

const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const msg = useMessage()
const a = ref<AutoBan | null>(null)
const saved = ref('')
const saving = ref(false)
const selected = ref('')
const siteOptions = ref<{ label: string; value: string }[]>([])
const modes = computed(() => ['observe', 'enforce'].map(value => ({ value, label: t(`policy.${value}`) })))
const editing = computed(() => a.value ? (selected.value && a.value.scope === 'site' ? a.value.sites[selected.value] : a.value) : null)
function selectSite(site: string) {
  selected.value = site
  if (site && a.value && !a.value.sites[site]) {
    const { enabled, mode, window, threshold, ban_minutes, sources } = a.value
    a.value.sites[site] = { enabled, mode, window, threshold, ban_minutes, sources: [...sources] }
  }
}
function inherit() { if (a.value) delete a.value.sites[selected.value]; selected.value = '' }
const sources = ['waf', 'rule', 'protection', 'list', 'cc']

onMounted(async () => {
  try {
    a.value = await get<AutoBan>('/security/autoban')
    saved.value = JSON.stringify(a.value)
    const r = await get<{ sites: { domain: string; supported: boolean }[] }>('/protect/sites')
    siteOptions.value = r.sites.filter(x => x.supported).map(x => ({ label: x.domain, value: x.domain }))
  } catch (e) {
    msg.error(e instanceof ApiError ? e.text : String(e))
  }
})
const dirty = computed(() => !!a.value && JSON.stringify(a.value) !== saved.value)
async function save() {
  if (!a.value) return
  saving.value = true
  try {
    a.value = await put<AutoBan>('/security/autoban', a.value)
    saved.value = JSON.stringify(a.value)
    msg.success(t('common.saved'))
    emit('changed')
  } catch (e) {
    msg.error(e instanceof ApiError ? e.text : String(e))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div v-if="a && editing" class="ab" :class="{ on: a.enabled }">
    <div class="ab-head">
      <n-switch :aria-label="t('ab.title')" v-model:value="a.enabled" size="small" />
      <b>{{ t('ab.title') }}</b>
      <span class="ab-sum">{{ a.enabled ? t('ab.summary', { w: a.window, n: a.threshold, m: a.ban_minutes }) : t('ab.off') }}</span>
    </div>
    <div class="ab-rule">
      <label>{{ t('policy.scope') }}</label>
      <n-select v-model:value="a.scope" :aria-label="t('policy.scope')" :options="['site', 'global'].map(value => ({ value, label: t(`policy.${value}`) }))" style="width: 190px" @update:value="selected = ''" />
      <n-select v-if="a.scope === 'site'" :value="selected" :aria-label="t('policy.site_policy')" :options="[{ label: t('policy.defaults'), value: '' }, ...siteOptions]" style="width: min(300px, 100%)" @update:value="selectSite" />
      <n-button v-if="selected" size="small" @click="inherit">{{ t('policy.inherit') }}</n-button>
    </div>
    <div class="ab-rule">
      <n-switch v-if="selected" v-model:value="editing.enabled" :aria-label="t('policy.site_enabled')" />
      <n-select v-model:value="editing.mode" :aria-label="t('policy.mode')" :options="modes" style="width: 190px" />
      <span>{{ t('policy.autoban_hint') }}</span>
    </div>
    <div class="ab-rule">
      <span>{{ t('ab.within') }}</span>
      <n-input-number v-model:value="editing.window" :show-button="false" :input-props="{ 'aria-label': t('ab.within') }" class="ab-num" size="small" :min="1" :max="1440"><template #suffix>{{ t('ab.min') }}</template></n-input-number>
      <span>{{ t('ab.refused') }}</span>
      <n-input-number v-model:value="editing.threshold" :show-button="false" :input-props="{ 'aria-label': t('ab.refused') }" class="ab-num" size="small" :min="2" :max="100000"><template #suffix>{{ t('ab.times') }}</template></n-input-number>
      <span>{{ t('ab.ban_for') }}</span>
      <n-input-number v-model:value="editing.ban_minutes" :show-button="false" :input-props="{ 'aria-label': t('ab.ban_for') }" class="ab-num" size="small" :min="1" :max="525600"><template #suffix>{{ t('ab.min') }}</template></n-input-number>
    </div>
    <div class="ab-rule">
      <span>{{ t('ab.counts') }}</span>
      <n-checkbox-group v-model:value="editing.sources">
        <n-space :size="[12, 4]">
          <n-checkbox v-for="s in sources" :key="s" :value="s" :label="t(`evt.sources.${s}`)" />
        </n-space>
      </n-checkbox-group>
    </div>
    <div class="ab-foot">
      <HintLabel :text="t('ab.note')">{{ t('common.detail') }}</HintLabel>
      <n-button size="small" type="primary" :disabled="!dirty" :loading="saving" @click="save">{{ t('common.save') }}</n-button>
    </div>
  </div>
  <SecPolicy section="decisions" />
</template>

<style scoped>
.ab {
  border: 1px solid rgba(128, 128, 128, 0.2);
  border-radius: 8px;
  padding: 10px 12px;
  margin-bottom: 14px;
}
.ab.on {
  border-color: rgba(24, 160, 88, 0.5);
}
.ab-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.ab-sum {
  font-size: 12.5px;
  color: var(--lm-text-muted);
}
.ab-rule {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 8px;
  margin-top: 10px;
  font-size: 13px;
}
.ab-num {
  width: 136px;
  flex: 0 0 136px;
}
.ab-foot {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  gap: 12px;
  margin-top: 10px;
}
.ab-note {
  font-size: 12px;
  opacity: 0.6;
}
@media (max-width: 600px) {
  .ab-foot {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
