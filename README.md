# 斥候导航 · Scout Nav

自托管的网址导航站。**一个二进制、一个 SQLite 文件**：前端用 `go:embed` 打进可执行文件，没有运行时依赖，Docker 里就是一个容器一个卷。

配一个 Windows 客户端和浏览器扩展，把浏览器里散落几百个书签扫出来回传到「收件箱」，慢慢归类成自己要的导航页。

- 仓库：<https://github.com/heyzhu/scout-nav>
- 许可证：[AGPL-3.0](LICENSE)

## 功能

**导航页**

- 访问码门禁，私密分类仅登录可见
- 分类 / 书签增删改、拖拽排序、折叠、实时搜索
- 四种外观风格：极简、毛玻璃、商务、二次元；明暗主题 + 背景图 + 卡片宽度滑杆
- 二维码扫码在手机上打开、链接失效检测与筛选、重复网址去重
- `Ctrl+K` 命令面板：搜索并回车打开、输入网址快速添加
- HTML / JSON 导入导出（导入统一进收件箱，不直接污染导航页）

**收件箱**

- 客户端 / 扩展上传的书签按「主机 → 浏览器/Profile → 文件夹」分组
- 单条或批量归类、忽略、恢复，重复项自动标记与合并
- 采集端运行日志上报，后台按时间 / 来源 / 级别筛选排查

**运维**

- 全量备份 / 恢复（JSON，恢复前自动留底）
- favicon 一键抓取、批量链接检测
- 客户端发布管理：多版本、多文件、SHA-256 校验、公开下载页

## 快速开始（Docker）

```bash
git clone https://github.com/heyzhu/scout-nav.git && cd scout-nav
bash docker/build.sh                                   # 出 scout-nav:<版本> 和 :latest，并导出 tar
docker run -d --name scout-nav -p 8080:8080 -v scout-data:/data scout-nav:latest
```

打开 `http://<主机>:8080`，首次访问会引导设置访问码。

`docker/build.sh` 跑完会在 `docker/` 下留一个 `scout-nav-<版本>-amd64.tar`，拷到离线机器 `docker load -i` 就能用。打包参数、内置客户端机制、备份升级、常见问题见 **[DOCKER.md](DOCKER.md)**。

### 本地开发

```bash
cd web && npm ci && npm run build   # 前端 → web/dist
cd .. && go run .                   # http://localhost:8080
```

需要 Go 1.26+（与 `go.mod` 的 go 指令一致）、Node 18+。主包在仓库根目录（`main.go` + `embed.go`），所以是 `go run .` —— 这样才能用 `go:embed web/dist` 编成单文件。

## 配置

全部走环境变量，本地开发可放 `.env`（见 `.env.example`）：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | 监听端口 |
| `DB_PATH` | `./data/scout.db` | SQLite 路径（容器内 `/data/scout.db`） |
| `BASE_URL` | `http://localhost:<PORT>` | 对外地址，决定 Cookie 的 Secure 属性 |
| `SESSION_TTL` | `7` | 登录有效期（天） |
| `STORE_DIR` | `./data/favicons` | 图标缓存目录 |
| `DOWNLOAD_DIR` | `./data/downloads` | 客户端安装包目录 |
| `SEED_DIR` | 空 | 包内预置客户端目录，空 = 不启用 |
| `AGENT_VERSION` | `0.4.3` | 当前客户端版本号（页脚与下载页显示） |
| `BASE_PATH` | 空 | 挂在子路径时的前缀，如 `/nav`；空 = 根路径 |
| `SOCKET_PATH` | 空 | 额外监听的 Unix Socket（可选），空 = 只监听 TCP |

## 目录结构

```
main.go embed.go        # 服务入口 + 前端 embed
internal/
  config/               # 环境变量
  handler/              # HTTP 接口（导航、收件箱、发布、备份…）
  store/                # SQLite 访问层（纯 Go，无 CGO）
  importer/             # 浏览器书签 HTML 解析
  middleware/           # gzip 等
web/                    # Vue 3 + Vite 前端
agent/                  # Tauri 2 客户端（Rust + Vue）
release/                # 客户端成品，打包时拷进镜像
docker/                 # build.sh / build.bat
Dockerfile              # 前端 → 服务端 → alpine 三段构建
docker-compose.yml
```

## 客户端

两种采集端，与服务端协议完全一致（访问码鉴权）：

**浏览器扩展**（Chromium 通用包 + Firefox 包，共用 `extension/shared/` 核心）

```bash
bash extension/build.sh          # 产出 extension/dist/ 下两个 zip
```

Chrome / Edge / 360 / QQ 用 `chromium` 包，Firefox 用 `firefox` 包。首次打开按引导填服务端地址 + 访问码并测试连接。详见 **[extension/README.md](extension/README.md)**。

**Tauri 2 桌面端**（Windows x64）
只读扫描 Chrome / Edge / Firefox（含所有 Profile），勾选上传、失败缓存重试、可选定时同步，可导出 HTML / JSON，关键事件上报运行日志。

```bash
cd agent && npm install
npx tauri build --no-bundle            # 出 scout-agent.exe
python build-installer.py              # 出安装包 exe
python build-portable.py               # 出免安装 zip
```

产物放进 `release/` 后重新打包镜像，或在后台「发布管理」直接上传。**必须用 `tauri build`**，直接 `cargo build` 编出来的 exe 不含前端资源，双击会白屏。

## 公网部署（HTTPS 反代）

内网 HTTP 直连开箱即用。要放到公网，建议在前面挂一层 HTTPS 反代，只把反代暴露出去。

**关键差异**：Cookie 的 `Secure` 属性由 `BASE_URL` 决定。公网域名必须设 `BASE_URL=https://你的域名`，否则浏览器在 HTTPS 页面会拒绝发送 Cookie，表现为「反复跳登录」。

Nginx 示例：

```nginx
server {
    listen 443 ssl http2;
    server_name nav.example.com;
    ssl_certificate     /etc/letsencrypt/live/nav.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/nav.example.com/privkey.pem;

    add_header X-Content-Type-Options nosniff always;
    add_header X-Frame-Options SAMEORIGIN always;
    add_header Referrer-Policy same-origin always;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;   # 让后端识别 HTTPS
    }
}
```

对应服务端环境变量：`BASE_URL=https://nav.example.com`。安全提醒：

- 反代只暴露 443，后端端口不要直接对公网开放（云安全组 / 防火墙拦掉）。
- 访问码至少 4 位，不要在公网用弱口令；登录失败有内存限流。
- 挂在子路径（如 `/nav`）时同时设 `BASE_PATH`，反代需保留该前缀转发。

## 文档

- [DOCKER.md](DOCKER.md) —— 镜像打包、离线包、部署、备份升级、常见问题
- [使用说明.md](使用说明.md) —— 部署运维、客户端打包、接口与排障的完整手册

## 已知限制

- Tauri 桌面客户端仅 Windows；macOS / Linux 未打包（浏览器扩展无此限制）
- 扩展只读取当前浏览器 Profile，多账户需在每个 Profile 分别安装
- favicon 抓不到时回退首字母占位
- 自动更新只做版本提示，不静默替换

## 许可证

[GNU AGPL-3.0](LICENSE)。改了自己用没问题；把修改后的版本作为网络服务提供给他人时，需要按协议公开源码。
