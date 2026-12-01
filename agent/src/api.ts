import { invoke } from '@tauri-apps/api/core'

export interface BookmarkItem {
  folder_path: string[]
  title: string
  url: string
}

export interface BrowserProfile {
  name: string
  profile: string
  account?: string | null
  bookmarks: BookmarkItem[]
  folders: string[]
  error: string | null
}

export interface Config {
  server_url: string
  access_code: string
  sync_interval: string
}

export interface UploadResult {
  received: number
  duplicates: number
  ok: boolean
}

export interface ReleaseInfo {
  version: string
  notes: string
  file_name: string
  published_at: string
}

// Tauri 命令失败时 reject 的是 Rust Err(String) 的原始字符串，而非 Error 对象。
// 统一转成 Error，避免界面读取 .message 得到 undefined 而看起来毫无反应。
function toError(e: unknown): Error {
  if (e instanceof Error) return e
  if (typeof e === 'string') return new Error(e)
  if (e && typeof e === 'object' && 'message' in e) return new Error(String((e as { message: unknown }).message))
  return new Error(String(e))
}

async function call<T>(cmd: string, args?: Record<string, unknown>): Promise<T> {
  try {
    return await invoke<T>(cmd, args)
  } catch (e) {
    throw toError(e)
  }
}

export const agentApi = {
  getConfig: () => call<Config>('get_config'),
  saveConfig: (config: Config) => call<void>('save_config', { config }),
  ping: (serverUrl: string, accessCode: string) => call<string>('ping', { serverUrl, accessCode }),
  scan: () => call<BrowserProfile[]>('scan_browsers'),
  upload: (serverUrl: string, accessCode: string, payload: unknown) =>
    call<UploadResult>('upload', { serverUrl, accessCode, payload }),
  cache: (payload: string) => call<void>('cache_result', { payload }),
  loadCache: () => call<string | null>('load_cache'),
  clearCache: () => call<void>('clear_cache'),
  loadUploaded: () => call<string[]>('load_uploaded'),
  saveUploaded: (keys: string[]) => call<void>('save_uploaded', { keys }),
  clearUploaded: () => call<void>('clear_uploaded'),
  hostname: () => call<string>('hostname'),
  latestRelease: (serverUrl: string) => call<ReleaseInfo>('latest_release', { serverUrl }),
  // 弹系统「另存为」对话框；用户取消时返回 null。
  saveTextFile: (defaultName: string, content: string) =>
    call<string | null>('save_text_file', { defaultName, content }),
  // 运行日志上报（失败不影响主流程）
  reportLogs: (serverUrl: string, accessCode: string, logs: { level: string; message: string }[]) =>
    call<number>('report_logs', { serverUrl, accessCode, logs }),
}
