<script setup lang="ts">
import { NDrawer, NDrawerContent, NMenu, type MenuOption } from 'naive-ui'
import BrandLogo from '../BrandLogo.vue'
import { useSession } from '../../stores/session'
import { Icon } from '../icons'

defineProps<{ show: boolean; width: number; active: string; menu: MenuOption[] }>()
const emit = defineEmits<{ close: [] }>()
const session = useSession()
</script>

<template>
  <n-drawer :aria-label="session.alias" id="panel-navigation" :show="show" placement="left" :width="width" @update:show="(v: boolean) => !v && emit('close')">
    <n-drawer-content :title="session.alias" :native-scrollbar="false" :scrollbar-props="{ trigger: 'none' }" body-content-style="padding: 0;" class="portable-menu" closable @close="emit('close')">
      <div class="drawer-brand">
        <div><BrandLogo /><span v-if="session.version" class="version">{{ session.version }}</span></div>
      </div>
      <n-menu :value="active" :options="menu" />
      <div class="drawer-user"><Icon name="user" :size="17" />{{ session.user?.username }}</div>
    </n-drawer-content>
  </n-drawer>
</template>

<style scoped>
.drawer-brand {
  display: flex;
  align-items: center;
  min-height: 64px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--lm-border);
}
.drawer-brand > div {
  display: flex;
  align-items: baseline;
  gap: 10px;
}
.version {
  color: var(--lm-text-muted);
  font-size: 12px;
}
.portable-menu :deep(.n-menu) {
  padding: 12px 10px;
}
.portable-menu :deep(.n-menu-item-content) {
  min-height: 48px;
  border-radius: 8px;
}
.portable-menu :deep(.n-menu-item-content .lm-icon) {
  width: 20px;
  height: 20px;
}
.drawer-user {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 8px 16px 16px;
  padding-top: 16px;
  border-top: 1px solid var(--lm-border);
  color: var(--lm-text-muted);
  font-size: 14px;
}
</style>
