<script setup lang="ts">
import { computed, ref } from 'vue'
import { ICON_GROUPS } from '../icons'
import AppIcon from './AppIcon.vue'

const props = withDefaults(defineProps<{ modelValue: string; allowImage?: boolean }>(), { allowImage: false })
const emit = defineEmits<{ 'update:modelValue': [string] }>()

const custom = ref(props.allowImage || (props.modelValue && !props.modelValue.startsWith('i:')) ? props.modelValue : '')
const activeGroup = ref(0)
const groups = computed(() => ICON_GROUPS)

function pick(key: string) {
  custom.value = ''
  emit('update:modelValue', `i:${key}`)
}
function applyCustom() {
  emit('update:modelValue', custom.value.trim())
}
function clear() {
  custom.value = ''
  emit('update:modelValue', '')
}
</script>

<template>
  <div class="picker">
    <div class="picker-tabs">
      <button v-for="(g, i) in groups" :key="g.label" type="button" class="ptab" :class="{ on: activeGroup === i }"
        @click="activeGroup = i">{{ g.label }}</button>
      <button type="button" class="ptab clear" @click="clear">清除</button>
    </div>
    <div class="picker-grid">
      <button v-for="k in groups[activeGroup].keys" :key="k" type="button" class="pcell"
        :class="{ on: modelValue === `i:${k}` }" :title="k" @click="pick(k)">
        <AppIcon :value="`i:${k}`" :size="19" />
      </button>
    </div>
    <div class="picker-custom">
      <div class="pc-preview"><AppIcon :value="modelValue" :size="20" /></div>
      <input v-model="custom" class="input" :placeholder="allowImage ? '自定义：emoji 或图片地址' : '自定义：emoji'" @change="applyCustom" @keyup.enter="applyCustom" />
      <button type="button" class="btn btn-sm" @click="applyCustom">使用</button>
    </div>
  </div>
</template>

<style scoped>
.picker { border: 1px solid var(--line); border-radius: 12px; padding: 10px; background: var(--panel-soft); margin-bottom: 16px; }
.picker-tabs { display: flex; flex-wrap: wrap; gap: 4px; margin-bottom: 9px; }
.ptab { padding: 3px 9px; border: 1px solid transparent; border-radius: 20px; background: transparent; color: var(--muted); font-size: 11.5px; }
.ptab:hover { color: var(--accent); }
.ptab.on { background: var(--accent-soft); color: var(--accent); border-color: color-mix(in srgb, var(--accent) 35%, transparent); }
.ptab.clear { margin-left: auto; color: var(--muted); }
.picker-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(38px, 1fr)); gap: 6px; }
.pcell { height: 38px; display: grid; place-items: center; border: 1px solid var(--line); border-radius: 9px; background: var(--panel); color: var(--ink-soft); }
.pcell:hover { color: var(--accent); border-color: var(--accent); }
.pcell.on { color: var(--accent-ink); background: var(--accent); border-color: var(--accent); }
.picker-custom { display: flex; align-items: center; gap: 8px; margin-top: 10px; }
.pc-preview { width: 34px; height: 34px; flex: 0 0 34px; display: grid; place-items: center; border-radius: 9px; border: 1px solid var(--line); background: var(--panel); color: var(--accent); }
.picker-custom .input { height: 34px; }
@media (max-width: 560px) { .picker-grid { grid-template-columns: repeat(auto-fill, minmax(34px, 1fr)); } .pcell { height: 34px; } }
</style>
