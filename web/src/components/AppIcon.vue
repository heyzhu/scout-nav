<script setup lang="ts">
import { computed } from 'vue'
import { presetPath } from '../icons'

const props = withDefaults(defineProps<{ value?: string; size?: number | string; stroke?: number }>(), {
  value: '',
  size: 20,
  stroke: 1.6,
})

const path = computed(() => presetPath(props.value))
const isImage = computed(() => /^(https?:\/\/|data:|\/api\/)/.test((props.value || '').trim()))
const px = computed(() => (typeof props.size === 'number' ? `${props.size}px` : props.size))
const text = computed(() => (path.value || isImage.value ? '' : (props.value || '').trim()))
</script>

<template>
  <img v-if="isImage" class="ai ai-img" :src="value" alt="" :style="{ width: px, height: px }" loading="lazy" decoding="async" />
  <svg v-else-if="path" class="ai ai-svg" :width="px" :height="px" viewBox="0 0 24 24" fill="none"
    :stroke-width="stroke" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path :d="path" />
  </svg>
  <span v-else class="ai ai-text">{{ text }}</span>
</template>

<style scoped>
.ai { display: block; flex: 0 0 auto; }
.ai-img { object-fit: contain; }
.ai-svg { overflow: visible; }
.ai-text { line-height: 1; text-align: center; }
</style>
