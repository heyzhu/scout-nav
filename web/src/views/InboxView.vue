<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../api'
import { useAppStore } from '../stores/app'
import type { DuplicateEntry, DuplicateGroup, InboxDuplicateGroup, InboxItem, InboxMergeRecord, InboxStats } from '../types'

const store = useAppStore()
const stats = ref<InboxStats | null>(null)
const items = ref<InboxItem[]>([])
const status = ref<'pending' | 'ignored'>('pending')
const loading = ref(true)
const selected = ref<Set<number>>(new Set())
const targetCat = ref(0)
const collapsed = ref<Set<string>>(new Set())
const dupGroups = ref<DuplicateGroup[]>([])
const dupOpen = ref(false)
const dupBusy = ref(false)
const busy = ref(false)
const importOpen = ref(false)
const importFile = ref<File | null>(null)
const importing = ref(false)
const confirmBox = ref<{ title: string; text: string; run: () => Promise<void> } | null>(null)

// ── 筛选（持久化到 localStorage） ──────────────────────────
const FILTER_KEY = 'scout.inboxFilter'
const savedFilter = (() => {
  try { return JSON.parse(localStorage.getItem(FILTER_KEY) || '{}') as Record<string, string> } catch { return {} }
})()
const filterHost = ref(savedFilter.host || '')
const filterBrowser = ref(savedFilter.browser || '')
const filterDup = ref(savedFilter.dup || '')
watch([filterHost, filterBrowser, filterDup], () => {
  localStorage.setItem(FILTER_KEY, JSON.stringify({ host: filterHost.value, browser: filterBrowser.value, dup: filterDup.value }))
})

// ── 整组拖拽归类 ──────────────────────────────────────────
const dragging = ref<{ ids: number[]; label: string } | null>(null)
const dragOverCat = ref(0)

// ── 重复合并 ──────────────────────────────────────────────
const mergeOpen = ref(false)
const mergeGroups = ref<InboxDuplicateGroup[]>([])
const mergeChoice = ref<Record<string, number>>({})
const mergeBusy = ref(false)
const mergeRecords = ref<InboxMergeRecord[]>([])
const showMergeRecords = ref(false)

interface FolderGroup { key: string; folder: string; items: InboxItem[] }
interface BrowserGroup { key: string; label: string; folders: FolderGroup[] }
interface HostGroup { key: string; hostname: string; browsers: BrowserGroup[] }

// 应用筛选后的条目才参与分组
const filtered = computed(() => items.value.filter(it => {
  if (filterHost.value && it.hostname !== filterHost.value) return false
  if (filterBrowser.value && it.browser_name !== filterBrowser.value) return false
  if (filterDup.value === 'dup' && !it.duplicate) return false
  if (filterDup.value === 'clean' && it.duplicate) return false
  return true
}))

const hostOptions = computed(() => Array.from(new Set(items.value.map(i => i.hostname))).sort())
const browserOptions = computed(() => Array.from(new Set(items.value.map(i => i.browser_name))).sort())

const groups = computed<HostGroup[]>(() => {
  const tree = new Map<string, Map<string, Map<string, InboxItem[]>>>()
  for (const it of filtered.value) {
    const browser = `${it.browser_name}${it.profile ? ' · ' + it.profile : ''}`
    if (!tree.has(it.hostname)) tree.set(it.hostname, new Map())
    const bmap = tree.get(it.hostname)!
    if (!bmap.has(browser)) bmap.set(browser, new Map())
    const fmap = bmap.get(browser)!
    const folder = it.folder_path || '未分组'
    if (!fmap.has(folder)) fmap.set(folder, [])
    fmap.get(folder)!.push(it)
  }
  return Array.from(tree, ([hostname, bmap]) => ({
    key: hostname, hostname,
    browsers: Array.from(bmap, ([label, fmap]) => ({
      key: `${hostname}/${label}`, label,
      folders: Array.from(fmap, ([folder, list]) => ({ key: `${hostname}/${label}/${folder}`, folder, items: list })),
    })),
  }))
})

