/**
 * 打包 + 上传 + 失败缓存续传 + 定时同步入口。
 * 与 Tauri 客户端共用同一套协议和指纹规则。
 */
import {
  callAsync, getApi, postJson, ApiError, VERSION, LIMITS, errorMessage,
} from './bridge.js'
import {
  getConfig,
  getUploaded,
  addUploaded,
  setPendingPayload,
  getPendingPayload,
  clearPendingPayload,
  effectiveHostname,
  fingerprint,
  setLastSync,
} from './config.js'
import { scanCurrentProfile } from './bookmark-utils.js'
import { log, flushLogs } from './report.js'

export const ALARM_NAME = 'scout-auto-sync'

/**
 * 构建上传 payload（不含 access_code，鉴权在 uploadPayload 时从配置注入）。
 * 默认只传新增，forceFull 时全量重传。
 */
export function buildPayload({ hostname, profile, items, uploaded, forceFull }) {
  const host = effectiveHostname({ hostname })
  const name = profile && profile.name ? profile.name : 'Browser'
  const prof = profile && profile.profile ? profile.profile : 'Default'
  const source = Array.isArray(items) ? items : []
  const selected = forceFull
    ? source.slice()
    : source.filter((it) => !uploaded || !uploaded.has(fingerprint(host, name, prof, it.url)))

  return {
    agent_version: VERSION,
    hostname: host,
    browsers: [{ name, profile: prof, items: selected }],
  }
}

/** payload 内条目总数。 */
export function payloadCount(payload) {
  const browsers = (payload && payload.browsers) || []
  return browsers.reduce((n, b) => n + ((b && b.items && b.items.length) || 0), 0)
}

/** 上传前校验服务端限制，避免无谓请求。 */
function assertWithinLimits(payload) {
  const count = payloadCount(payload)
  if (count > LIMITS.MAX_ITEMS) {
    throw new ApiError(`单次最多上传 ${LIMITS.MAX_ITEMS} 条，当前 ${count} 条，请分批上传`, 'limit')
  }
  const bytes = new TextEncoder().encode(JSON.stringify(payload)).length
  if (bytes > LIMITS.MAX_BODY_BYTES) {
    throw new ApiError('上传内容超过 8MB，请减少条目后重试', 'limit')
  }
  return count
}

/**
 * 上传 payload。
 * 成功后写入已上传指纹并清理失败缓存；
 * 失败时把原始 payload 存入 storage，供弹窗「继续上次上传」使用。
 */
export async function uploadPayload(config, payload, { cacheOnFailure = true } = {}) {
  const count = assertWithinLimits(payload)
  await log('info', `上传开始：${count} 条`)

  try {
    const result = await postJson(config.server_url, '/api/agent/bookmarks', {
      agent_version: VERSION,
      access_code: config.access_code,
      hostname: payload.hostname,
      browsers: payload.browsers,
    })

    const keys = []
    for (const b of payload.browsers || []) {
      for (const it of b.items || []) {
        keys.push(fingerprint(payload.hostname, b.name, b.profile, it.url))
      }
    }
    await addUploaded(keys)
    await clearPendingPayload()
    await log('info', `上传成功：received ${result.received || 0}，duplicates ${result.duplicates || 0}`)
    await flushLogs(config)
    return result
  } catch (e) {
    await log('error', `上传失败：${errorMessage(e)}`)
    if (cacheOnFailure) {
      try {
        await setPendingPayload(payload)
      } catch {
        // 缓存写入失败不能覆盖网络错误本身
      }
    }
    await flushLogs(config)
    throw e
  }
}

/** 从缓存恢复并重试上次失败的上传。 */
export async function retryPendingUpload(config) {
  const payload = await getPendingPayload()
  if (!payload) throw new ApiError('没有待续传的内容', 'config')
  return uploadPayload(config, payload)
}

/**
 * 定时同步入口：扫描 -> 只传新增 -> 上报日志。
 * popup 关闭后由 service worker 中的 alarm 触发，复用与手动上传完全相同的逻辑。
 */
export async function syncOnce() {
  const config = await getConfig()
  if (!config.server_url || !config.access_code) {
    await log('warn', '定时同步跳过：未配置服务端地址或访问码')
    await flushLogs(config)
    throw new ApiError('请先填写服务端地址与访问码', 'config')
  }

  await log('info', '定时同步触发：开始扫描')
  const profile = await scanCurrentProfile()
  if (profile.error) {
    await log('error', `定时同步扫描失败：${profile.error}`)
    await flushLogs(config)
    throw new ApiError(profile.error, 'permission')
  }

  const uploaded = await getUploaded()
  const payload = buildPayload({
    hostname: effectiveHostname(config),
    profile,
    items: profile.bookmarks,
    uploaded,
    forceFull: false,
  })
  const count = payloadCount(payload)
  if (!count) {
    await log('info', '定时同步：没有新增书签，跳过上传')
    await flushLogs(config)
    return { received: 0, duplicates: 0, skipped: true }
  }

  const result = await uploadPayload(config, payload)
  await setLastSync(Date.now())
  return result
}

/** 按设置创建或清除 alarm。interval: off | hour | day */
export async function setupAlarm(interval) {
  const api = getApi()
  if (!api || !api.alarms) return

  try {
    await callAsync(api.alarms, 'clear', ALARM_NAME)
  } catch {
    // alarm 不存在时忽略
  }

  const minutes = interval === 'hour' ? 60 : interval === 'day' ? 1440 : 0
  if (!minutes) return

  await callAsync(api.alarms, 'create', ALARM_NAME, {
    periodInMinutes: minutes,
    delayInMinutes: minutes,
  })
}
