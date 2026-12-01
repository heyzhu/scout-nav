<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { listen } from '@tauri-apps/api/event'
import { agentApi, type BookmarkItem, type BrowserProfile, type Config } from './api'

const VERSION = '0.4.3'
const config = ref<Config>({ server_url: '', access_code: '', sync_interval: 'off' })
const host = ref('')
const conn = ref('')
const connKind = ref('')
const busyPing = ref(false)
const busyScan = ref(false)
const busyUpload = ref(false)
const busyExport = ref('')
const confirmForget = ref(false)
const scanned = ref<BrowserProfile[]>([])
const chosen = ref<Set<string>>(new Set())
const expanded = ref<Set<string>>(new Set())
const uploaded = ref<Set<string>>(new Set())
const forceFull = ref(false)
const message = ref('')
const messageKind = ref('')
const cached = ref<string | null>(null)
const updateNote = ref('')
let syncTimer: number | undefined

function key(p: BrowserProfile) { return `${p.name}/${p.profile}` }
function itemKey(p: BrowserProfile, item: BookmarkItem) { return `${host.value}|${p.name}|${p.profile}|${item.url}` }

const selected = computed(() => scanned.value.filter(p => chosen.value.has(key(p)) && !p.error))
const selectedCount = computed(() => selected.value.reduce((n, p) => n + p.bookmarks.length, 0))

// 本机已上传过的指纹直接跳过，只传增量
const pending = computed(() => {
  const out: { profile: BrowserProfile; items: BookmarkItem[] }[] = []
  for (const p of selected.value) {
    const items = forceFull.value ? p.bookmarks : p.bookmarks.filter(b => !uploaded.value.has(itemKey(p, b)))
    if (items.length) out.push({ profile: p, items })
  }
  return out
})
const newCount = computed(() => pending.value.reduce((n, x) => n + x.items.length, 0))
const skipped = computed(() => Math.max(0, selectedCount.value - newCount.value))

onMounted(async () => {
  try {
    config.value = await agentApi.getConfig()
    host.value = await agentApi.hostname()
    cached.value = await agentApi.loadCache()
    uploaded.value = new Set(await agentApi.loadUploaded())
    if (config.value.server_url) {
      try {
        const release = await agentApi.latestRelease(config.value.server_url)
        if (release.version && release.version !== VERSION) updateNote.value = `服务端已发布 ${release.version}，可到导航页右上角「斥候下载」更新`
      } catch { /* ignore */ }
    }
    setupSync()
    listen('tray-sync', async () => {
      // 托盘「立即同步」：扫描 + 只传新增
      try {
        await scan()
        if (newCount.value) await doUpload()
        else notify('没有新增书签，无需同步', 'ok')
      } catch { /* 错误已在内部提示 */ }
    }).catch(() => { /* 非 Tauri 环境忽略 */ })
  } catch (e) { notify((e as Error).message, 'err') }
})

function setupSync() {
  if (syncTimer) { clearInterval(syncTimer); syncTimer = undefined }
  const ms = config.value.sync_interval === 'hour' ? 3600000 : config.value.sync_interval === 'day' ? 86400000 : 0
  if (!ms) return
  syncTimer = window.setInterval(async () => {
    try { await scan(); if (newCount.value) await doUpload() } catch { /* ignore */ }
  }, ms)
}

async function changeSync() {
  try { await agentApi.saveConfig(config.value); setupSync(); notify('同步设置已保存', 'ok') }
  catch (e) { notify((e as Error).message, 'err') }
}

function notify(text: string, kind: string) { message.value = text; messageKind.value = kind }

/** 关键事件上报服务端，失败静默（日志是排查手段，不能影响主流程）。 */
function report(level: 'info' | 'warn' | 'error', text: string) {
  if (!config.value.server_url || !config.value.access_code) return
  const levelNum = level === 'error' ? 3 : level === 'warn' ? 2 : 1
  if (levelNum < 2 && !logOptIn.value) return
  agentApi.reportLogs(config.value.server_url, config.value.access_code, [{ level, message: text }]).catch(() => {})
}
const logOptIn = ref(true)

