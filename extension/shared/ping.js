/**
 * 测试连接：POST /api/agent/ping
 * body: { access_code }，返回 { status, version, server }
 */
import { postJson, ApiError } from './bridge.js'

export async function ping(serverUrl, accessCode) {
  const data = await postJson(
    serverUrl,
    '/api/agent/ping',
    { access_code: accessCode || '' },
    15000,
  )
  if (!data || data.status !== 'ok') {
    throw new ApiError('服务端返回异常，请确认地址是否正确', 'server')
  }
  return { version: data.version || '', server: data.server || '' }
}
