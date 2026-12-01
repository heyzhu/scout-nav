/**
 * Chromium 包弹窗入口。
 * 只负责声明使用的 API 命名空间，全部业务逻辑来自 _shared/。
 */
globalThis.__SCOUT_API__ = globalThis.chrome || globalThis.browser

import { initPopup } from './_shared/popup-controller.js'

initPopup()
