#!/usr/bin/env python3
"""把编译好的 scout-agent.exe 与 WebView2Loader.dll 打成免安装 ZIP，解压即可运行。"""
import argparse
import json
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent


def version() -> str:
    try:
        return json.loads((ROOT / "src-tauri" / "tauri.conf.json").read_text(encoding="utf-8"))["version"]
    except (OSError, ValueError, KeyError):
        return "0.4.0"


def default_exe() -> Path:
    candidates = [
        ROOT / "src-tauri" / "target" / "x86_64-pc-windows-gnu" / "release" / "scout-agent.exe",
        ROOT.parents[2] / "scout-agent-build" / "src-tauri" / "target" / "x86_64-pc-windows-gnu" / "release" / "scout-agent.exe",
    ]
    for path in candidates:
        if path.is_file():
            return path
    return candidates[0]


def find_webview_loader(exe: Path) -> Path:
    release_dir = exe.parent
    candidates = [release_dir / "WebView2Loader.dll"]
    candidates.extend(sorted(release_dir.glob("build/webview2-com-sys-*/out/x64/WebView2Loader.dll")))
    candidates.extend(sorted(release_dir.glob("build/webview2-com-sys-*/out/WebView2Loader.dll")))
    for path in candidates:
        if path.is_file():
            return path
    raise FileNotFoundError(
        f"找不到 WebView2Loader.dll（已查找：{release_dir}）。请先完成 Tauri 编译，再执行打包。"
    )


def main() -> int:
    parser = argparse.ArgumentParser(description="打包 scout-agent 客户端免安装版")
    parser.add_argument("exe", nargs="?", help="scout-agent.exe 路径，默认自动查找 Tauri 编译产物")
    parser.add_argument("--out", help="输出目录，默认当前目录")
    args = parser.parse_args()

    exe = Path(args.exe).expanduser().resolve() if args.exe else default_exe().resolve()
    if not exe.is_file():
        print(f"找不到客户端主程序：{exe}", file=sys.stderr)
        return 1

    try:
        dll = find_webview_loader(exe)
    except FileNotFoundError as e:
        print(str(e), file=sys.stderr)
        return 1

    ver = version()
    out_dir = Path(args.out).expanduser().resolve() if args.out else Path.cwd()
    out_dir.mkdir(parents=True, exist_ok=True)
    zip_path = out_dir / f"scout-agent-{ver}-x64-portable.zip"
    note = (
        "斥候 · 书签回传客户端（免安装版）\r\n"
        "解压后双击 scout-agent.exe 即可运行，无需安装、无需管理员权限。\r\n"
        f"版本：{ver}\r\n"
        "已附带 WebView2Loader.dll；若系统提示缺少 WebView2 运行时，按提示安装 Edge WebView2 Runtime。\r\n"
        "配置与缓存保存在当前用户的 AppData 目录。\r\n"
    )
    with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        z.write(exe, "scout-agent.exe")
        z.write(dll, "WebView2Loader.dll")
        z.writestr("使用说明.txt", note.encode("utf-8"))

    print(f"已生成：{zip_path}")
    print(f"主程序：{exe}")
    print(f"动态库：{dll}")
    print(f"大小：{zip_path.stat().st_size / 1048576:.1f} MB")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
