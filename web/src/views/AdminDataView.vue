<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { api } from '../api'
import { useAppStore } from '../stores/app'
import type { LinkCheckItem, LinkStatus } from '../types'

const store = useAppStore()
const restoreFile = ref<File | null>(null)
const favState = ref<{ running: boolean; total: number; done: number; found: number }>({ running: false, total: 0, done: 0, found: 0 })
let favTimer: number | undefined
const emptyState = { running: false, total: 0, done: 0, started_at: '' }
const linkState = ref<LinkStatus>({ state: { ...emptyState }, dead: 0, items: [] })
const deadOpen = ref(false)
const detail = ref<LinkCheckItem | null>(null)
const confirmBox = ref<{ title: string; text: string; run: () => Promise<void> } | null>(null)
const busy = ref(false)
let pollTimer: number | undefined

const checkInfo = computed(() => linkState.value.state)
const deadCount = computed(() => linkState.value.dead)
const skipCount = computed(() => linkState.value.items.filter(i => i.status === 'skip').length)
const deadItems = computed<LinkCheckItem[]>(() => linkState.value.items.filter(i => i.status === 'dead'))
const warnItems = computed<LinkCheckItem[]>(() => linkState.value.items.filter(i => i.status === 'warn'))

function pickRestore(e: Event) {
  restoreFile.value = (e.target as HTMLInputElement).files?.[0] || null
}
function poll() {
  if (pollTimer) return
  pollTimer = window.setInterval(async () => {
    try {
      const s = await api.linkStatus()
      linkState.value = s
      if (!s.state?.running) { clearInterval(pollTimer); pollTimer = undefined }
    } catch { /* ignore */ }
  }, 1500)
}
onBeforeUnmount(() => {
  if (pollTimer) clearInterval(pollTimer)
  if (favTimer) clearInterval(favTimer)
})

async function loadFavStatus() {
  try { favState.value = await api.faviconStatus() } catch { /* ignore */ }
}
function pollFav() {
  if (favTimer) return
  favTimer = window.setInterval(async () => {
    try {
      const s = await api.faviconStatus()
      favState.value = s
      if (!s.running) {
        clearInterval(favTimer); favTimer = undefined
        await store.refresh()
        store.toast(`图标抓取完成：${s.found}/${s.total} 个成功`)
      }
    } catch { /* ignore */ }
  }, 1500)
}
async function fetchAllIcons() {
  try { await api.fetchAllFavicons(); pollFav(); store.toast('已开始抓取图标') }
  catch (e) { store.toast((e as Error).message, 'error') }
}
loadFavStatus()

function doRestore() {
  if (!restoreFile.value) { store.toast('请选择备份文件', 'error'); return }
  confirmBox.value = {
    title: '恢复备份',
    text: '恢复会用备份内容覆盖当前全部分类、书签、设置与版本公告。系统会先自动备份当前库，但覆盖后无法在页面撤销。',
    run: async () => {
      busy.value = true
      try {
        const r = await api.restoreBackup(restoreFile.value!)
        store.toast(`恢复完成，安全备份：${r.safety_backup}`)
        restoreFile.value = null
        await store.refresh()
      } finally { busy.value = false }
    },
  }
}
async function checkLinks() {
  try {
    await api.checkLinks()
    poll()
    store.toast('链接检测已开始，内网地址会自动跳过')
  } catch (e) { store.toast((e as Error).message, 'error') }
}
async function loadStatus() {
  try { linkState.value = await api.linkStatus() }
  catch (e) { store.toast((e as Error).message, 'error') }
}
loadStatus()

function reasonText(it: LinkCheckItem) {
  if (it.http_code === 404) return '404 页面不存在'
  if (it.http_code === 410) return '410 已删除'
  if (it.status === 'warn') return '超时 / 无法连接'
  if (it.http_code === 0) return '域名解析失败'
  return `HTTP ${it.http_code}`
}
function openDetail(it: LinkCheckItem) { detail.value = it }

function askDelete(it: LinkCheckItem) {
  confirmBox.value = {
    title: '删除网址',
    text: `从导航页删除「${it.title}」？该操作不可恢复。`,
    run: async () => {
      await api.deleteBookmark(it.id)
      store.toast('已删除')
      detail.value = null
      await loadStatus()
      await store.refresh()
    },
  }
}

async function runConfirm() {
  const c = confirmBox.value
  if (!c) return
  try { await c.run(); confirmBox.value = null }
  catch (e) { store.toast((e as Error).message, 'error') }
}
</script>

