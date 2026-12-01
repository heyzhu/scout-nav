# Docker 打包与部署

一个镜像 = 前端静态资源 + Go 单二进制 + 客户端成品（`release/`）。启动后是一个容器、一个 `/data` 卷，没有外部依赖。

## 1. 准备

- Docker 20.10+（Windows 用 Docker Desktop）
- 把客户端成品放进 `release/`，文件名保持 `scout-agent-<版本>-x64-setup.exe` / `-portable.zip` 的形式（版本号会被自动识别）
- 没有成品也能打包，只是镜像里不含客户端，`/download` 会是空的

## 2. 打包

```bash
bash docker/build.sh                # Linux / macOS / Git Bash
```

```bat
docker\build.bat                    :: Windows CMD
```

产物：

1. 本机镜像 `scout-nav:<版本>` 与 `scout-nav:latest`，默认平台 `linux/amd64`；
2. **离线包** `docker/scout-nav-<版本>-<架构>.tar` —— 由 `docker save` 导出，落在脚本所在目录。

常用变量（环境变量或行内传）：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `IMAGE` | `scout-nav` | 镜像名，带仓库地址可直接推 |
| `TAG` | 客户端版本号 | 镜像标签 |
| `VERSION` | 自动识别 | 写进镜像的 `AGENT_VERSION` |
| `PLATFORM` | `linux/amd64` | 需要 ARM 就 `linux/arm64` |
| `NPM_REGISTRY` | `https://registry.npmmirror.com` | 海外改 `https://registry.npmjs.org` |
| `GOPROXY` | `https://goproxy.cn,direct` | 海外改 `https://proxy.golang.org,direct` |
| `PUSH=1` | 关 | 构建完推送到仓库 |
| `NO_CACHE=1` | 关 | 跳过缓存重新构建 |
| `SKIP_SAVE=1` | 关 | 不导出离线 tar，只留本机镜像 |
| `OUT_DIR` | 脚本所在目录 | 离线 tar 的输出目录 |

```bash
IMAGE=ghcr.io/you/scout-nav TAG=0.4.3 PUSH=1 bash docker/build.sh
```

### 离线包怎么用

`docker/build.sh` 跑完会在 `docker/` 下留一个 `scout-nav-0.4.3-amd64.tar`。拷到不能连外网的机器上：

```bash
docker load -i scout-nav-0.4.3-amd64.tar
docker run -d --name scout-nav -p 8080:8080 -v scout-data:/data scout-nav:latest
```

导出 ARM 架构的离线包：`PLATFORM=linux/arm64 bash docker/build.sh`（文件名会带 `-arm64`，两个架构不会互相覆盖）。
只想要 `:latest` 一个标签时传 `TAG=latest`，脚本就不会再加 `:latest`。

## 3. 运行

```bash
docker run -d --name scout-nav \
  -p 8080:8080 \
  -v scout-data:/data \
  --restart unless-stopped \
  scout-nav:latest
```

或 `docker compose up -d --build`。首次打开 `http://<主机>:8080` 会引导设置访问码。

**反代提醒**：`BASE_URL` 要填对外地址（如 `https://nav.example.com`），否则下载链接和二维码会指向内网地址。

## 4. 内置客户端怎么生效

镜像里的成品放在 `/app/seed`（`SEED_DIR`）。容器**首次启动**时，程序把它们复制到 `/data/downloads` 并登记成发布版本，`/download` 立刻可下载；重复启动不会重复登记，也不会覆盖你在后台上传过的文件。

因此：

- 换了新版客户端 → 把新文件放进 `release/`，重新 `build.sh`，删旧容器重建（保留同一个 `/data` 卷），新版本会被自动登记并激活
- 想彻底换成自己上传的版本 → 后台「发布管理」上传后切主版本即可，`/download` 以数据库为准

## 5. 数据与升级

```bash
# 备份（数据库 + 图标 + 安装包）
docker run --rm -v scout-data:/data -v "$PWD":/backup alpine \
  tar czf /backup/scout-data-$(date +%F).tar.gz -C /data .

# 升级到新镜像
docker compose pull && docker compose up -d      # 用仓库镜像
docker compose up -d --build                     # 本地重新构建
```

`/data` 里是 `scout.db`、`favicons/`、`downloads/`，直接拷走即可迁移。

## 6. 常见问题

| 现象 | 原因与处理 |
| --- | --- |
| 构建卡在 `npm ci` | 网络问题，换 `NPM_REGISTRY`；或先在本机构建好用 `docker build --build-arg` 缓存 |
| `unhealthy` | 看 `docker logs scout-nav`；端口不对或 `/data` 不可写 |
| `/download` 是空的 | `release/` 里没成品，或旧容器没重建（`seed` 只在启动时读一次） |
| 中文文件名下载异常 | 用浏览器直接点，不要手拼 URL（服务端已做 UTF-8 编码） |
