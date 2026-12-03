<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Sortable from 'sortablejs'
import { withBase } from '../base'
import { api } from '../api'
import { openTileMenu } from '../ui'
import { useAppStore } from '../stores/app'
import type { Bookmark, Category, CategoryDraft, DuplicateEntry, DuplicateGroup, Release } from '../types'
import CategorySection from '../components/CategorySection.vue'
import CategoryForm from '../components/CategoryForm.vue'
import SiteFooter from '../components/SiteFooter.vue'
import NavActions from '../components/NavActions.vue'
import IconPicker from '../components/IconPicker.vue'
import AppIcon from '../components/AppIcon.vue'

const store = useAppStore()
const router = useRouter()
const route = useRoute()
const loading = ref(true)
const searchEl = ref<HTMLInputElement | null>(null)
const urlInputEl = ref<HTMLInputElement | null>(null)
const listEl = ref<HTMLElement | null>(null)
const railListEl = ref<HTMLElement | null>(null)
let catSortable: Sortable | null = null
let railSortable: Sortable | null = null
// 拖动结束后浏览器还会补一次 click，这里用时间戳挡掉，避免「拖完跳走」。
let railDragAt = 0
let clockTimer: number | undefined
let favTimer: number | undefined
let sizeTimer: number | undefined

const now = ref(new Date())
const clockTime = computed(() => now.value.toLocaleTimeString('zh-CN', { hour12: false }))
const clockDate = computed(() => now.value.toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric', weekday: 'short' }))

const catDialog = ref<{ mode: 'create' | 'edit'; id?: number; draft: CategoryDraft } | null>(null)
const markDialog = ref<{ mode: 'create' | 'edit'; id?: number; category_id: number; title: string; url: string; icon: string; description: string } | null>(null)
const confirmBox = ref<{ title: string; text: string; run: () => Promise<void> } | null>(null)
const busy = ref(false)
const noResults = ref(false)
const previewing = ref(false)
const noDead = new Set<number>()

const appearanceOpen = ref(false)
const downloadOpen = ref(false)
const release = ref<Release | null>(null)
const releaseLoading = ref(false)
const bgUrl = ref('')
const favState = ref<{ running: boolean; total: number; done: number; found: number }>({ running: false, total: 0, done: 0, found: 0 })
const dupGroups = ref<DuplicateGroup[]>([])
const dupDialog = ref<{ group: DuplicateGroup; keep: string } | null>(null)

const dupCounts = computed(() => {
  const map = new Map<number, number>()
  for (const g of dupGroups.value) {
    for (const item of g.items) if (item.kind === 'bookmark') map.set(item.id, g.count)
  }
  return map
})

/** 移动端每行个数：跟随「按钮大小」滑杆，从 4 列（滑杆最小）到 1 列（滑杆最大）。 */
const mCols = computed(() => {
  const w = store.appearance.tile_width
  if (w <= 176) return 4
  if (w <= 238) return 3
  if (w <= 330) return 2
  return 1
})

const tileSize = computed({
  get: () => store.appearance.tile_width,
  set: (v: number) => {
    store.appearance.tile_width = v
    store.applyAppearance()
    window.clearTimeout(sizeTimer)
    sizeTimer = window.setTimeout(() => store.updateAppearance({ tile_width: v }), 350)
  },
})

// 布局列数偏好：0 = 自适应（按按钮大小），2~6 = 固定列数，存服务端 ui_preferences
const columnPref = ref(0)
async function loadColumns() {
  try {
    const prefs = await api.uiPreferences()
    const n = Number(prefs.columns || 0)
    columnPref.value = [0, 2, 3, 4, 5, 6].includes(n) ? n : 0
    applyColumns()
  } catch { /* 未登录或接口失败时用默认自适应 */ }
}
function applyColumns() {
  document.documentElement.style.setProperty('--pc-cols', String(columnPref.value || 4))
}
async function setColumns(n: number) {
  columnPref.value = n
  applyColumns()
  try { await api.saveUiPreferences({ columns: String(n) }); store.toast(n ? `电脑端已设为每行 ${n} 列` : '电脑端已恢复自适应') }
  catch (e) { store.toast((e as Error).message, 'error') }
}

async function load() {
  // 已有数据先渲染，再在后台刷新，避免每次回导航页都空屏等接口。
  if (store.categories.length || store.bookmarks.length) loading.value = false
  try {
    await store.refresh(false)
    noResults.value = !!store.query.trim() && !store.filtered.length
    // 重复检测、图标抓取进度不参与首屏渲染，放到后台并行，不再串行阻塞。
    if (store.status.authenticated) {
      loadDuplicates()
      loadFavStatus()
    }
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { loading.value = false }
}

async function loadDuplicates() {
  try { dupGroups.value = await api.duplicates() } catch { /* ignore */ }
}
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
async function startFavicons() {
  try { await api.fetchAllFavicons(); pollFav(); store.toast('已开始抓取图标') }
  catch (e) { store.toast((e as Error).message, 'error') }
}

function entryKey(e: DuplicateEntry) { return `${e.kind}:${e.id}` }
function openDuplicates(b: Bookmark) {
  const group = dupGroups.value.find(g => g.items.some(i => i.kind === 'bookmark' && i.id === b.id))
  if (!group) return
  const keep = group.items.find(i => i.kind === 'bookmark') || group.items[0]
  dupDialog.value = { group, keep: entryKey(keep) }
}
function resolveDuplicates() {
  const d = dupDialog.value
  if (!d) return
  const keep = d.group.items.find(i => entryKey(i) === d.keep)
  if (!keep) return
  const drop = d.group.items.filter(i => entryKey(i) !== d.keep)
  ask('删除重复网址', `保留「${keep.title}」，删除其余 ${drop.length} 项？删除后无法恢复。`, async () => {
    busy.value = true
    try {
      const r = await api.resolveDuplicates(keep, drop)
      store.toast(`已删除 ${r.deleted} 个重复项`)
      dupDialog.value = null
      await load()
    } finally { busy.value = false }
  })
}

function onKey(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); void openPalette() }
  if (e.key === 'Escape') { catDialog.value = null; markDialog.value = null; confirmBox.value = null; dupDialog.value = null; appearanceOpen.value = false; downloadOpen.value = false; paletteOpen.value = false }
}

