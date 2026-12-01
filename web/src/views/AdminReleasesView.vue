<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { withBase } from '../base'
import { api } from '../api'
import { useAppStore } from '../stores/app'
import type { Release } from '../types'

const store = useAppStore()
const releases = ref<Release[]>([])
const loading = ref(true)
const busy = ref(false)
const version = ref('')
const notes = ref('')
const label = ref('')
const target = ref(0)
const file = ref<File | null>(null)
const editing = ref<{ id: number; version: string; notes: string; active: boolean } | null>(null)
const confirmBox = ref<{ title: string; text: string; run: () => Promise<void> } | null>(null)

const activeRelease = computed(() => releases.value.find(r => r.active))
function sizeText(n: number) {
  if (!n) return '—'
  return n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`
}
function downloadUrl(name: string) { return withBase(`/download/${encodeURIComponent(name)}`) }

async function load() {
  loading.value = true
  try { releases.value = await api.adminReleases() }
  catch (e) { store.toast((e as Error).message, 'error') }
  finally { loading.value = false }
}
onMounted(load)

function pick(e: Event) { file.value = (e.target as HTMLInputElement).files?.[0] || null }

async function upload() {
  if (!file.value || (!target.value && !version.value.trim())) {
    store.toast('请选择文件；新版本还需填写版本号', 'error')
    return
  }
  busy.value = true
  try {
    const form = new FormData()
    form.append('file', file.value)
    if (target.value) form.append('release_id', String(target.value))
    else { form.append('version', version.value.trim()); form.append('notes', notes.value.trim()) }
    if (label.value.trim()) form.append('label', label.value.trim())
    await api.uploadRelease(form)
    version.value = ''; notes.value = ''; label.value = ''; target.value = 0; file.value = null
    const input = document.getElementById('release-file') as HTMLInputElement | null
    if (input) input.value = ''
    store.toast('文件已发布')
    await load()
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { busy.value = false }
}

async function saveEdit() {
  const d = editing.value
  if (!d || !d.version.trim()) { store.toast('请填写版本号', 'error'); return }
  busy.value = true
  try {
    await api.updateRelease(d.id, { version: d.version.trim(), notes: d.notes.trim(), active: d.active })
    editing.value = null
    store.toast('版本已保存')
    await load()
  } catch (e) { store.toast((e as Error).message, 'error') }
  finally { busy.value = false }
}

async function activate(r: Release) {
  try { await api.activateRelease(r.id); store.toast(`${r.version} 已设为主版本`); await load() }
  catch (e) { store.toast((e as Error).message, 'error') }
}
function remove(r: Release) {
  const n = r.assets?.length || 0
  confirmBox.value = {
    title: '删除版本',
    text: r.active
      ? `「${r.version}」是当前主版本，删除后下载页会失去默认版本，客户端更新检查也会失效。${n ? `同时会删掉它的 ${n} 个文件。` : ''}删除后不可恢复。`
      : `删除版本「${r.version}」${n ? `及其 ${n} 个文件` : ''}？删除后不可恢复。`,
    run: async () => {
      await api.deleteRelease(r.id)
      store.toast('版本已删除')
      await load()
    },
  }
}
function removeFile(id: number, r: Release) {
  const f = r.assets.find(a => a.id === id)
  confirmBox.value = {
    title: '删除文件',
    text: `删除「${f?.file_name || '该文件'}」？已发布出去的下载链接会立即失效，删除后不可恢复。`,
    run: async () => {
      await api.deleteReleaseFile(id)
      store.toast('文件已删除')
      await load()
    },
  }
}
function runConfirm() {
  const c = confirmBox.value
  if (!c) return
  busy.value = true
  c.run()
    .then(() => { confirmBox.value = null })
    .catch((e) => store.toast((e as Error).message, 'error'))
    .finally(() => { busy.value = false })
}
async function copy(text: string) {
  try { await navigator.clipboard.writeText(text); store.toast('已复制') }
  catch { store.toast('复制失败', 'error') }
}
</script>

<template>
  <div>
    <div class="head">
      <div>
        <h1 class="page-title">客户端发布</h1>
        <div class="page-sub">当前主版本 {{ activeRelease?.version || '未设置' }} · 文件从后台上传，下载页对外可见</div>
      </div>
    </div>

    <div class="grid">
      <section class="panel upload">
        <h2 class="section-title">上传文件</h2>
        <div class="field"><label>目标版本</label>
          <select v-model.number="target" class="select">
            <option :value="0">新建版本</option>
            <option v-for="r in releases" :key="r.id" :value="r.id">{{ r.version }}{{ r.active ? ' · 主版本' : '' }}</option>
          </select>
        </div>
        <div v-if="!target" class="field"><label>版本号</label><input v-model="version" class="input" placeholder="0.4.0" /></div>
        <div v-if="!target" class="field"><label>更新说明</label><textarea v-model="notes" class="textarea" placeholder="本次更新内容"></textarea></div>
        <div class="field"><label>文件标签</label><input v-model="label" class="input" placeholder="免安装版 / 安装包" /></div>
        <div class="field"><label>文件</label><input id="release-file" type="file" class="input" @change="pick" /></div>
        <button class="btn btn-primary full" :disabled="busy" @click="upload">上传并发布</button>
      </section>

      <section class="panel list">
        <h2 class="section-title">版本列表</h2>
        <div v-if="loading" class="loading"><span class="spin"></span>加载中</div>
        <div v-else-if="!releases.length" class="empty">还没有版本</div>
        <div v-for="r in releases" :key="r.id" class="release">
          <div class="release-head">
            <div class="version">{{ r.version }}</div>
            <span v-if="r.active" class="badge">主版本</span>
            <div class="grow"></div>
            <button class="btn btn-sm" @click="editing = { id: r.id, version: r.version, notes: r.notes, active: r.active }">编辑</button>
            <button v-if="!r.active" class="btn btn-sm" @click="activate(r)">设为主版本</button>
            <button class="btn btn-sm btn-danger" @click="remove(r)">删除</button>
          </div>
          <div class="notes">{{ r.notes || '暂无说明' }}</div>
          <div class="asset" v-for="f in r.assets" :key="f.id">
            <div class="asset-name">{{ f.label || '文件' }} · {{ f.file_name }}</div>
            <div class="asset-meta">{{ sizeText(f.size) }} · {{ f.created_at }}</div>
            <div class="grow"></div>
            <button class="btn btn-sm" @click="copy(f.sha256)">SHA</button>
            <a class="btn btn-sm" :href="downloadUrl(f.file_name)">下载</a>
            <button class="btn btn-sm btn-danger" @click="removeFile(f.id, r)">删除</button>
          </div>
        </div>
      </section>
    </div>

    <div class="modal-backdrop" v-if="confirmBox" @click.self="confirmBox = null">
      <div class="modal" style="max-width:400px">
        <h3>{{ confirmBox.title }}</h3>
        <div style="color:var(--ink-soft);line-height:1.7">{{ confirmBox.text }}</div>
        <div class="modal-foot"><button class="btn" @click="confirmBox = null">取消</button><button class="btn btn-danger" :disabled="busy" @click="runConfirm">确定删除</button></div>
      </div>
    </div>

    <div class="modal-backdrop" v-if="editing" @click.self="editing = null">
      <div class="modal">
        <h3>编辑版本</h3>
        <div class="field"><label>版本号</label><input v-model="editing.version" class="input" /></div>
        <div class="field"><label>更新说明</label><textarea v-model="editing.notes" class="textarea"></textarea></div>
        <div class="field"><label>设为主版本</label><button class="toggle" :class="{ on: editing.active }" @click="editing.active = !editing.active"></button></div>
        <div class="modal-foot"><button class="btn" @click="editing = null">取消</button><button class="btn btn-primary" :disabled="busy" @click="saveEdit">保存</button></div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.head { margin-bottom: 20px; }
.grid { display: grid; grid-template-columns: 340px 1fr; gap: 18px; align-items: start; }
.upload, .list { padding: 22px; }
.section-title { font-size: 15px; margin: 0 0 18px; font-weight: 650; }
.full { width: 100%; }
.release { padding: 16px 0; border-top: 1px solid var(--line); }
.release-head { display: flex; align-items: center; gap: 8px; }
.version { font-size: 16px; font-weight: 680; }
.badge { padding: 2px 8px; border-radius: 20px; background: var(--ok-soft); color: var(--ok); font-size: 11px; }
.grow { flex: 1; }
.notes { color: var(--ink-soft); margin: 8px 0 12px; white-space: pre-line; font-size: 13px; }
.asset { display: flex; align-items: center; gap: 8px; padding: 10px 12px; margin-top: 6px; border-radius: var(--radius-sm); background: var(--panel-soft); }
.asset-name { font-weight: 560; font-size: 13px; word-break: break-all; }
.asset-meta { color: var(--muted); font-size: 11px; white-space: nowrap; }
@media (max-width: 1000px) { .grid { grid-template-columns: 1fr; } .asset { flex-wrap: wrap; } }
</style>
