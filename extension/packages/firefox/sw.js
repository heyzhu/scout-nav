/**
 * Firefox 包后台脚本（MV3 event page）。
 * 使用 browser.* 命名空间；alarm 触发时动态加载 _shared/upload.js。
 * 动态 import 用于兼容经典脚本形式的后台脚本，避免依赖 background.type=module。
 */
globalThis.__SCOUT_API__ = globalThis.browser || globalThis.chrome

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
