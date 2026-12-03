<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { withBase } from '../base'
import { api } from '../api'
import { useAppStore } from '../stores/app'
import type { Release } from '../types'

const store = useAppStore()
const release = ref<Release | null>(null)
const loading = ref(true)

onMounted(async () => {
  try { release.value = await api.latestRelease() }
  catch (e) { store.toast((e as Error).message, 'error') }
  finally { loading.value = false }
})

function downloadUrl(name: string) { return withBase(`/download/${encodeURIComponent(name)}`) }
function sizeText(n: number) { return n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : n ? `${Math.max(1, Math.round(n / 1024))} KB` : '' }
async function copy(text: string) {
  try { await navigator.clipboard.writeText(text); store.toast('已复制') }
  catch { store.toast('复制失败', 'error') }
}
</script>

<template>
  <div class="download-shell">
    <div class="brand"><div class="brand-mark">斥</div><div class="brand-name">{{ store.site.name || '斥候导航' }}</div></div>
    <div v-if="loading" class="loading"><span class="spin"></span>加载中</div>
    <div v-else-if="release" class="download-card">
      <div class="release-head">
        <div class="version-mark">{{ release.version }}</div>
        <div>
          <h1 class="page-title">斥候 · Windows 客户端<span class="side-note">只能获取未登录浏览器的书签</span></h1>
          <div class="page-sub">发布于 {{ release.published_at || '—' }}</div>
        </div>
      </div>
      <div class="changelog">{{ release.notes || '暂无更新说明' }}</div>
      <div v-for="f in release.assets" :key="f.id" class="asset">
        <div class="asset-icon">⇩</div>
        <div class="asset-main">
          <div class="asset-name">{{ f.label || '客户端' }} · {{ f.file_name }}</div>
          <div class="asset-sha">{{ sizeText(f.size) }} · SHA-256 <code>{{ f.sha256 || '未提供' }}</code></div>
        </div>
        <button v-if="f.sha256" class="btn btn-sm" @click="copy(f.sha256)">复制校验值</button>
        <a class="btn btn-primary" :href="downloadUrl(f.file_name)">下载</a>
      </div>
      <div v-if="release.file_name && !release.assets.length" class="asset">
        <div class="asset-icon">⇩</div>
        <div class="asset-main">
          <div class="asset-name">{{ release.file_name }}</div>
          <div class="asset-sha">SHA-256 <code>{{ release.sha256 || '未提供' }}</code></div>
        </div>
        <a class="btn btn-primary" :href="downloadUrl(release.file_name)">下载</a>
      </div>
      <div v-if="!release.assets.length && !release.file_name" class="empty-mark" style="padding:24px;text-align:center">客户端尚未发布</div>
    </div>

    <div class="download-card ext-card">
      <div class="release-head">
        <div class="version-mark">扩展</div>
        <div>
          <h1 class="page-title">浏览器扩展<span class="side-note">可获取浏览器账号内书签</span></h1>
          <div class="page-sub">自动收集浏览器书签并上传到本站，支持 Chrome / Edge 与 Firefox</div>
        </div>
      </div>
      <div class="ext-grid">
        <div class="ext-item">
          <div class="ext-icon">◈</div>
          <div class="ext-main">
            <div class="ext-name">Chromium 系（Chrome / Edge / 360 / QQ）</div>
            <div class="ext-desc">Manifest V3 · 定时同步</div>
          </div>
          <div class="ext-actions">
            <a class="btn btn-primary" :href="withBase('/extensions/scout-bookmark-chromium.zip')" download>下载 zip</a>
          </div>
        </div>
        <div class="ext-item">
          <div class="ext-icon">◈</div>
          <div class="ext-main">
            <div class="ext-name">Firefox</div>
            <div class="ext-desc">Manifest V3 · 定时同步</div>
          </div>
          <a class="btn btn-primary" :href="withBase('/extensions/scout-bookmark-firefox.zip')" download>下载 zip</a>
        </div>
      </div>
      <div class="ext-tip">安装：解压后打开浏览器扩展页，开启「开发者模式」点「加载已解压的扩展程序」选择解压出的文件夹（Firefox 用「从文件附加附加组件」选择 zip）。首次打开填写本站地址与访问码，按引导完成连接。多账号需在每个 Profile 分别安装。</div>
    </div>
  </div>
</template>

<style scoped>
.download-shell { min-height: 100vh; padding: 40px 20px; }
.brand { max-width: 760px; margin: 0 auto 18px; display: flex; align-items: center; gap: 10px; }
.brand-mark { width: 32px; height: 32px; border-radius: 10px; display: grid; place-items: center; background: var(--accent); color: var(--accent-ink); font-weight: 700; }
.brand-name { font-weight: 650; }
.download-card { max-width: 760px; margin: 0 auto; padding: 28px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius); box-shadow: var(--shadow-sm); }
.release-head { display: flex; align-items: center; gap: 16px; margin-bottom: 22px; }
.version-mark { padding: 8px 14px; border-radius: 10px; background: var(--accent-soft); color: var(--accent); font-weight: 700; }
.changelog { white-space: pre-line; color: var(--ink-soft); line-height: 1.7; padding: 16px 0; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); margin-bottom: 18px; }
.asset { display: flex; align-items: center; gap: 14px; padding: 12px 0; border-bottom: 1px solid var(--line); }
.asset:last-child { border-bottom: 0; }
.asset-icon { width: 38px; height: 38px; display: grid; place-items: center; border-radius: 10px; background: var(--panel-soft); color: var(--accent); font-size: 17px; }
.asset-main { flex: 1; min-width: 0; }
.asset-name { font-weight: 620; }
.asset-sha { color: var(--muted); font-size: 11px; margin-top: 3px; }
.asset-sha code { font-family: ui-monospace, monospace; word-break: break-all; }
.page-title { display: flex; align-items: center; flex-wrap: wrap; gap: 9px; }
.side-note { font-size: 11px; font-weight: 400; color: var(--muted); border: 1px solid var(--line); border-radius: 20px; padding: 2px 9px; background: var(--panel-soft); }
.ext-card { margin-top: 18px; }
.ext-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 12px; }
.ext-item { display: flex; align-items: center; gap: 12px; padding: 14px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--panel-soft); }
.ext-icon { width: 36px; height: 36px; flex: 0 0 36px; display: grid; place-items: center; border-radius: 9px; background: var(--accent-soft); color: var(--accent); font-size: 18px; }
.ext-main { flex: 1; min-width: 0; }
.ext-name { font-size: 13px; font-weight: 620; }
.ext-desc { color: var(--muted); font-size: 11px; margin-top: 3px; }
.ext-actions { display: flex; gap: 8px; flex: 0 0 auto; }
.ext-tip { margin-top: 14px; color: var(--muted); font-size: 11.5px; line-height: 1.7; }
@media (max-width: 900px) { .asset { flex-wrap: wrap; } .ext-item { flex-wrap: wrap; } .ext-item .btn { width: 100%; } }
</style>
