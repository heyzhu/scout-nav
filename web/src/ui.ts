import { ref } from 'vue'

/**
 * 全页共享的「⋯」菜单状态。
 * 卡片各自持有 open 状态时，手机上可以同时展开多个菜单，遮住半屏；
 * 提到模块级后，打开新菜单会自动收起旧的，并且点空白处只关一次。
 */
export const openTileMenu = ref<number | null>(null)

let bound = false

/** 只绑定一次 document 监听；点在菜单或触发按钮上不关闭，
 *  其余位置（含拖拽排序后的空白）统一收起，避免依赖 stopPropagation 的时序。 */
export function bindMenuDismiss() {
  if (bound || typeof document === 'undefined') return
  bound = true
  document.addEventListener('click', (e) => {
    const t = e.target as Element | null
    if (t && t.closest('.more-trigger, .tile-menu')) return
    openTileMenu.value = null
  })
  // 菜单是 fixed 定位，页面滚动/旋转后坐标会失效，直接收起。
  window.addEventListener('scroll', () => { openTileMenu.value = null }, true)
  window.addEventListener('resize', () => { openTileMenu.value = null })
}
