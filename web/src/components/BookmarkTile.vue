<script setup lang="ts">
import { nextTick, computed, onMounted, ref, type CSSProperties } from 'vue'
import QRCode from 'qrcode'
import type { Bookmark } from '../types'
import AppIcon from './AppIcon.vue'
import { bindMenuDismiss, openTileMenu } from '../ui'
import { withBase } from '../base'
import { useAppStore } from '../stores/app'

const props = defineProps<{ item: Bookmark; dead?: boolean; duplicateCount?: number }>()
const emit = defineEmits<{ edit: []; remove: []; fetchIcon: []; duplicates: []; moveTo: [categoryId: number] }>()
const store = useAppStore()

const href = computed(() => props.item.url)
const parsed = computed(() => {
  try { return new URL(href.value) } catch { return null }
})
const domain = computed(() => {
  const u = parsed.value
  return u ? u.hostname.replace(/^www\./, '') : href.value
})

// 副标题带上路径片段：同一站点不同页面（如 github.com › torvalds › linux）能直接区分，
// 同时把每段截断到 14 字，避免长链接把整行撑爆。
const urlHint = computed(() => {
  const u = parsed.value
  if (!u) return href.value
  const segs = u.pathname.split('/').filter(Boolean).slice(0, 2)
    .map(s => { try { return decodeURIComponent(s) } catch { return s } })
    .map(s => (s.length > 14 ? `${s.slice(0, 13)}…` : s))
  if (u.search && !segs.length) {
    const q = u.search.replace(/^\?/, '')
    segs.push(q.length > 14 ? `${q.slice(0, 13)}…` : q)
  }
  return segs.length ? `${domain.value} › ${segs.join(' › ')}` : domain.value
})

const glyph = computed(() => (props.item.title || domain.value).trim().charAt(0).toUpperCase())
const iconValue = computed(() => {
  const raw = props.item.icon || ''
  if (props.item.icon_url) return withBase(props.item.icon_url)
  if (raw.startsWith('i:')) return raw
  if (/^(https?:\/\/|data:)/.test(raw)) return raw
  return ''
})

const qr = ref('')
const qrOpen = ref(false)
const triggerEl = ref<HTMLElement | null>(null)
const wrapEl = ref<HTMLElement | null>(null)
const tipEl = ref<HTMLElement | null>(null)
const tipStyle = ref<CSSProperties>({})
const moreEl = ref<HTMLElement | null>(null)
const menuEl = ref<HTMLElement | null>(null)
const menuStyle = ref<CSSProperties>({})
const moveOpen = ref(false)
// 菜单状态放在模块级：多个卡片共享一个 id，天然保证全页只展开一个。
const menuOpen = computed(() => openTileMenu.value === props.item.id)
onMounted(bindMenuDismiss)
const qrStyle = ref<CSSProperties>({})
const mobile = ref(false)

// 二维码浮层统一用 fixed + 计算坐标：卡片贴边、窄屏都不会跑出视口。
// 默认放在图标上方，上方空间不足时翻到下方，并左右夹在视口内。
function place() {
  const el = triggerEl.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const vw = window.innerWidth
  const vh = window.innerHeight
  mobile.value = vw <= 640
  const w = Math.min(mobile.value ? 260 : 196, vw - 24)
  const h = w + 34
  if (mobile.value) {
    qrStyle.value = { left: `${(vw - w) / 2}px`, top: `${Math.max(12, (vh - h) / 2)}px`, width: `${w}px` }
    return
  }
  const left = Math.max(8, Math.min(r.right - w, vw - w - 8))
  const top = r.top - h - 8 >= 8 ? r.top - h - 8 : Math.min(r.bottom + 8, vh - h - 8)
  qrStyle.value = { left: `${left}px`, top: `${top}px`, width: `${w}px` }
}

