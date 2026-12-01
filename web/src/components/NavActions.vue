<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useAppStore } from '../stores/app'

withDefaults(defineProps<{ vertical?: boolean }>(), { vertical: false })
const emit = defineEmits<{ appearance: []; add: []; download: [] }>()

const store = useAppStore()
const router = useRouter()

async function logout() {
  await store.logout()
  router.push('/')
}
</script>

<template>
  <nav class="nav-actions" :class="{ vertical }" aria-label="导航操作">
    <template v-if="store.status.authenticated">
      <button class="nav-action" @click="emit('appearance')">调整界面</button>
      <button class="nav-action" @click="emit('add')">添加网站</button>
      <button class="nav-action" @click="emit('download')">斥候下载</button>
      <router-link to="/admin" class="nav-action">后台管理</router-link>
      <button class="nav-action nav-action-quiet" @click="logout">退出管理</button>
    </template>
    <template v-else>
      <button class="nav-action" @click="emit('download')">斥候下载</button>
      <router-link to="/login" class="nav-action nav-action-primary">管理登录</router-link>
    </template>
  </nav>
</template>

<style scoped>
.nav-actions { display: flex; align-items: center; gap: 7px; flex-wrap: wrap; }
.nav-actions.vertical { flex-direction: column; align-items: stretch; gap: 6px; flex-wrap: nowrap; }
.nav-action { display: inline-flex; align-items: center; justify-content: center; height: 34px; padding: 0 13px; border: 1px solid var(--line); border-radius: 999px; background: color-mix(in srgb, var(--panel) 76%, transparent); color: var(--ink-soft); font-size: 12.5px; font-weight: 560; line-height: 1; white-space: nowrap; text-decoration: none; backdrop-filter: blur(10px); transition: all .16s var(--ease); }
.nav-actions.vertical .nav-action { height: 36px; border-radius: var(--radius-sm); justify-content: flex-start; padding: 0 12px; }
.nav-action:hover { color: var(--accent); border-color: var(--accent); background: var(--accent-soft); }
.nav-action-primary { color: var(--accent-ink); background: var(--accent); border-color: var(--accent); }
.nav-action-primary:hover { color: var(--accent-ink); background: var(--accent); filter: brightness(1.06); }
.nav-action-quiet { color: var(--muted); }
.nav-action-quiet:hover { color: var(--danger); border-color: color-mix(in srgb, var(--danger) 40%, var(--line)); background: var(--danger-soft); }
@media (max-width: 560px) {
  .nav-actions { gap: 4px; }
  .nav-action { height: 32px; padding: 0 9px; font-size: 11.5px; }
}
</style>
