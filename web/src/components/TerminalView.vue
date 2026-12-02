<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { NButton, NInput, NSpace, NAlert } from 'naive-ui'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { post, ApiError } from '../api/client'
import { currentLayoutKind } from '../viewport'

export interface SSHTarget { host: string; user: string; port: number }
const props = withDefaults(defineProps<{ container?: string; shell?: string; root?: boolean; cwd?: string; ssh?: SSHTarget; active?: boolean }>(), {active:true})
const emit = defineEmits<{status:[value:'idle'|'connecting'|'connected'|'closed']}>()
const { t } = useI18n()
const password = ref(''), error = ref('')
const busy = ref(false), connected = ref(false), closed = ref(false)
const host = ref<HTMLElement | null>(null)
let term: Terminal | null = null, ws: WebSocket | null = null, ro: ResizeObserver | null = null, fit: FitAddon | null = null
let generation = 0, disposed = false
function send(msg: object) { if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(msg)) }
function fitTerminal() {
  if (!props.active || !host.value || host.value.clientWidth < 1 || host.value.clientHeight < 1) return
  if (term) term.options.fontSize = currentLayoutKind() === 'desktop' ? 13 : 16
  fit?.fit()
}
function release() {
  ro?.disconnect(); ro=null
  const socket=ws; ws=null
  if(socket){socket.onopen=null;socket.onmessage=null;socket.onclose=null;socket.onerror=null;socket.close()}
  term?.dispose();term=null;fit=null
}
async function connect() {
  if(busy.value || !password.value) return
  const epoch=++generation
  busy.value=true;error.value='';emit('status','connecting')
  try {
    const request={password:password.value,container:props.container??'',shell:props.shell??'',root:!!props.root,...(props.ssh?{ssh:{...props.ssh}}:{})}
    const r=await post<{ticket:string}>('/terminal/ticket',request)
    if(disposed || epoch!==generation) return
    password.value='';release();closed.value=false;connected.value=true
    await nextTick()
    if(disposed || epoch!==generation || !host.value) return
    const terminal=new Terminal({cursorBlink:true,fontSize:currentLayoutKind()==='desktop'?13:16,fontFamily:'Menlo, Consolas, "DejaVu Sans Mono", monospace',theme:{background:'#1e1e1e'}})
    term=terminal;fit=new FitAddon();terminal.loadAddon(fit);terminal.open(host.value);fitTerminal()
    if(props.active)terminal.focus()
    const scheme=location.protocol==='https:'?'wss':'ws'
    const socket=new WebSocket(`${scheme}://${location.host}/api/v1/terminal/ws?ticket=${encodeURIComponent(r.ticket)}`)
    ws=socket;socket.binaryType='arraybuffer'
    socket.onopen=()=>{
      if(ws!==socket)return
      emit('status','connected');fitTerminal();send({t:'r',c:terminal.cols,r:terminal.rows})
      if(props.cwd && !props.container && !props.ssh)send({t:'i',d:`cd -- '${props.cwd.replace(/'/g,"'\\''")}' && clear\r`})
    }
    socket.onmessage=ev=>{if(ws===socket)terminal.write(typeof ev.data==='string'?ev.data:new Uint8Array(ev.data as ArrayBuffer))}
    socket.onclose=()=>{if(ws===socket){closed.value=true;emit('status','closed');terminal.write(`\r\n\x1b[33m${t('term.closed')}\x1b[0m\r\n`)}}
    terminal.onData(d=>send({t:'i',d}));terminal.onResize(({cols,rows})=>send({t:'r',c:cols,r:rows}))
    ro=new ResizeObserver(fitTerminal);ro.observe(host.value)
  } catch(e) {
    if(!disposed && epoch===generation){error.value=e instanceof ApiError?e.text:String(e);emit('status','idle');release();connected.value=false}
  } finally { if(!disposed && epoch===generation)busy.value=false }
}
function disconnect(){generation++;password.value='';busy.value=false;release();connected.value=false;closed.value=false;emit('status','idle')}
watch(()=>props.active,async active=>{if(active){await nextTick();fitTerminal();if(!closed.value)term?.focus()}})
onBeforeUnmount(()=>{disposed=true;disconnect()})
</script>

<template>
  <div class="terminal-view" :data-status="busy ? 'connecting' : closed ? 'closed' : connected ? 'connected' : 'idle'">
    <div v-if="!connected" class="terminal-login">
      <p>{{ ssh ? t('term.verify_ssh',{user:ssh.user,host:ssh.host,port:ssh.port}) : container ? t('term.verify_container',{name:container}) : t('term.verify') }}</p>
      <p v-if="ssh" class="terminal-hint">{{ t('term.ssh_hint') }}</p>
      <n-alert v-if="error" type="error" :show-icon="false" style="margin-bottom:12px">{{ error }}</n-alert>
      <n-space>
        <n-input v-model:value="password" type="password" show-password-on="click" :placeholder="t('login.password')" :input-props="{'aria-label':t('term.panel_password'),autocomplete:'current-password'}" style="width:min(240px,100%)" @keyup.enter="connect" />
        <n-button type="primary" :loading="busy" :disabled="!password || busy" @click="connect">{{ t('term.connect') }}</n-button>
      </n-space>
    </div>
    <n-space v-if="connected" style="margin-bottom:8px" justify="end">
      <n-button v-if="closed" size="small" @click="disconnect">{{ t('term.reconnect') }}</n-button>
      <n-button size="small" @click="disconnect">{{ t('term.disconnect') }}</n-button>
    </n-space>
    <div v-show="connected" ref="host" class="term" :aria-label="t('term.session')" />
  </div>
</template>

<style scoped>
.terminal-view { height:100%;min-width:0;min-height:0;display:flex;flex-direction:column; }
.terminal-login p { margin:0 0 12px;overflow-wrap:anywhere; }
.terminal-hint { color:var(--lm-text-muted);font-size:14px; }
.term { flex:1;min-width:0;min-height:120px;overflow:hidden;background:#1e1e1e;padding:6px;border-radius:6px; }
</style>