async function openQr() {
  qrOpen.value = true
  openTileMenu.value = null
  await nextTick()
  place()
  if (!qr.value) {
    try { qr.value = await QRCode.toDataURL(href.value, { margin: 1, width: 360, color: { dark: '#111827', light: '#ffffff' } }) }
    catch { qr.value = '' }
  }
}
function leaveQr() { qrOpen.value = false }
function toggleQr() {
  if (qrOpen.value) qrOpen.value = false
  else openQr()
}

/** 悬停标题气泡：先按卡片居中，再夹到视口内。
 *  纯 CSS 只能居中，靠边的卡片气泡会被视口切掉，所以这里用实体元素量宽后修正 left。 */
function placeTip() {
  const el = tipEl.value
  const wrap = wrapEl.value
  if (!el || !wrap) return
  const r = wrap.getBoundingClientRect()
  const w = el.offsetWidth
  const pad = 10
  const left = Math.max(pad, Math.min(r.left + (r.width - w) / 2, window.innerWidth - w - pad))
  tipStyle.value = { left: `${Math.round(left - r.left)}px`, width: `${w}px` }
}
/** 卡片里 activeMenu 是共享状态，菜单本体 Teleport 到 body 用 fixed 定位：
 *  卡片自身有 container-type（layout containment），fixed 会被困在卡片内。 */
function placeMenu(at?: { x: number; y: number }) {
  const vw = window.innerWidth
  const vh = window.innerHeight
  const w = Math.min(212, vw - 16)
  const h = menuEl.value?.getBoundingClientRect().height || 220
  let left: number
  let top: number
  if (at) {
    // 右键：菜单左上角落在鼠标处，靠边时翻转
    left = at.x + w + 8 > vw ? at.x - w : at.x
    top = at.y + h + 8 > vh ? Math.max(8, at.y - h) : at.y
  } else {
    const r = moreEl.value?.getBoundingClientRect()
    if (!r) return
    left = r.right - w
    top = r.bottom + 6
    if (top + h > vh - 8) top = Math.max(8, r.top - h - 6)
  }
  left = Math.max(8, Math.min(left, vw - w - 8))
  menuStyle.value = { left: `${left}px`, top: `${top}px`, width: `${w}px`, visibility: 'visible' }
}
async function openMenuAt(x: number, y: number) {
  if (menuOpen.value) { openTileMenu.value = null; return }
  menuStyle.value = { visibility: 'hidden' }
  openTileMenu.value = props.item.id
  moveOpen.value = false
  await nextTick()
  placeMenu({ x, y })
}
function onContextMenu(e: MouseEvent) {
  e.preventDefault()
  e.stopPropagation()
  void openMenuAt(e.clientX, e.clientY)
}
async function toggleMenu() {
  if (menuOpen.value) { openTileMenu.value = null; return }
  menuStyle.value = { visibility: 'hidden' }
  openTileMenu.value = props.item.id
  moveOpen.value = false
  await nextTick()
  placeMenu()
}
function act(kind: 'edit' | 'remove' | 'fetchIcon' | 'open' | 'copyLink' | 'copyTitle') {
  openTileMenu.value = null
  if (kind === 'edit') emit('edit')
  else if (kind === 'remove') emit('remove')
  else if (kind === 'fetchIcon') emit('fetchIcon')
  else if (kind === 'open') window.open(href.value, '_blank', 'noopener,noreferrer')
  else if (kind === 'copyLink' || kind === 'copyTitle') {
    const text = kind === 'copyLink' ? href.value : (props.item.title || href.value)
    if (navigator.clipboard?.writeText) {
      navigator.clipboard.writeText(text).then(
        () => store.toast(kind === 'copyLink' ? '链接已复制' : '标题已复制'),
        () => store.toast('复制失败，请手动复制', 'error'),
      )
    } else store.toast('浏览器不支持剪贴板，请手动复制', 'error')
  }
}
function moveTo(id: number) {
  openTileMenu.value = null
  moveOpen.value = false
  emit('moveTo', id)
}
</script>

