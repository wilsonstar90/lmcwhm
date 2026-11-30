<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import DesktopLayout from './DesktopLayout.vue'
import TabletLayout from './TabletLayout.vue'
import MobileLayout from './MobileLayout.vue'
import { currentLayoutKind, type LayoutKind } from '../viewport'

const kind = ref<LayoutKind>(currentLayoutKind())
const resize = () => { kind.value = currentLayoutKind() }
onMounted(() => window.addEventListener('resize', resize, { passive: true }))
onBeforeUnmount(() => window.removeEventListener('resize', resize))
</script>

<template>
  <DesktopLayout v-if="kind === 'desktop'" />
  <TabletLayout v-else-if="kind === 'tablet'" />
  <MobileLayout v-else />
</template>
