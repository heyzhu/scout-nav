# 斥候（Windows 桌面客户端）

Tauri v2 + Vue 3。只读扫描 Chrome / Edge / Firefox 书签，回传服务端收件箱。

## 构建

需要 Rust 工具链、C 编译器（MSVC 或 MinGW-w64）与 WebView2 Runtime。已生成 `src-tauri/icons/`，并在 `tauri.conf.json` 中登记，无需额外准备图标。

```bash
npm install
npm run tauri dev          # 开发调试
npm run tauri build        # 生成 msi / nsis 安装包到 src-tauri/target/<target>/release/bundle
```

本机已验证的 GNU 交叉编译路径（需把源码放在**纯英文路径**，中文路径会导致 MinGW 的 ld.exe 链接失败）：

```bash
export PATH="$HOME/.cargo/bin:<mingw64>/bin:$PATH"
export CARGO_TARGET_X86_64_PC_WINDOWS_GNU_LINKER=gcc
export CC_x86_64_pc_windows_gnu=gcc
npm run tauri build -- --target x86_64-pc-windows-gnu --bundles nsis
```

`lib.rs` 中的 `#[command]` 函数不能标 `pub`，否则会触发 `__cmd__*` 宏重复定义。MSI 打包依赖在线下载 WiX；网络受限时先只打 NSIS。

## 只读约束

Rust 端仅读取浏览器书签文件：Chromium 读 `Bookmarks` JSON，Firefox 复制 `places.sqlite` 到临时文件后只读查询。不写入、不删除浏览器数据。
