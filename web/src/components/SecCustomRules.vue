<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NAlert,NButton,NCard,NCheckbox,NDatePicker,NEmpty,NForm,NFormItem,NInput,NModal,NSelect,NSpace,NSwitch,NTag,useMessage } from 'naive-ui'
import { ApiError,get,post,put } from '../api/client'
import { blankRule,expressionText,newID,type CustomRule,type Ruleset,type IPSource } from '../customrules'
import CustomRuleExpression from './CustomRuleExpression.vue'
import DateTime from './DateTime.vue'
import TaskModal from './TaskModal.vue'
interface Meta { ruleset: Ruleset; version: string; sources: IPSource[]; stats: Record<string,{hits:number;last:number}>; sites:{domain:string}[]; pages:{id:number;name:string;html:string}[]; installed:boolean }
const {t,locale}=useI18n(),msg=useMessage()
const copy = <T,>(value:T):T => JSON.parse(JSON.stringify(value))
const meta=ref<Meta|null>(null),draft=ref<Ruleset>({rules:[],lists:[]}),loading=ref(false),saving=ref(false),error=ref(''),dirty=ref(false)
const reviewToken=ref('')
const dragging=ref<number|null>(null)
const editor=ref<CustomRule|null>(null),listEditor=ref(false),review=ref(false),history=ref<{id:number;at:number;before:Ruleset;after:Ruleset}[]|null>(null),previewPage=ref<number|null>(null),task=ref<{id:string;title:string}|null>(null)
const actions=['pass','block','log','skip','redirect'] as const
const skips=['custom','dedicated','crawler','idc','cc','waf']
const sources=computed<IPSource[]>(()=>[...(meta.value?.sources??[]).filter(s=>!s.id.startsWith('named:')),...draft.value.lists.map(l=>({id:'named:'+l.id,name:l.name,applied:false,count:l.ips.length,group:'named',available:l.ips.length>0}))])
const pageOptions=computed(()=>[{value:0,label:t('cr.default_page')},...(meta.value?.pages??[]).map(p=>({value:p.id,label:p.name}))])
const pageHTML=computed(()=>meta.value?.pages.find(p=>p.id===previewPage.value)?.html??'')
const expires=computed({get:()=>editor.value?.expires_at ? editor.value.expires_at*1000:null,set:(v:number|null)=>{if(editor.value)editor.value.expires_at=v?Math.floor(v/1000):0}})
const num=(v:number)=>v.toLocaleString(locale.value)
function fail(e:unknown){error.value=e instanceof ApiError?e.text:String(e)}
async function load(){loading.value=true;error.value='';try{const r=await get<Meta>('/customrules');meta.value=r;draft.value=copy(r.ruleset??{rules:[],lists:[]});dirty.value=false}catch(e){fail(e)}finally{loading.value=false}}
function edit(rule?:CustomRule){editor.value=rule?copy(rule):blankRule()}
function stage(){if(!editor.value)return;const r=copy(editor.value);if(r.action!=='block')r.page_id=0;if(r.action!=='redirect')delete r.redirect;if(r.action!=='skip')delete r.skip;const i=draft.value.rules.findIndex(x=>x.id===r.id);if(i<0)draft.value.rules.push(r);else draft.value.rules[i]=r;dirty.value=true;editor.value=null}
function move(index:number,delta:number){const list=draft.value.rules;[list[index],list[index+delta]]=[list[index+delta],list[index]];dirty.value=true}
function dropRule(index:number){if(dragging.value===null)return;const from=dragging.value;dragging.value=null;if(from===index)return;const [r]=draft.value.rules.splice(from,1);draft.value.rules.splice(index,0,r);dirty.value=true}
function clone(rule:CustomRule){const r=copy(rule);r.id=newID();r.revision=0;r.name+=' · '+t('cr.copy');r.mode='observe';draft.value.rules.push(r);dirty.value=true}
async function preview(){error.value='';saving.value=true;try{const result=await post<{review_token:string}>('/customrules/preview',{ruleset:draft.value,version:meta.value?.version});reviewToken.value=result.review_token;review.value=true}catch(e){fail(e)}finally{saving.value=false}}
async function apply(){saving.value=true;error.value='';try{const r=await put<{ruleset:Ruleset;version:string;applied:boolean;task_id:string}>('/customrules',{ruleset:draft.value,version:meta.value?.version,review_token:reviewToken.value});review.value=false;if(r.task_id)task.value={id:r.task_id,title:t('cr.title')};msg.success(t(r.applied?'cr.applied':'cr.saved_pending'));await load()}catch(e){review.value=false;fail(e)}finally{saving.value=false}}
async function showHistory(){try{history.value=(await get<{items:NonNullable<typeof history.value>}>('/customrules/history')).items}catch(e){fail(e)}}
function restore(before:Ruleset){draft.value=copy(before);dirty.value=true;history.value=null}
function addList(){draft.value.lists.push({id:newID(),name:'',ips:[]});dirty.value=true}
function listText(index:number,text:string){draft.value.lists[index].ips=text.split(/[\s,]+/).map(x=>x.trim()).filter(Boolean);dirty.value=true}
function actionChanged(action:CustomRule['action']){if(!editor.value)return;editor.value.action=action;editor.value.page_id=0;editor.value.status=action==='redirect'?302:403;editor.value.redirect=action==='redirect'?'https://':undefined;editor.value.skip=action==='skip'?['waf']:undefined}
onMounted(load)
</script>
<template>
 <n-card :title="t('cr.title')" class="custom-rules">
  <n-space vertical :size="16">
   <n-alert type="info" :show-icon="false">{{ t('cr.intro') }}</n-alert>
   <n-alert v-if="meta&&!meta.installed" type="warning" :show-icon="false">{{ t('cr.saved_pending') }}</n-alert>
   <n-alert v-if="error" type="error" :show-icon="false">{{ error }}</n-alert>
   <n-space>
    <n-button type="primary" :disabled="!meta" @click="edit()">{{ t('cr.add') }}</n-button>
    <n-button :disabled="!meta" @click="listEditor=true">{{ t('cr.ip_lists') }}</n-button>
    <n-button :disabled="!meta" @click="showHistory">{{ t('cr.history') }}</n-button>
    <n-button v-if="dirty" @click="load">{{ t('cr.discard') }}</n-button>
    <n-button :loading="loading" :disabled="dirty" @click="load">{{ t('common.refresh') }}</n-button>
    <n-button type="primary" :disabled="!dirty" :loading="saving" @click="preview">{{ t('cr.review') }}</n-button>
   </n-space>
   <n-alert v-if="dirty" type="warning" :show-icon="false">{{ t('cr.unsaved') }}</n-alert>
   <n-empty v-if="!loading&&!draft.rules.length" :description="t('cr.empty')" />
   <article v-for="(r,index) in draft.rules" :key="r.id" class="custom-rule-card" @dragover.prevent @drop.prevent="dropRule(index)">
    <div class="rule-head"><n-button draggable="true" :aria-label="t('cr.drag')+' '+r.name" @dragstart="dragging=index" @dragend="dragging=null">↕</n-button><strong>{{ index+1 }}. {{ r.name }}</strong><n-tag :type="r.mode==='observe'?'warning':'info'">{{ t('cr.'+r.mode) }}</n-tag><n-tag>{{ t('cr.actions.'+r.action) }}</n-tag><n-switch :aria-label="t('cr.enabled')+' '+r.name" v-model:value="r.enabled" @update:value="dirty=true" /></div>
    <p>{{ r.sites.length?r.sites.join(', '):t('cr.all_sites') }}</p>
    <code>{{ expressionText(r.when) }}</code>
    <p>{{ t('cr.hits') }}: {{ num(meta?.stats?.[r.id]?.hits??0) }} <DateTime v-if="meta?.stats?.[r.id]?.last" :unix="meta.stats[r.id].last" /></p>
    <n-space><n-button @click="edit(r)">{{ t('common.edit') }}</n-button><n-button @click="clone(r)">{{ t('cr.copy') }}</n-button><n-button :disabled="index===0" @click="move(index,-1)">{{ t('cr.up') }}</n-button><n-button :disabled="index===draft.rules.length-1" @click="move(index,1)">{{ t('cr.down') }}</n-button><n-button type="error" @click="draft.rules.splice(index,1);dirty=true">{{ t('common.delete') }}</n-button><n-button @click="$router.push({name:'security',query:{tab:'events',source:'custom',q:r.id}})">{{ t('cr.events') }}</n-button></n-space>
   </article>
  </n-space>
 </n-card>
 <n-modal v-if="editor" :show="true" @update:show="!$event&&(editor=null)">
  <n-card :title="t('cr.edit')" closable class="custom-rule-editor" @close="editor=null">
   <n-form label-placement="top">
    <n-form-item :label="t('cr.name')"><n-input v-model:value="editor.name" :maxlength="120" /></n-form-item>
    <n-form-item :label="t('cr.description')"><n-input v-model:value="editor.description" :maxlength="500" /></n-form-item>
    <n-form-item :label="t('cr.sites')"><n-select v-model:value="editor.sites" multiple filterable :placeholder="t('cr.all_sites')" :options="(meta?.sites??[]).map(s=>({value:s.domain,label:s.domain}))" /></n-form-item>
    <p>{{ t('cr.aliases') }}</p>
    <n-form-item :label="t('cr.conditions')"><CustomRuleExpression v-model="editor.when" :sources="sources" class="condition-root" /></n-form-item>
    <n-form-item :label="t('cr.action')"><n-select :value="editor.action" :options="actions.map(value=>({value,label:t('cr.actions.'+value)}))" @update:value="actionChanged" /></n-form-item>
    <n-alert v-if="editor.action==='pass'" type="warning" :show-icon="false">{{ t('cr.pass_hint') }}</n-alert>
    <n-form-item v-if="editor.action==='skip'" :label="t('cr.skip_targets')"><n-space><n-checkbox v-for="value in skips" :key="value" :checked="editor.skip?.includes(value)" @update:checked="checked=>editor!.skip=checked?[...(editor!.skip??[]),value]:(editor!.skip??[]).filter(x=>x!==value)">{{ t('cr.targets.'+value) }}</n-checkbox></n-space></n-form-item>
    <n-form-item v-if="editor.action==='block'||editor.action==='redirect'" :label="t('cr.status')"><n-select v-model:value="editor.status" :options="(editor.action==='redirect'?[301,302,307,308]:[400,401,403,404,405,406,410,418,429,444,451,500,502,503]).map(value=>({value,label:String(value)}))" @update:value="editor.status===444&&(editor.page_id=0)" /></n-form-item>
    <n-form-item v-if="editor.action==='block'&&editor.status!==444" :label="t('cr.error_page')"><n-space vertical class="fill"><n-select v-model:value="editor.page_id" :options="pageOptions" /><n-button v-if="editor.page_id" @click="previewPage=editor.page_id">{{ t('cr.preview_page') }}</n-button></n-space></n-form-item>
    <n-form-item v-if="editor.action==='redirect'" :label="t('cr.redirect_url')"><n-input v-model:value="editor.redirect" placeholder="https://example.com/" /></n-form-item>
    <n-form-item :label="t('cr.mode')"><n-select v-model:value="editor.mode" :options="['observe','enforce'].map(value=>({value,label:t('cr.'+value)}))" /></n-form-item>
    <n-form-item :label="t('cr.expiry')"><n-date-picker v-model:value="expires" type="datetime" clearable /></n-form-item>
    <n-alert type="info" :show-icon="false">{{ t('cr.observe_hint') }}</n-alert>
   </n-form>
   <n-space justify="end" style="margin-top:16px"><n-button @click="editor=null">{{ t('common.cancel') }}</n-button><n-button type="primary" :disabled="!editor.name.trim()" @click="stage">{{ t('cr.stage') }}</n-button></n-space>
  </n-card>
 </n-modal>
 <n-modal :show="listEditor" @update:show="listEditor=$event"><n-card :title="t('cr.ip_lists')" closable class="custom-rule-editor" @close="listEditor=false">
  <p>{{ t('cr.lists_hint') }}</p><n-button @click="addList">{{ t('cr.add_list') }}</n-button>
  <div v-for="(l,index) in draft.lists" :key="l.id" class="named-list"><n-input v-model:value="l.name" :placeholder="t('cr.name')" @update:value="dirty=true" /><n-input type="textarea" :value="l.ips.join('\n')" :placeholder="t('cr.ip_values')" @update:value="listText(index,$event)" /><n-button type="error" @click="draft.lists.splice(index,1);dirty=true">{{ t('common.delete') }}</n-button></div>
 </n-card></n-modal>
 <n-modal :show="review" @update:show="review=$event"><n-card :title="t('cr.review')" closable class="custom-rule-editor" @close="review=false">
  <p>{{ t('cr.review_hint',{count:draft.rules.length}) }}</p>
  <ol><li v-for="r in draft.rules" :key="r.id">{{ r.name }} · {{ r.sites.length?r.sites.join(', '):t('cr.all_sites') }} · {{ t('cr.actions.'+r.action) }} · {{ t('cr.'+r.mode) }}<p><code>{{ expressionText(r.when) }}</code></p><p v-if="r.action==='block'">HTTP {{ r.status }} · {{ meta?.pages.find(p=>p.id===r.page_id)?.name??t('cr.default_page') }}</p><p v-if="r.action==='redirect'">HTTP {{ r.status }} → {{ r.redirect }}</p><p v-if="r.action==='skip'">{{ (r.skip??[]).map(s=>t('cr.targets.'+s)).join(', ') }}</p></li></ol>
  <n-alert v-if="!meta?.installed" type="warning" :show-icon="false">{{ t('cr.saved_pending') }}</n-alert>
  <n-space justify="end" style="margin-top:16px"><n-button @click="review=false">{{ t('common.cancel') }}</n-button><n-button type="primary" :loading="saving" @click="apply">{{ t('cr.apply') }}</n-button></n-space>
 </n-card></n-modal>
 <n-modal :show="history!==null" @update:show="!$event&&(history=null)"><n-card :title="t('cr.history')" closable class="custom-rule-editor" @close="history=null">
  <n-empty v-if="!history?.length" /><div v-for="item in history" :key="item.id" class="history-row"><DateTime :unix="item.at" /><n-button @click="restore(item.before)">{{ t('cr.restore') }}</n-button></div>
 </n-card></n-modal>
 <n-modal :show="previewPage!==null" @update:show="!$event&&(previewPage=null)"><n-card :title="t('cr.preview_page')" closable class="custom-rule-editor" @close="previewPage=null"><iframe sandbox="" :srcdoc="pageHTML" :title="t('cr.preview_page')" /></n-card></n-modal>
 <TaskModal v-if="task" :task-id="task.id" :title="task.title" @close="task=null" />
</template>
<style scoped>
.custom-rule-card { border:1px solid var(--lm-border);border-radius:10px;padding:16px;min-width:0; }
.rule-head { display:flex;gap:10px;align-items:center;flex-wrap:wrap; }
.rule-head strong { overflow-wrap:anywhere; }
.custom-rule-card p { color:var(--lm-text-muted);overflow-wrap:anywhere; }
code { white-space:pre-wrap;overflow-wrap:anywhere; }
.custom-rule-editor { width:min(900px,calc(100vw - 32px));max-height:calc(100dvh - 32px);overflow:auto; }
.condition-root,.fill { width:100%;min-width:0; }
.named-list { display:grid;gap:10px;border-top:1px solid var(--lm-border);margin-top:16px;padding-top:16px; }
.history-row { display:flex;justify-content:space-between;gap:12px;margin:12px 0; }
iframe { width:100%;height:55vh;border:0; }
</style>
