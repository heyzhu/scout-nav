/**
 * 弹窗 UI 控制器（两包共用业务逻辑，入口只负责设置 API 命名空间）。
 * 交互风格对齐 Tauri 客户端：品牌头、服务端卡片、配置列表、勾选、计数摘要、消息条。
 */
import { errorMessage } from './bridge.js'
import {
  getConfig,
  saveConfig,
  getUploaded,
  clearUploaded,
  effectiveHostname,
  fingerprint,
  isOnboarded,
  setOnboarded,
  getPendingPayload,
} from './config.js'
import { scanCurrentProfile } from './bookmark-utils.js'
import { ping } from './ping.js'
import { log, flushLogs } from './report.js'
import {
  buildPayload,
  payloadCount,
  uploadPayload,
  retryPendingUpload,
  setupAlarm,
} from './upload.js'

const $ = (id) => document.getElementById(id)

const state = {
  config: { server_url: '', access_code: '', hostname: '', sync_interval: 'off' },
  profile: null,
  chosen: true,
  uploaded: new Set(),
  pending: null,
  forceFull: false,
  connected: false,
  guideStep: 0,
  finishedGuide: false,
  forgetArmed: false,
  busy: { ping: false, scan: false, upload: false },
}

const GUIDE_STEPS = [
  '第 1 步 / 共 3 步：在下方填写服务端地址与访问码',
  '第 2 步 / 共 3 步：点击「测试连接」验证地址与访问码',
  '第 3 步 / 共 3 步：点击「扫描浏览器」，允许读取书签后扫描',
]

function notify(text, kind = '') {
  const el = $('message')
  if (!el) return
  el.textContent = text || ''
  el.className = 'msg' + (kind ? ' ' + kind : '')
  el.hidden = !text
}

/** 引导区的即时提示，可附带「重试」按钮。 */
function guideResult(text, kind = '', retryKind = '') {
  const el = $('guide-result')
  if (!el) return
  el.hidden = !text
  el.className = 'status' + (kind ? ' ' + kind : '')
  el.textContent = text || ''
  if (retryKind) {
    const btn = document.createElement('button')
    btn.className = 'link'
    btn.textContent = '重试'
    btn.onclick = retryKind === 'ping' ? onPing : onScan
    el.appendChild(btn)
  }
}

function renderGuide() {
  const box = $('guide')
  if (!box) return
  box.hidden = state.finishedGuide
  if (state.finishedGuide) return
  $('guide-step').textContent = `第 ${state.guideStep + 1} / 3 步`
  $('guide-text').textContent = GUIDE_STEPS[state.guideStep] || ''
  $('guide-prev').hidden = state.guideStep === 0
  $('guide-next').textContent = state.guideStep === 2 ? '完成' : '下一步'
}

function renderConfig() {
  $('serverUrl').value = state.config.server_url
  $('accessCode').value = state.config.access_code
  $('hostname').value = state.config.hostname
  $('syncInterval').value = state.config.sync_interval
  if (!state.busy.ping) {
    $('conn').textContent = state.connected
      ? `已连接 · ${effectiveHostname(state.config)}`
      : `本机：${effectiveHostname(state.config)}`
    $('conn').className = 'status' + (state.connected ? ' ok' : '')
  }
}

/** 本次待上传条目：默认只传新增；全量重传时忽略本机指纹。 */
function pendingItems() {
  if (!state.profile || !state.chosen || state.profile.error) return []
  const host = effectiveHostname(state.config)
  const { name, profile, bookmarks } = state.profile
  if (state.forceFull) return bookmarks.slice()
  return bookmarks.filter(
    (it) => !state.uploaded.has(fingerprint(host, name, profile, it.url)),
  )
}

function renderProfiles() {
  const box = $('profiles')
  box.innerHTML = ''
  const p = state.profile
  if (!p) return

  const card = document.createElement('div')
  card.className = 'profile'

  const head = document.createElement('div')
  head.className = 'profile-head'

  const cb = document.createElement('input')
  cb.type = 'checkbox'
  cb.checked = state.chosen && !p.error
  cb.disabled = !!p.error
  cb.onchange = () => {
    state.chosen = cb.checked
    renderSummary()
  }

  const info = document.createElement('div')
  info.className = 'grow'
  const name = document.createElement('div')
  name.className = 'profile-name'
  name.textContent = `${p.name} · ${p.profile}`
  const meta = document.createElement('div')
  meta.className = 'profile-meta'
  meta.textContent = `${p.bookmarks.length} 个书签 · ${p.folders.length} 个文件夹`
  info.appendChild(name)
  info.appendChild(meta)

  head.appendChild(cb)
  head.appendChild(info)
  if (p.error) {
    const err = document.createElement('span')
    err.className = 'status err'
    err.textContent = p.error
    head.appendChild(err)
    // 授权被拒等失败场景，除引导区外在这里也提供持久的重试入口
    const retry = document.createElement('button')
    retry.className = 'link'
    retry.textContent = '重试'
    retry.onclick = onScan
    head.appendChild(retry)
  }
  card.appendChild(head)

  if (p.folders.length) {
    const folders = document.createElement('div')
    folders.className = 'folders'
    for (const f of p.folders) {
      const row = document.createElement('div')
      row.className = 'folder'
      const label = document.createElement('span')
      label.textContent = f
      const count = document.createElement('span')
      count.textContent = String(
        p.bookmarks.filter((b) => b.folder_path.join(' / ') === f).length,
      )
      row.appendChild(label)
      row.appendChild(count)
      folders.appendChild(row)
    }
    card.appendChild(folders)
  }

  box.appendChild(card)
}

