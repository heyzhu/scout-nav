# ── 1. 前端 ──────────────────────────────────────────────────────────────
FROM node:22-alpine AS web
# 默认走国内镜像源；海外网络可传 --build-arg NPM_REGISTRY=https://registry.npmjs.org
ARG NPM_REGISTRY=https://registry.npmmirror.com
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --registry="${NPM_REGISTRY}" --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ── 2. 服务端（纯 Go SQLite，无需 CGO）────────────────────────────────────
# 版本与 go.mod 的 go 指令保持一致（go.mod 目前要求 1.26）
FROM golang:1.26-alpine AS app
ARG GOPROXY=https://goproxy.cn,direct
ENV CGO_ENABLED=0 GOOS=linux GOFLAGS=-trimpath GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
RUN go build -ldflags="-s -w" -o /out/scout-nav .

# ── 3. 运行时 ────────────────────────────────────────────────────────────
FROM alpine:3.20
ARG VERSION=0.4.3
ENV AGENT_VERSION=${VERSION} \
    PORT=8080 \
    DB_PATH=/data/scout.db \
    STORE_DIR=/data/favicons \
    DOWNLOAD_DIR=/data/downloads \
    SEED_DIR=/app/seed \
    TZ=Asia/Shanghai
LABEL org.opencontainers.image.title="Scout Nav" \
      org.opencontainers.image.description="自托管导航站 + 浏览器书签回传客户端" \
      org.opencontainers.image.version="${VERSION}"

RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=app /out/scout-nav /app/scout-nav
# 客户端成品打进镜像；首次启动由程序复制到 /data/downloads 并登记为发布版本。
COPY release/ /app/seed/
RUN mkdir -p /data/downloads /data/favicons
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=15s --retries=3 \
    CMD wget -q -O- http://127.0.0.1:8080/api/health || exit 1
CMD ["/app/scout-nav"]
