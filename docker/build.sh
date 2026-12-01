#!/usr/bin/env bash
# 打包 Scout Nav 镜像：前端 + Go 单二进制 + release/ 里的客户端成品，全部塞进一个镜像。
#
#   bash docker/build.sh                 # 打 scout-nav:<版本> 和 :latest，并导出 tar 到本目录
#   IMAGE=ghcr.io/me/scout-nav TAG=test bash docker/build.sh
#   PUSH=1 bash docker/build.sh          # 构建完顺带 docker push
#   NO_CACHE=1 bash docker/build.sh      # 不用缓存，彻底重来
#   SKIP_SAVE=1 bash docker/build.sh     # 不导出 tar（只要本机镜像时用）
#
# 可用环境变量：IMAGE / TAG / VERSION / PLATFORM / NPM_REGISTRY / GOPROXY / PUSH / NO_CACHE / SKIP_SAVE / OUT_DIR
set -euo pipefail

# 脚本所在目录：导出的镜像 tar 默认落在这里，拿到离线机器上 docker load 就能用。
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
IMAGE="${IMAGE:-scout-nav}"
PLATFORM="${PLATFORM:-linux/amd64}"
OUT_DIR="${OUT_DIR:-$SCRIPT_DIR}"

die() { echo "错误: $*" >&2; exit 1; }
command -v docker >/dev/null 2>&1 || die "找不到 docker，请先安装 Docker"

# 版本号优先级：VERSION 环境变量 > release/ 里最新的安装包 > 客户端 tauri.conf.json
detect_version() {
  local v=""
  if [ -n "${VERSION:-}" ]; then printf '%s' "$VERSION"; return; fi
  v="$(ls -1 "$ROOT"/release/scout-agent-*-x64-setup.exe 2>/dev/null \
        | sed -E 's/.*scout-agent-([0-9]+\.[0-9]+\.[0-9]+)-x64-setup\.exe/\1/' \
        | sort -V | tail -1 || true)"
  if [ -z "$v" ] && [ -f "$ROOT/agent/src-tauri/tauri.conf.json" ]; then
    v="$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]+)".*/\1/p' "$ROOT/agent/src-tauri/tauri.conf.json" | head -1)"
  fi
  printf '%s' "${v:-0.0.0}"
}

VER="$(detect_version)"
TAG="${TAG:-$VER}"

# 客户端成品检查：没有也能编，但镜像里就没有内置客户端，/download 会是空的。
ASSETS="$(ls -1 "$ROOT"/release/scout-agent-* 2>/dev/null | grep -E '\.(zip|exe|msi)$' || true)"
if [ -z "$ASSETS" ]; then
  echo "提示: release/ 下没有客户端产物，本次镜像不含内置客户端（仍可正常使用导航站）。"
  echo "      需要内置时先把 exe/zip 放进 release/，或看 agent/README.md 自己编一个。"
else
  echo "内置客户端:"
  echo "$ASSETS" | while read -r f; do printf '  %s (%s)\n' "$(basename "$f")" "$(du -h "$f" | cut -f1)"; done
fi

BUILD_ARGS=(
  --platform "$PLATFORM"
  --build-arg "VERSION=$VER"
  --build-arg "NPM_REGISTRY=${NPM_REGISTRY:-https://registry.npmmirror.com}"
  --build-arg "GOPROXY=${GOPROXY:-https://goproxy.cn,direct}"
  -t "${IMAGE}:${TAG}"
  -f "$ROOT/Dockerfile"
)
if [ "$TAG" != "latest" ]; then BUILD_ARGS+=(-t "${IMAGE}:latest"); fi
if [ "${NO_CACHE:-0}" = "1" ]; then BUILD_ARGS+=(--no-cache); fi

echo "构建 ${IMAGE}:${TAG}（客户端版本 ${VER}，平台 ${PLATFORM}）"
docker build "${BUILD_ARGS[@]}" "$ROOT"

echo
echo "完成: ${IMAGE}:${TAG}"
echo "启动: docker run -d --name scout-nav -p 8080:8080 -v scout-data:/data ${IMAGE}:${TAG}"

# 把镜像导出成 tar，落到脚本所在目录：目标机器没有外网 / 不能连镜像仓库时，
# scp 过去 `docker load -i <tar>` 就能起。文件名带版本和架构，避免两个架构互相覆盖。
if [ "${SKIP_SAVE:-0}" = "1" ]; then
  echo "已按 SKIP_SAVE=1 跳过导出 tar"
else
  ARCH_TAG="${PLATFORM#*/}"
  ARCH_TAG="${ARCH_TAG//\//-}"
  TAR="${OUT_DIR}/${IMAGE##*/}-${TAG}-${ARCH_TAG}.tar"
  mkdir -p "$OUT_DIR"
  echo "导出镜像: ${TAR}"
  docker save -o "$TAR" "${IMAGE}:${TAG}"
  printf '导出完成: %s (%s)\n' "$TAR" "$(du -h "$TAR" | cut -f1)"
  echo "在目标机器上: docker load -i $(basename "$TAR")"
fi

if [ "${PUSH:-0}" = "1" ]; then
  echo "推送 ${IMAGE}:${TAG}"
  docker push "${IMAGE}:${TAG}"
  if [ "$TAG" != "latest" ]; then docker push "${IMAGE}:latest"; fi
fi
