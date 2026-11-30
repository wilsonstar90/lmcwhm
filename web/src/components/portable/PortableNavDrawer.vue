<script setup lang="ts">
import { NDrawer, NDrawerContent, NMenu, type MenuOption } from 'naive-ui'
import BrandLogo from '../BrandLogo.vue'
import TaskBox from '../TaskBox.vue'
import { useSession } from '../../stores/session'

defineProps<{ show: boolean; width: number; active: string; menu: MenuOption[] }>()
const emit = defineEmits<{ close: [] }>()
const session = useSession()
</script>

<template>
  <n-drawer :show="show" placement="left" :width="width" @update:show="(v: boolean) => !v && emit('close')">
    <n-drawer-content body-content-style="padding: 0;" class="portable-menu">
      <div class="drawer-brand"><BrandLogo /><TaskBox v-if="session.user?.is_admin" /></div>
      <n-menu :value="active" :options="menu" />
    </n-drawer-content>
  </n-drawer>
</template>

<style scoped>
.drawer-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 64px;
  padding: 10px 16px;
}
.portable-menu :deep(.n-menu-item-content) {
  min-height: 48px;
}
</style>
