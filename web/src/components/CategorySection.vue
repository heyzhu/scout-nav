<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Sortable from 'sortablejs'
import type { Bookmark, Category } from '../types'
import { useAppStore } from '../stores/app'
import BookmarkTile from './BookmarkTile.vue'
import AppIcon from './AppIcon.vue'

const props = defineProps<{
  category: Category
  items: Bookmark[]
  deadIds: Set<number>
  dupCounts: Map<number, number>
  searching: boolean
  fixedCols?: boolean
}>()
const emit = defineEmits<{
  editCat: []
  removeCat: []
  editBookmark: [item: Bookmark]
  removeBookmark: [item: Bookmark]
  fetchIcon: [item: Bookmark]
  showDuplicates: [item: Bookmark]
  moveTo: [item: Bookmark, categoryId: number]
  reorderCards: [toCat: number, ids: number[], fromCat: number | null]
}>()

const store = useAppStore()
const grid = ref<HTMLElement | null>(null)
const expanded = ref(false)
let sortable: Sortable | null = null

const limited = computed(() => props.category.limit_count > 0 && !props.searching && !expanded.value && props.items.length > props.category.limit_count)
const visible = computed(() => limited.value ? props.items.slice(0, props.category.limit_count) : props.items)
watch(() => props.category.id, () => { expanded.value = false })

onMounted(() => {
  if (!grid.value) return
  sortable = Sortable.create(grid.value, {
    animation: 180,
    group: { name: 'scout-cards' },
    ghostClass: 'drag-ghost',
    chosenClass: 'drag-chosen',
    disabled: !store.status.authenticated,
    // 触屏上默认按下即拖会把页面滚动吃掉：改为长按 220ms 才进入拖拽，
    // 手指轻微移动即取消，正常上下滑动不受影响。
    delay: 220,
    delayOnTouchOnly: true,
    touchStartThreshold: 4,
    // 卡片上的按钮/二维码不参与拖拽，避免点按钮变成拖卡片。
    filter: '.act, .qr-trigger, .more-trigger, .tile-menu, .dup-mark',
    onEnd(evt) {
      const ids = Array.from((evt.to as HTMLElement).children)
        .map(el => Number((el as HTMLElement).dataset.id))
        .filter(n => n > 0)
      // onEnd 只会在「拖拽起始列表」的 Sortable 实例上触发，props.category.id
      // 恒等于来源分类。目标/来源必须从 evt.to / evt.from 上的 data-cat 取，
      // 否则跨分类拖拽会被当成源分类内部排序，卡片刷新后弹回原分类。
      const toCat = Number((evt.to as HTMLElement).dataset.cat)
      const fromCat = Number((evt.from as HTMLElement).dataset.cat)
      emit('reorderCards', toCat, ids, fromCat === toCat ? null : fromCat)
    },
  })
})
onBeforeUnmount(() => sortable?.destroy())
watch(() => store.status.authenticated, v => sortable?.option('disabled', !v))
</script>

<template>
  <section class="section" :class="{ collapsed: store.collapsed.includes(category.id) }">
    <header class="section-head">
      <span v-if="store.status.authenticated" class="cat-handle" title="拖动排序">⠿</span>
      <span class="cat-icon"><AppIcon :value="category.icon || '◈'" :size="17" /></span>
      <h2>{{ category.name }}</h2>
      <span v-if="category.private" class="badge" title="仅登录后可见">锁</span>
      <span class="count">{{ items.length }}</span>
      <div class="head-actions">
        <template v-if="store.status.authenticated">
          <button class="mini" title="编辑分类" @click="emit('editCat')">✎</button>
          <button class="mini danger" title="删除分类" @click="emit('removeCat')">✕</button>
        </template>
        <button class="mini" :title="store.collapsed.includes(category.id) ? '展开' : '折叠'" @click="store.toggleCollapse(category.id)">
          {{ store.collapsed.includes(category.id) ? '⌄' : '⌃' }}
        </button>
      </div>
    </header>
    <div v-show="!store.collapsed.includes(category.id)">
      <div ref="grid" class="cards" :class="{ 'fixed-cols': !!fixedCols }" :data-cat="category.id">
        <BookmarkTile v-for="b in visible" :key="b.id" :item="b" :data-id="b.id" :dead="deadIds.has(b.id)"
          :duplicate-count="dupCounts.get(b.id) || 0"
          @edit="emit('editBookmark', b)" @remove="emit('removeBookmark', b)" @fetch-icon="emit('fetchIcon', b)"
          @duplicates="emit('showDuplicates', b)" @move-to="(id: number) => emit('moveTo', b, id)" />
      </div>
      <button v-if="limited" class="load-more" @click="expanded = true">
        加载全部（还有 {{ items.length - category.limit_count }} 个）
      </button>
    </div>
  </section>
</template>

<style scoped>
.section { margin-bottom: 26px; }
.section-head { display: flex; align-items: center; gap: 9px; padding: 0 3px 12px; }
.cat-handle { cursor: grab; color: var(--muted); font-size: 15px; letter-spacing: -2px; padding: 0 3px; user-select: none; }
.cat-handle:active { cursor: grabbing; }
.cat-icon { display: inline-flex; align-items: center; justify-content: center; width: 25px; color: var(--ink-soft); }
.section-head h2 { margin: 0; font-size: 15px; font-weight: 660; }
.count { color: var(--muted); font-size: 11px; background: var(--panel); border: 1px solid var(--line); border-radius: 20px; padding: 0 8px; line-height: 18px; }
.head-actions { margin-left: auto; display: flex; gap: 3px; opacity: .55; transition: opacity .16s; }
.section:hover .head-actions, .section.collapsed .head-actions { opacity: 1; }
.mini { width: 26px; height: 26px; border: 1px solid transparent; border-radius: 7px; background: transparent; color: var(--muted); font-size: 12px; }
.mini:hover { background: var(--panel); border-color: var(--line); color: var(--accent); }
.mini.danger:hover { color: var(--danger); border-color: var(--danger); }
.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(var(--tile-min, 258px), 100%), 1fr)); gap: 12px; min-height: 60px; }
/* 固定列数偏好：仅 PC 生效，--pc-cols 由 HomeView 写入 html 根。
   0（自适应）时 HomeView 不加 fixed-cols 类，保持上面的 auto-fill。 */
@media (min-width: 641px) {
  .cards.fixed-cols { grid-template-columns: repeat(var(--pc-cols, 4), minmax(0, 1fr)); }
}
.load-more { display: block; margin: 12px auto 0; padding: 7px 18px; border: 1px solid var(--line); border-radius: 20px; background: var(--panel); color: var(--ink-soft); font-size: 12px; }
.load-more:hover { border-color: var(--accent); color: var(--accent); }
.section.collapsed .section-head { padding-bottom: 2px; }
:deep(.drag-ghost) { opacity: .35; }
:deep(.drag-chosen) { box-shadow: var(--shadow-md); }
@media (max-width: 900px) {
  .head-actions { opacity: 1; }
  .cards { gap: 10px; }
  .section { margin-bottom: 22px; }
  .section-head { gap: 7px; padding-bottom: 10px; }
  .section-head h2 { font-size: 14.5px; }
}
@media (max-width: 640px) {
  /* 移动端列数由「按钮大小」滑杆换算，--m-cols 由 HomeView 写入 */
  .cards { grid-template-columns: repeat(var(--m-cols, 2), minmax(0, 1fr)); gap: 8px; }
  .cat-icon { width: 20px; }
  .mini { width: 30px; height: 30px; font-size: 13px; }
  .count { padding: 0 6px; }
}
</style>