function jump(id: number) {
  const el = document.querySelector(`[data-cat="${id}"]`)
  el?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

/** 侧栏分类点击：拖拽刚结束的那一下不触发跳转。 */
function jumpRail(id: number) {
  if (Date.now() - railDragAt < 300) return
  jump(id)
}

/** 分类顺序变了：本地先同步，避免等接口回来再抖一次；失败则回读服务端。 */
async function saveCategoryOrder(ids: number[]) {
  if (ids.join(',') === store.categories.map(c => c.id).join(',')) return
  try {
    await api.reorderCategories(ids)
    const byId = new Map(store.categories.map(c => [c.id, c]))
    store.categories = ids.map(id => byId.get(id)!).filter(Boolean)
  } catch (e) { store.toast((e as Error).message, 'error'); await store.refresh() }
}

onMounted(async () => {
  clockTimer = window.setInterval(() => { now.value = new Date() }, 1000)
  await load()
  if (store.status.authenticated) loadColumns()
  if (route.query.dl === '1') openDownload()
  window.addEventListener('keydown', onKey)
  if (listEl.value) {
    catSortable = Sortable.create(listEl.value, {
      animation: 180, handle: '.cat-handle', ghostClass: 'drag-ghost',
      disabled: !store.status.authenticated,
      onEnd: async () => {
        const ids = Array.from(listEl.value!.children).map(el => Number((el as HTMLElement).dataset.cat)).filter(n => n > 0)
        await saveCategoryOrder(ids)
      },
    })
  }
  // 商务风格的左侧分类栏：整行可直接拖动排序（PC 才看得到，触屏无副作用）。
  if (railListEl.value) {
    railSortable = Sortable.create(railListEl.value, {
      animation: 160, draggable: '.rail-cat', ghostClass: 'rail-ghost', chosenClass: 'rail-chosen',
      disabled: !store.status.authenticated,
      onStart() { openTileMenu.value = null },
      onEnd: async (evt) => {
        railDragAt = Date.now()
        const ids = Array.from((evt.to as HTMLElement).children)
          .map(el => Number((el as HTMLElement).dataset.id))
          .filter(n => n > 0)
        await saveCategoryOrder(ids)
      },
    })
  }
})
watch(() => store.status.authenticated, v => {
  catSortable?.option('disabled', !v)
  railSortable?.option('disabled', !v)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKey)
  if (clockTimer) clearInterval(clockTimer)
  if (favTimer) clearInterval(favTimer)
  window.clearTimeout(sizeTimer)
  catSortable?.destroy()
  railSortable?.destroy()
})

