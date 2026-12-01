/**
 * Firefox 包弹窗入口。
 * 优先使用 Promise 风格的 browser.*，全部业务逻辑来自 _shared/。
 */
globalThis.__SCOUT_API__ = globalThis.browser || globalThis.chrome

import { initPopup } from './_shared/popup-controller.js'

initPopup()
