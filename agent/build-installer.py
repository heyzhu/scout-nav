#!/usr/bin/env python3
"""用本机 NSIS 打包 Windows 安装包（不依赖 tauri bundler 的在线下载）。

用法：
    python build-installer.py                 # 自动查找 tauri 编译产物与 NSIS
    python build-installer.py --exe xxx.exe --nsis C:\\path\\to\\nsis-3.13 --out dist

说明：原先 `tauri build` 的 NSIS 环节需要从 GitHub 下载 NSIS 与插件 DLL，
在弱网环境下经常失败；本脚本改用已解压到本机的 NSIS 3.13 直接编译 .nsi，
产物与免安装版使用同一个 scout-agent.exe。
"""
import argparse
import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent

NSI_TEMPLATE = r"""Unicode true
!include "MUI2.nsh"
!include "FileFunc.nsh"

!define APP_NAME "斥候"
!define APP_ID "scout-agent"
!define APP_VERSION "__VERSION__"
!define APP_PUBLISHER "斥候"
!define APP_EXE "scout-agent.exe"
!define UNKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP_ID}"

Name "${APP_NAME} ${APP_VERSION}"
OutFile "__OUTFILE__"
InstallDir "$LOCALAPPDATA\${APP_ID}"
InstallDirRegKey HKCU "Software\${APP_ID}" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "${APP_NAME} ${APP_VERSION}"

VIProductVersion "__VERSION__.0"
VIAddVersionKey "ProductName" "${APP_NAME}"
VIAddVersionKey "FileDescription" "${APP_NAME} 客户端安装程序"
VIAddVersionKey "FileVersion" "${APP_VERSION}"
VIAddVersionKey "ProductVersion" "${APP_VERSION}"
VIAddVersionKey "CompanyName" "${APP_PUBLISHER}"
VIAddVersionKey "LegalCopyright" ""

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "立即运行 ${APP_NAME}"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Section "主程序" SEC_MAIN
  SetOutPath "$INSTDIR"
  nsExec::Exec 'taskkill /IM ${APP_EXE} /F'
  File "scout-agent.exe"
  File "WebView2Loader.dll"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APP_NAME}"
  CreateShortCut "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
  CreateShortCut "$SMPROGRAMS\${APP_NAME}\卸载 ${APP_NAME}.lnk" "$INSTDIR\uninstall.exe"
  CreateShortCut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"

  WriteRegStr HKCU "Software\${APP_ID}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\${APP_ID}" "Version" "${APP_VERSION}"

  WriteRegStr HKCU "${UNKEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKCU "${UNKEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${UNKEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
  WriteRegStr HKCU "${UNKEY}" "Publisher" "${APP_PUBLISHER}"
  WriteRegStr HKCU "${UNKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNKEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNKEY}" "EstimatedSize" $0
SectionEnd

Section "Uninstall"
  nsExec::Exec 'taskkill /IM ${APP_EXE} /F'
  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\WebView2Loader.dll"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk"
  Delete "$SMPROGRAMS\${APP_NAME}\卸载 ${APP_NAME}.lnk"
  RMDir "$SMPROGRAMS\${APP_NAME}"
  Delete "$DESKTOP\${APP_NAME}.lnk"
  DeleteRegKey HKCU "${UNKEY}"
  DeleteRegKey HKCU "Software\${APP_ID}"
SectionEnd
"""


def version() -> str:
    try:
        conf = json.loads((ROOT / "src-tauri" / "tauri.conf.json").read_text(encoding="utf-8"))
        return str(conf["version"])
    except (OSError, ValueError, KeyError):
        return "0.4.2"


def default_exe() -> Path:
    return ROOT / "src-tauri" / "target" / "x86_64-pc-windows-gnu" / "release" / "scout-agent.exe"


def find_nsis(explicit: str | None) -> Path | None:
    candidates = []
    if explicit:
        candidates.append(Path(explicit))
    if os.environ.get("NSIS_DIR"):
        candidates.append(Path(os.environ["NSIS_DIR"]))
    local = os.environ.get("LOCALAPPDATA")
    if local:
        candidates.append(Path(local) / "tauri" / "NSIS" / "nsis-3.13")
        candidates.append(Path(local) / "tauri" / "NSIS")
    candidates.append(Path(r"C:\Program Files (x86)\NSIS"))
    for base in candidates:
        for rel in ("Bin/makensis.exe", "makensis.exe"):
            p = base / rel
            if p.is_file():
                return p
    found = shutil.which("makensis")
    return Path(found) if found else None


def main() -> int:
    parser = argparse.ArgumentParser(description="打包 scout-agent 安装版")
    parser.add_argument("--exe", help="scout-agent.exe 路径，默认取 tauri 编译产物")
    parser.add_argument("--nsis", help="NSIS 目录或 makensis.exe 路径")
    parser.add_argument("--out", help="输出目录，默认项目根目录")
    args = parser.parse_args()

    exe = Path(args.exe).expanduser().resolve() if args.exe else default_exe()
    if not exe.is_file():
        print(f"找不到客户端主程序：{exe}", file=sys.stderr)
        return 1
    dll = exe.parent / "WebView2Loader.dll"
    if not dll.is_file():
        print(f"找不到 WebView2Loader.dll：{dll}", file=sys.stderr)
        return 1
    icon = ROOT / "src-tauri" / "icons" / "icon.ico"
    if not icon.is_file():
        print(f"找不到图标：{icon}", file=sys.stderr)
        return 1

    makensis = find_nsis(args.nsis)
    if not makensis:
        print("找不到 makensis.exe，请用 --nsis 指定 NSIS 目录。", file=sys.stderr)
        return 1

    ver = version()
    out_dir = Path(args.out).expanduser().resolve() if args.out else ROOT.parent
    out_dir.mkdir(parents=True, exist_ok=True)
    target = out_dir / f"scout-agent-{ver}-x64-setup.exe"

    work = ROOT / "installer-build"
    if work.exists():
        shutil.rmtree(work)
    work.mkdir(parents=True)
    shutil.copy2(exe, work / "scout-agent.exe")
    shutil.copy2(dll, work / "WebView2Loader.dll")
    shutil.copy2(icon, work / "icon.ico")

    script = NSI_TEMPLATE.replace("__VERSION__", ver).replace("__OUTFILE__", str(target))
    nsi = work / "installer.nsi"
    nsi.write_text(script, encoding="utf-8-sig")  # BOM 让 makensis 正确识别中文

    print(f"NSIS: {makensis}")
    print("编译安装包…", flush=True)
    proc = subprocess.run(
        [str(makensis), "/V2", "/INPUTCHARSET", "UTF8", str(nsi)],
        cwd=work, capture_output=True, text=True, encoding="utf-8", errors="replace",
    )
    if proc.stdout:
        print(proc.stdout.strip()[-2000:])
    if proc.returncode != 0:
        print(proc.stderr.strip()[-2000:] if proc.stderr else "", file=sys.stderr)
        print(f"makensis 失败，退出码 {proc.returncode}", file=sys.stderr)
        return proc.returncode
    if not target.is_file():
        print("未生成安装包", file=sys.stderr)
        return 1
    print(f"已生成：{target}  {target.stat().st_size / 1048576:.1f} MB")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
