<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NAlert, NButton, NCard, NCheckbox, NModal, NSpace, useMessage } from 'naive-ui'
import { get, post, ApiError } from '../api/client'
interface Preview { version: string; current: { login_scope: string; autoban_scope: string; autoban_mode: string }; address: { Peer: string; Client: string; known: boolean; source: string } }
const { t } = useI18n()
const msg = useMessage()
const preview = ref<Preview | null>(null)
const visible = ref(false)
const loading = ref(false)
const login = ref(true)
const autoban = ref(true)
async function load(open = false) {
  loading.value = true
  try { preview.value = await get<Preview>('/settings/firewall-migration'); visible.value = open }
  catch (e) { if (open) msg.error(e instanceof ApiError ? e.text : String(e)) }
  finally { loading.value = false }
}
onMounted(() => load())
async function apply() {
  if (!preview.value) return
  loading.value = true
  try { await post('/settings/firewall-migration', { version: preview.value.version, login: login.value, autoban: autoban.value }); visible.value = false; await load() }
  catch (e) { msg.error(e instanceof ApiError ? e.text : String(e)) }
  finally { loading.value = false }
}
</script>
<template>
  <n-card v-if="preview" size="small" :title="t('unified.address')" style="margin-top: 16px">
    <p>{{ t('unified.peer') }}: {{ preview.address.Peer }}<br>{{ t('unified.visitor') }}: {{ preview.address.known ? preview.address.Client : t('unified.unknown') }}<br>{{ t('unified.address_source') }}: {{ preview.address.source }}</p>
    <n-alert type="info">{{ t('unified.address_hint') }}</n-alert>
    <n-button style="margin-top: 12px" :loading="loading" @click="load(true)">{{ t('unified.migrate') }}</n-button>
  </n-card>
  <n-modal v-model:show="visible" preset="card" :title="t('unified.migrate')" style="width: min(620px, 94vw)">
    <n-alert type="warning">{{ t('unified.migrate_hint') }}</n-alert>
    <n-space v-if="preview" vertical style="margin-top: 16px">
      <n-checkbox v-model:checked="login">{{ t('unified.login_change', { current: preview.current.login_scope }) }}</n-checkbox>
      <n-checkbox v-model:checked="autoban">{{ t('unified.autoban_change', { scope: preview.current.autoban_scope, mode: preview.current.autoban_mode }) }}</n-checkbox>
      <n-space justify="end"><n-button @click="visible = false">{{ t('common.cancel') }}</n-button><n-button type="primary" :loading="loading" :disabled="!login && !autoban" @click="apply">{{ t('common.confirm') }}</n-button></n-space>
    </n-space>
  </n-modal>
</template>
