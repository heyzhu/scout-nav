@echo off
setlocal EnableDelayedExpansion
REM Windows 构建脚本：把 shared/ 复制到各包 _shared/，并产出 zip 到 dist/。
set "ROOT=%~dp0"
set "SHARED=%ROOT%shared"
set "DIST=%ROOT%dist"

if not exist "%DIST%" mkdir "%DIST%"

for %%P in (chromium firefox) do (
  set "PKG=%ROOT%packages\%%P"
  set "ZIP=%DIST%\scout-bookmark-%%P.zip"
  if not exist "!PKG!" (
    echo 缺少扩展包目录：!PKG!
    exit /b 1
  )
  if exist "!PKG!\_shared" rmdir /s /q "!PKG!\_shared"
  mkdir "!PKG!\_shared"
  copy /y "!SHARED!\*.js" "!PKG!\_shared\" >nul

  if exist "!ZIP!" del /q "!ZIP!"
  powershell -NoProfile -Command "Compress-Archive -Path '!PKG!\*' -DestinationPath '!ZIP!' -Force"
  echo 已生成：!ZIP!
)

echo 构建完成，产物目录：%DIST%
endlocal