async function testConnection() {
  if (!config.value.server_url || !config.value.access_code) return notify('请填写服务端地址与访问码', 'err')
  busyPing.value = true
  conn.value = '连接中'
  connKind.value = ''
  try {
    const version = await agentApi.ping(config.value.server_url, config.value.access_code)
    conn.value = `已连接 · 服务端 ${version}`
    connKind.value = 'ok'
    await agentApi.saveConfig(config.value)
  } catch (e) { conn.value = (e as Error).message; connKind.value = 'err' }
  finally { busyPing.value = false }
}

async function scan() {
  busyScan.value = true
  try {
    const list = await agentApi.scan()
    scanned.value = list
    const ok = list.filter(p => !p.error)
    // 只勾选有书签的配置，避免空配置干扰
    chosen.value = new Set(ok.filter(p => p.bookmarks.length).map(key))
    const accounts = ok.filter(p => p.account).length
    report('info', `扫描完成：${list.length} 个配置，${selectedCount.value} 条书签`)
    notify(
      list.length
        ? `发现 ${list.length} 个浏览器配置${accounts ? `（${accounts} 个已登录账号）` : ''}`
        : '未发现可读取的浏览器书签',
      list.length ? 'ok' : 'err',
    )
  } catch (e) { report('error', `扫描失败：${(e as Error).message}`); notify((e as Error).message, 'err') }
  finally { busyScan.value = false }
}

function toggleChosen(p: BrowserProfile) {
  const next = new Set(chosen.value)
  const k = key(p)
  if (next.has(k)) next.delete(k); else next.add(k)
  chosen.value = next
}
function toggleExpand(p: BrowserProfile) {
  const next = new Set(expanded.value)
  const k = key(p)
  if (next.has(k)) next.delete(k); else next.add(k)
  expanded.value = next
}

function buildPayload() {
  return {
    agent_version: VERSION,
    hostname: host.value,
    browsers: pending.value.map(x => ({ name: x.profile.name, profile: x.profile.profile, items: x.items })),
  }
}

async function doUpload(payload?: unknown) {
  const data = payload || buildPayload()
  if (!payload && newCount.value === 0) {
    return notify(forceFull.value ? '请先选择要上传的浏览器' : '没有新增书签，本机记录显示已全部上传', 'err')
  }
  busyUpload.value = true
  try {
    await agentApi.saveConfig(config.value)
    const res = await agentApi.upload(config.value.server_url, config.value.access_code, data)
    const body = data as { hostname: string; browsers: { name: string; profile: string; items: BookmarkItem[] }[] }
    const keys: string[] = []
    for (const b of body.browsers) for (const it of b.items) keys.push(`${body.hostname}|${b.name}|${b.profile}|${it.url}`)
    if (keys.length) {
      await agentApi.saveUploaded(keys)
      const next = new Set(uploaded.value)
      keys.forEach(k => next.add(k))
      uploaded.value = next
    }
    cached.value = null
    await agentApi.clearCache()
    report('info', `上传成功：${res.received} 条，重复 ${res.duplicates} 条`)
    notify(`上传成功：${res.received} 条，服务端判定重复 ${res.duplicates} 条`, 'ok')
  } catch (e) {
    try { await agentApi.cache(JSON.stringify(data)); cached.value = JSON.stringify(data) } catch { /* ignore */ }
    report('error', `上传失败：${(e as Error).message}`)
    notify(`${(e as Error).message} · 已缓存，可稍后重试`, 'err')
  } finally { busyUpload.value = false }
}

async function retryCached() {
  if (!cached.value) return
  try { await doUpload(JSON.parse(cached.value)) }
  catch { notify('缓存内容无效，请重新扫描', 'err') }
}

async function forgetUploaded() {
  try {
    await agentApi.clearUploaded()
    uploaded.value = new Set()
    notify('已清除本机上传记录，下次将全量上传', 'ok')
  } catch (e) { notify((e as Error).message, 'err') }
}

/* ── 导出：本机勾选的浏览器书签 → 系统「另存为」 ──
   HTML 走标准 NETSCAPE-Bookmark-file 格式（浏览器与服务端 ParseHTML 都认）；
   JSON 与服务端「管理员备份」结构一致，导入后进入收件箱而非直接建分类。 */

