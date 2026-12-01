/**
 * 跨端兼容层与通用工具（两包共用，禁止在包内复制）。
 *
 * 各包入口脚本会在调用业务逻辑前设置 globalThis.__SCOUT_API__：
 *   Chromium 包 -> globalThis.chrome || globalThis.browser
 *   Firefox 包  -> globalThis.browser || globalThis.chrome
 * 这里采用懒解析：即使静态 import 先于入口赋值执行，也不会拿到 undefined。
 */

// 与 Tauri 客户端保持一致的版本号，会随上传包上报。
export const VERSION = '0.4.3'

// 服务端限制：单次 ≤5000 条、body ≤8MB；日志单次 ≤100 条。
export const LIMITS = {
  MAX_ITEMS: 5000,
  MAX_BODY_BYTES: 8 * 1024 * 1024,
  MAX_LOGS: 100,
  MAX_QUEUE: 500,
}

/** 返回当前浏览器扩展命名空间（懒解析）。 */
export function getApi() {
  return globalThis.__SCOUT_API__ || globalThis.chrome || globalThis.browser
}

function runtimeLastError() {
  try {
    const chrome = globalThis.chrome
    return chrome && chrome.runtime ? chrome.runtime.lastError : null
  } catch {
    return null
  }
}

/**
 * 把扩展 API 调用统一包装成 Promise。
 * - Firefox 的 browser.* 原生返回 Promise，不接收回调；
 * - Chromium 的 chrome.* 使用回调风格，错误通过 runtime.lastError 传递。
 *
 * 用法：callAsync(api.storage.local, 'get', 'server_url')
 */
export function callAsync(obj, method, ...args) {
  const target = obj || getApi()
  if (!target || typeof target[method] !== 'function') {
    return Promise.reject(new Error(`扩展 API 不可用：${method}`))
  }
  const fn = target[method].bind(target)

  // Firefox：browser.* 为 Promise 风格
  if (typeof globalThis.browser !== 'undefined' && getApi() === globalThis.browser) {
    try {
      return Promise.resolve(fn(...args))
    } catch (e) {
      return Promise.reject(e)
    }
  }

  // Chromium：chrome.* 为回调风格
  return new Promise((resolve, reject) => {
    try {
      fn(...args, (value) => {
        const last = runtimeLastError()
        if (last) reject(new Error(last.message || '扩展 API 调用失败'))
        else resolve(value)
      })
    } catch (e) {
      reject(e)
    }
  })
}

/** 带错误分类的应用错误：auth / network / server / limit / config / permission / unknown。 */
export class ApiError extends Error {
  constructor(message, kind = 'unknown', status = 0) {
    super(message)
    this.name = 'ApiError'
    this.kind = kind
    this.status = status
  }
}

/** 用户填写的地址补全协议、去掉尾部斜杠。 */
export function normalizeServerUrl(value) {
  let url = String(value == null ? '' : value).trim()
  if (!url) throw new ApiError('请先填写服务端地址', 'config')
  if (!/^https?:\/\//i.test(url)) url = 'http://' + url
  return url.replace(/\/+$/, '')
}

/**
 * POST JSON。错误按状态码分类：
 *   401/403 -> auth（访问码无效）
 *   5xx     -> server（服务端错误）
 *   网络/超时 -> network
 */
export async function postJson(serverUrl, path, body, timeoutMs = 20000) {
  const url = normalizeServerUrl(serverUrl) + path
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null
  const timer = controller ? setTimeout(() => controller.abort(), timeoutMs) : null
  let response

  try {
    const init = {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }
    if (controller) init.signal = controller.signal
    response = await fetch(url, init)
  } catch (e) {
    if (e && e.name === 'AbortError') {
      throw new ApiError('请求超时，请检查服务端地址与网络', 'network')
    }
    throw new ApiError(`网络不通：${(e && e.message) || e}`, 'network')
  } finally {
    if (timer) clearTimeout(timer)
  }

  if (response.status === 401 || response.status === 403) {
    throw new ApiError('访问码无效或已过期，请检查导航访问码', 'auth', response.status)
  }
  if (response.status >= 500) {
    throw new ApiError(`服务端错误（HTTP ${response.status}）`, 'server', response.status)
  }

  let data = null
  try {
    data = await response.json()
  } catch {
    // 响应体可能为空或非 JSON，交给下面的状态判断处理
  }
  if (!response.ok) {
    const msg = (data && (data.error || data.message)) || `请求失败（HTTP ${response.status}）`
    throw new ApiError(msg, 'unknown', response.status)
  }
  return data || {}
}

/** 把任意异常转成可读文案。 */
export function errorMessage(e) {
  if (e instanceof Error) return e.message
  if (typeof e === 'string') return e
  return String(e || '未知错误')
}