<template>
  <div ref="wrapEl" class="tile-wrap" :class="{ dead }" @mouseenter="placeTip" @focusin="placeTip" @contextmenu="onContextMenu">
    <div ref="tipEl" class="tile-tip" :style="tipStyle" aria-hidden="true">{{ item.title || domain }}</div>
    <a class="tile" :href="href" target="_blank" rel="noopener noreferrer">
      <div class="tile-icon" :class="{ image: !!iconValue }">
        <AppIcon v-if="iconValue" :value="iconValue" size="calc(var(--icon-size) * .62)" />
        <span v-else>{{ glyph }}</span>
      </div>
      <div class="tile-body">
        <div class="tile-title">{{ item.title }}</div>
        <div class="tile-url" :title="item.url">{{ urlHint }}</div>
        <div v-if="item.description" class="tile-desc">{{ item.description }}</div>
      </div>
      <span v-if="dead" class="dead-mark" title="链接检测失败">!</span>
    </a>
    <button v-if="duplicateCount && duplicateCount > 1" class="dup-mark" :title="`${duplicateCount} 个重复网址，点击查看`" @click.stop="emit('duplicates')">
      ×{{ duplicateCount }}
    </button>
    <div class="tile-actions">
      <button class="act" title="抓取图标" @click.stop="emit('fetchIcon')">✧</button>
      <button class="act" title="编辑" @click.stop="emit('edit')">✎</button>
      <button class="act danger" title="删除" @click.stop="emit('remove')">✕</button>
    </div>
    <button ref="moreEl" class="more-trigger" :class="{ on: menuOpen }" title="更多操作" aria-label="更多操作"
      @click.stop.prevent="toggleMenu">⋯</button>
    <button ref="triggerEl" class="qr-trigger" :class="{ on: qrOpen }" title="二维码" aria-label="显示二维码"
      @mouseenter="openQr" @mouseleave="leaveQr" @focus="openQr" @blur="leaveQr" @click.stop="toggleQr">
      <svg viewBox="0 0 16 16" width="15" height="15" aria-hidden="true" fill="currentColor">
        <path d="M1 1h5.2v5.2H1V1zm1.7 1.7v1.8h1.8V2.7H2.7zM9.8 1H15v5.2H9.8V1zm1.7 1.7v1.8h1.8V2.7h-1.8zM1 9.8h5.2V15H1V9.8zm1.7 1.7v1.8h1.8v-1.8H2.7z" />
        <rect x="7.3" y="1" width="1.5" height="1.5" /><rect x="7.3" y="4.3" width="1.5" height="1.5" />
        <rect x="1" y="7.3" width="1.5" height="1.5" /><rect x="4.3" y="7.3" width="1.5" height="1.5" />
        <rect x="7.3" y="7.3" width="1.5" height="1.5" /><rect x="10.1" y="7.3" width="1.5" height="1.5" /><rect x="13.5" y="7.3" width="1.5" height="1.5" />
        <rect x="7.3" y="10.1" width="1.5" height="1.5" /><rect x="10.1" y="10.1" width="1.5" height="1.5" /><rect x="13.5" y="10.1" width="1.5" height="1.5" />
        <rect x="7.3" y="13.5" width="1.5" height="1.5" /><rect x="10.1" y="13.5" width="1.5" height="1.5" /><rect x="13.5" y="13.5" width="1.5" height="1.5" />
      </svg>
    </button>
    <Teleport to="body">
      <div v-if="menuOpen" ref="menuEl" class="tile-menu" :style="menuStyle" @click.stop>
        <div class="menu-title">{{ item.title || domain }}</div>
        <button @click="act('open')">打开</button>
        <button @click="act('copyLink')">复制链接</button>
        <button @click="act('copyTitle')">复制标题</button>
        <button v-if="store.status.authenticated" @click="moveOpen = !moveOpen">移动到分类 <span class="menu-arrow">{{ moveOpen ? '⌄' : '›' }}</span></button>
        <div v-if="moveOpen" class="menu-sublist">
          <button v-for="c in store.categories" :key="c.id" :class="{ current: c.id === item.category_id }" @click="moveTo(c.id)">{{ c.name }}</button>
        </div>
        <button v-if="store.status.authenticated" @click="act('fetchIcon')">抓取图标</button>
        <button v-if="store.status.authenticated" @click="act('edit')">编辑</button>
        <button v-if="store.status.authenticated" class="danger" @click="act('remove')">删除</button>
      </div>
      <div v-if="qrOpen && mobile" class="qr-mask" @click.stop="leaveQr"></div>
      <div v-if="qrOpen" class="qr-pop" :class="{ mobile }" :style="qrStyle">
        <img v-if="qr" :src="qr" alt="二维码" />
        <div v-else class="qr-empty">二维码生成失败</div>
        <span>扫一扫打开</span>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.tile-wrap { position: relative; container-type: inline-size; --icon-size: 52px; }
