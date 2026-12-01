<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api } from '../api'
import { useAppStore } from '../stores/app'
import type { AgentLog } from '../types'

const store = useAppStore()
const logs = ref<AgentLog[]>([])
const loading = ref(true)
const agentType = ref('')
const level = ref('')
const hostname = ref('')
const since = ref('')
const autoRefresh = ref(false)
let timer: number | undefined

async function load() {
  loading.value = true
  try {
    logs.value = await api.agentLogs({
      agent_type: agentType.value,
      level: level.value,
      hostname: hostname.value,
      since: since.value ? new Date(since.value).toISOString().slice(0, 19).replace('T', ' ') : '',
      limit: 300,
    })
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { loading.value = false }
}
function toggleAuto() {
  autoRefresh.value = !autoRefresh.value
  if (autoRefresh.value) timer = window.setInterval(load, 10000)
  else if (timer) { clearInterval(timer); timer = undefined }
}
function clearLogs() {
  store.toast('确定清空全部运行日志？', 'error')
  // 二次确认：再用一次 toast 提示操作入口，避免误清空后无法找回
  if (!window.confirm('确定清空全部采集端运行日志？此操作不可撤销。')) return
  api.clearAgentLogs().then(() => { store.toast('日志已清空'); load() }).catch(e => store.toast((e as Error).message, 'error'))
}
function levelClass(l: string) { return l === 'error' ? 'lv-error' : l === 'warn' ? 'lv-warn' : 'lv-info' }
onMounted(load)
onBeforeUnmount(() => { if (timer) clearInterval(timer) })
</script>

<template>
  <section class="panel">
    <header class="log-head">
      <h2>采集端运行日志</h2>
      <div class="grow"></div>
      <button class="btn btn-sm" :class="{ 'btn-primary': autoRefresh }" @click="toggleAuto">{{ autoRefresh ? '自动刷新中' : '自动刷新' }}</button>
      <button class="btn btn-sm" @click="load">刷新</button>
      <button class="btn btn-sm btn-danger" @click="clearLogs">清空</button>
    </header>
    <div class="filters">
      <select v-model="agentType" class="select" @change="load">
        <option value="">全部来源</option><option value="extension">浏览器扩展</option><option value="tauri">桌面客户端</option>
      </select>
      <select v-model="level" class="select" @change="load">
        <option value="">全部级别</option><option value="info">info</option><option value="warn">warn</option><option value="error">error</option>
      </select>
      <input v-model="hostname" class="input" placeholder="主机名包含…" @keyup.enter="load" />
      <input v-model="since" type="datetime-local" class="input" @change="load" />
      <button class="btn btn-sm" @click="load">筛选</button>
    </div>
    <div v-if="loading" class="loading"><span class="spin"></span>加载中</div>
    <div v-else-if="!logs.length" class="empty">暂无日志记录</div>
    <div v-else class="log-list">
      <div v-for="l in logs" :key="l.id" class="log-row">
        <span class="log-time">{{ l.created_at }}</span>
        <span class="log-level" :class="levelClass(l.level)">{{ l.level }}</span>
        <span class="log-source">{{ l.agent_type === 'extension' ? '扩展' : l.agent_type === 'tauri' ? '客户端' : l.agent_type }}</span>
        <span class="log-host">{{ l.hostname }}</span>
        <span class="log-msg">{{ l.message }}</span>
      </div>
    </div>
    <p class="log-note">最多显示 300 条。采集端关键事件（扫描、上传、授权、同步）会自动上报；这里只读，不改动业务数据。</p>
  </section>
</template>

<style scoped>
.panel { padding: 18px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius); }
.log-head { display: flex; align-items: center; gap: 8px; margin-bottom: 14px; flex-wrap: wrap; }
.log-head h2 { margin: 0; font-size: 16px; }
.grow { flex: 1; }
.filters { display: flex; gap: 8px; margin-bottom: 14px; flex-wrap: wrap; }
.filters .select { width: 140px; }
.filters .input { width: 180px; }
.log-list { display: flex; flex-direction: column; gap: 2px; max-height: 62vh; overflow: auto; border: 1px solid var(--line); border-radius: 10px; }
.log-row { display: flex; align-items: flex-start; gap: 10px; padding: 7px 10px; font-size: 12px; border-bottom: 1px solid var(--line); }
.log-row:last-child { border-bottom: 0; }
.log-row:hover { background: var(--panel-soft); }
.log-time { flex: 0 0 150px; color: var(--muted); font-family: ui-monospace, monospace; font-size: 11px; }
.log-level { flex: 0 0 46px; font-weight: 700; font-size: 11px; }
.lv-info { color: var(--accent); }
.lv-warn { color: var(--warn); }
.lv-error { color: var(--danger); }
.log-source { flex: 0 0 48px; color: var(--ink-soft); }
.log-host { flex: 0 0 120px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.log-msg { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.log-note { color: var(--muted); font-size: 11px; margin: 12px 0 0; }
@media (max-width: 720px) {
  .log-time { flex-basis: 118px; }
  .log-host { display: none; }
}
</style>
