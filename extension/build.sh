#!/usr/bin/env bash
# 构建两个浏览器扩展包：把 shared/ 复制到各包的 _shared/，并产出 zip 到 dist/。
# 在 Windows 下用 Git Bash 运行：bash extension/build.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SHARED="$ROOT/shared"
DIST="$ROOT/dist"

mkdir -p "$DIST"

for pkg in chromium firefox; do
  PKG="$ROOT/packages/$pkg"
  if [ ! -d "$PKG" ]; then
    echo "缺少扩展包目录：$PKG" >&2
    exit 1
  fi

  # 重新生成 _shared/，避免残留旧文件
  rm -rf "$PKG/_shared"
  mkdir -p "$PKG/_shared"
  cp "$SHARED"/*.js "$PKG/_shared/"

  ZIP="$DIST/scout-bookmark-$pkg.zip"
  rm -f "$ZIP"

  if command -v zip >/dev/null 2>&1; then
    (cd "$PKG" && zip -qr "$ZIP" .)
  else
    # 没有 zip 命令时用 Python 打包（Python 3 环境）
    python - "$PKG" "$ZIP" <<'PY'
import os
import sys
import zipfile

src, out = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as zf:
    for root, _dirs, files in os.walk(src):
        for name in files:
            path = os.path.join(root, name)
            zf.write(path, os.path.relpath(path, src))
PY
  fi

  echo "已生成：$ZIP"
done

# 同步到前端 public 目录：vite build 会原样拷进 web/dist/extensions/，
# 这样下载页 /extensions/ 下的产物始终与 extension/dist 一致。
mkdir -p "$ROOT/../web/public/extensions"
cp -f "$DIST"/scout-bookmark-*.zip "$ROOT/../web/public/extensions/"

echo "构建完成，产物目录：$DIST（已同步到 web/public/extensions/）"