.tile { display: flex; align-items: flex-start; gap: 13px; min-height: var(--tile-h, 100px); padding: 16px; border-radius: var(--radius); background: var(--panel); border: 1px solid var(--line); box-shadow: var(--shadow-sm); overflow: hidden; transition: transform .18s var(--ease), box-shadow .18s var(--ease), border-color .18s; }
.tile:hover { transform: translateY(-2px); border-color: color-mix(in srgb, var(--accent) 45%, var(--line)); box-shadow: var(--shadow-md); }
.tile-wrap.dead .tile { border-color: color-mix(in srgb, var(--danger) 35%, var(--line)); }
.tile-wrap.dead .tile-title { color: var(--muted); }
/* PC 悬停浮出完整标题：卡片里标题长于一行时会被省略号截断，这里补全。
   实体元素（而不是 ::after）是为了能测量宽度并把气泡夹在视口内；
   宽度 560px、最多两行，长标题一眼能读全，不做成窄竖条。 */
.tile-tip { display: none; }
@media (hover: hover) and (min-width: 641px) {
  .tile-tip {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    position: absolute;
    left: 0;
    bottom: calc(100% + 8px);
    width: max-content;
    max-width: min(560px, 88vw);
    padding: 7px 12px;
    border-radius: 9px;
    background: color-mix(in srgb, var(--ink) 92%, transparent);
    color: var(--bg);
    font-size: 12.5px;
    font-weight: 500;
    line-height: 1.45;
    letter-spacing: 0;
    text-align: center;
    white-space: normal;
    overflow: hidden;
    overflow-wrap: break-word;
    box-shadow: var(--shadow-md);
    opacity: 0;
    visibility: hidden;
    pointer-events: none;
    z-index: 45;
    transition: opacity .14s var(--ease), transform .14s var(--ease);
    transform: translateY(4px);
  }
  .tile-wrap:hover, .tile-wrap:focus-within { z-index: 25; }
  .tile-wrap:hover .tile-tip, .tile-wrap:focus-within .tile-tip { opacity: 1; visibility: visible; transform: none; }
}
.tile-icon { width: var(--icon-size); height: var(--icon-size); flex: 0 0 var(--icon-size); border-radius: 14px; display: grid; place-items: center; background: var(--accent-soft); color: var(--accent); font-weight: 700; font-size: calc(var(--icon-size) * .4); overflow: hidden; }
.tile-icon.image { background: var(--panel-soft); }
.tile-icon img { width: 73%; height: 73%; object-fit: contain; }
.tile-body { min-width: 0; flex: 1; padding-top: 1px; overflow: hidden; }
.tile-title { font-weight: 620; font-size: 14px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 100%; }
.tile-url { color: var(--muted); font-size: 11.5px; margin-top: 3px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 100%; }
.tile-desc { color: var(--ink-soft); font-size: 11.5px; margin-top: 7px; line-height: 1.45; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; }
.dead-mark, .dup-mark { position: absolute; font-size: 11px; z-index: 3; }
.dead-mark { left: 60px; top: 8px; color: var(--danger); font-weight: 700; }
.dup-mark { left: 9px; bottom: 9px; padding: 1px 6px; border-radius: 20px; background: var(--warn-soft); color: var(--warn); border: 1px solid color-mix(in srgb, var(--warn) 35%, transparent); font-weight: 700; }
.dup-mark:hover { background: var(--warn); color: #fff; }
.qr-mask { display: none; }
.qr-pop { position: fixed; z-index: 80; width: 196px; padding: 8px; border-radius: 12px; background: #fff; border: 1px solid var(--line); box-shadow: var(--shadow-lg); text-align: center; pointer-events: auto; animation: pop .16s var(--ease); }
.qr-pop img { display: block; width: 100%; height: auto; aspect-ratio: 1; }
.qr-pop span { display: block; color: #64748b; font-size: 11px; padding-top: 4px; }
.qr-empty { aspect-ratio: 1; display: grid; place-items: center; color: #94a3b8; font-size: 12px; }
.tile-actions { position: absolute; right: 8px; top: 7px; display: flex; gap: 3px; padding: 2px; border-radius: 8px; background: color-mix(in srgb, var(--panel) 88%, transparent); backdrop-filter: blur(8px); opacity: 0; transform: translateY(-2px); transition: all .16s var(--ease); z-index: 5; }
.tile-wrap:hover .tile-actions, .tile-wrap:focus-within .tile-actions { opacity: 1; transform: none; }
.act { width: 24px; height: 24px; border: 1px solid var(--line); border-radius: 6px; background: var(--panel); color: var(--muted); font-size: 12px; line-height: 1; }
.act:hover, .act.on { color: var(--accent); border-color: var(--accent); }
.act.danger:hover { color: var(--danger); border-color: var(--danger); background: var(--danger-soft); }
.qr-trigger { position: absolute; right: 8px; bottom: 8px; width: 26px; height: 26px; display: grid; place-items: center; border: 1px solid var(--line); border-radius: 8px; background: color-mix(in srgb, var(--panel) 92%, transparent); color: var(--ink-soft); line-height: 1; opacity: .62; transition: all .16s var(--ease); z-index: 6; }
.qr-trigger svg { display: block; }
.qr-trigger:hover, .qr-trigger:focus-visible, .qr-trigger.on { opacity: 1; color: var(--accent); border-color: color-mix(in srgb, var(--accent) 45%, var(--line)); background: var(--accent-soft); outline: none; }
.more-trigger, .tile-menu { display: none; }
@container (max-width: 205px) {
  /* 纵向排布时必须 stretch：基础样式是 align-items:flex-start，列方向下会让
     正文按 max-content 撑开，URL 会跑到二维码按钮底下（手机上看得见）。 */
  .tile { flex-direction: column; align-items: stretch; gap: 9px; min-height: 118px; padding: 13px; --icon-size: 44px; }
  .tile-icon { border-radius: 12px; }
  .tile-desc { display: none; }
  .tile-url { padding-right: 22px; }
  .dead-mark { left: 16px; top: 64px; }
  .qr-trigger { width: 24px; height: 24px; right: 6px; bottom: 6px; }
}
@container (max-width: 152px) {
  .tile { min-height: 100px; padding: 10px; gap: 7px; --icon-size: 34px; }
  .tile-icon { border-radius: 10px; }
  .tile .tile-title { font-size: 12.5px; }
  .tile-url { font-size: 10.5px; padding-right: 18px; }
  .qr-trigger { width: 22px; height: 22px; right: 5px; bottom: 5px; }
  .qr-trigger svg { width: 12px; height: 12px; }
  .dead-mark { left: 12px; top: 52px; }
}
/* 每行 3～4 个时的极窄卡片：只留图标与标题，避免文字挤成竖条 */
@container (max-width: 108px) {
  .tile { min-height: 86px; padding: 9px 7px; gap: 5px; --icon-size: 28px; align-items: center; }
  .tile-icon { border-radius: 8px; }
  .tile .tile-title { font-size: 11.5px; white-space: normal; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; line-height: 1.25; padding-right: 0; }
  .tile-url, .tile-desc { display: none; }
  /* 极窄时二维码让位给「⋯」，避免两个按钮压住两行标题 */
  .qr-trigger { display: none; }
  .more-trigger { top: auto; bottom: 3px; right: 3px; width: 20px; height: 20px; font-size: 12px; }
}
/* 触屏：没有 hover，收成「⋯」菜单，避免按钮压住文字 */
/* 卡片「⋯」菜单：结构与样式常驻，只有 display 由「是否触屏」控制，
   这样带触摸屏的 Windows 设备、以及强制显示时都能拿到完整样式。 */
.tile-menu { display: none; flex-direction: column; position: fixed; z-index: 45; padding: 4px; border-radius: 12px; background: var(--panel); border: 1px solid var(--line); box-shadow: var(--shadow-lg); animation: pop .16s var(--ease); }
.menu-title { padding: 7px 9px 8px; margin-bottom: 2px; border-bottom: 1px solid var(--line); color: var(--ink); font-size: 12px; font-weight: 620; line-height: 1.4; white-space: normal; overflow-wrap: anywhere; }
.tile-menu button { padding: 9px 10px; border: 0; border-radius: 7px; background: transparent; color: var(--ink-soft); font-size: 12.5px; text-align: left; }
.tile-menu button:hover { background: var(--panel-soft); color: var(--accent); }
.tile-menu button.danger { color: var(--danger); }
.menu-arrow { float: right; color: var(--muted); }
.menu-sublist { max-height: 168px; overflow: auto; margin: 2px 0 4px; padding-left: 8px; border-left: 2px solid var(--accent-soft); }
.menu-sublist button { padding: 6px 9px !important; font-size: 12px !important; }
.menu-sublist button.current { color: var(--accent); font-weight: 620; }
/* 触屏：没有 hover，收成「⋯」菜单，避免按钮压住文字 */
@media (hover: none) {
  .tile-actions { display: none; }
  .more-trigger { display: grid; place-items: center; position: absolute; right: 6px; top: 6px; width: 26px; height: 26px; border: 1px solid var(--line); border-radius: 8px; background: color-mix(in srgb, var(--panel) 90%, transparent); color: var(--muted); font-size: 15px; line-height: 1; z-index: 7; }
  .more-trigger.on { color: var(--accent); border-color: var(--accent); background: var(--accent-soft); }
  .tile-menu { display: flex; }
}
/* 移动端：标题优先完整显示——从第一个字排起、最多两行，操作按钮不再挤占正文宽度 */
@media (max-width: 640px) {
  .tile { gap: 9px; padding: 10px 11px; min-height: 84px; border-radius: 12px; }
  /* 二维码/更多入口在手机上收小，避免比网址图标还显眼 */
  .qr-trigger { width: 22px; height: 22px; right: 6px; bottom: 6px; opacity: .5; }
  .qr-trigger svg { width: 12px; height: 12px; }
  .more-trigger { width: 24px; height: 24px; right: 6px; top: 6px; font-size: 14px; }
  .tile-icon { border-radius: 10px; }
  .tile-body { padding-right: 0; }
  .tile-title { font-size: 13px; line-height: 1.3; white-space: normal; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow-wrap: anywhere; text-align: start; padding-right: 20px; }
  .tile-url { font-size: 10.5px; padding-right: 32px; }
  .tile { --icon-size: 28px; --icon-size: clamp(22px, 22cqw, 30px); }
  .qr-pop.mobile { padding: 12px; }
  .qr-pop.mobile img { max-width: 236px; margin: 0 auto; }
  .qr-mask { display: block; position: fixed; inset: 0; background: rgba(8, 12, 22, .48); z-index: 79; }
}
</style>