type FolderNode = { name: string; items: BookmarkItem[]; children: FolderNode[]; index: Map<string, FolderNode> }

function emptyNode(name: string): FolderNode {
  return { name, items: [], children: [], index: new Map() }
}

function buildTree(items: BookmarkItem[]): FolderNode {
  const root = emptyNode('')
  for (const it of items) {
    let cur = root
    for (const seg of it.folder_path) {
      let next = cur.index.get(seg)
      if (!next) {
        next = emptyNode(seg)
        cur.index.set(seg, next)
        cur.children.push(next)
      }
      cur = next
    }
    cur.items.push(it)
  }
  return root
}

function esc(s: string) {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function emitHTML(node: FolderNode, now: number, out: string[]) {
  for (const child of node.children) {
    out.push(`<DT><H3 ADD_DATE="${now}">${esc(child.name)}</H3>`)
    out.push('<DL><p>')
    emitHTML(child, now, out)
    out.push('</DL><p>')
  }
  for (const it of node.items) {
    out.push(`<DT><A HREF="${esc(it.url)}" ADD_DATE="${now}">${esc(it.title || it.url)}</A>`)
  }
}

function fileStamp() {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}`
}

function buildHTML(): string {
  const now = Math.floor(Date.now() / 1000)
  const out = [
    '<!DOCTYPE NETSCAPE-Bookmark-file-1>',
    '<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">',
    '<TITLE>斥候书签导出</TITLE>',
    '<H1>书签</H1>',
    '<DL><p>',
  ]
  for (const p of selected.value) {
    out.push(`<DT><H3 ADD_DATE="${now}">${esc(`${p.name} · ${p.profile}`)}</H3>`)
    out.push('<DL><p>')
    emitHTML(buildTree(p.bookmarks), now, out)
    out.push('</DL><p>')
  }
  out.push('</DL><p>')
  return out.join('\n')
}

function buildJSON(): string {
  const categories: Record<string, unknown>[] = []
  const bookmarks: Record<string, unknown>[] = []
  let cid = 0
  let bid = 0
  for (const p of selected.value) {
    cid += 1
    categories.push({
      id: cid,
      name: `${p.name} · ${p.profile}`,
      icon: '',
      sort: cid,
      private: false,
      limit_count: 0,
      created_at: '',
    })
    for (const it of p.bookmarks) {
      bid += 1
      bookmarks.push({
        id: bid,
        category_id: cid,
        title: it.title || it.url,
        url: it.url,
        icon: '',
        description: it.folder_path.join(' / '),
        sort: bid,
        source: 'agent',
        created_at: '',
        updated_at: '',
      })
    }
  }
  return JSON.stringify({
    version: 1,
    exported_at: new Date().toISOString(),
    source: `scout-agent ${VERSION}`,
    hostname: host.value,
    categories,
    bookmarks,
  }, null, 2)
}

async function doExport(kind: 'html' | 'json') {
  if (!selected.value.length) return notify('请先扫描并勾选要导出的浏览器', 'err')
  busyExport.value = kind
  try {
    const content = kind === 'html' ? buildHTML() : buildJSON()
    const saved = await agentApi.saveTextFile(`scout-bookmarks-${fileStamp()}.${kind}`, content)
    if (saved) notify(`已导出 ${selectedCount.value} 条书签到 ${saved}`, 'ok')
  } catch (e) { notify((e as Error).message, 'err') }
  finally { busyExport.value = '' }
}
</script>

<template>
  <div class="app">
    <div class="brand"><div class="brand-mark">斥</div><div class="brand-name">斥候 · 书签回传</div></div>
    <div v-if="updateNote" class="msg ok" style="margin:-8px 0 14px">{{ updateNote }}</div>

    <section class="card">
      <h2 class="card-title">服务端</h2>
      <div class="row">
        <input class="text grow" v-model="config.server_url" placeholder="http://域名:18080" />
        <input class="text grow" v-model="config.access_code" type="password" placeholder="导航访问码" />
        <button class="btn" :disabled="busyPing" @click="testConnection">测试连接</button>
      </div>
      <div class="status" :class="connKind">{{ conn || `本机：${host || '读取中'}` }}</div>
      <div class="row" style="margin-top:12px">
        <span class="note">定时同步</span>
        <select v-model="config.sync_interval" class="text" style="width:150px" @change="changeSync">
          <option value="off">关闭</option><option value="hour">每小时</option><option value="day">每天</option>
        </select>
      </div>

      <div class="divider"></div>

      <div class="row">
        <button class="btn btn-primary" :disabled="busyScan" @click="scan">
          <span v-if="busyScan" class="spin"></span> 扫描浏览器
        </button>
        <span class="note">含 Chrome、Edge、Brave、Vivaldi、Opera、360、QQ、搜狗、Firefox、LibreWolf、Floorp、Zen 等；多账号配置会逐个列出</span>
      </div>

      <div v-if="scanned.length" class="profiles" style="margin-top:14px">
        <div v-for="p in scanned" :key="key(p)" class="profile">
          <div class="profile-head">
            <input type="checkbox" :checked="chosen.has(key(p))" :disabled="!!p.error" @change="toggleChosen(p)" />
            <div class="grow" @click="toggleExpand(p)" style="cursor:pointer">
              <div class="profile-name">
                {{ p.name }}
                <span class="profile-meta">· {{ p.profile }}</span>
                <span v-if="p.account" class="account">{{ p.account }}</span>
              </div>
              <div class="profile-meta">{{ p.bookmarks.length }} 个书签 · {{ p.folders.length }} 个文件夹</div>
            </div>
            <span v-if="p.error" class="status err">{{ p.error }}</span>
          </div>
          <div v-if="expanded.has(key(p)) && p.folders.length" class="folders">
            <div v-for="f in p.folders" :key="f" class="folder"><span>{{ f }}</span><span>{{ p.bookmarks.filter(b => b.folder_path.join(' / ') === f).length }}</span></div>
          </div>
        </div>
      </div>

      <div class="summary">
        <div><div class="big">{{ newCount }}</div><div class="note">本次新增</div></div>
        <div><div class="big">{{ skipped }}</div><div class="note">本机已传</div></div>
        <label class="check"><input type="checkbox" v-model="forceFull" /> 忽略本机记录，全量重传</label>
        <div class="grow"></div>
        <button v-if="cached" class="btn" :disabled="busyUpload" @click="retryCached">继续上次上传</button>
        <button class="btn btn-primary" :disabled="busyUpload || (!newCount && !forceFull)" @click="doUpload()">
          <span v-if="busyUpload" class="spin"></span> 确认上传
        </button>
      </div>
      <div class="foot-note">
        <span>同一台电脑会记住已上传的网址，只传新增项。</span>
        <template v-if="confirmForget">
          <span style="color:#c0392b">清除后下次会全量重传，确定？</span>
          <button class="link" @click="forgetUploaded().finally(() => (confirmForget = false))">确定清除</button>
          <button class="link" @click="confirmForget = false">取消</button>
        </template>
        <button v-else class="link" @click="confirmForget = true">清除本机记录</button>
      </div>

      <div class="divider"></div>

      <div class="row">
        <span class="note">导出勾选的浏览器书签（不需要连接服务端）</span>
        <div class="grow"></div>
        <button class="btn" :disabled="!!busyExport || !selected.length" @click="doExport('html')">
          <span v-if="busyExport === 'html'" class="spin"></span> 导出 HTML
        </button>
        <button class="btn" :disabled="!!busyExport || !selected.length" @click="doExport('json')">
          <span v-if="busyExport === 'json'" class="spin"></span> 导出 JSON
        </button>
      </div>
      <div class="foot-note">
        <span>HTML 保留文件夹层级，可直接导入浏览器；JSON 与导航服务端「数据导入」格式一致，导入后进入收件箱待分类。</span>
      </div>
      <div class="foot-note">
        <span>关闭窗口会缩到右下角托盘；右键托盘图标可「打开面板 / 立即同步 / 退出」。</span>
      </div>
      <div v-if="message" class="msg" :class="messageKind">{{ message }}</div>
    </section>
  </div>
</template>