<template>
  <div class="grid">
    <section class="panel block">
      <h2 class="section-title">导出与备份</h2>
      <div class="actions">
        <a class="btn" :href="api.exportUrl('html')">导出 HTML</a>
        <a class="btn" :href="api.exportUrl('json')">导出 JSON</a>
        <a class="btn" :href="api.backupUrl()">全量备份</a>
      </div>
      <div class="divider"></div>
      <div class="field"><label>恢复备份（会覆盖当前数据，系统先自动备份）</label><input type="file" accept=".json" class="input" @change="pickRestore" /></div>
      <button class="btn btn-danger" :disabled="busy" @click="doRestore">恢复备份</button>
    </section>

    <section class="panel block">
      <h2 class="section-title">链接检测</h2>
      <div class="metrics">
        <button class="metric-btn" :disabled="!deadCount && !warnItems.length" title="查看失效链接明细" @click="deadOpen = true">
          <div class="big" :class="{ danger: deadCount > 0 }">{{ deadCount }}</div>
          <div class="note">失效链接{{ deadCount || warnItems.length ? ' · 点击查看' : '' }}</div>
        </button>
        <div>
          <div class="big">{{ checkInfo.done }}/{{ checkInfo.total }}</div>
          <div class="note">检测进度</div>
        </div>
        <div v-if="skipCount">
          <div class="big">{{ skipCount }}</div>
          <div class="note">内网已跳过</div>
        </div>
        <button v-if="warnItems.length" class="metric-btn" title="查看无法确认的链接" @click="deadOpen = true">
          <div class="big">{{ warnItems.length }}</div>
          <div class="note">无法确认 · 点击查看</div>
        </button>
      </div>
      <div class="hint">判定规则：先 HEAD，不通再用 GET 复核并重试一次；只有 404/410 或域名解析失败才算失效，401/403/429/5xx 视为站点存活，超时/被拦截单独记为「无法确认」；内网与本机地址直接跳过。</div>
      <div class="btn-row">
        <button class="btn" :disabled="checkInfo.running" @click="checkLinks">
          <span v-if="checkInfo.running" class="spin"></span>
          {{ checkInfo.running ? '检测中' : '开始检测' }}
        </button>
        <button class="btn" @click="loadStatus">刷新状态</button>
      </div>
      <div class="divider"></div>
      <div class="metrics">
        <div><div class="big">{{ favState.done }}/{{ favState.total }}</div><div class="note">图标抓取进度</div></div>
        <div><div class="big">{{ favState.found }}</div><div class="note">已获取图标</div></div>
      </div>
      <button class="btn" :disabled="favState.running" @click="fetchAllIcons">{{ favState.running ? '抓取中' : '一键抓取图标' }}</button>
    </section>
  </div>

  <div class="modal-backdrop" v-if="deadOpen" @click.self="deadOpen = false">
    <div class="modal" style="max-width:660px">
      <h3>失效链接 · {{ deadItems.length }}<span v-if="warnItems.length" class="sub">（另有 {{ warnItems.length }} 条无法确认）</span></h3>
      <div class="hint" style="margin-top:-8px">检测时间：{{ checkInfo.started_at || '—' }}。点任意一行查看详情，也可直接删除。</div>
      <div v-if="!deadItems.length && !warnItems.length" class="empty" style="padding:20px 0">没有失效链接</div>
      <div v-else class="dead-list">
        <div v-for="it in deadItems" :key="it.id" class="dead-row" role="button" tabindex="0" @click="openDetail(it)" @keyup.enter="openDetail(it)">
          <div class="dead-main">
            <div class="dead-title">{{ it.title }}</div>
            <div class="dead-url">{{ it.url }}</div>
          </div>
          <div class="dead-meta">
            <span class="badge danger">{{ reasonText(it) }}</span>
            <span class="note">{{ it.checked_at.slice(5, 16) }}</span>
          </div>
          <button class="btn btn-sm btn-danger" @click.stop="askDelete(it)">删除</button>
        </div>
        <div v-if="warnItems.length" class="warn-split">以下链接服务器连不上，但不代表失效（可能限流、需登录或被拦截），建议手动确认</div>
        <div v-for="it in warnItems" :key="'w' + it.id" class="dead-row warn" role="button" tabindex="0" @click="openDetail(it)" @keyup.enter="openDetail(it)">
          <div class="dead-main">
            <div class="dead-title">{{ it.title }}</div>
            <div class="dead-url">{{ it.url }}</div>
          </div>
          <div class="dead-meta">
            <span class="badge warn">{{ reasonText(it) }}</span>
            <span class="note">{{ it.checked_at.slice(5, 16) }}</span>
          </div>
          <button class="btn btn-sm btn-danger" @click.stop="askDelete(it)">删除</button>
        </div>
      </div>
      <div class="modal-foot">
        <button class="btn" @click="deadOpen = false">关闭</button>
        <button class="btn btn-primary" :disabled="checkInfo.running" @click="deadOpen = false; checkLinks()">重新检测</button>
      </div>
    </div>
  </div>

  <div class="modal-backdrop" v-if="detail" @click.self="detail = null">
    <div class="modal" style="max-width:520px">
      <h3>链接详情</h3>
      <div class="detail-title">{{ detail.title }}</div>
      <div class="detail-row"><span>网址</span><a :href="detail.url" target="_blank" rel="noopener noreferrer">{{ detail.url }}</a></div>
      <div class="detail-row"><span>检测结果</span><span class="badge" :class="detail.status === 'dead' ? 'danger' : 'warn'">{{ reasonText(detail) }}</span></div>
      <div class="detail-row"><span>状态码</span><span>{{ detail.http_code || '无响应' }}</span></div>
      <div class="detail-row"><span>检测时间</span><span>{{ detail.checked_at || '—' }}</span></div>
      <div class="detail-row"><span>书签编号</span><span>#{{ detail.id }}</span></div>
      <div class="modal-foot">
        <button class="btn" @click="detail = null">关闭</button>
        <button class="btn btn-danger" @click="askDelete(detail)">删除这个网址</button>
      </div>
    </div>
  </div>

  <div class="modal-backdrop" v-if="confirmBox" @click.self="confirmBox = null">
    <div class="modal" style="max-width:380px">
      <h3>{{ confirmBox.title }}</h3>
      <div style="color:var(--ink-soft)">{{ confirmBox.text }}</div>
      <div class="modal-foot"><button class="btn" @click="confirmBox = null">取消</button><button class="btn btn-danger" @click="runConfirm">确定</button></div>
    </div>
  </div>
