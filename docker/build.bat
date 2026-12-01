@echo off
rem 打包 Scout Nav 镜像（Windows / Docker Desktop）
rem   build.bat                      自动取版本号，打 scout-nav:<版本> 和 :latest，并导出 tar 到本目录
rem   set IMAGE=me/scout-nav & build.bat
rem   set SKIP_SAVE=1 & build.bat    只留本机镜像，不导出 tar
rem 可用变量：IMAGE / TAG / VERSION / PLATFORM / NPM_REGISTRY / GOPROXY / NO_CACHE / SKIP_SAVE / OUT_DIR
setlocal enabledelayedexpansion
set "SCRIPT_DIR=%~dp0"
set "SCRIPT_DIR=%SCRIPT_DIR:~0,-1%"
cd /d "%~dp0.."

where docker >nul 2>nul
if errorlevel 1 (
  echo 错误: 找不到 docker，请先安装 Docker Desktop 并确认已启动。
  exit /b 1
)

set "IMAGE=%IMAGE%"
if "%IMAGE%"=="" set "IMAGE=scout-nav"
set "PLATFORM=%PLATFORM%"
if "%PLATFORM%"=="" set "PLATFORM=linux/amd64"
set "NPM_REGISTRY=%NPM_REGISTRY%"
if "%NPM_REGISTRY%"=="" set "NPM_REGISTRY=https://registry.npmmirror.com"
set "GOPROXY=%GOPROXY%"
if "%GOPROXY%"=="" set "GOPROXY=https://goproxy.cn,direct"

set "VER=%VERSION%"
if "%VER%"=="" (
  for /f "delims=" %%v in ('powershell -NoProfile -Command "(Get-ChildItem release\scout-agent-*-x64-setup.exe -ErrorAction SilentlyContinue | ForEach-Object { if ($_.Name -match 'scout-agent-([0-9.]+)-x64-setup') { $matches[1] } } | Sort-Object { [version]$_ } | Select-Object -Last 1)"') do set "VER=%%v"
)
if "%VER%"=="" (
  for /f "delims=" %%v in ('powershell -NoProfile -Command "(Select-String -Path agent\src-tauri\tauri.conf.json -Pattern '\"version\":\s*\"([^\"]+)\"').Matches.Groups[1].Value"') do set "VER=%%v"
)
if "%VER%"=="" set "VER=0.0.0"
set "TAG=%TAG%"
if "%TAG%"=="" set "TAG=%VER%"

dir /b release\scout-agent-*.exe release\scout-agent-*.zip >nul 2>nul
if errorlevel 1 (
  echo 提示: release\ 下没有客户端产物，本次镜像不含内置客户端。
) else (
  echo 内置客户端:
  dir /b release\scout-agent-*.exe release\scout-agent-*.zip
)

echo 构建 %IMAGE%:%TAG%（客户端版本 %VER%，平台 %PLATFORM%）
set "CACHE_ARG="
if "%NO_CACHE%"=="1" set "CACHE_ARG=--no-cache"

docker build %CACHE_ARG% --platform %PLATFORM% ^
  --build-arg VERSION=%VER% ^
  --build-arg NPM_REGISTRY=%NPM_REGISTRY% ^
  --build-arg GOPROXY=%GOPROXY% ^
  -t %IMAGE%:%TAG% -t %IMAGE%:latest -f Dockerfile .
if errorlevel 1 exit /b 1

echo.
echo 完成: %IMAGE%:%TAG%
echo 启动: docker run -d --name scout-nav -p 8080:8080 -v scout-data:/data %IMAGE%:%TAG%

rem 导出镜像 tar 到脚本所在目录：拷到离线机器上 docker load -i 就能起。
if "%SKIP_SAVE%"=="1" (
  echo 已按 SKIP_SAVE=1 跳过导出 tar
) else (
  set "OUT_DIR=%OUT_DIR%"
  if "!OUT_DIR!"=="" set "OUT_DIR=!SCRIPT_DIR!"
  for %%p in ("%PLATFORM%") do set "ARCH_TAG=%%~nxp"
  for %%i in ("%IMAGE%") do set "IMAGE_LEAF=%%~nxi"
  set "TAR=!OUT_DIR!\!IMAGE_LEAF!-%TAG%-!ARCH_TAG!.tar"
  echo 导出镜像: !TAR!
  docker save -o "!TAR!" %IMAGE%:%TAG%
  if errorlevel 1 (
    echo 导出失败：可加 SKIP_SAVE=1 只保留本机镜像
    exit /b 1
  )
  echo 导出完成: !TAR!
)
endlocal
