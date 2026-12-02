<script setup lang="ts">
import {computed,nextTick,ref,watch} from 'vue'
import {useRoute} from 'vue-router'
import {useI18n} from 'vue-i18n'
import {NButton,NCard,NEmpty,NForm,NFormItem,NInput,NInputNumber,NModal,NSpace} from 'naive-ui'
import TerminalView,{type SSHTarget} from '../components/TerminalView.vue'
import {Icon} from '../components/icons'

const route=useRoute(),{t}=useI18n()
interface Tab {id:number;cwd:string;ssh?:SSHTarget;status:'idle'|'connecting'|'connected'|'closed'}
let sequence=1
const tabs=ref<Tab[]>([{id:1,cwd:typeof route.query.cwd==='string'?route.query.cwd:'',status:'idle'}]),active=ref(1)
const remote=ref<SSHTarget|null>(null)
const label=(tab:Tab)=>tab.ssh?`${tab.ssh.user}@${tab.ssh.host}:${tab.ssh.port}`:t('term.local_tab',{n:tab.id})
function add(ssh?:SSHTarget,cwd=''){
  if(tabs.value.length>=12)return
  const id=++sequence;tabs.value.push({id,cwd,ssh,status:'idle'});active.value=id;remote.value=null
}
function close(id:number){const index=tabs.value.findIndex(x=>x.id===id);if(index<0)return;tabs.value.splice(index,1);if(active.value===id)active.value=tabs.value[Math.max(0,index-1)]?.id??0}
async function navigate(event:KeyboardEvent,index:number){
  let target=index
  if(event.key==='ArrowRight')target=(index+1)%tabs.value.length
  else if(event.key==='ArrowLeft')target=(index+tabs.value.length-1)%tabs.value.length
  else if(event.key==='Home')target=0
  else if(event.key==='End')target=tabs.value.length-1
  else return
  event.preventDefault();active.value=tabs.value[target].id;await nextTick();document.getElementById('terminal-tab-'+active.value)?.focus()
}
const validRemote=computed(()=>!!remote.value?.host.trim()&&!!remote.value?.user.trim()&&Number.isInteger(remote.value.port)&&remote.value.port>=1&&remote.value.port<=65535)
function addRemote(){if(validRemote.value && remote.value)add({host:remote.value.host.trim(),user:remote.value.user.trim(),port:remote.value.port})}
watch(()=>route.query.cwd,(cwd,previous)=>{if(typeof cwd==='string'&&cwd!==previous)add(undefined,cwd)})
</script>

<template>
  <div class="terminal-page">
    <n-space class="terminal-actions">
      <n-button :disabled="tabs.length>=12" @click="add()"><template #icon><Icon name="plus" /></template>{{ t('term.new_local') }}</n-button>
      <n-button :disabled="tabs.length>=12" @click="remote={host:'',user:'root',port:22}"><template #icon><Icon name="globe" /></template>{{ t('term.new_ssh') }}</n-button>
    </n-space>
    <div class="terminal-tabs" role="tablist" :aria-label="t('term.tabs')">
      <div v-for="(tab,index) in tabs" :key="tab.id" class="terminal-tab" :class="{active:active===tab.id}">
        <button :id="'terminal-tab-'+tab.id" type="button" role="tab" :aria-selected="active===tab.id" :aria-controls="'terminal-panel-'+tab.id" :tabindex="active===tab.id?0:-1" :title="label(tab)" @click="active=tab.id" @keydown="navigate($event,index)"><span class="connection-dot" :class="tab.status" :aria-label="t('term.status.'+tab.status)" /><span class="tab-label">{{ label(tab) }}</span></button>
        <button type="button" class="tab-close" :aria-label="t('term.close_tab',{name:label(tab)})" @click="close(tab.id)"><Icon name="close" /></button>
      </div>
    </div>
    <p class="terminal-help">{{ t('term.tabs_hint') }}</p>
    <div v-for="tab in tabs" v-show="active===tab.id" :id="'terminal-panel-'+tab.id" :key="tab.id" class="terminal-panel" role="tabpanel" :aria-labelledby="'terminal-tab-'+tab.id">
      <TerminalView :cwd="tab.cwd" :ssh="tab.ssh" :active="active===tab.id" @status="tab.status=$event" />
    </div>
    <n-empty v-if="!tabs.length" :description="t('term.no_tabs')" />
    <n-modal :show="!!remote" @update:show="(show:boolean)=>!show&&(remote=null)">
      <n-card v-if="remote" :title="t('term.new_ssh')" style="width:min(520px,calc(100vw - 24px))" closable @close="remote=null">
        <n-form label-placement="top" @submit.prevent="addRemote">
          <n-form-item :label="t('term.ssh_host')" :label-props="{for:'ssh-host'}"><n-input v-model:value="remote.host" :input-props="{id:'ssh-host',autocapitalize:'none',spellcheck:false}" placeholder="server.example.com" /></n-form-item>
          <n-form-item :label="t('term.ssh_port')" :label-props="{for:'ssh-port'}"><n-input-number v-model:value="remote.port" :min="1" :max="65535" :input-props="{id:'ssh-port'}" /></n-form-item>
          <n-form-item :label="t('term.ssh_user')" :label-props="{for:'ssh-user'}"><n-input v-model:value="remote.user" :input-props="{id:'ssh-user',autocapitalize:'none',spellcheck:false}" /></n-form-item>
          <p class="terminal-help">{{ t('term.ssh_hint') }}</p>
        </n-form>
        <template #footer><n-space justify="end"><n-button @click="remote=null">{{ t('common.cancel') }}</n-button><n-button type="primary" :disabled="!validRemote" @click="addRemote">{{ t('term.add_tab') }}</n-button></n-space></template>
      </n-card>
    </n-modal>
  </div>
</template>

<style scoped>
.terminal-page { display:flex;flex-direction:column;gap:10px;flex:1;min-width:0;min-height:0;height:100%; }
.terminal-actions { flex:none; }
.terminal-tabs { display:flex;flex:none;overflow-x:auto;min-width:0;border-bottom:1px solid var(--lm-border); }
.terminal-tab { display:flex;flex:none;max-width:300px;border-bottom:2px solid transparent; }
.terminal-tab.active { border-bottom-color:var(--lm-primary); }
.terminal-tab button { display:flex;align-items:center;gap:8px;min-width:0;min-height:44px;border:0;background:transparent;color:inherit;padding:6px 10px;font:inherit; }
.terminal-tab button[role=tab] { flex:1; }
.terminal-tab.active button[role=tab] { color:var(--lm-primary); }
.tab-label { overflow:hidden;text-overflow:ellipsis;white-space:nowrap; }
.terminal-tab .tab-close { flex:none;width:44px;justify-content:center;padding:0; }
.connection-dot { width:8px;height:8px;flex:none;border-radius:50%;background:var(--lm-text-muted); }
.connection-dot.connected { background:var(--lm-primary); }.connection-dot.connecting{background:var(--lm-warning)}
.terminal-panel { flex:1;min-width:0;min-height:0; }
.terminal-help { margin:0;color:var(--lm-text-muted);font-size:13px;overflow-wrap:anywhere; }
</style>
