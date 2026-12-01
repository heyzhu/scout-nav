// 应用可能被挂在子路径下（例如反向代理把应用挂在 /nav，并且**保留前缀**转发）。
//
// 服务端在 index.html 里注入了 <base href>，所以 document.baseURI 永远指向
// 应用根目录，与当前路由无关（在 /admin/settings 下也成立）。这里读它得到前缀，
// 站内所有「以 / 开头」的地址都过一遍 withBase()：
//   - 根路径部署时前缀是 /，withBase 原样返回，行为与改造前完全一致
//   - 子路径部署时变成 /nav/api/...
//
// 注意：不要用 import.meta.env.BASE_URL（那是构建期常量，运行时拿不到实际前缀），
// 也不要用 location.pathname（子路由下会算错）。
function readBase(): string {
  if (typeof document === 'undefined') return '/'
  try {
    const p = new URL(document.baseURI).pathname
    return p.endsWith('/') ? p : p + '/'
  } catch {
    return '/'
  }
}

export const APP_BASE = readBase()

/** 给站内绝对路径加应用前缀；非 / 开头的（外链、data:）原样返回。 */
export function withBase(path: string): string {
  if (!path || !path.startsWith('/')) return path
  if (APP_BASE === '/') return path
  return APP_BASE.replace(/\/$/, '') + path
}