const dupCounts = computed(() => {
  const map = new Map<number, number>()
  for (const g of dupGroups.value) {
    for (const item of g.items) if (item.kind === 'inbox') map.set(item.id, g.count)
  }
  return map
})

// 只保留与收件箱有关的重复组
const dupInboxGroups = computed(() => dupGroups.value.filter(g => g.items.some(i => i.kind === 'inbox')))
const dupInboxRows = computed(() => dupInboxGroups.value.reduce((n, g) => n + g.items.filter(i => i.kind === 'inbox').length, 0))

function entryKey(e: DuplicateEntry) { return `${e.kind}:${e.id}` }

function isOpen(key: string) { return !collapsed.value.has(key) }
function toggleKey(key: string) {
  const next = new Set(collapsed.value)
  if (next.has(key)) next.delete(key); else next.add(key)
  collapsed.value = next
}

async function load() {
  loading.value = true
  try {
    // 只拉收件箱与统计；分类单独取，重复检测放后台，首屏不再等 4 个请求。
    const [list, s] = await Promise.all([api.inbox(status.value), api.inboxStats()])
    items.value = list
    stats.value = s
    selected.value = new Set()
    if (!store.categories.length) await store.refreshCategories()
    if (!targetCat.value && store.categories.length) targetCat.value = store.categories[0].id
    loadDup()
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { loading.value = false }
}
async function loadDup() {
  try { dupGroups.value = await api.duplicates() } catch { /* 重复检测失败不影响列表 */ }
}
onMounted(load)

function switchTab(key: 'pending' | 'ignored') { status.value = key; load() }

/** 点顶部统计数字直接切到对应标签，省掉一次「找标签」的动作。 */
function goTab(key: 'pending' | 'ignored') {
  if (status.value !== key) { status.value = key; load() }
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

function pickImport(e: Event) {
  importFile.value = (e.target as HTMLInputElement).files?.[0] || null
}
async function doImport() {
  if (!importFile.value) { store.toast('请选择 HTML 或 JSON 文件', 'error'); return }
  importing.value = true
  try {
    const r = await api.import(importFile.value)
    store.toast(`已进入收件箱 ${r.added} 条（跳过 ${r.skipped} 条）`)
    importFile.value = null
    importOpen.value = false
    status.value = 'pending'
    await load()
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { importing.value = false }
}

function toggleSelect(id: number) {
  const next = new Set(selected.value)
  if (next.has(id)) next.delete(id); else next.add(id)
  selected.value = next
}
function idsOfFolder(f: FolderGroup) { return f.items.map(i => i.id) }
function idsOfBrowser(b: BrowserGroup) { return b.folders.flatMap(f => f.items.map(i => i.id)) }
function idsOfHost(h: HostGroup) { return h.browsers.flatMap(b => idsOfBrowser(b)) }
function allSelected(ids: number[]) { return ids.length > 0 && ids.every(id => selected.value.has(id)) }
function someSelected(ids: number[]) { return ids.some(id => selected.value.has(id)) }
function toggleGroup(ids: number[]) {
  const next = new Set(selected.value)
  if (allSelected(ids)) ids.forEach(id => next.delete(id))
  else ids.forEach(id => next.add(id))
  selected.value = next
}
function clearSelection() { selected.value = new Set() }

async function changeOne(it: InboxItem, action: 'ignore' | 'restore' | 'delete') {
  if (action === 'delete') {
    confirmBox.value = {
      title: '删除条目', text: `从收件箱永久删除「${it.title}」？`, run: async () => {
        await api.batchInbox([it.id], 'delete')
        store.toast('已删除')
        await load()
      },
    }
    return
  }
  try { await api.patchInbox(it.id, action); await load() }
  catch (e) { store.toast((e as Error).message, 'error') }
}

async function batch(action: 'file' | 'ignore' | 'restore' | 'delete') {
  const ids = [...selected.value]
  if (!ids.length) return
  if (action === 'file' && targetCat.value <= 0) { store.toast('请先选择目标分类', 'error'); return }
  if (action === 'delete') {
    confirmBox.value = {
      title: '批量删除', text: `从收件箱永久删除选中的 ${ids.length} 项？`, run: async () => {
        const res = await api.batchInbox(ids, 'delete')
        store.toast(`已删除 ${res.done} 项`)
        await load()
      },
    }
    return
  }
  busy.value = true
  try {
    const res = await api.batchInbox(ids, action, targetCat.value)
    store.toast(`已处理 ${res.done} 项`)
    await load()
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { busy.value = false }
}

async function runConfirm() {
  const c = confirmBox.value
  if (!c) return
  try { await c.run(); confirmBox.value = null }
  catch (e) { store.toast((e as Error).message, 'error') }
}

async function openDup() {
  dupOpen.value = true
  try { dupGroups.value = await api.duplicates() }
  catch (e) { store.toast((e as Error).message, 'error') }
}
function runDedupe() {
  const n = dupInboxRows.value
  confirmBox.value = {
    title: '处理重复项',
    text: `将把 ${n} 条重复的收件箱条目设为「已忽略」，导航页数据不受影响。`,
    run: async () => {
      dupBusy.value = true
      try {
        const r = await api.inboxDedupe()
        store.toast(r.ignored ? `已忽略 ${r.ignored} 个重复项` : '没有需要处理的重复项')
        dupOpen.value = false
        await load()
      } finally { dupBusy.value = false }
    },
  }
}

// ── 拖拽整组文件夹进分类 ──────────────────────────────────
function onFolderDragStart(f: FolderGroup, e: DragEvent) {
  dragging.value = { ids: idsOfFolder(f), label: f.folder }
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', f.key)
  }
}
function onDragEnd() { dragging.value = null; dragOverCat.value = 0 }
function onCatDragOver(catId: number, e: DragEvent) {
  if (!dragging.value) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
  dragOverCat.value = catId
}
function onCatLeave(catId: number) { if (dragOverCat.value === catId) dragOverCat.value = 0 }
function onCatDrop(catId: number, e: DragEvent) {
  e.preventDefault()
  const d = dragging.value
  dragging.value = null
  dragOverCat.value = 0
  if (!d || !d.ids.length) return
  const cat = store.categories.find(c => c.id === catId)
  confirmBox.value = {
    title: '整组归类确认',
    text: `把文件夹「${d.label}」内的 ${d.ids.length} 条全部归入分类「${cat?.name || catId}」？`,
    run: async () => {
      const r = await api.batchInbox(d.ids, 'file', catId)
      store.toast(`已归类 ${r.done} 项`)
      await load()
    },
  }
}

// ── 重复项合并 ────────────────────────────────────────────
async function openMerge() {
  mergeOpen.value = true
  mergeBusy.value = true
  try {
    const [groups, recs] = await Promise.all([api.inboxDuplicates(), api.inboxMerges()])
    mergeGroups.value = groups
    mergeRecords.value = recs
    const choices: Record<string, number> = {}
    for (const g of groups) choices[g.key] = g.items[0]?.id || 0
    mergeChoice.value = choices
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { mergeBusy.value = false }
}
function keptOf(g: InboxDuplicateGroup) { return mergeChoice.value[g.key] || g.items[0]?.id || 0 }
async function doMerge(g: InboxDuplicateGroup) {
  const kept = keptOf(g)
  const ids = g.items.map(i => i.id).filter(id => id !== kept)
  if (!ids.length) return
  mergeBusy.value = true
  try {
    const r = await api.inboxMerge(kept, ids)
    store.toast(r.merged ? `已合并 ${r.merged} 项（可追溯）` : '没有可合并的条目')
    await openMerge()
    await load()
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { mergeBusy.value = false }
}
</script>

<template>
  <header class="topbar">
    <div class="tabs">
      <button class="tab" :class="{ on: status === 'pending' }" @click="switchTab('pending')">待整理</button>
      <button class="tab" :class="{ on: status === 'ignored' }" @click="switchTab('ignored')">已忽略</button>
    </div>
    <div class="topbar-spacer"></div>
    <button class="btn btn-sm" @click="openDup">检测重复<span v-if="dupInboxRows"> · {{ dupInboxRows }}</span></button>
    <button class="btn btn-sm" @click="openMerge">重复合并</button>
    <button class="btn btn-sm" @click="importOpen = !importOpen">导入书签</button>
  </header>

  <div class="page">
    <section v-if="importOpen" class="panel import-panel">
      <input type="file" accept=".html,.htm,.json" class="input" @change="pickImport" />
      <button class="btn btn-primary" :disabled="importing" @click="doImport">
        <span v-if="importing" class="spin"></span>导入到收件箱
      </button>
      <span class="import-hint">只进收件箱，不改导航</span>
    </section>

    <div class="stat-grid" v-if="stats">
      <button class="stat" :class="{ on: status === 'pending' }" title="查看待整理条目" @click="goTab('pending')">
        <div class="stat-num">{{ stats.pending }}</div><div class="stat-label">待整理</div>
      </button>
      <button class="stat" :class="{ on: status === 'ignored' }" title="查看已忽略条目" @click="goTab('ignored')">
        <div class="stat-num">{{ stats.ignored }}</div><div class="stat-label">已忽略</div>
      </button>
      <div class="stat static"><div class="stat-num">{{ stats.total }}</div><div class="stat-label">累计上传</div></div>
    </div>

    <div class="filter-bar">
      <span class="filter-label">筛选</span>
      <select v-model="filterHost" class="select"><option value="">全部主机</option><option v-for="h in hostOptions" :key="h" :value="h">{{ h }}</option></select>
      <select v-model="filterBrowser" class="select"><option value="">全部浏览器</option><option v-for="b in browserOptions" :key="b" :value="b">{{ b }}</option></select>
      <select v-model="filterDup" class="select">
        <option value="">全部状态</option><option value="dup">仅重复</option><option value="clean">仅不重复</option>
      </select>
      <button v-if="filterHost || filterBrowser || filterDup" class="btn btn-sm btn-ghost" @click="filterHost='';filterBrowser='';filterDup=''">清除筛选</button>
      <span class="filter-spacer"></span>
      <span class="filter-hint">拖动文件夹到下方分类可整组归类</span>
    </div>

    <div class="drop-zones" v-if="dragging">
      <span class="drop-label">放到分类：</span>
      <button v-for="c in store.categories" :key="c.id" class="drop-chip"
        :class="{ over: dragOverCat === c.id }"
        @dragover="onCatDragOver(c.id, $event)" @dragleave="onCatLeave(c.id)" @drop="onCatDrop(c.id, $event)">
        {{ c.name }}
      </button>
    </div>

    <div class="batch-bar" v-if="selected.size">
      <span>已选 {{ selected.size }} 项</span>
      <select v-model.number="targetCat" class="select"><option v-for="c in store.categories" :key="c.id" :value="c.id">{{ c.name }}</option></select>
      <button class="btn btn-primary btn-sm" :disabled="busy" @click="batch('file')">批量归类</button>
      <button v-if="status === 'pending'" class="btn btn-sm" @click="batch('ignore')">批量忽略</button>
      <button v-else class="btn btn-sm" @click="batch('restore')">批量恢复</button>
      <button class="btn btn-danger btn-sm" @click="batch('delete')">批量删除</button>
      <button class="btn btn-sm btn-ghost" @click="clearSelection">取消选择</button>
    </div>

    <div v-if="loading" class="loading"><span class="spin"></span>加载中</div>
    <div v-else-if="!items.length" class="empty"><div class="empty-mark">⌂</div>这里没有条目</div>

    <div v-for="host in groups" :key="host.key" class="host-group">
      <div class="group-head host-head" @click="toggleKey(host.key)">
        <input type="checkbox" :checked="allSelected(idsOfHost(host))" :indeterminate.prop="someSelected(idsOfHost(host)) && !allSelected(idsOfHost(host))"
          @click.stop @change="toggleGroup(idsOfHost(host))" />
        <span class="chev">{{ isOpen(host.key) ? '⌄' : '›' }}</span>
        <strong>{{ host.hostname }}</strong>
        <span class="count">{{ idsOfHost(host).length }}</span>
      </div>
      <div v-if="isOpen(host.key)" class="host-body">
        <div v-for="browser in host.browsers" :key="browser.key" class="browser-group">
          <div class="group-head browser-head" @click="toggleKey(browser.key)">
            <input type="checkbox" :checked="allSelected(idsOfBrowser(browser))" :indeterminate.prop="someSelected(idsOfBrowser(browser)) && !allSelected(idsOfBrowser(browser))"
              @click.stop @change="toggleGroup(idsOfBrowser(browser))" />
            <span class="chev">{{ isOpen(browser.key) ? '⌄' : '›' }}</span>
            <span class="browser-name">◈ {{ browser.label }}</span>
            <span class="count">{{ idsOfBrowser(browser).length }}</span>
          </div>
          <div v-if="isOpen(browser.key)">
            <div v-for="folder in browser.folders" :key="folder.key" class="folder-group">
              <div class="group-head folder-head" @click="toggleKey(folder.key)" draggable="true"
                @dragstart="onFolderDragStart(folder, $event)" @dragend="onDragEnd">
                <input type="checkbox" :checked="allSelected(idsOfFolder(folder))" :indeterminate.prop="someSelected(idsOfFolder(folder)) && !allSelected(idsOfFolder(folder))"
                  @click.stop @change="toggleGroup(idsOfFolder(folder))" />
                <span class="chev">{{ isOpen(folder.key) ? '⌄' : '›' }}</span>
                <span>▤ {{ folder.folder }}</span>
                <span class="drag-handle" title="拖动整组文件夹到分类">⠿</span>
                <span class="count">{{ folder.items.length }}</span>
              </div>
              <div v-if="isOpen(folder.key)" class="rows">
                <div v-for="it in folder.items" :key="it.id" class="ib-row">
                  <input type="checkbox" :checked="selected.has(it.id)" @change="toggleSelect(it.id)" />
                  <div class="row-main">
                    <a :href="it.url" target="_blank" rel="noopener noreferrer" class="row-title">{{ it.title }}</a>
                    <div class="row-url">{{ it.url }}</div>
                  </div>
                  <button v-if="dupCounts.get(it.id)" class="badge warn dup-badge" title="与导航页或其他条目重复" @click="openDup">
                    重复 ×{{ dupCounts.get(it.id) }}
                  </button>
                  <span class="row-time">{{ it.uploaded_at.slice(5, 16) }}</span>
                  <div class="row-actions">
                    <button v-if="status === 'pending'" class="btn btn-sm btn-ghost" @click="changeOne(it, 'ignore')">忽略</button>
                    <button v-else class="btn btn-sm" @click="changeOne(it, 'restore')">恢复</button>
                    <button class="btn btn-sm btn-ghost" title="删除" @click="changeOne(it, 'delete')">删除</button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>

  <div class="modal-backdrop" v-if="dupOpen" @click.self="dupOpen = false">
    <div class="modal" style="max-width:620px">
      <h3>重复检测</h3>
      <div class="dup-hint">共 {{ dupInboxGroups.length }} 组重复，涉及收件箱 {{ dupInboxRows }} 项。</div>
      <div class="dup-rule">
        <div>导航页已有的网址 → 收件箱内的重复项全部忽略</div>
        <div>导航页没有的网址 → 收件箱内保留最早一条，其余忽略</div>
        <div class="muted">只改收件箱状态，不会删除导航页数据。</div>
      </div>
      <div class="dup-list" v-if="dupInboxGroups.length">
        <div v-for="g in dupInboxGroups.slice(0, 60)" :key="g.key" class="dup-row">
          <span class="dup-count">×{{ g.count }}</span>
          <span class="dup-url">{{ g.items[0]?.url }}</span>
          <span class="dup-tags">
            <span v-if="g.items.some(i => i.kind === 'bookmark')" class="tag on">导航已有</span>
            <span v-else class="tag">仅收件箱</span>
          </span>
        </div>
      </div>
      <div v-else class="empty" style="padding:20px 0">没有检测到重复网址</div>
      <div class="modal-foot">
        <button class="btn" @click="dupOpen = false">关闭</button>
        <button class="btn btn-primary" :disabled="dupBusy || !dupInboxGroups.length" @click="runDedupe">
          <span v-if="dupBusy" class="spin"></span>一键处理重复
        </button>
      </div>
    </div>
  </div>

  <div class="modal-backdrop" v-if="mergeOpen" @click.self="mergeOpen = false">
    <div class="modal" style="max-width:680px">
      <h3>重复项合并</h3>
      <div class="dup-hint">按网址归一化分组，合并后被合并条目置为「已忽略」，并写入可追溯记录。与「一键处理重复」不同，这里由你指定保留哪一条。</div>
      <div v-if="mergeBusy" class="loading"><span class="spin"></span>加载中</div>
      <template v-else>
        <div class="merge-list" v-if="mergeGroups.length">
          <div v-for="g in mergeGroups" :key="g.key" class="merge-group">
            <div class="merge-group-head">
              <span class="dup-count">×{{ g.count }}</span>
              <span class="merge-url">{{ g.items[0]?.url }}</span>
            </div>
            <div class="merge-items">
              <label v-for="it in g.items" :key="it.id" class="merge-item">
                <input type="radio" :name="`keep-${g.key}`" :checked="keptOf(g) === it.id" @change="mergeChoice[g.key] = it.id" />
                <span class="merge-item-title">{{ it.title }}</span>
                <span class="merge-item-meta">{{ it.hostname }} · {{ it.browser }}</span>
              </label>
            </div>
            <button class="btn btn-sm btn-primary" :disabled="mergeBusy" @click="doMerge(g)">合并其余 {{ g.count - 1 }} 项</button>
          </div>
        </div>
        <div v-else class="empty" style="padding:16px 0">没有检测到收件箱内部重复项</div>

        <div class="merge-records" v-if="mergeRecords.length">
          <button class="link-btn" @click="showMergeRecords = !showMergeRecords">
            {{ showMergeRecords ? '收起' : '查看' }}合并追溯记录（{{ mergeRecords.length }}）
          </button>
          <div v-if="showMergeRecords" class="merge-rec-list">
            <div v-for="(r, i) in mergeRecords.slice(0, 50)" :key="i" class="merge-rec-row">
              <span>#{{ r.merged_id }} → #{{ r.kept_id }}</span>
              <span class="merge-rec-title">{{ r.kept_title }}</span>
              <span class="merge-rec-time">{{ r.merged_at }}</span>
            </div>
          </div>
        </div>
      </template>
      <div class="modal-foot"><button class="btn" @click="mergeOpen = false">关闭</button></div>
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
.tabs { display: flex; gap: 4px; }
.tab { padding: 7px 14px; border: 0; border-radius: 8px; background: transparent; color: var(--muted); font-weight: 560; }
.tab:hover { color: var(--ink); background: var(--panel-soft); }
.tab.on { background: var(--accent-soft); color: var(--accent); }
.import-panel { display: flex; align-items: center; gap: 10px; padding: 12px 14px; margin-bottom: 16px; flex-wrap: wrap; }
.import-panel .input { flex: 1; min-width: 220px; height: 34px; padding-top: 5px; }
.import-hint { color: var(--muted); font-size: 11px; }
.stat-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; margin-bottom: 20px; }
.stat { padding: 16px 18px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius); box-shadow: var(--shadow-sm); text-align: left; color: inherit; transition: border-color .16s, transform .16s; }
.stat.on { border-color: var(--accent); }
.stat:not(.static):hover { border-color: var(--accent); transform: translateY(-1px); }
.stat.static { cursor: default; }
.stat-num { font-size: 23px; font-weight: 680; letter-spacing: -.02em; }
.stat-label { color: var(--muted); font-size: 12px; margin-top: 2px; }
.filter-bar { display: flex; align-items: center; gap: 8px; padding: 10px 14px; margin-bottom: 14px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius); flex-wrap: wrap; }
.filter-label { font-size: 12px; color: var(--muted); font-weight: 600; }
.filter-bar .select { width: 148px; height: 32px; }
.filter-spacer { flex: 1; }
.filter-hint { font-size: 11px; color: var(--muted); }
.drop-zones { display: flex; align-items: center; gap: 8px; padding: 10px 14px; margin-bottom: 14px; background: var(--accent-soft); border: 1px dashed var(--accent); border-radius: var(--radius); flex-wrap: wrap; }
.drop-label { font-size: 12px; color: var(--accent); font-weight: 600; }
.drop-chip { padding: 6px 12px; border: 1px solid var(--line); border-radius: 16px; background: var(--panel); color: var(--ink); font-size: 12px; transition: background .15s, border-color .15s; }
.drop-chip.over { background: var(--accent); color: var(--panel); border-color: var(--accent); }
.drag-handle { color: var(--muted); cursor: grab; font-size: 15px; margin-left: 4px; }
.batch-bar { position: sticky; top: 74px; z-index: 6; display: flex; align-items: center; gap: 10px; padding: 10px 14px; margin-bottom: 16px; background: var(--panel); border: 1px solid var(--accent); border-radius: var(--radius); box-shadow: var(--shadow-md); flex-wrap: wrap; }
.batch-bar .select { width: 160px; height: 32px; }
.merge-list { display: flex; flex-direction: column; gap: 10px; max-height: 46vh; overflow: auto; margin-bottom: 12px; }
.merge-group { border: 1px solid var(--line); border-radius: 10px; padding: 10px 12px; }
.merge-group-head { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; }
.merge-url { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--muted); font-size: 12px; }
.merge-items { display: flex; flex-direction: column; gap: 4px; margin-bottom: 8px; }
.merge-item { display: flex; align-items: center; gap: 8px; padding: 5px 8px; border-radius: 6px; font-size: 12px; cursor: pointer; }
.merge-item:hover { background: var(--panel-soft); }
.merge-item-title { font-weight: 560; }
.merge-item-meta { margin-left: auto; color: var(--muted); font-size: 11px; }
.merge-records { margin-top: 10px; border-top: 1px solid var(--line); padding-top: 10px; }
.link-btn { border: 0; background: transparent; color: var(--accent); font-size: 12px; cursor: pointer; padding: 0; }
.merge-rec-list { margin-top: 8px; max-height: 160px; overflow: auto; display: flex; flex-direction: column; gap: 4px; }
.merge-rec-row { display: flex; gap: 10px; font-size: 11px; color: var(--muted); padding: 4px 6px; border-bottom: 1px solid var(--line); }
.merge-rec-title { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--ink-soft); }
.merge-rec-time { white-space: nowrap; }
.host-group { margin-bottom: 14px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius); overflow: hidden; }
.group-head { display: flex; align-items: center; gap: 8px; cursor: pointer; user-select: none; padding: 11px 15px; }
.host-head { font-size: 14px; border-bottom: 1px solid var(--line); }
.browser-head { padding-left: 28px; color: var(--ink-soft); background: var(--panel-soft); }
.folder-head { padding-left: 44px; color: var(--muted); font-size: 12.5px; }
.chev { width: 14px; color: var(--muted); }
.count { margin-left: auto; color: var(--muted); font-size: 11px; }
.rows { border-top: 1px solid var(--line); }
.ib-row { display: flex; align-items: center; gap: 12px; padding: 10px 15px 10px 62px; border-bottom: 1px solid var(--line); }
.ib-row:last-child { border-bottom: 0; }
.ib-row:hover { background: var(--panel-soft); }
.row-main { flex: 1; min-width: 0; }
.row-title { font-weight: 590; font-size: 13px; }
.row-title:hover { color: var(--accent); }
.row-url { color: var(--muted); font-size: 11px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.row-time { color: var(--muted); font-size: 11px; white-space: nowrap; }
.row-actions { display: flex; gap: 6px; }
.dup-badge { border: 0; cursor: pointer; white-space: nowrap; }
.dup-badge:hover { background: var(--warn); color: #fff; }
.dup-hint { color: var(--muted); font-size: 12px; margin: -8px 0 12px; }
.dup-rule { font-size: 12px; color: var(--ink-soft); line-height: 1.75; background: var(--panel-soft); border: 1px solid var(--line); border-radius: 10px; padding: 10px 12px; margin-bottom: 14px; }
.dup-rule .muted { color: var(--muted); }
.dup-list { display: flex; flex-direction: column; gap: 5px; max-height: 300px; overflow: auto; }
.dup-row { display: flex; align-items: center; gap: 10px; padding: 7px 10px; border: 1px solid var(--line); border-radius: 8px; font-size: 12px; }
.dup-count { flex: 0 0 auto; color: var(--warn); font-weight: 700; }
.dup-url { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--muted); }
.tag { flex: 0 0 auto; font-size: 10.5px; padding: 1px 7px; border-radius: 10px; border: 1px solid var(--line); color: var(--muted); }
.tag.on { color: var(--accent); border-color: var(--accent); background: var(--accent-soft); }
@media (max-width: 900px) {
  /* 手机上先整行放标签，按钮换到第二行右对齐，避免按钮跑到标签上面 */
  .topbar { flex-wrap: wrap; gap: 8px; justify-content: flex-end; }
  .tabs { flex: 1 1 100%; }
  .topbar-spacer { display: none; }
  .stat-grid { grid-template-columns: repeat(3, 1fr); gap: 8px; margin-bottom: 14px; }
  .stat { padding: 11px 12px; border-radius: 10px; }
  .stat-num { font-size: 20px; }
  .stat-label { font-size: 11px; }
  .filter-bar { padding: 10px; gap: 6px; }
  .filter-bar .select { flex: 1 1 calc(50% - 30px); width: auto; min-width: 0; }
  .filter-spacer { display: none; }
  .filter-hint { flex: 1 1 100%; }
  .drop-zones { padding: 10px; }
  .group-head { padding: 12px; gap: 7px; font-size: 13.5px; }
  .group-head input[type="checkbox"], .ib-row input[type="checkbox"] { width: 18px; height: 18px; flex: 0 0 18px; }
  .browser-head { padding-left: 20px; }
  .folder-head { padding-left: 28px; }
  /* 每条记录：手机上只留复选框与内容，操作统一交给底部批量条 */
  .ib-row { padding: 10px 12px; gap: 8px; flex-wrap: wrap; }
  .ib-row > input[type="checkbox"] { order: 0; }
  .row-main { flex: 1 1 0; order: 1; min-width: 0; }
  .dup-badge { order: 2; }
  .row-actions { display: none; }
  .row-time { display: none; }
  /* 批量操作条固定在底部，拇指可及，不再跟着页面滚走 */
  .batch-bar { position: fixed; left: 12px; right: 12px; bottom: 12px; top: auto; z-index: 40; gap: 8px; padding: 10px; box-shadow: var(--shadow-lg); }
  .batch-bar .select { width: 100%; height: 34px; flex: 1 1 100%; }
  .page { padding-bottom: 104px; }
  .dup-list { max-height: 40vh; }
  .import-panel { padding: 10px; }
  .import-panel .input { min-width: 0; flex: 1 1 100%; }
}
</style>
