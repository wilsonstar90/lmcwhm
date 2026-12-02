<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { NCard, NForm, NFormItem, NInput, NButton, NAlert } from 'naive-ui'
import { useSession } from '../stores/session'
import { ApiError } from '../api/client'
import LangSwitch from '../components/LangSwitch.vue'
import ThemeSwitch from '../components/ThemeSwitch.vue'
import BrandLogo from '../components/BrandLogo.vue'

const { t } = useI18n()
const session = useSession()
const router = useRouter()
const route = useRoute()
session.loadMeta().catch(() => {})

const username = ref('')
const password = ref('')
const totp = ref('')
const needTotp = ref(false)
const loading = ref(false)
const error = ref('')
const online = ref(navigator.onLine)
const syncOnline = () => { online.value = navigator.onLine }
onMounted(() => { window.addEventListener('online', syncOnline); window.addEventListener('offline', syncOnline) })
onBeforeUnmount(() => { window.removeEventListener('online', syncOnline); window.removeEventListener('offline', syncOnline) })

async function submit() {
  if (loading.value) return
  error.value = ''
  loading.value = true
  try {
    const r = await session.login(username.value, password.value, totp.value)
    if (r === 'totp') {
      needTotp.value = true
      return
    }
    let savedRedirect = ''
    try { savedRedirect = sessionStorage.getItem('lmcwhm.auth.return') ?? ''; sessionStorage.removeItem('lmcwhm.auth.return') } catch { /* private mode */ }
    const redirect = route.query.redirect ?? savedRedirect
    router.push(typeof redirect === 'string' && redirect.startsWith('/') && !redirect.startsWith('//') ? redirect : { name: 'home' })
  } catch (e) {
    error.value = e instanceof ApiError ? e.text : String(e)
    if (needTotp.value) totp.value = ''
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="wrap">
    <div class="lang"><ThemeSwitch /> <LangSwitch /></div>
    <n-card class="card">
      <template #header><BrandLogo /></template>
      <p class="sub">{{ t('login.title') }}</p>
      <n-alert v-if="!online" type="warning" role="status" style="margin-bottom: 16px">{{ t('common.offline_hint') }}</n-alert>
      <n-form @submit.prevent="submit">
        <template v-if="!needTotp">
          <n-form-item :label="t('login.username')" :label-props="{ for: 'login-username' }" :show-feedback="false" style="margin-bottom: 12px">
            <n-input v-model:value="username" autofocus :input-props="{ id: 'login-username', name: 'username', autocomplete: 'username', required: true }" />
          </n-form-item>
          <n-form-item :label="t('login.password')" :label-props="{ for: 'login-password' }" :show-feedback="false" style="margin-bottom: 16px">
            <n-input
              v-model:value="password"
              type="password"
              show-password-on="click"
              :input-props="{ id: 'login-password', name: 'password', autocomplete: 'current-password', required: true }"
            />
          </n-form-item>
        </template>
        <n-form-item v-else :label-props="{ for: 'login-totp' }" style="margin-bottom: 16px">
          <template #label><HintLabel :text="t('login.totp_hint')">{{ t('login.totp') }}</HintLabel></template>
          <n-input
            v-model:value="totp"
            autofocus
            maxlength="6"
            :input-props="{ id: 'login-totp', name: 'totp', inputmode: 'numeric', autocomplete: 'one-time-code', pattern: '[0-9]{6}', required: true }"
          />
        </n-form-item>
        <n-alert v-if="error" type="error" role="alert" :show-icon="false" style="margin-bottom: 12px">{{ error }}</n-alert>
        <n-button type="primary" block :loading="loading" :disabled="!online" attr-type="submit">
          {{ t('login.submit') }}
        </n-button>
      </n-form>
    </n-card>
  </div>
</template>

<style scoped>
.wrap {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 100vh;
  min-height: 100dvh;
  padding: max(88px, env(safe-area-inset-top, 0px)) max(16px, env(safe-area-inset-right, 0px)) max(24px, env(safe-area-inset-bottom, 0px)) max(16px, env(safe-area-inset-left, 0px));
  background: radial-gradient(circle at 50% 10%, rgba(32, 165, 58, 0.1), transparent 42%), var(--lm-bg);
}
.lang {
  position: absolute;
  top: max(16px, env(safe-area-inset-top, 0px));
  right: 16px;
  display: flex;
  gap: 8px;
  align-items: center;
}
.card {
  width: 100%;
  max-width: 380px;
}
.sub {
  margin: -8px 0 20px;
  opacity: 0.7;
}
</style>
