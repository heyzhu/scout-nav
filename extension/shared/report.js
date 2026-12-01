/**
 * 本地日志队列 + POST /api/agent/logs 批量上报。
 * 上报失败只保留队列并写 console，绝不影响扫描/上传主流程。
 */
import { postJson, VERSION, LIMITS, errorMessage } from './bridge.js'
import { getLogQueue, setLogQueue, effectiveHostname } from './config.js'

/** 写入一条本地日志。level 仅允许 info/warn/error。 */
export async function log(level, message) {
  const safeLevel = ['info', 'warn', 'error'].indexOf(level) >= 0 ? level : 'info'
  let queue = []
  try {
    queue = await getLogQueue()
  } catch {
    // 存储不可用时无法记录，放弃即可
    return
  }
  queue.push({
    level: safeLevel,
    message: String(message == null ? '' : message).slice(0, 500),
    at: Date.now(),
  })
  if (queue.length > LIMITS.MAX_QUEUE) {
    queue.splice(0, queue.length - LIMITS.MAX_QUEUE)
  }
  try {
    await setLogQueue(queue)
  } catch {
    // 同上：日志写入失败不影响主流程
  }
}

/**
 * 把队列按每批最多 100 条上报。
 * 服务端尚未部署 /api/agent/logs 时会 404，此处归类为 unknown 并保留队列。
 */
export async function flushLogs(config) {
  let queue
  try {
    queue = await getLogQueue()
  } catch {
    return { sent: 0 }
  }
  if (!queue.length) return { sent: 0 }
  if (!config || !config.server_url || !config.access_code) return { sent: 0 }

  const batch = queue.slice(0, LIMITS.MAX_LOGS)
  const body = {
    agent_type: 'extension',
    agent_version: VERSION,
    access_code: config.access_code,
    hostname: effectiveHostname(config),
    logs: batch.map((x) => ({ level: x.level, message: x.message })),
  }

  try {
    await postJson(config.server_url, '/api/agent/logs', body, 10000)
    await setLogQueue(queue.slice(batch.length))
    return { sent: batch.length }
  } catch (e) {
    console.warn('[斥候] 日志上报失败：' + errorMessage(e))
    return { sent: 0, error: e }
  }
}