function openCategory(c?: Category) {
  catDialog.value = c
    ? { mode: 'edit', id: c.id, draft: { name: c.name, icon: c.icon, private: c.private, limit_count: c.limit_count } }
    : { mode: 'create', draft: { name: '', icon: 'i:star', private: false, limit_count: 0 } }
}
async function saveCategory() {
  const d = catDialog.value
  if (!d || !d.draft.name.trim()) { store.toast('请填写分类名称', 'error'); return }
  busy.value = true
  try {
    const body = { name: d.draft.name.trim(), icon: d.draft.icon, private: d.draft.private, limit_count: d.draft.limit_count }
    if (d.mode === 'create') await api.createCategory(body)
    else await api.updateCategory(d.id!, body)
    await store.refresh(); catDialog.value = null
    store.toast(d.mode === 'create' ? '分类已添加' : '分类已更新')
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { busy.value = false }
}

async function logout() {
  await store.logout()
  router.push('/')
}

function openBookmark(b?: Bookmark) {
  const first = store.categories[0]?.id || 0
  markDialog.value = b
    ? { mode: 'edit', id: b.id, category_id: b.category_id, title: b.title, url: b.url, icon: b.icon, description: b.description }
    : { mode: 'create', category_id: first, title: '', url: '', icon: '', description: '' }
}

/** 从任意文本里取出网址：支持带 http(s)、裸域名、以及夹在文字里的链接。 */
function extractUrl(text: string): string {
  const raw = (text || '').trim()
  if (!raw) return ''
  const m = raw.match(/https?:\/\/[^\s"'<>]+/i)
  if (m) return m[0]
  const bare = raw.split(/\s+/)[0]
  if (/^[\w.-]+\.[a-z]{2,}([/:?#].*)?$/i.test(bare)) return `https://${bare}`
  return ''
}

/** 用服务端抓标题和图标：浏览器直连会被 CORS 拦，交给后端更可靠。 */
async function autoFill() {
  const d = markDialog.value
  if (!d || previewing.value) return
  const url = extractUrl(d.url)
  if (!url || !/^https?:\/\//i.test(url)) { store.toast('请先填写网站链接', 'error'); return }
  previewing.value = true
  try {
    const r = await api.preview(url)
    if (!d.title.trim() && r.title) d.title = r.title
    if (!d.icon.trim() && r.icon) d.icon = r.icon
    if (r.url && r.url !== d.url) d.url = r.url
    store.toast(r.title ? '已读取网站标题与图标' : '已读取网站图标，标题请手动填写')
  } catch (e) {
    store.toast((e as Error).message, 'error')
  } finally { previewing.value = false }
}

async function onUrlPaste(e: ClipboardEvent) {
  const d = markDialog.value
  if (!d) return
  const text = e.clipboardData?.getData('text') || ''
  const url = extractUrl(text)
  if (!url) return
  e.preventDefault()
  d.url = url
  // 粘贴只填网址；抓取标题与图标统一由「读取网站」按钮触发，避免重复请求。
}

async function saveBookmark() {
  const d = markDialog.value
  if (!d || !d.title.trim() || !/^https?:\/\//i.test(d.url.trim())) { store.toast('请填写标题和以 http(s) 开头的地址', 'error'); return }
  busy.value = true
  try {
    const payload = { category_id: d.category_id, title: d.title.trim(), url: d.url.trim(), icon: d.icon.trim(), description: d.description.trim() }
    if (d.mode === 'create') await api.createBookmark(payload)
    else await api.updateBookmark(d.id!, payload)
    await store.refresh(); markDialog.value = null
    store.toast(d.mode === 'create' ? '书签已添加' : '书签已更新')
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { busy.value = false }
}

async function fetchIcon(b: Bookmark) {
  try {
    const r = await api.fetchFavicon(b.id)
    store.toast(r.ok ? '图标已更新' : '未找到可用图标', r.ok ? 'ok' : 'error')
    await store.refresh()
  } catch (e) { store.toast((e as Error).message, 'error') }
}

async function uploadBg(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  if (!file) return
  try {
    const r = await api.uploadBackground(file)
    await store.updateAppearance({ background: r.url })
    bgUrl.value = r.url
  } catch (err) { store.toast((err as Error).message, 'error') }
}

function ask(title: string, text: string, run: () => Promise<void>) { confirmBox.value = { title, text, run } }
async function runConfirm() {
  const c = confirmBox.value
  if (!c) return
  try { await c.run(); confirmBox.value = null }
  catch (e) { store.toast((e as Error).message, 'error') }
}

function openDownload() {
  downloadOpen.value = true
  if (release.value || releaseLoading.value) return
  releaseLoading.value = true
  api.latestRelease()
    .then(r => { release.value = r })
    .catch(e => store.toast((e as Error).message, 'error'))
    .finally(() => { releaseLoading.value = false })
}
function downloadUrl(name: string) { return withBase(`/download/${encodeURIComponent(name)}`) }
function sizeText(n: number) {
  if (!n) return ''
  return n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`
}
async function copySha(text: string) {
  try { await navigator.clipboard.writeText(text); store.toast('校验值已复制') }
  catch { store.toast('复制失败', 'error') }
}

async function reorderCards(toCat: number, ids: number[], fromCat: number | null) {
  try {
    if (fromCat !== null) {
      for (const id of ids) {
        const b = store.bookmarks.find(x => x.id === id)
        if (b && b.category_id !== toCat) await api.updateBookmark(id, { ...b, category_id: toCat })
      }
    }
    await api.reorderBookmarks(toCat, ids)
    await store.refresh()
  } catch (e) { store.toast((e as Error).message, 'error'); await store.refresh() }
}

async function moveBookmarkTo(b: Bookmark, categoryId: number) {
  if (b.category_id === categoryId) return
  try {
    await api.updateBookmark(b.id, { ...b, category_id: categoryId })
    await store.refresh()
    const cat = store.categories.find(c => c.id === categoryId)
    store.toast(`已移动到「${cat?.name || categoryId}」`)
  } catch (e) { store.toast((e as Error).message, 'error') }
}

// ── Ctrl+K 命令面板 ────────────────────────────────────────
const paletteOpen = ref(false)
const paletteQuery = ref('')
const paletteInputEl = ref<HTMLInputElement | null>(null)
const paletteIndex = ref(0)
const paletteCategory = ref(0)

const paletteResults = computed(() => {
  const q = paletteQuery.value.trim().toLowerCase()
  const list = q
    ? store.bookmarks.filter(b => b.title.toLowerCase().includes(q) || b.url.toLowerCase().includes(q))
    : store.bookmarks.slice(0, 8)
  return list.slice(0, 12)
})
const paletteIsUrl = computed(() => /^https?:\/\/\S+$/i.test(paletteQuery.value.trim()))

async function openPalette() {
  if (!paletteOpen.value) {
    paletteOpen.value = true
    paletteQuery.value = ''
    paletteIndex.value = 0
    paletteCategory.value = store.categories[0]?.id || 0
    await nextTick()
    paletteInputEl.value?.focus()
  } else paletteOpen.value = false
}
function paletteMove(delta: number) {
  const n = paletteResults.value.length
  if (!n) return
  paletteIndex.value = (paletteIndex.value + delta + n) % n
}
function palettePick(b?: Bookmark) {
  const target = b || paletteResults.value[paletteIndex.value]
  if (!target) return
  paletteOpen.value = false
  window.open(target.url, '_blank', 'noopener,noreferrer')
}
async function paletteAdd() {
  const url = paletteQuery.value.trim()
  if (!/^https?:\/\//i.test(url)) { store.toast('请输入以 http(s) 开头的网址', 'error'); return }
  if (!paletteCategory.value) { store.toast('请先添加一个分类', 'error'); return }
  paletteOpen.value = false
  markDialog.value = { mode: 'create', category_id: paletteCategory.value, title: '', url, icon: '', description: '' }
  await nextTick()
  autoFill()
}
</script>

<template>
  <div class="home" :class="`style-${store.appearance.style}`" :style="{ '--m-cols': String(mCols) }">
    <aside class="home-rail">
      <div class="rail-brand">
        <span class="rail-mark"><AppIcon value="i:grid" :size="18" /></span>
        <span class="rail-name">{{ store.site.name || '斥候导航' }}</span>
      </div>
      <NavActions vertical @appearance="appearanceOpen = true" @add="openBookmark()" @download="openDownload" />
      <div class="rail-cats">
        <div class="rail-label">分类</div>
        <div ref="railListEl" class="rail-list">
          <button v-for="c in store.categories" :key="c.id" class="rail-cat" :data-id="c.id"
            :title="store.status.authenticated ? `${c.name}（按住可拖动排序）` : c.name" @click="jumpRail(c.id)">
            <span class="rail-ico"><AppIcon :value="c.icon || '◈'" :size="15" /></span>
            <span class="rail-cat-name">{{ c.name }}</span>
            <em>{{ (store.byCategory.get(c.id) || []).length }}</em>
          </button>
        </div>
      </div>
      <div class="rail-foot">{{ clockTime }}</div>
    </aside>

    <header class="home-head">
      <div class="head-clock" :title="`${clockDate} ${clockTime}`">
        <span class="head-time">{{ clockTime }}</span>
        <span class="head-date">{{ clockDate }}</span>
      </div>

      <div class="brand-block">
        <h1 class="site-name">{{ store.site.name || '斥候导航' }}</h1>
        <div class="brand-sub">{{ store.categories.length }} 个分类 · {{ store.bookmarks.length }} 个网址</div>
      </div>

      <div class="search hero-search">
        <span class="ico" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round">
            <circle cx="7" cy="7" r="4.6" />
            <path d="M10.4 10.4 14 14" />
          </svg>
        </span>
        <input ref="searchEl" v-model="store.query" placeholder="搜索标题或网址" @input="noResults = !!store.query.trim() && !store.filtered.length" />
      </div>

      <NavActions class="head-actions" @appearance="appearanceOpen = true" @add="openBookmark()" @download="openDownload" />
    </header>

    <main class="page home-page">
      <div v-if="loading" class="loading"><span class="spin"></span>加载中</div>
      <template v-else>
        <div v-if="noResults" class="empty"><div class="empty-mark">⌕</div>没有匹配的网址</div>
        <div v-else-if="!store.categories.length" class="empty">
          <div class="empty-mark">◈</div>
          <div style="margin-bottom:14px">还没有分类</div>
          <button v-if="store.status.authenticated" class="btn btn-primary" @click="openCategory()">添加第一个分类</button>
        </div>
        <div ref="listEl" v-else>
          <CategorySection v-for="c in store.categories" :key="c.id" :category="c" :items="store.byCategory.get(c.id) || []"
            :dead-ids="noDead" :dup-counts="dupCounts" :searching="!!store.query.trim()" :fixed-cols="columnPref > 0" :data-cat="c.id"
            @edit-cat="openCategory(c)" @remove-cat="ask('删除分类', `删除「${c.name}」及其下所有网址？`, async () => { await api.deleteCategory(c.id); await store.refresh(); store.toast('分类已删除') })"
            @edit-bookmark="openBookmark" @remove-bookmark="b => ask('删除书签', `删除「${b.title}」？`, async () => { await api.deleteBookmark(b.id); await store.refresh(); store.toast('书签已删除') })"
            @fetch-icon="fetchIcon" @show-duplicates="openDuplicates" @reorder-cards="reorderCards"
            @move-to="moveBookmarkTo" />
        </div>
      </template>
    </main>

    <SiteFooter />

    <div class="modal-backdrop" v-if="appearanceOpen" @click.self="appearanceOpen = false">
      <div class="modal" style="max-width:400px">
        <h3>调整界面</h3>
        <div class="panel-row"><span>明暗</span>
          <button class="chip" :class="{ on: store.appearance.theme === 'light' }" @click="store.updateAppearance({ theme: 'light' })">浅色</button>
          <button class="chip" :class="{ on: store.appearance.theme === 'dark' }" @click="store.updateAppearance({ theme: 'dark' })">深色</button>
        </div>
        <div class="panel-row"><span>风格</span>
          <button v-for="s in ([['minimal','极简'],['glass','毛玻璃'],['business','商务'],['anime','二次元']] as const)" :key="s[0]" class="chip"
            :class="{ on: store.appearance.style === s[0] }" @click="store.updateAppearance({ style: s[0] })">{{ s[1] }}</button>
        </div>
        <div class="panel-row"><span>每行个数</span>
          <button v-for="n in [0, 2, 3, 4, 5, 6]" :key="n" class="chip" :class="{ on: columnPref === n }" @click="setColumns(n)">{{ n === 0 ? '自适应' : n }}</button>
        </div>
        <div class="panel-row"><span>按钮大小</span><input class="range" type="range" min="120" max="420" step="2" :value="tileSize" @input="tileSize = Number(($event.target as HTMLInputElement).value)" /></div>
        <div class="panel-hint">电脑端以这里设置的每行个数为准；选「自适应」则按按钮大小换算，手机端始终按每行 {{ mCols }} 个。</div>
        <div class="panel-row"><span>图标</span><button class="chip" :disabled="favState.running" @click="startFavicons">{{ favState.running ? `${favState.done}/${favState.total}` : '一键抓取' }}</button></div>
        <div class="panel-row"><span>背景图</span><input type="file" accept="image/*" class="file-input" @change="uploadBg" /></div>
        <div class="panel-row"><input v-model="bgUrl" class="input" placeholder="或填写图片地址" /><button class="btn btn-sm" @click="store.updateAppearance({ background: bgUrl })">应用</button></div>
        <button class="btn btn-sm btn-ghost" @click="store.updateAppearance({ background: '' }); bgUrl = ''">清除背景</button>
        <div class="modal-foot"><button class="btn btn-primary" @click="appearanceOpen = false">完成</button></div>
      </div>
    </div>

    <div class="modal-backdrop" v-if="downloadOpen" @click.self="downloadOpen = false">
      <div class="modal" style="max-width:600px">
        <h3>下载斥候</h3>

        <div class="dl-sec">
          <div class="dl-sec-title">Windows 客户端<span class="dl-side-note">只能获取未登录浏览器的书签</span></div>
          <div v-if="releaseLoading" class="loading"><span class="spin"></span>加载中</div>
          <div v-else-if="release">
            <div class="dl-version">版本 {{ release.version }}<span v-if="release.published_at"> · {{ release.published_at }}</span></div>
            <div v-if="!release.assets.length && !release.file_name" class="dl-empty">客户端尚未发布</div>
            <div v-for="f in release.assets" :key="f.id" class="dl-asset">
              <div class="dl-main">
                <div class="dl-name">{{ f.label || '客户端' }} · {{ f.file_name }}</div>
                <div class="dl-meta">{{ sizeText(f.size) }}<span v-if="f.sha256"> · SHA-256 <code>{{ f.sha256.slice(0, 16) }}…</code></span></div>
              </div>
              <button v-if="f.sha256" class="btn btn-sm" @click="copySha(f.sha256)">校验值</button>
              <a class="btn btn-primary btn-sm" :href="downloadUrl(f.file_name)">下载</a>
            </div>
            <div v-if="release.file_name && !release.assets.length" class="dl-asset">
              <div class="dl-main"><div class="dl-name">{{ release.file_name }}</div></div>
              <a class="btn btn-primary btn-sm" :href="downloadUrl(release.file_name)">下载</a>
            </div>
            <div class="dl-tip">免安装版解压后双击 scout-agent.exe 运行；首次使用填写服务端地址与访问码。</div>
          </div>
        </div>

        <div class="dl-sec">
          <div class="dl-sec-title">浏览器扩展<span class="dl-side-note">可获取浏览器账号内书签</span></div>
          <div class="dl-ext-row">
            <span>Chromium 系（Chrome / Edge）</span>
            <a class="btn btn-sm btn-primary" :href="withBase('/extensions/scout-bookmark-chromium.zip')" download>下载 zip</a>
          </div>
          <div class="dl-ext-row">
            <span>Firefox</span>
            <a class="btn btn-sm btn-primary" :href="withBase('/extensions/scout-bookmark-firefox.zip')" download>下载 zip</a>
          </div>
          <div class="dl-tip">解压后打开浏览器扩展页，开启「开发者模式」点「加载已解压的扩展程序」选择解压出的文件夹；Firefox 用「从文件附加附加组件」选择 zip。首次打开填本站地址与访问码。</div>
        </div>

        <div class="modal-foot"><button class="btn" @click="downloadOpen = false">关闭</button></div>
      </div>
    </div>

    <div class="modal-backdrop" v-if="catDialog" @click.self="catDialog = null">
      <div class="modal">
        <h3>{{ catDialog.mode === 'create' ? '新建分类' : '编辑分类' }}</h3>
        <CategoryForm v-model="catDialog.draft" :busy="busy" @save="saveCategory" @cancel="catDialog = null" />
      </div>
    </div>

    <div class="modal-backdrop" v-if="markDialog" @click.self="markDialog = null">
      <div class="modal">
        <h3>{{ markDialog.mode === 'create' ? '添加网址' : '编辑网址' }}</h3>
        <div class="field">
          <label>网址</label>
          <div class="url-row">
            <input ref="urlInputEl" v-model="markDialog.url" class="input" placeholder="填入网站链接，再点右侧读取网站"
              @paste="onUrlPaste" @keyup.enter="autoFill" />
            <button class="btn btn-sm" type="button" :disabled="previewing" @click="autoFill">
              <span v-if="previewing" class="spin"></span>{{ previewing ? '读取中' : '读取网站' }}
            </button>
          </div>
          <div class="field-hint">点击「读取网站」自动抓取标题与图标，可再手动修改；内网地址无法抓取。</div>
        </div>
        <div class="field"><label>标题</label><input v-model="markDialog.title" class="input" /></div>
        <div class="row">
          <div class="field"><label>分类</label><select v-model.number="markDialog.category_id" class="select"><option v-for="c in store.categories" :key="c.id" :value="c.id">{{ c.name }}</option></select></div>
        </div>
        <div class="field">
          <label>图标（可选）</label>
          <IconPicker v-model="markDialog.icon" allow-image />
          <div class="field-hint">留空则下次抓取图标时自动补上。</div>
        </div>
        <div class="field"><label>备注</label><textarea v-model="markDialog.description" class="textarea"></textarea></div>
        <div class="modal-foot"><button class="btn" @click="markDialog = null">取消</button><button class="btn btn-primary" :disabled="busy" @click="saveBookmark">保存</button></div>
      </div>
    </div>

    <div class="modal-backdrop" v-if="dupDialog" @click.self="dupDialog = null">
      <div class="modal" style="max-width:560px">
        <h3>重复网址 · {{ dupDialog.group.count }} 项</h3>
        <div class="dup-hint">选择保留一个，其余将从导航页和收件箱删除。</div>
        <div class="dup-list">
          <label v-for="item in dupDialog.group.items" :key="entryKey(item)" class="dup-item" :class="{ keep: dupDialog.keep === entryKey(item) }">
            <input type="radio" v-model="dupDialog.keep" :value="entryKey(item)" />
            <span class="dup-kind">{{ item.kind === 'bookmark' ? '导航' : '收件箱' }}</span>
            <span class="dup-main"><strong>{{ item.title }}</strong><small>{{ item.url }}</small></span>
          </label>
        </div>
        <div class="modal-foot"><button class="btn" @click="dupDialog = null">取消</button><button class="btn btn-danger" :disabled="busy" @click="resolveDuplicates">删除其余</button></div>
      </div>
    </div>

    <div class="modal-backdrop palette-backdrop" v-if="paletteOpen" @click.self="paletteOpen = false">
      <div class="palette">
        <div class="palette-input-row">
          <span class="palette-icon">⌕</span>
          <input ref="paletteInputEl" v-model="paletteQuery" class="palette-input"
            placeholder="搜索书签、输入网址快速添加、回车打开…"
            @keydown.down.prevent="paletteMove(1)" @keydown.up.prevent="paletteMove(-1)"
            @keydown.enter.prevent="paletteIsUrl ? paletteAdd() : palettePick()" />
          <kbd class="palette-kbd">ESC</kbd>
        </div>
        <div class="palette-body">
          <template v-if="paletteIsUrl">
            <button class="palette-add" @click="paletteAdd">
              <span class="palette-add-mark">＋</span>
              <span>添加到「{{ store.categories.find(c => c.id === paletteCategory)?.name || '未选择' }}」</span>
              <code>{{ paletteQuery }}</code>
            </button>
            <div class="palette-cat-row" v-if="store.categories.length > 1">
              <span>分类</span>
              <select v-model.number="paletteCategory" class="select"><option v-for="c in store.categories" :key="c.id" :value="c.id">{{ c.name }}</option></select>
            </div>
          </template>
          <template v-else>
            <div class="palette-hint">{{ paletteQuery ? `找到 ${paletteResults.length} 项` : '最近书签' }}</div>
            <button v-for="(b, i) in paletteResults" :key="b.id" class="palette-result" :class="{ on: i === paletteIndex }"
              @mouseenter="paletteIndex = i" @click="palettePick(b)">
              <span class="palette-result-name">{{ b.title }}</span>
              <span class="palette-result-url">{{ b.url }}</span>
            </button>
            <div v-if="!paletteResults.length" class="palette-empty">没有匹配的书签，输入 http(s) 网址可直接添加</div>
          </template>
        </div>
        <div class="palette-foot"><span>↑↓ 选择</span><span>↵ 打开 / 添加</span><span>Ctrl+K 开关</span></div>
      </div>
    </div>

    <div class="modal-backdrop" v-if="confirmBox" @click.self="confirmBox = null">
      <div class="modal" style="max-width:380px">
        <h3>{{ confirmBox.title }}</h3>
        <div style="color:var(--ink-soft)">{{ confirmBox.text }}</div>
        <div class="modal-foot"><button class="btn" @click="confirmBox = null">取消</button><button class="btn btn-danger" @click="runConfirm">确定</button></div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.home { min-height: 100vh; display: flex; flex-direction: column; padding: 0 34px; max-width: 1440px; margin: 0 auto; width: 100%; box-sizing: border-box; overflow-x: clip; }
/* 头部用 grid 排：默认时钟左上、操作右上、站名与搜索居中；
   各风格只改 grid-template-areas，就能把同样的元素排成完全不同的一行/侧栏结构。 */
.home-head {
  padding: 24px 0 4px;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  grid-template-areas:
    "clock actions"
    "brand brand"
    "search search";
  align-items: center;
}
.head-clock { grid-area: clock; justify-self: start; display: inline-flex; align-items: center; gap: 7px; height: 34px; font-size: 12.5px; font-variant-numeric: tabular-nums; color: var(--muted); letter-spacing: .02em; }
.head-time { font-weight: 620; color: var(--ink-soft); }
.head-date { color: var(--muted); }
.head-actions { grid-area: actions; justify-self: end; z-index: 20; }
.brand-block { grid-area: brand; text-align: center; padding-top: 26px; }
.site-name { margin: 0; font-size: clamp(32px, 4.4vw, 54px); font-weight: 760; letter-spacing: .1em; line-height: 1.12; text-wrap: balance; }
.brand-sub { margin-top: 9px; color: var(--muted); font-size: 12px; letter-spacing: .08em; }
.hero-search { grid-area: search; justify-self: center; width: 100%; max-width: 780px; flex: none; margin: 22px auto 0; }
.hero-search input { height: 46px; padding: 0 16px 0 44px; border-radius: 14px; font-size: 14.5px; background: color-mix(in srgb, var(--panel) 82%, transparent); backdrop-filter: blur(12px); box-shadow: var(--shadow-sm); }
.hero-search .ico { top: 0; left: 15px; height: 46px; display: flex; align-items: center; font-size: 18px; z-index: 2; pointer-events: none; }
.home-page { flex: 1; width: 100%; max-width: none; padding: 26px 0 0; }
.home-rail { display: none; }
.panel-row { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--ink-soft); margin-bottom: 10px; }
.panel-row > span:first-child { width: 62px; flex: 0 0 62px; }
.panel-hint { color: var(--muted); font-size: 11px; line-height: 1.6; margin: -4px 0 12px; }
.chip { padding: 4px 9px; border: 1px solid var(--line); border-radius: 16px; background: var(--panel-soft); color: var(--muted); font-size: 11px; }
.chip:hover, .chip.on { background: var(--accent-soft); border-color: var(--accent); color: var(--accent); }
.chip:disabled { opacity: .55; cursor: default; }
.range { flex: 1; accent-color: var(--accent); }
.file-input { flex: 1; font-size: 11px; min-width: 0; }
.url-row { display: flex; gap: 8px; }
.url-row .input { flex: 1; min-width: 0; }
.url-row .btn { flex: 0 0 auto; }
.dl-version { color: var(--muted); font-size: 12px; margin: -6px 0 14px; }
.dl-empty { color: var(--muted); font-size: 13px; padding: 14px 0; }
.dl-asset { display: flex; align-items: center; gap: 10px; padding: 11px 0; border-top: 1px solid var(--line); }
.dl-main { flex: 1; min-width: 0; }
.dl-name { font-size: 13px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.dl-meta { color: var(--muted); font-size: 11px; margin-top: 3px; }
.dl-meta code { font-family: ui-monospace, monospace; }
.dl-tip { margin-top: 14px; color: var(--muted); font-size: 11.5px; line-height: 1.6; }
.dl-sec { margin-top: 16px; padding-top: 14px; border-top: 1px solid var(--line); }
.dl-sec:first-of-type { margin-top: 4px; padding-top: 0; border-top: 0; }
.dl-sec-title { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; font-size: 13px; font-weight: 650; margin-bottom: 8px; }
.dl-side-note { font-weight: 400; font-size: 11px; color: var(--muted); border: 1px solid var(--line); border-radius: 20px; padding: 1px 8px; background: var(--panel-soft); }
.dl-ext-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 7px 0; font-size: 12.5px; }
.dl-ext-row .dl-tip { margin-top: 8px; }
.dup-hint { color: var(--muted); font-size: 12px; margin: -8px 0 14px; }
.dup-list { display: flex; flex-direction: column; gap: 7px; max-height: 360px; overflow: auto; }
.dup-item { display: flex; align-items: center; gap: 10px; padding: 10px 12px; border: 1px solid var(--line); border-radius: 10px; cursor: pointer; }
.dup-item.keep { border-color: var(--accent); background: var(--accent-soft); }
.dup-kind { font-size: 11px; color: var(--muted); background: var(--panel-soft); border-radius: 12px; padding: 1px 8px; }
.dup-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.dup-main small { color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
@media (max-width: 1180px) {
  .home-head {
    grid-template-columns: minmax(0, 1fr);
    grid-template-areas:
      "clock"
      "actions"
      "brand"
      "search";
    row-gap: 10px;
  }
  .head-clock { justify-self: center; }
  .head-actions { justify-self: center; }
  .brand-block { padding-top: 6px; }
}
/* 移动端：参照 PC 端各风格的元素顺序压缩为三行——站名+时间 / 搜索 / 菜单，
   不再是「时钟、菜单、站名、搜索」四行散排。各风格自己的 PC 规则特异性更高，
   在更宽的断点仍优先生效，这里只接管窄屏。 */
@media (max-width: 900px) {
  .home { padding: 0 16px; }
  .home-head {
    padding-top: 14px;
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      "brand clock"
      "search search"
      "actions actions";
    align-items: center;
    row-gap: 12px;
  }
  .brand-block { padding-top: 0; text-align: left; }
  .site-name { font-size: clamp(23px, 6vw, 30px); letter-spacing: .04em; overflow-wrap: anywhere; }
  .brand-sub { margin-top: 3px; font-size: 10.5px; }
  .head-clock { justify-self: end; height: auto; font-size: 11.5px; gap: 5px; }
  .hero-search { margin-top: 0; }
  .head-actions { justify-self: stretch; justify-content: center; }
}
@media (max-width: 560px) {
  .site-name { font-size: 26px; letter-spacing: .04em; }
  .head-date { display: none; }
  .head-clock { height: auto; }
  .hero-search input { height: 42px; font-size: 14px; }
  .hero-search .ico { top: 0; height: 42px; z-index: 2; }
  .url-row { flex-wrap: wrap; }
  .url-row .btn { width: 100%; }
}

/* ══════════════════════════════════════════════════════════════
   风格系统：四种风格在「控件位置 / 版式骨架 / 卡片形态」上分别变化，
   不只是换色。根节点由 `<div class="home" :class="style-*">` 承载，
   子组件内部样式用 :deep() 覆盖（作用域属性使特异性高于子组件自身规则）。
   ══════════════════════════════════════════════════════════════ */

/* ── 商务：左侧固定侧栏，品牌/操作/分类导航全部搬进侧栏 ── */
.rail-brand { display: flex; align-items: center; gap: 9px; padding: 0 6px 16px; border-bottom: 1px solid var(--line); }
.rail-mark { display: grid; place-items: center; width: 30px; height: 30px; flex: 0 0 30px; border-radius: 7px; background: var(--accent); color: var(--accent-ink); }
.rail-name { font-weight: 700; font-size: 14px; letter-spacing: .02em; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.rail-cats { display: flex; flex-direction: column; gap: 2px; flex: 1; min-height: 0; overflow: auto; }
.rail-list { display: flex; flex-direction: column; gap: 2px; }
.rail-label { font-size: 10.5px; letter-spacing: .14em; color: var(--muted); padding: 0 8px 6px; text-transform: uppercase; }
.rail-cat { display: flex; align-items: flex-start; gap: 8px; width: 100%; padding: 8px 9px; border: 0; border-radius: 6px; background: transparent; color: var(--ink-soft); font-size: 12.5px; line-height: 1.35; text-align: left; cursor: pointer; }
/* 图标是按钮里的第一个子元素，必须写死不参与伸缩：
   父级 `.rail-cat span` 一旦命中它（flex:1），图标会被拉成几十像素宽，
   分类名被挤到右边、留下大片空白。所以图标与名字都用类名精确控制。 */
.rail-ico { flex: 0 0 16px; width: 16px; display: grid; place-items: center; color: var(--muted); }
.rail-cat:hover .rail-ico { color: var(--accent); }
/* 分类名允许换行到第二行，不再因为侧栏宽度被截成「…」 */
.rail-cat-name { flex: 1 1 auto; min-width: 0; white-space: normal; overflow-wrap: anywhere; }
.rail-cat em { flex: 0 0 auto; font-style: normal; color: var(--muted); font-size: 11px; font-variant-numeric: tabular-nums; padding-left: 2px; line-height: 1.55; }
.rail-cat:hover { background: var(--accent-soft); color: var(--accent); }
.rail-cat:active { cursor: grabbing; }
.rail-cat.rail-ghost { opacity: .35; background: var(--accent-soft); }
.rail-cat.rail-chosen { background: var(--accent-soft); color: var(--accent); box-shadow: var(--shadow-sm); cursor: grabbing; }
.rail-foot { padding: 10px 8px 0; border-top: 1px solid var(--line); color: var(--muted); font-size: 11.5px; font-variant-numeric: tabular-nums; }

@media (min-width: 1101px) {
  .home.style-business { display: grid; grid-template-columns: 252px minmax(0, 1fr); padding: 0; max-width: none; }
  .home.style-business .home-rail {
    display: flex; flex-direction: column; gap: 16px;
    grid-column: 1; grid-row: 1 / span 4;
    position: sticky; top: 0; height: 100vh; padding: 20px 16px 16px;
    background: var(--panel); border-right: 1px solid var(--line);
  }
  .home.style-business .home-rail :deep(.nav-actions) { gap: 4px; }
  .home.style-business .home-rail :deep(.nav-action) { border-radius: 6px; background: var(--panel-soft); border-color: transparent; height: 34px; font-size: 12.5px; }
  /* 管理登录是主按钮：上面统一设的浅灰背景会盖掉蓝底白字，这里恢复高对比 */
  .home.style-business .home-rail :deep(.nav-action.nav-action-primary) { background: var(--accent); border-color: var(--accent); color: var(--accent-ink); font-weight: 650; }
  .home.style-business .home-rail :deep(.nav-action.nav-action-primary:hover) { filter: brightness(1.08); }
  .home.style-business .home-head {
    display: grid; grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas: "brand search clock";
    align-items: center; gap: 22px;
    padding: 18px 34px 15px; border-bottom: 1px solid var(--line);
  }
  .home.style-business .brand-block { grid-area: brand; padding-top: 0; text-align: left; }
  .home.style-business .site-name { font-size: 19px; font-weight: 700; letter-spacing: .01em; }
  .home.style-business .brand-sub { margin-top: 3px; letter-spacing: 0; font-size: 11.5px; }
  .home.style-business .hero-search { grid-area: search; margin: 0; max-width: none; }
  .home.style-business .hero-search input { height: 36px; border-radius: 6px; font-size: 13px; background: var(--panel-soft); box-shadow: none; backdrop-filter: none; }
  .home.style-business .head-clock { grid-area: clock; justify-self: end; height: auto; }
  .home.style-business .head-actions { display: none; }
  .home.style-business .home-page { padding: 20px 34px 0; }
}
.home.style-business :deep(.section-head) { border-bottom: 1px solid var(--line); padding-bottom: 8px; margin-bottom: 12px; gap: 8px; }
.home.style-business :deep(.section-head h2) { font-size: 13.5px; font-weight: 700; letter-spacing: .05em; }
.home.style-business :deep(.count) { border: 0; background: var(--panel-soft); border-radius: 4px; }
.home.style-business :deep(.cards) { gap: 10px; }
.home.style-business :deep(.tile) { border-radius: 7px; box-shadow: none; }
.home.style-business :deep(.tile:hover) { transform: none; border-color: var(--line-strong); box-shadow: inset 3px 0 0 var(--accent), 0 2px 10px rgba(20, 33, 61, .09); }
.home.style-business :deep(.tile-icon) { border-radius: 6px; background: var(--panel-soft); color: var(--accent); }
.home.style-business :deep(.tile-title) { font-size: 13.5px; font-weight: 640; }

/* ── 毛玻璃：操作区变成顶部悬浮应用栏（标题 / 搜索 / 按钮同一行） ── */
.home.style-glass .brand-block { text-align: left; padding-top: 20px; }
.home.style-glass .site-name { font-size: clamp(26px, 3.4vw, 40px); letter-spacing: .02em; font-weight: 720; }
.home.style-glass .brand-sub { letter-spacing: 0; }
.home.style-glass .hero-search { margin-left: 0; margin-right: 0; max-width: none; }
@media (min-width: 901px) {
  .home.style-glass .home-head {
    position: sticky; top: 0; z-index: 30;
    display: grid;
    grid-template-columns: auto auto minmax(0, 1fr) auto;
    grid-template-areas: "brand clock search actions";
    align-items: center; gap: 18px;
    margin: 0 -34px; padding: 12px 34px;
    background: color-mix(in srgb, var(--bg) 58%, transparent);
    backdrop-filter: blur(24px) saturate(180%);
    border-bottom: 1px solid color-mix(in srgb, var(--line) 64%, transparent);
  }
  .home.style-glass .brand-block { grid-area: brand; padding-top: 0; }
  .home.style-glass .site-name { font-size: 22px; letter-spacing: .01em; white-space: nowrap; }
  .home.style-glass .brand-sub { margin-top: 2px; font-size: 11px; }
  /* 时间从右上角挪到搜索框前，与站名、菜单拉平成一行 */
  .home.style-glass .head-clock { grid-area: clock; height: auto; justify-self: start; }
  .home.style-glass .hero-search { grid-area: search; margin: 0; max-width: none; }
  .home.style-glass .hero-search input { height: 40px; border-radius: 999px; font-size: 13.5px; }
  .home.style-glass .hero-search .ico { top: 0; height: 40px; }
  .home.style-glass .head-actions { grid-area: actions; justify-self: end; }
  .home.style-glass .home-page { padding-top: 22px; }
}
/* 901～1180 之间横向空间紧：缩小按钮，保证一行放得下站名+时间+搜索+菜单 */
@media (min-width: 901px) and (max-width: 1180px) {
  .home.style-glass .head-actions :deep(.nav-action) { height: 30px; padding: 0 8px; font-size: 11px; }
  .home.style-glass .head-actions { gap: 4px; flex-wrap: nowrap; }
}
.home.style-glass :deep(.tile) {
  border-radius: 18px;
  background: color-mix(in srgb, var(--panel) 74%, transparent);
  border-color: color-mix(in srgb, var(--line) 72%, transparent);
  box-shadow: 0 10px 34px rgba(31, 45, 80, .10), inset 0 1px 0 rgba(255, 255, 255, .5);
  backdrop-filter: blur(16px) saturate(160%);
}
.home.style-glass :deep(.tile:hover) { transform: translateY(-4px); box-shadow: 0 18px 46px rgba(31, 45, 80, .16), inset 0 1px 0 rgba(255, 255, 255, .6); }
.home.style-glass :deep(.tile-icon) { border-radius: 50%; }
.home.style-glass :deep(.cards) { gap: 14px; }
.home.style-glass :deep(.section-head h2) { letter-spacing: .05em; font-weight: 640; }

/* ── 二次元：海报式纵向构图，按钮从右上角移到搜索框下方的居中操作条 ── */
.home.style-anime .home-head { display: flex; flex-direction: column; position: relative; padding-top: 46px; }
.home.style-anime .head-clock {
  position: absolute; top: 14px; left: 50%; transform: translateX(-50%);
  height: 26px; padding: 0 13px; border-radius: 999px;
  background: linear-gradient(120deg, #ffe1ef, #e7dcff);
  color: #8b3f6d; font-weight: 620; letter-spacing: .06em;
}
.home.style-anime .head-time { color: #8b3f6d; }
.home.style-anime .head-date { color: #a86a90; }
.home.style-anime .head-actions { order: 3; justify-content: center; margin: 18px auto 0; gap: 9px; }
.home.style-anime .brand-block { order: 1; padding-top: 4px; }
.home.style-anime .hero-search { order: 2; margin: 20px auto 0; }
.home.style-anime .site-name {
  font-size: clamp(30px, 4.6vw, 56px); letter-spacing: .1em; font-weight: 800;
  background: linear-gradient(118deg, #ff4d94, #a855f7 52%, #38bdf8);
  -webkit-background-clip: text; background-clip: text; -webkit-text-fill-color: transparent;
  filter: drop-shadow(0 3px 10px rgba(255, 77, 148, .22));
}
.home.style-anime .head-actions :deep(.nav-action) { height: 36px; padding: 0 17px; border-width: 2px; border-radius: 999px; font-weight: 640; background: var(--panel); }
.home.style-anime .head-actions :deep(.nav-action:hover) { transform: translateY(-2px); box-shadow: 0 6px 18px rgba(255, 77, 148, .24); }
.home.style-anime :deep(.tile) { border-radius: 22px; border-width: 2px; border-color: var(--line-strong); }
.home.style-anime :deep(.tile:hover) { transform: translateY(-4px) rotate(-.6deg); border-color: var(--accent); box-shadow: 0 14px 32px rgba(255, 77, 148, .22); }
.home.style-anime :deep(.tile-icon) { border-radius: 50%; background: linear-gradient(135deg, #ffe1ef, #e7dcff); color: #a855f7; }
.home.style-anime :deep(.cards) { gap: 14px; }
.home.style-anime :deep(.section-head h2) {
  padding: 3px 14px; border-radius: 999px; font-weight: 720;
  background: linear-gradient(120deg, var(--accent-soft), color-mix(in srgb, var(--accent-soft) 45%, transparent));
  color: var(--accent);
}
.home.style-anime :deep(.count) { border: 0; border-radius: 999px; background: var(--panel-soft); }

/* 极简：控件全部收紧到右上角，弱化一切装饰 */
.home.style-minimal .site-name { font-weight: 700; }
.home.style-minimal :deep(.tile) { box-shadow: none; border-color: transparent; background: var(--panel-soft); }
.home.style-minimal :deep(.tile:hover) { border-color: var(--line-strong); box-shadow: var(--shadow-sm); }
.home.style-minimal :deep(.tile-icon) { background: transparent; color: var(--ink-soft); }
.home.style-minimal :deep(.section-head) { padding-bottom: 8px; }
.home.style-minimal :deep(.count) { background: transparent; border-color: transparent; }
/* 极简 PC：不显示站名，时间 / 搜索框 / 菜单压成一条工具行 */
@media (min-width: 901px) {
  .home.style-minimal .home-head {
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas: "clock search actions";
    padding: 18px 0 2px;
    column-gap: 20px;
  }
  .home.style-minimal .brand-block { display: none; }
  .home.style-minimal .head-clock { grid-area: clock; height: 32px; }
  .home.style-minimal .hero-search { grid-area: search; margin: 0; max-width: none; }
  .home.style-minimal .hero-search input { height: 36px; border-radius: 8px; font-size: 13px; }
  .home.style-minimal .hero-search .ico { top: 0; height: 36px; left: 13px; }
  .home.style-minimal .head-actions { grid-area: actions; }
  .home.style-minimal .head-actions :deep(.nav-action) { height: 28px; padding: 0 9px; font-size: 11px; border-radius: 6px; }
  .home.style-minimal .home-page { padding-top: 20px; }
}

/* 移动端：商务侧栏折叠回顶部操作条；各风格沿用通用三行布局 */
@media (max-width: 1100px) {
  .home.style-business .home-rail { display: none; }
  /* 侧栏收起后菜单必须回到头部，否则窄屏下「管理登录/添加网站」全部消失 */
  .home.style-business .head-actions { display: flex; justify-self: stretch; justify-content: center; }
  .home.style-business .home-head {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      "brand clock"
      "search search"
      "actions actions";
    row-gap: 12px;
    padding-bottom: 6px;
  }
  .home.style-business .brand-block { padding-top: 0; text-align: left; }
  .home.style-business .site-name { font-size: clamp(20px, 5vw, 26px); }
  .home.style-business .hero-search { margin-top: 0; }
  .home.style-business .head-clock { justify-self: end; height: auto; }
}
@media (max-width: 900px) {
  .home.style-glass .brand-block { padding-top: 0; }
  .home.style-anime .home-head { padding-top: 42px; }
  .home.style-anime .home-head :deep(.nav-actions) { margin-top: 14px; }
}
@media (max-width: 560px) {
  .home.style-glass .site-name { font-size: 24px; }
  .home.style-anime .site-name { font-size: 28px; letter-spacing: .06em; }
  .home.style-anime .head-actions :deep(.nav-action) { height: 33px; padding: 0 12px; font-size: 11.5px; }
}

/* ── Ctrl+K 命令面板 ─────────────────────────────────────── */
.palette-backdrop { align-items: flex-start; padding-top: 12vh; }
.palette { width: min(620px, calc(100vw - 28px)); background: var(--panel); border: 1px solid var(--line); border-radius: 16px; box-shadow: var(--shadow-lg); overflow: hidden; animation: pop .16s var(--ease); }
.palette-input-row { display: flex; align-items: center; gap: 10px; padding: 14px 16px; border-bottom: 1px solid var(--line); }
.palette-icon { color: var(--accent); font-size: 22px; line-height: 1; }
.palette-input { flex: 1; min-width: 0; border: 0; outline: none; background: transparent; color: var(--ink); font-size: 15px; }
.palette-input::placeholder { color: var(--muted); }
.palette-kbd { font-size: 10px; color: var(--muted); border: 1px solid var(--line); border-radius: 5px; padding: 2px 6px; }
.palette-body { max-height: 52vh; overflow: auto; padding: 8px; }
.palette-hint { font-size: 11px; color: var(--muted); padding: 6px 9px 8px; }
.palette-result { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; width: 100%; padding: 9px 11px; border: 0; border-radius: 9px; background: transparent; color: var(--ink); text-align: left; cursor: pointer; }
.palette-result.on, .palette-result:hover { background: var(--accent-soft); }
.palette-result-name { font-size: 13.5px; font-weight: 600; }
.palette-result-url { font-size: 11px; color: var(--muted); max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.palette-empty { padding: 20px 10px; text-align: center; color: var(--muted); font-size: 12.5px; }
.palette-add { display: flex; align-items: center; gap: 10px; width: 100%; padding: 11px 12px; border: 1px solid var(--accent); border-radius: 10px; background: var(--accent-soft); color: var(--ink); cursor: pointer; text-align: left; }
.palette-add-mark { color: var(--accent); font-size: 18px; font-weight: 700; }
.palette-add code { margin-left: auto; color: var(--muted); font-size: 11px; max-width: 45%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.palette-cat-row { display: flex; align-items: center; gap: 10px; padding: 10px 12px 4px; font-size: 12px; color: var(--muted); }
.palette-cat-row .select { height: 30px; font-size: 12px; }
.palette-foot { display: flex; gap: 16px; padding: 9px 16px; border-top: 1px solid var(--line); font-size: 10.5px; color: var(--muted); }

</style>
