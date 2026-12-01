/**
 * Chromium 包 MV3 service worker。
 * 只注册 alarm 监听：popup 关闭后由它触发扫描+上传，复用 _shared/upload.js 的逻辑。
 * 使用动态 import 是为了兼容经典脚本形式的 service worker，避免不同浏览器对
 * manifest 中 background.type=module 支持不一致的问题。
 */
globalThis.__SCOUT_API__ = globalThis.chrome || globalThis.browser

const api = globalThis.__SCOUT_API__

if (api && api.alarms && api.alarms.onAlarm) {
  api.alarms.onAlarm.addListener((alarm) => {
    if (!alarm || alarm.name !== 'scout-auto-sync') return

    import('./_shared/upload.js')
      .then((mod) => mod.syncOnce())
      .catch((e) => {
        // 兜底：同步入口自身的异常也要落到日志队列，并尽力上报。
        const msg = '定时同步异常：' + ((e && e.message) || e)
        Promise.all([
          import('./_shared/report.js'),
          import('./_shared/config.js'),
        ])
          .then(([report, configMod]) =>
            configMod.getConfig().then((cfg) =>
              report.log('error', msg).then(() => report.flushLogs(cfg)),
            ),
          )
          .catch(() => { /* 日志失败不影响主流程 */ })
      })
  })
}
