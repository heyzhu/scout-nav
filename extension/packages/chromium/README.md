# 斥候 · 书签回传（Chromium 包）

适用于 Chrome、Edge、360、QQ 浏览器等 Chromium 内核浏览器（Manifest V3）。

## 安装（开发模式）

1. 打开浏览器扩展管理页（Chrome 为 `chrome://extensions`）。
2. 开启「开发者模式」。
3. 点击「加载已解压的扩展程序」，选择 `extension/packages/chromium` 目录。
   - 若使用构建产物，先运行 `extension/build.sh`，解压 `dist/scout-bookmark-chromium.zip` 后选择解压目录。

## 使用

1. 首次打开弹窗会显示三步引导：
   1. 填写服务端地址（如 `http://域名:18080`）与导航访问码；
   2. 点击「测试连接」；
   3. 点击「扫描浏览器」并允许读取书签。
2. 主机名可留空，留空时按 UA 自动填充（如 `Chrome on Windows`）。
3. 勾选要上传的配置，点击「确认上传」。
4. 默认只传新增；需要全量重传时勾选「忽略本机记录，全量重传」。
5. 自动同步可设为「关闭 / 每小时 / 每天」，由后台 service worker 触发。

## 权限说明

- `bookmarks`：读取当前 Profile 的书签树。
- `storage`：保存地址、访问码、已上传指纹、失败缓存与日志队列。
- `alarms`：定时同步。
- 主机权限 `http://*/*`、`https://*/*`：服务端地址由用户自行填写，需允许向该地址发起请求。

## 隐私

书签数据仅发送到用户填写的服务端地址；访问码只用于鉴权，不上传浏览器账号信息。

## 商店元数据

见 `store/metadata.md`；截图占位说明见 `screenshots/README.md`。
