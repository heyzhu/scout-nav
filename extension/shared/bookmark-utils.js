/**
 * 书签树扁平化与当前 Profile 扫描。
 * 扁平化规则与 Tauri 客户端一致：
 *   item = { folder_path: string[], title: string, url: string }
 */
import { callAsync, getApi } from './bridge.js'

/** 从 UA 识别浏览器名（与上报包 browsers[].name 对应）。 */
export function detectBrowserName(ua) {
  const s = ua || (typeof navigator !== 'undefined' ? navigator.userAgent : '')
  if (/Edg\//i.test(s)) return 'Edge'
  if (/OPR\//i.test(s)) return 'Opera'
  if (/Vivaldi\//i.test(s)) return 'Vivaldi'
  if (/Brave\//i.test(s)) return 'Brave'
  if (/QQBrowser\//i.test(s)) return 'QQBrowser'
  if (/360SE|QIHU/i.test(s)) return '360'
  if (/Firefox\//i.test(s)) return 'Firefox'
  if (/Chrome\//i.test(s)) return 'Chrome'
  return 'Browser'
}

/** 从 UA 识别操作系统，用于主机名兜底。 */
export function detectPlatform(ua) {
  const s = ua || (typeof navigator !== 'undefined' ? navigator.userAgent : '')
  if (/Windows NT/i.test(s)) return 'Windows'
  if (/Mac OS X/i.test(s)) return 'macOS'
  if (/Android/i.test(s)) return 'Android'
  if (/iPhone|iPad|iPod/i.test(s)) return 'iOS'
  if (/Linux/i.test(s)) return 'Linux'
  return '未知系统'
}

/** 主机名留空时的兜底，例如 "Chrome on Windows"。 */
export function fallbackHostname(ua) {
  return `${detectBrowserName(ua)} on ${detectPlatform(ua)}`
}

/**
 * 把 chrome.bookmarks.getTree() 返回的树扁平化。
 * 根节点（id 为 '0'）本身不计入 folder_path，它的直接子文件夹即为第一层。
 * 返回 { items, folders }，folders 为 'a / b' 形式的文件夹路径列表。
 */
export function flattenBookmarkTree(tree) {
  const items = []
  const folderSet = new Set()
  const roots = Array.isArray(tree) ? tree : tree ? [tree] : []

  const walk = (nodes, path) => {
    if (!Array.isArray(nodes)) return
    for (const node of nodes) {
      if (!node) continue
      if (node.url) {
        const url = String(node.url)
        if (!url.trim()) continue
        items.push({
          folder_path: path.slice(),
          title: node.title || url,
          url,
        })
      } else if (Array.isArray(node.children)) {
        // 根目录 id '0' 没有有效名称，跳过，避免 folder_path 出现无意义层级。
        const name = node.title && String(node.id) !== '0' ? String(node.title) : ''
        const nextPath = name ? [...path, name] : path.slice()
        if (nextPath.length) folderSet.add(nextPath.join(' / '))
        walk(node.children, nextPath)
      }
    }
  }

  for (const root of roots) {
    if (root && String(root.id) === '0' && Array.isArray(root.children)) {
      walk(root.children, [])
    } else {
      walk([root], [])
    }
  }

  return { items, folders: [...folderSet] }
}

/**
 * 扫描当前浏览器 Profile 的书签。
 * 扩展只能读取当前 Profile，因此只返回一个配置项；多账户需在每个 Profile 分别安装。
 * 权限被拒时返回带明确文案的 error，便于 UI 显示「重试」入口。
 */
export async function scanCurrentProfile() {
  const api = getApi()
  const empty = {
    name: detectBrowserName(),
    profile: 'Default',
    account: null,
    bookmarks: [],
    folders: [],
    error: null,
  }
  if (!api || !api.bookmarks) {
    return { ...empty, error: '书签 API 不可用，请检查浏览器版本' }
  }

  try {
    const tree = await callAsync(api.bookmarks, 'getTree')
    const { items, folders } = flattenBookmarkTree(tree)
    return { ...empty, bookmarks: items, folders }
  } catch (e) {
    const raw = (e && e.message) || String(e)
    const denied = /permission|denied|not allowed|拒绝|权限/i.test(raw)
    return {
      ...empty,
      error: denied
        ? '读取书签被拒绝，请允许扩展读取书签后重试'
        : `扫描书签失败：${raw}`,
    }
  }
}
