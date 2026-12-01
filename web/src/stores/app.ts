import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '../api'
import { withBase } from '../base'
import type { Appearance, AuthStatus, Bookmark, Category, SiteInfo, ToastItem } from '../types'

const defaultAppearance: Appearance = {
  theme: 'light',
  style: 'minimal',
  background: '',
  tile_width: 258,
}

const defaultSite: SiteInfo = {
  name: '斥候导航',
  license: 'AGPL-3.0',
  repo_url: 'https://github.com/heyzhu/scout-nav',
  feedback_url: '',
  version: '0.4.3',
}

export const useAppStore = defineStore('app', () => {
  const ready = ref(false)
  const status = ref<AuthStatus>({ setup: false, authenticated: false })
  const categories = ref<Category[]>([])
  const bookmarks = ref<Bookmark[]>([])
  const site = ref<SiteInfo>({ ...defaultSite })
  const query = ref('')
  const toasts = ref<ToastItem[]>([])
  const collapsed = ref<number[]>(JSON.parse(localStorage.getItem('scout.collapsed') || '[]'))
  const appearance = ref<Appearance>({ ...defaultAppearance, ...JSON.parse(localStorage.getItem('scout.appearance') || '{}') })

  let toastSeq = 0
  function toast(text: string, kind: 'ok' | 'error' = 'ok') {
    const id = ++toastSeq
    toasts.value.push({ id, text, kind })
    setTimeout(() => { toasts.value = toasts.value.filter(t => t.id !== id) }, 3200)
  }

  function applyAppearance() {
    const a = appearance.value
    document.documentElement.dataset.theme = a.theme
    document.documentElement.dataset.style = a.style
    document.documentElement.style.setProperty('--tile-min', `${a.tile_width}px`)
    document.body.style.backgroundImage = a.background
      ? `linear-gradient(rgba(12,18,32,.42), rgba(12,18,32,.42)), url("${withBase(a.background)}")`
      : ''
    document.body.style.backgroundSize = 'cover'
    document.body.style.backgroundPosition = 'center'
    document.body.style.backgroundAttachment = 'fixed'
    localStorage.setItem('scout.appearance', JSON.stringify(a))
  }

  async function loadAppearance() {
    try {
      const saved = await api.appearance()
      appearance.value = { ...appearance.value, ...saved }
    } catch { /* 使用本地缓存 */ }
    applyAppearance()
  }

  async function loadSite() {
    try { site.value = { ...site.value, ...(await api.site()) } }
    catch { /* 使用默认站点信息 */ }
    document.title = site.value.name || '斥候导航'
  }

  async function updateSite(patch: { name?: string }) {
    if (!status.value.authenticated) {
      toast('登录后可修改站点设置', 'error')
      return
    }
    const saved = await api.updateSite(patch)
    site.value = { ...site.value, ...saved }
    document.title = site.value.name || '斥候导航'
    toast('站点设置已保存')
  }

  async function updateAppearance(patch: Partial<Appearance>) {
    if (!status.value.authenticated) {
      toast('登录后可保存外观设置', 'error')
      return
    }
    try {
      const saved = await api.updateAppearance(patch)
      appearance.value = { ...appearance.value, ...saved }
      applyAppearance()
      toast('外观已保存')
    } catch (e) { toast((e as Error).message, 'error') }
  }

  async function init() {
    if (ready.value) return
    // 三个接口互不依赖，并行发起，少一个串行往返。
    const [st] = await Promise.all([api.status(), loadAppearance(), loadSite()])
    status.value = st
    ready.value = true
  }

  let lastRefresh = 0

  /** 默认强制刷新；只有导航页首屏用 refresh(false) 复用 30 秒内的数据。 */
  async function refresh(force = true) {
    if (!force && lastRefresh && Date.now() - lastRefresh < 30_000 && (categories.value.length || bookmarks.value.length)) {
      return { categories: categories.value, bookmarks: bookmarks.value }
    }
    const [c, b] = status.value.authenticated
      ? await Promise.all([api.categories(), api.bookmarks()])
      : await Promise.all([api.publicCategories(), api.publicBookmarks()])
    categories.value = c
    bookmarks.value = b
    lastRefresh = Date.now()
    return { categories: c, bookmarks: b }
  }

  /** 只要分类（收件箱这类页面不需要全量书签）。 */
  async function refreshCategories() {
    categories.value = status.value.authenticated ? await api.categories() : await api.publicCategories()
    return categories.value
  }

  function invalidate() { lastRefresh = 0 }

  async function login(code: string) {
    await api.login(code)
    status.value = { setup: true, authenticated: true }
    invalidate()
  }

  async function setup(code: string, confirm: string) {
    await api.setup(code, confirm)
    status.value = { setup: true, authenticated: true }
    invalidate()
  }

  async function logout() {
    await api.logout()
    status.value = { ...status.value, authenticated: false }
    categories.value = []
    bookmarks.value = []
    invalidate()
    await refresh()
  }

  function toggleCollapse(id: number) {
    collapsed.value = collapsed.value.includes(id)
      ? collapsed.value.filter(x => x !== id)
      : [...collapsed.value, id]
    localStorage.setItem('scout.collapsed', JSON.stringify(collapsed.value))
  }

  const filtered = computed(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return bookmarks.value
    return bookmarks.value.filter(b => b.title.toLowerCase().includes(q) || b.url.toLowerCase().includes(q))
  })

  const byCategory = computed(() => {
    const map = new Map<number, Bookmark[]>()
    for (const b of filtered.value) {
      if (!map.has(b.category_id)) map.set(b.category_id, [])
      map.get(b.category_id)!.push(b)
    }
    return map
  })

  return {
    ready, status, categories, bookmarks, site, query, toasts, collapsed, appearance,
    filtered, byCategory, toast, init, refresh, refreshCategories, invalidate, login, setup, logout, toggleCollapse,
    applyAppearance, loadAppearance, loadSite, updateSite, updateAppearance,
  }
})