function renderSummary() {
  const total = state.profile && state.chosen && !state.profile.error
    ? state.profile.bookmarks.length
    : 0
  const pending = pendingItems().length
  $('newCount').textContent = String(pending)
  $('skipCount').textContent = String(Math.max(0, total - pending))
  $('btnUpload').disabled = state.busy.upload || pending === 0
  $('btnRetry').hidden = !state.pending
  $('btnRetry').disabled = state.busy.upload
  $('btnScan').disabled = state.busy.scan
  $('btnPing').disabled = state.busy.ping
  $('forceFull').checked = state.forceFull
  $('btnForget').textContent = state.forgetArmed ? '确定清除' : '清除本机记录'
}

/** 保存配置并按当前设置重建 alarm（关闭时停止）。 */
async function persistConfig() {
  await saveConfig(state.config)
  await setupAlarm(state.config.sync_interval)
}

function collectConfigInputs() {
  state.config.server_url = $('serverUrl').value.trim()
  state.config.access_code = $('accessCode').value.trim()
  state.config.hostname = $('hostname').value.trim()
  state.config.sync_interval = $('syncInterval').value
}

async function refreshUploaded() {
  try {
    state.uploaded = await getUploaded()
  } catch {
    state.uploaded = new Set()
  }
}

async function refreshPending() {
  try {
    state.pending = await getPendingPayload()
  } catch {
    state.pending = null
  }
}

async function onPing() {
  collectConfigInputs()
  if (!state.config.server_url || !state.config.access_code) {
    notify('请填写服务端地址与访问码', 'err')
    guideResult('请填写服务端地址与访问码', 'err')
    return
  }

  state.busy.ping = true
  state.connected = false
  $('conn').textContent = '连接中'
  $('conn').className = 'status'
  renderSummary()

  try {
    const result = await ping(state.config.server_url, state.config.access_code)
    state.connected = true
    $('conn').textContent = `已连接 · 服务端 ${result.version || '未知版本'}`
    $('conn').className = 'status ok'
    await log('info', `测试连接成功：服务端 ${result.version || ''}`)
    await flushLogs(state.config)
    await persistConfig()
    if (state.guideStep === 1) guideResult('连接成功，可以进入下一步', 'ok')
    notify('连接成功', 'ok')
  } catch (e) {
    const msg = errorMessage(e)
    $('conn').textContent = msg
    $('conn').className = 'status err'
    await log('warn', `测试连接失败：${msg}`)
    await flushLogs(state.config)
    if (state.guideStep === 1) guideResult(msg, 'err', 'ping')
    notify(msg, 'err')
  } finally {
    state.busy.ping = false
    renderConfig()
    renderSummary()
  }
}

async function onScan() {
  state.busy.scan = true
  notify('扫描中…')
  renderSummary()
  await log('info', '扫描开始：读取当前 Profile 书签树')

  const profile = await scanCurrentProfile()
  state.profile = profile
  state.chosen = !profile.error
  renderProfiles()
  renderSummary()

  if (profile.error) {
    notify(profile.error, 'err')
    await log('error', `扫描失败：${profile.error}`)
    await flushLogs(state.config)
    if (state.guideStep === 2) guideResult(profile.error, 'err', 'scan')
  } else {
    const msg = `发现 1 个浏览器配置（${profile.name} · ${profile.profile}），共 ${profile.bookmarks.length} 个书签`
    notify(msg, 'ok')
    await log('info', `扫描完成：${profile.bookmarks.length} 个书签，${profile.folders.length} 个文件夹`)
    await flushLogs(state.config)
    if (state.guideStep === 2) guideResult(msg, 'ok')
  }
  state.busy.scan = false
  renderSummary()
}

