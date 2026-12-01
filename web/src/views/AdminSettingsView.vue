<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import { useAppStore } from '../stores/app'
import type { Category, CategoryDraft } from '../types'
import CategoryForm from '../components/CategoryForm.vue'
import AppIcon from '../components/AppIcon.vue'

const store = useAppStore()
const oldCode = ref('')
const newCode = ref('')
const confirm = ref('')
const busy = ref(false)

const siteForm = ref<{ name: string }>({ name: store.site.name })
const savingSite = ref(false)
const catDialog = ref<{ mode: 'create' | 'edit'; id?: number; draft: CategoryDraft } | null>(null)
const catBusy = ref(false)
const confirmBox = ref<{ title: string; text: string; run: () => Promise<void> } | null>(null)
const categories = computed(() => store.categories)

onMounted(async () => {
  siteForm.value = { name: store.site.name }
  try { await store.refresh() } catch (e) { store.toast((e as Error).message, 'error') }
})

async function saveSite() {
  if (!siteForm.value.name.trim()) { store.toast('请填写站点名称', 'error'); return }
  savingSite.value = true
  try {
    await store.updateSite({ name: siteForm.value.name.trim() })
    siteForm.value = { name: store.site.name }
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { savingSite.value = false }
}

function openCategory(c?: Category) {
  catDialog.value = c
    ? { mode: 'edit', id: c.id, draft: { name: c.name, icon: c.icon, private: c.private, limit_count: c.limit_count } }
    : { mode: 'create', draft: { name: '', icon: 'i:star', private: false, limit_count: 0 } }
}
async function saveCategory() {
  const d = catDialog.value
  if (!d || !d.draft.name.trim()) { store.toast('请填写分类名称', 'error'); return }
  catBusy.value = true
  try {
    const body = { name: d.draft.name.trim(), icon: d.draft.icon, private: d.draft.private, limit_count: d.draft.limit_count }
    if (d.mode === 'create') await api.createCategory(body)
    else await api.updateCategory(d.id!, body)
    await store.refresh()
    catDialog.value = null
    store.toast(d.mode === 'create' ? '分类已添加' : '分类已更新')
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { catBusy.value = false }
}
function askDelete(c: Category) {
  confirmBox.value = {
    title: '删除分类',
    text: `删除「${c.name}」及其下的所有网址？删除后无法恢复。`,
    run: async () => {
      await api.deleteCategory(c.id)
      await store.refresh()
      store.toast('分类已删除')
    },
  }
}
async function moveCategory(index: number, delta: number) {
  const ids = store.categories.map(c => c.id)
  const to = index + delta
  if (to < 0 || to >= ids.length) return
  ;[ids[index], ids[to]] = [ids[to], ids[index]]
  try {
    await api.reorderCategories(ids)
    await store.refresh()
  } catch (e) { store.toast((e as Error).message, 'error') }
}

async function runConfirm() {
  const c = confirmBox.value
  if (!c) return
  try { await c.run(); confirmBox.value = null }
  catch (e) { store.toast((e as Error).message, 'error') }
}

async function save() {
  if (newCode.value.length < 4 || newCode.value !== confirm.value) {
    store.toast('新访问码至少 4 位且两次输入一致', 'error')
    return
  }
  busy.value = true
  try {
    await api.password(oldCode.value, newCode.value)
    oldCode.value = ''; newCode.value = ''; confirm.value = ''
    store.toast('访问码已更新')
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { busy.value = false }
}
</script>

<template>
  <div class="settings-grid">
    <section class="panel block">
      <h2 class="section-title">站点信息</h2>
      <div class="field"><label>站点名称</label><input v-model="siteForm.name" class="input" maxlength="40" /></div>
      <div class="field-hint" style="margin-bottom:14px">显示在导航页标题、页脚与浏览器标签上。源码仓库与许可证是项目固定信息，无需设置。</div>
      <button class="btn btn-primary" :disabled="savingSite" @click="saveSite">保存站点信息</button>
    </section>

    <section class="panel block">
      <div class="head-row">
        <h2 class="section-title" style="margin:0">分类调整</h2>
        <button class="btn btn-sm" @click="openCategory()">新增分类</button>
      </div>
      <div v-if="!categories.length" class="field-hint" style="padding:16px 0">还没有分类</div>
      <div v-else class="cat-list">
        <div v-for="(c, index) in categories" :key="c.id" class="cat-row">
          <span class="cat-icon"><AppIcon :value="c.icon || '◈'" :size="18" /></span>
          <div class="cat-main">
            <div class="cat-name">{{ c.name }} <span v-if="c.private" class="badge">仅登录</span></div>
            <div class="cat-meta">{{ c.limit_count > 0 ? `默认显示 ${c.limit_count} 个` : '显示全部' }}</div>
          </div>
          <div class="cat-actions">
            <button class="mini" title="上移" aria-label="上移" :disabled="index === 0" @click.stop="moveCategory(index, -1)"><span class="ar">↑</span><span class="lbl">上移</span></button>
            <button class="mini" title="下移" aria-label="下移" :disabled="index === categories.length - 1" @click.stop="moveCategory(index, 1)"><span class="ar">↓</span><span class="lbl">下移</span></button>
            <button class="mini" title="编辑" aria-label="编辑" @click.stop="openCategory(c)"><span class="ar">✎</span><span class="lbl">编辑</span></button>
            <button class="mini danger" title="删除" aria-label="删除" @click.stop="askDelete(c)"><span class="ar">✕</span><span class="lbl">删除</span></button>
          </div>
        </div>
      </div>
    </section>

    <section class="panel block">
      <h2 class="section-title">修改访问码</h2>
      <div class="field"><label>当前访问码</label><input v-model="oldCode" class="input" type="password" autocomplete="current-password" /></div>
      <div class="field"><label>新访问码</label><input v-model="newCode" class="input" type="password" autocomplete="new-password" /></div>
      <div class="field"><label>确认新访问码</label><input v-model="confirm" class="input" type="password" autocomplete="new-password" @keyup.enter="save" /></div>
      <button class="btn btn-primary" :disabled="busy" @click="save">保存访问码</button>
    </section>
  </div>

  <div class="modal-backdrop" v-if="catDialog" @click.self="catDialog = null">
    <div class="modal">
      <h3>{{ catDialog.mode === 'create' ? '新建分类' : '编辑分类' }}</h3>
      <CategoryForm v-model="catDialog.draft" :busy="catBusy" @save="saveCategory" @cancel="catDialog = null" />
    </div>
  </div>

  <div class="modal-backdrop" v-if="confirmBox" @click.self="confirmBox = null">
    <div class="modal" style="max-width:380px">
      <h3>{{ confirmBox.title }}</h3>
      <div style="color:var(--ink-soft)">{{ confirmBox.text }}</div>
      <div class="modal-foot"><button class="btn" @click="confirmBox = null">取消</button><button class="btn btn-danger" @click="runConfirm">确定删除</button></div>
    </div>
  </div>
</template>

<style scoped>
.settings-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 18px; align-items: start; }
.block { padding: 22px; }
.section-title { font-size: 15px; margin: 0 0 18px; font-weight: 650; }
.head-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 14px; }
.cat-list { display: flex; flex-direction: column; gap: 6px; }
.cat-row { display: flex; align-items: center; gap: 10px; padding: 9px 0; border-bottom: 1px solid var(--line); }
.cat-row:last-child { border-bottom: 0; }
.cat-icon { width: 28px; display: inline-flex; align-items: center; justify-content: center; color: var(--ink-soft); }
.cat-main { flex: 1; min-width: 0; }
.cat-name { font-weight: 600; font-size: 13px; display: flex; align-items: center; gap: 7px; }
.cat-meta { color: var(--muted); font-size: 11px; margin-top: 2px; }
.cat-actions { display: flex; align-items: center; gap: 2px; }
.mini { display: inline-flex; align-items: center; justify-content: center; gap: 4px; min-width: 26px; height: 26px; padding: 0 7px; border: 1px solid transparent; border-radius: 7px; background: transparent; color: var(--muted); font-size: 11px; line-height: 1; }
.mini:hover:not(:disabled) { border-color: var(--line); background: var(--panel-soft); color: var(--accent); }
.mini:disabled { opacity: .3; cursor: default; }
.mini.danger:hover:not(:disabled) { color: var(--danger); border-color: var(--danger); }
.lbl { display: none; }
@media (max-width: 640px) {
  .settings-grid { gap: 14px; }
  .block { padding: 16px; }
  .cat-row { flex-wrap: wrap; row-gap: 8px; }
  /* 手机上操作按钮排到第二行并放大到 36px，避免点 25px 小箭头点不中 */
  .cat-actions { width: 100%; margin-left: 0; justify-content: flex-end; gap: 6px; padding-top: 8px; border-top: 1px dashed var(--line); }
  .mini { height: 36px; min-width: 46px; padding: 0 10px; font-size: 12px; border-color: var(--line); background: var(--panel-soft); color: var(--ink-soft); }
  .mini .lbl { display: inline; }
  .mini .ar { font-size: 13px; }
  .mini.danger { color: var(--danger); }
}
</style>
