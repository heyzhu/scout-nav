<script setup lang="ts">
import { onMounted } from 'vue'
import { useAppStore } from './stores/app'

const store = useAppStore()

onMounted(() => store.applyAppearance())
</script>

<template>
  <div class="shell"><router-view /></div>

  <div class="toasts">
    <div v-for="t in store.toasts" :key="t.id" class="toast" :class="{ error: t.kind === 'error' }">{{ t.text }}</div>
  </div>
</template>

<style scoped>
.shell { min-height: 100vh; }
</style>
