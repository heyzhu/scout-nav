<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SiteFooter from '../components/SiteFooter.vue'
import { useAppStore } from '../stores/app'

const route = useRoute()
const router = useRouter()
const store = useAppStore()
const tabs = [
  { path: '/admin/settings', icon: '⚙', label: '设置' },
  { path: '/admin/inbox', icon: '⌂', label: '收件箱' },
  { path: '/admin/data', icon: '▣', label: '检测与备份' },
  { path: '/admin/logs', icon: '≡', label: '运行日志' },
  { path: '/admin/releases', icon: '⇩', label: '客户端发布' },
]
const current = computed(() => tabs.find(t => t.path === route.path)?.label || '管理')

async function logout() {
  await store.logout()
  router.push('/')
}
</script>

<template>
  <div class="admin-shell">
    <header class="topbar">
      <div class="page-title">管理</div>
      <div class="topbar-spacer"></div>
      <div class="page-sub">{{ current }}</div>
      <router-link to="/" class="btn btn-sm btn-primary">返回导航页</router-link>
      <button class="btn btn-sm btn-ghost" title="退出管理" @click="logout">退出</button>
    </header>
    <nav class="tabs">
      <router-link v-for="t in tabs" :key="t.path" :to="t.path" class="tab" :class="{ active: route.path === t.path }">
        <span>{{ t.icon }}</span>{{ t.label }}
      </router-link>
    </nav>
    <div class="page admin-page"><router-view /></div>
    <div class="admin-foot"><SiteFooter /></div>
  </div>
</template>

<style scoped>
.admin-shell { min-height: 100vh; display: flex; flex-direction: column; }
.admin-page { flex: 1; width: 100%; }
.admin-foot { padding: 0 34px 18px; }
.tabs { display: flex; gap: 4px; padding: 0 34px; border-bottom: 1px solid var(--line); background: var(--panel); overflow-x: auto; }
.tab { display: inline-flex; align-items: center; gap: 7px; padding: 11px 15px; color: var(--ink-soft); font-weight: 560; white-space: nowrap; border-bottom: 2px solid transparent; }
.tab:hover { color: var(--accent); }
.tab.active { color: var(--accent); border-bottom-color: var(--accent); }
.page { padding-top: 24px; }
@media (max-width: 720px) { .tabs, .page, .admin-foot { padding-left: 16px; padding-right: 16px; } }
</style>
