<script setup lang="ts">
defineProps<{ text: string }>()
</script>

<template>
  <span class="hint-label">
    <span class="text"><slot /></span>
    <HintIcon v-if="text" :text="text" />
  </span>
</template>

<style scoped>
.hint-label {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
}
.text {
  min-width: 0;
  overflow-wrap: anywhere;
}
</style>
