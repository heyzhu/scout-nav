# release/

放**客户端成品**，打包镜像时会被拷进 `/app/seed`，容器首次启动自动登记为发布版本。

需要的文件（文件名带上版本号，程序靠它识别）：

```
scout-agent-0.4.3-x64-setup.exe       # 安装包
scout-agent-0.4.3-x64-portable.zip    # 免安装包
```

生成方式见 `agent/README.md`：

```bash
cd agent
npx tauri build --no-bundle     # → scout-agent.exe
python build-installer.py       # → scout-agent-<ver>-x64-setup.exe
python build-portable.py        # → scout-agent-<ver>-x64-portable.zip
```

本目录下的二进制默认被 `.gitignore` 忽略（体积大、可复现），这里只保留说明文件以保证目录存在。
