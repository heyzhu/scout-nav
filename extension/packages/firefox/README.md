# 斥候 · 书签回传（Firefox 包）

适用于 Firefox（Manifest V3，最低版本 115）。使用 `browser.*` 命名空间，并在 manifest 中声明 `browser_specific_settings.gecko`。

## 安装（开发模式）

1. 打开 `about:debugging#/runtime/this-firefox`。
2. 点击「临时载入附加组件」，选择 `extension/packages/firefox/manifest.json`。
   - 若使用构建产物，先运行 `extension/build.sh`，解压 `dist/scout-bookmark-firefox.zip` 后选择其中的 manifest.json。

> 临时载入的扩展在重启 Firefox 后需要重新载入；正式分发需签名。

## 使用

与 Chromium 包一致：
1. 三步引导：填写服务端地址与访问码 → 测试连接 → 扫描书签。
2. 主机名留空时自动按 UA 生成（如 `Firefox on Windows`）。
3. 勾选配置后上传，默认只传新增，可全量重传。
4. 自动同步：「关闭 / 每小时 / 每天」，由后台脚本触发。

## 权限说明

- `bookmarks`：读取当前 Profile 的书签树。
- `storage`：保存地址、访问码、已上传指纹、失败缓存与日志队列。
- `alarms`：定时同步。
- 主机权限 `http://*/*`、`https://*/*`：服务端地址由用户自行填写。

## 隐私

书签数据仅发送到用户填写的服务端地址；不上传浏览器账号信息。当前只读取本浏览器 Profile，多账户需在每个 Profile 分别安装。

## 商店元数据

见 `store/metadata.md`；截图占位说明见 `screenshots/README.md`。
