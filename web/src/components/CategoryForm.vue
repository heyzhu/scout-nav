<script setup lang="ts">
import type { CategoryDraft } from '../types'
import IconPicker from './IconPicker.vue'

const model = defineModel<CategoryDraft>({ required: true })
defineProps<{ busy?: boolean }>()
const emit = defineEmits<{ save: []; cancel: [] }>()
</script>

<template>
  <div class="field"><label>名称</label><input v-model="model.name" class="input" @keyup.enter="emit('save')" /></div>
  <div class="field">
    <label>图标</label>
    <IconPicker v-model="model.icon" />
  </div>
  <div class="field"><label>默认显示数量（0 为全部）</label><input v-model.number="model.limit_count" class="input" type="number" min="0" /></div>
  <div class="inline-toggle">
    <span>访问码访问（未登录完全隐藏）</span>
    <button class="toggle" :class="{ on: model.private }" @click="model.private = !model.private"></button>
  </div>
  <div class="modal-foot">
    <button class="btn" @click="emit('cancel')">取消</button>
    <button class="btn btn-primary" :disabled="busy" @click="emit('save')">保存</button>
  </div>
</template>

<style scoped>
.inline-toggle { display: flex; align-items: center; justify-content: space-between; margin: -4px 0 16px; font-size: 12px; color: var(--ink-soft); }
</style>
