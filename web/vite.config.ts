import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  // 相对路径产物：同一个 dist 既能放在域名根目录，也能被反代挂在子路径下。
  // 页面处于子路由时由服务端注入的 <base href> 兜底解析。
  base: './',
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: { '/api': 'http://localhost:8080' },
  },
  build: { outDir: 'dist', emptyOutDir: true },
})