async function onUpload() {
  collectConfigInputs()
  if (!state.config.server_url || !state.config.access_code) {
    return notify('请填写服务端地址与访问码', 'err')
  }
  if (!state.profile || state.profile.error || !state.chosen) {
    return notify('请先扫描并勾选要上传的浏览器', 'err')
  }
  const items = pendingItems()
  if (!items.length && !state.forceFull) {
    return notify('没有新增书签，本机记录显示已全部上传', 'err')
  }
  if (payloadCount(buildPayload({
    hostname: effectiveHostname(state.config),
    profile: state.profile,
    items: state.profile.bookmarks,
    uploaded: state.uploaded,
    forceFull: state.forceFull,
  })) === 0) {
    return notify('请先选择要上传的浏览器', 'err')
  }

  state.busy.upload = true
  renderSummary()
  try {
    await persistConfig()
    const payload = buildPayload({
      hostname: effectiveHostname(state.config),
      profile: state.profile,
      items: state.profile.bookmarks,
      uploaded: state.uploaded,
      forceFull: state.forceFull,
    })
    const result = await uploadPayload(state.config, payload)
    await refreshUploaded()
    await refreshPending()
    notify(
      `上传成功：${result.received || 0} 条，服务端判定重复 ${result.duplicates || 0} 条`,
      'ok',
    )
  } catch (e) {
    await refreshPending()
    notify(`${errorMessage(e)} · 已缓存，可稍后重试`, 'err')
  } finally {
    state.busy.upload = false
    renderSummary()
  }
}

async function onRetry() {
  collectConfigInputs()
  if (!state.config.server_url || !state.config.access_code) {
    return notify('请填写服务端地址与访问码', 'err')
  }
  state.busy.upload = true
  renderSummary()
  try {
    const result = await retryPendingUpload(state.config)
    await refreshUploaded()
    await refreshPending()
    notify(
      `续传成功：${result.received || 0} 条，服务端判定重复 ${result.duplicates || 0} 条`,
      'ok',
    )
  } catch (e) {
    await refreshPending()
    notify(`${errorMessage(e)} · 缓存已保留，可稍后重试`, 'err')
  } finally {
    state.busy.upload = false
    renderSummary()
  }
}

async function onForget() {
  if (!state.forgetArmed) {
    state.forgetArmed = true
    renderSummary()
    notify('清除后下次会全量重传，请再次点击确认', '')
    return
  }
  try {
    await clearUploaded()
    await refreshUploaded()
    notify('已清除本机上传记录，下次将全量上传', 'ok')
  } catch (e) {
    notify(errorMessage(e), 'err')
  } finally {
    state.forgetArmed = false
    renderSummary()
  }
}

async function onGuideNext() {
  if (state.guideStep === 0) {
    collectConfigInputs()
    if (!state.config.server_url || !state.config.access_code) {
      return guideResult('请先填写服务端地址与访问码', 'err')
    }
    try {
      await persistConfig()
    } catch (e) {
      return guideResult(errorMessage(e), 'err')
    }
    state.guideStep = 1
  } else if (state.guideStep === 1) {
    if (!state.connected) {
      return guideResult('请先点击「测试连接」并确认连接成功', 'err')
    }
    state.guideStep = 2
  } else {
    if (!state.profile || state.profile.error) {
      return guideResult('请先完成书签扫描（或点击「跳过引导」）', 'err')
    }
    await setOnboarded(true)
    state.finishedGuide = true
    $('guide').hidden = true
    notify('引导完成，可以设置定时同步或上传书签', 'ok')
    return
  }
  guideResult('')
  renderGuide()
}

async function onGuidePrev() {
  if (state.guideStep > 0) {
    state.guideStep -= 1
    guideResult('')
    renderGuide()
  }
}

async function skipGuide() {
  collectConfigInputs()
  try {
    await persistConfig()
  } catch {
    // 跳过引导时存储失败不阻止用户继续
  }
  await setOnboarded(true)
  state.finishedGuide = true
  $('guide').hidden = true
}

function bindEvents() {
  $('btnPing').onclick = onPing
  $('btnScan').onclick = onScan
  $('btnUpload').onclick = onUpload
  $('btnRetry').onclick = onRetry
  $('btnForget').onclick = onForget
  $('guide-next').onclick = onGuideNext
  $('guide-prev').onclick = onGuidePrev
  $('guide-skip').onclick = skipGuide

  $('forceFull').onchange = () => {
    state.forceFull = $('forceFull').checked
    renderSummary()
  }

  const inputIds = ['serverUrl', 'accessCode', 'hostname', 'syncInterval']
  for (const id of inputIds) {
    $(id).addEventListener('change', async () => {
      collectConfigInputs()
      renderConfig()
      renderSummary()
      try {
        await persistConfig()
        notify('设置已保存', 'ok')
      } catch (e) {
        notify(errorMessage(e), 'err')
      }
    })
  }
}

/** 弹窗入口，由各包的 popup.js 调用。 */
export async function initPopup() {
  bindEvents()
  try {
    state.config = await getConfig()
    await refreshUploaded()
    await refreshPending()
    state.finishedGuide = await isOnboarded()
  } catch (e) {
    notify(errorMessage(e), 'err')
  }

  renderConfig()
  renderProfiles()
  renderSummary()
  renderGuide()
}