</template>

<style scoped>
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 18px; align-items: start; }
.block { padding: 22px; }
.section-title { font-size: 15px; margin: 0 0 18px; font-weight: 650; }
.actions { display: flex; flex-wrap: wrap; gap: 8px; }
.metrics { display: flex; gap: 24px; margin-bottom: 12px; align-items: flex-start; flex-wrap: wrap; }
.big { font-size: 26px; font-weight: 700; line-height: 1.2; }
.big.danger { color: var(--danger); }
.note { color: var(--muted); font-size: 11px; }
.metric-btn { padding: 0; border: 0; background: transparent; text-align: left; cursor: pointer; }
.metric-btn:disabled { cursor: default; }
.metric-btn:not(:disabled):hover .big { text-decoration: underline; }
.hint { color: var(--muted); font-size: 11.5px; line-height: 1.7; margin-bottom: 12px; }
.btn-row { display: flex; flex-wrap: wrap; gap: 8px; }
.dead-list { display: flex; flex-direction: column; gap: 6px; max-height: 52vh; overflow: auto; }
.dead-row { display: flex; align-items: center; gap: 10px; padding: 9px 11px; border: 1px solid var(--line); border-radius: 9px; cursor: pointer; }
.dead-row:hover { border-color: var(--accent); background: var(--panel-soft); }
.dead-main { flex: 1; min-width: 0; }
.dead-title { font-size: 13px; font-weight: 590; }
.dead-url { color: var(--muted); font-size: 11px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.dead-meta { display: flex; flex-direction: column; align-items: flex-end; gap: 3px; flex: 0 0 auto; }
.dead-row.warn { opacity: .82; }
.warn-split { color: var(--muted); font-size: 11.5px; padding: 8px 2px 2px; }
h3 .sub { color: var(--muted); font-size: 12px; font-weight: 500; }
.detail-title { font-size: 15px; font-weight: 620; margin: -6px 0 14px; overflow-wrap: anywhere; }
.detail-row { display: flex; gap: 12px; padding: 7px 0; border-bottom: 1px solid var(--line); font-size: 12.5px; }
.detail-row > span:first-child { flex: 0 0 72px; color: var(--muted); }
.detail-row a { color: var(--accent); overflow-wrap: anywhere; }
@media (max-width: 900px) {
  .grid { grid-template-columns: 1fr; gap: 14px; }
  .block { padding: 16px; }
  .metrics { gap: 16px; }
  .big { font-size: 22px; }
  .dead-row { align-items: flex-start; flex-wrap: wrap; gap: 6px; }
  .dead-main { flex: 1 1 60%; }
  .dead-meta { flex-direction: row; align-items: center; gap: 8px; }
  .dead-row .btn { margin-left: auto; }
}
</style>
