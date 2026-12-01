# 斥候导航 · 浏览器扩展

双端浏览器扩展，功能与交互对齐现有 Tauri 桌面客户端（`agent/`）。共享核心只维护一份，构建时复制到各包的 `_shared/`。

## 目录结构

```
extension/
  shared/                  共享核心（唯一实现，两包共用）
    bridge.js              兼容层：API 命名空间、Promise 包装、HTTP 与错误分类
    bookmark-utils.js      书签树扁平化为 folder_path / title / url
    config.js              storage 读写：地址/访问码/主机名/间隔/指纹/缓存/日志队列
    ping.js                测试连接
    report.js              日志批量上报
    upload.js              打包上传 + 失败缓存续传 + 定时同步
    popup-controller.js    弹窗 UI 业务逻辑
  packages/
    chromium/              Chrome / Edge / 360 / QQ 通用包（MV3 service worker）
    firefox/               Firefox 包（browser_specific_settings.gecko）
  build.sh / build.bat     构建脚本
  dist/                    构建产物 zip
  tools/gen_icons.py       图标生成脚本
```

## 构建

```bash
# Windows Git Bash
bash extension/build.sh
# Windows CMD
extension\build.bat
```

产物：
- `extension/dist/scout-bookmark-chromium.zip`
- `extension/dist/scout-bookmark-firefox.zip`

构建脚本会把 `shared/*.js` 复制到 `packages/<pkg>/_shared/`，`_shared/` 是生成目录，请勿手工修改。

## 协议（严格对齐服务端，禁止改字段）

- `POST /api/agent/ping`
  body `{ "access_code": "..." }` → `{ status:"ok", version, server }`
- `POST /api/agent/bookmarks`
  body：
  ```json
  {
    "agent_version": "0.4.3",
    "access_code": "...",
    "hostname": "...",
    "browsers": [
      { "name": "Chrome", "profile": "Default", "items": [ { "folder_path": ["收藏夹栏","工作"], "title": "标题", "url": "https://..." } ] }
    ]
  }
  ```
  → `{ received: n, duplicates: n, ok: true }`。单次 ≤5000 条、body ≤8MB。
- `POST /api/agent/logs`
  body：
  ```json
  {
    "agent_type": "extension",
    "agent_version": "0.4.3",
    "access_code": "...",
    "hostname": "...",
    "logs": [ { "level": "info", "message": "..." } ]
  }
  ```
  → `{ ok: true, received: n }`。单次最多 100 条。

鉴权仅使用访问码，不上传设备 Token。

## 两包差异

| 项 | Chromium | Firefox |
| --- | --- | --- |
| 命名空间 | `chrome.*` | `browser.*` |
| 后台 | MV3 service worker（`service_worker`） | MV3 event page（`scripts`） |
| manifest 特项 | 无 | `browser_specific_settings.gecko` |
| 业务逻辑 | 全部来自 `../shared/` | 全部来自 `../shared/` |
| API 风格 | 回调风格，读 `runtime.lastError` | Promise 风格 |

## 功能要点

- 三步引导：填地址与访问码 → 测试连接 → 允许读取书签并扫描；授权被拒时提示并可「重试」。
- 主机名手填，留空按 UA 兜底（如 `Chrome on Windows`）。
- 只传新增：指纹 `hostname|browser|profile|url`；可「忽略本机记录，全量重传」。
- 上传失败缓存 payload，弹窗显示「继续上次上传」；错误按鉴权失败、网络不通、服务端 5xx 分类提示。
- 关键事件写本地日志队列，批量经 `/api/agent/logs` 上报，失败不影响主流程。
- 自动同步：关闭 / 每小时 / 每天，由后台 alarm 触发，复用手动上传逻辑。
- 当前只读取本浏览器 Profile，多账户需在每个 Profile 分别安装。

## 验证

1. `bash extension/build.sh` 应产出两个 zip。
2. `for f in extension/shared/*.js extension/packages/*/*.js; do node --check "$f"; done` 应无语法错误。
3. 浏览器加载 unpacked 扩展，按三步引导测试连接、扫描、上传。
