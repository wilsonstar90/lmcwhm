<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { NButton, NCheckbox, NDynamicTags, NInput, NSelect, NSpace } from 'naive-ui'
import { countryName } from '../geo'
import { blankExpression, type Expression, type IPSource } from '../customrules'
const props = withDefaults(defineProps<{ modelValue: Expression; sources: IPSource[]; depth?: number }>(), { depth: 0 })
const emit = defineEmits<{ 'update:modelValue': [value: Expression] }>()
const { t, locale } = useI18n()
const x = computed(() => props.modelValue)
const kind = computed(() => x.value.all ? 'all' : x.value.any ? 'any' : x.value.not ? 'not' : 'condition')
const children = computed(() => x.value.all ?? x.value.any ?? [])
const groups = ['system', 'crawler', 'idc', 'country', 'cdn', 'feed', 'named']
const groupOf = (source: IPSource) => source.group ?? 'system'
function sourceLabel(source: IPSource): string {
 if (source.group === 'country') return countryName(source.name, locale.value) + ' · ' + source.name + (source.available === false ? ' · '+t('cr.geo_unavailable') : '')
 if (source.group === 'idc') return source.name + ' · AS' + source.id.slice(4) + (source.available === false ? ' · '+t('cr.asn_unavailable') : '')
 return source.name+' · '+(source.applied?t('cr.also_applied'):t('cr.reference_only'))+' · '+source.count.toLocaleString()
}
const sourceOptions = computed(() => groups.map(group => ({ type: 'group' as const, key: group, label: t('cr.source_groups.'+group), children: props.sources.filter(source => groupOf(source)===group).map(source => ({value:source.id,label:sourceLabel(source)})) })).filter(group => group.children.length))
const countryOptions = computed(() => props.sources.filter(source=>source.group==='country').map(source=>({value:source.id.slice(8),label:sourceLabel(source)})))
const asnOptions = computed(() => props.sources.filter(source=>source.group==='idc').map(source=>({value:source.id.slice(4),label:sourceLabel(source)})))
const fields = ['ip', 'ip_list', 'country', 'asn', 'host', 'path', 'query', 'method', 'ua', 'header', 'uri', 'uri_full', 'cookie']
const typed = computed(() => ['ip', 'ip_list', 'country', 'asn'].includes(x.value.field ?? ''))
function patch(value: Partial<Expression>) { emit('update:modelValue', { ...x.value, ...value }) }
function changeKind(value: string) {
 emit('update:modelValue', value === 'condition' ? blankExpression() : value === 'not' ? { not: blankExpression() } : { [value]: [blankExpression()] })
}
function changeField(field: string) { emit('update:modelValue', { field, op: ['ip', 'ip_list', 'country', 'asn'].includes(field) ? 'in' : 'equals', values: [], ...(field === 'header' ? { header: '' } : {}), ...(field === 'cookie' ? {cookie_name:''} : {}) }) }
const operator = computed(()=>x.value.negate?'not_'+x.value.op:x.value.op)
function changeOperator(value:string){const negate=value.startsWith('not_');const op=negate?value.slice(4):value;patch({op,negate,...(op==='exists'?{values:[],value_syntax:''}: {})})}
function changeSyntax(value_syntax:string){patch({value_syntax})}

function updateChild(index: number, value?: Expression) { const list = [...children.value]; if (value) list[index] = value; else list.splice(index, 1); emit('update:modelValue', { [kind.value]: list }) }
</script>
<template>
 <div class="rule-expression">
  <n-select :aria-label="t('cr.condition_kind')" :value="kind" :options="['condition', ...(depth < 6 ? ['all','any','not'] : [])].map(value => ({value,label:t('cr.'+value)}))" @update:value="changeKind" />
  <template v-if="kind === 'condition'">
   <n-select filterable :aria-label="t('cr.field')" :value="x.field" :options="fields.map(value => ({value,label:t('cr.fields.'+value)}))" @update:value="changeField" />
   <n-input v-if="x.field === 'header'" :aria-label="t('cr.header')" :value="x.header" :placeholder="t('cr.header')" @update:value="patch({header:$event})" />
   <n-input v-if="x.field === 'cookie'" :aria-label="t('cr.cookie_name')" :value="x.cookie_name" :placeholder="t('cr.cookie_name')" @update:value="patch({cookie_name:$event})" />
   <n-select :aria-label="t('cr.operator')" :value="operator" :options="(typed ? ['in','not_in'] : ['equals','not_equals','contains','not_contains','prefix','suffix','regex',...(x.field==='cookie'?['exists','not_exists']:[])]).map(value => ({value,label:t('cr.ops.'+value)}))" @update:value="changeOperator" />
   <n-select v-if="x.field === 'ip_list'" multiple filterable :aria-label="t('cr.ip_lists')" :value="x.values" :options="sourceOptions" @update:value="patch({values:$event})" />
   <n-select v-else-if="x.field === 'country'" multiple filterable :aria-label="t('cr.fields.country')" :value="x.values" :options="countryOptions" @update:value="patch({values:$event})" />
   <n-select v-else-if="x.field === 'asn'" multiple filterable tag :aria-label="t('cr.fields.asn')" :value="x.values" :options="asnOptions" :placeholder="t('cr.asn_values')" @update:value="patch({values:$event})" />
   <small v-if="['ip_list','country','asn'].includes(x.field??'')" class="source-hint">{{ t('cr.sources_hint') }}</small>
   <n-select v-if="!typed&&x.op!=='exists'" :aria-label="t('cr.value_syntax')" :value="x.value_syntax??'plain'" :options="['plain','cloudflare'].map(value=>({value,label:t('cr.syntax_'+value)}))" @update:value="changeSyntax" />
   <n-dynamic-tags v-if="!['ip_list','country','asn'].includes(x.field??'') && x.op!=='exists'" :value="x.values ?? []" :input-props="{placeholder:t('cr.values')}" @update:value="patch({values:$event})" />
   <small v-if="!typed&&x.op!=='exists'" class="source-hint">{{ t('cr.syntax_hint') }}</small>
   <small v-if="x.field==='cookie'" class="source-hint">{{ t('cr.cookie_hint') }}</small>
   <small v-if="x.field==='uri'||x.field==='uri_full'" class="source-hint">{{ t('cr.uri_hint') }}</small>
   <n-checkbox v-if="x.op!=='exists' && !typed && x.field !== 'host'" :checked="x.ignore_case" @update:checked="patch({ignore_case:$event})">{{ t('cr.ignore_case') }}</n-checkbox>
  </template>
  <CustomRuleExpression v-else-if="kind === 'not'" :model-value="x.not!" :sources="sources" :depth="depth+1" @update:model-value="emit('update:modelValue',{not:$event})" />
  <template v-else>
   <div v-for="(child,index) in children" :key="index" class="rule-child">
    <CustomRuleExpression :model-value="child" :sources="sources" :depth="depth+1" @update:model-value="updateChild(index,$event)" />
    <n-button :disabled="children.length <= 1" @click="updateChild(index)">{{ t('common.delete') }}</n-button>
   </div>
   <n-space><n-button :disabled="children.length >= 16" @click="emit('update:modelValue',{[kind]:[...children,blankExpression()]})">{{ t('cr.add_condition') }}</n-button></n-space>
  </template>
 </div>
</template>
<style scoped>
.rule-expression { display:grid;gap:10px;min-width:0;padding:12px;border:1px solid var(--lm-border);border-radius:8px; }
.rule-child { display:grid;gap:6px;min-width:0; }
.rule-child > :last-child { justify-self:end; }
.source-hint { color:var(--lm-text-muted);line-height:1.5; }
</style>
