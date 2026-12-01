/**
 * 配置与本机状态持久化（chrome.storage.local / browser.storage.local）。
 * 统一封装为 Promise，调用方无需关心回调与命名空间差异。
 */
import { callAsync, getApi, ApiError } from './bridge.js'
import { fallbackHostname } from './bookmark-utils.js'

const KEY = {
  serverUrl: 'server_url',
  accessCode: 'access_code',
  hostname: 'hostname',
  syncInterval: 'sync_interval',
  uploaded: 'uploaded_fingerprints',
  pendingPayload: 'pending_payload',
  logQueue: 'log_queue',
  onboarded: 'onboarded',
  lastSync: 'last_sync_at',
}

async function storageGet(keys) {
  const api = getApi()
  if (!api || !api.storage) throw new ApiError('扩展存储不可用', 'config')
  return (await callAsync(api.storage.local, 'get', keys)) || {}
}

async function storageSet(obj) {
  const api = getApi()
  if (!api || !api.storage) throw new ApiError('扩展存储不可用', 'config')
  await callAsync(api.storage.local, 'set', obj)
}

export async function getConfig() {
  const data = await storageGet([
    KEY.serverUrl,
    KEY.accessCode,
    KEY.hostname,
    KEY.syncInterval,
  ])
  return {
    server_url: data[KEY.serverUrl] || '',
    access_code: data[KEY.accessCode] || '',
    hostname: data[KEY.hostname] || '',
    sync_interval: data[KEY.syncInterval] || 'off',
  }
}

/** 只保存传入的字段，避免误清空未涉及的配置。 */
export async function saveConfig(config) {
  const patch = {}
  for (const k of ['server_url', 'access_code', 'hostname', 'sync_interval']) {
    if (config && Object.prototype.hasOwnProperty.call(config, k)) {
      patch[k] = config[k] == null ? '' : String(config[k])
    }
  }
  if (Object.keys(patch).length) await storageSet(patch)
}

/** 用户填了主机名就用用户的，否则用 UA 兜底。 */
export function effectiveHostname(config) {
  const custom = config && config.hostname ? String(config.hostname).trim() : ''
  return custom || fallbackHostname()
}

/** 已上传指纹：hostname|browser|profile|url（与 Tauri 客户端一致）。 */
export function fingerprint(hostname, browserName, profile, url) {
  return `${hostname || ''}|${browserName || ''}|${profile || ''}|${url || ''}`
}

export async function getUploaded() {
  const data = await storageGet(KEY.uploaded)
  const list = data[KEY.uploaded]
  return new Set(Array.isArray(list) ? list : [])
}

export async function addUploaded(keys) {
  if (!keys || !keys.length) return
  const current = await getUploaded()
  keys.forEach((k) => current.add(k))
  await storageSet({ [KEY.uploaded]: [...current] })
}

export async function clearUploaded() {
  await storageSet({ [KEY.uploaded]: [] })
}

export async function getPendingPayload() {
  const data = await storageGet(KEY.pendingPayload)
  const raw = data[KEY.pendingPayload]
  if (!raw) return null
  try {
    return typeof raw === 'string' ? JSON.parse(raw) : raw
  } catch {
    // 缓存损坏时视为无缓存，不阻塞用户重新扫描
    return null
  }
}

export async function setPendingPayload(payload) {
  await storageSet({ [KEY.pendingPayload]: payload ? JSON.stringify(payload) : null })
}

export async function clearPendingPayload() {
  await setPendingPayload(null)
}

export async function getLogQueue() {
  const data = await storageGet(KEY.logQueue)
  const list = data[KEY.logQueue]
  return Array.isArray(list) ? list : []
}

export async function setLogQueue(list) {
  await storageSet({ [KEY.logQueue]: Array.isArray(list) ? list : [] })
}

export async function isOnboarded() {
  const data = await storageGet(KEY.onboarded)
  return data[KEY.onboarded] === true
}

export async function setOnboarded(value) {
  await storageSet({ [KEY.onboarded]: !!value })
}

export async function getLastSync() {
  const data = await storageGet(KEY.lastSync)
  return data[KEY.lastSync] || 0
}

export async function setLastSync(ts) {
  await storageSet({ [KEY.lastSync]: ts || Date.now() })
}
