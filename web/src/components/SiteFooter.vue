<script setup lang="ts">
import { computed } from 'vue'
import { useAppStore } from '../stores/app'

const store = useAppStore()
const site = computed(() => store.site)
// 许可证写的是 AGPL 之类的 GNU 协议时给个官方链接，用户点进去能看全文；
// 其它取值（比如自己改成「保留所有权利」）就只当文字展示，不乱加链接。
const licenseHref = computed(() => {
  const v = (site.value.license || '').toUpperCase()
  return v.startsWith('AGPL') ? 'https://www.gnu.org/licenses/agpl-3.0.html' : ''
})
const repo = computed(() => (site.value.repo_url || '').trim())
</script>

<template>
  <footer class="site-footer">
    <div class="foot-main">
      <span class="foot-name">{{ site.name || '斥候导航' }}</span>
      <span class="foot-dot">·</span>
      <span>v{{ site.version || '0.4.3' }}</span>
      <span class="foot-dot">·</span>
      <a v-if="licenseHref" class="foot-link" :href="licenseHref" target="_blank" rel="noopener noreferrer">{{ site.license }}</a>
      <span v-else>{{ site.license }}</span>
      <template v-if="repo">
        <span class="foot-dot">·</span>
        <a class="foot-link" :href="repo" target="_blank" rel="noopener noreferrer">GitHub 源码</a>
      </template>
    </div>
  </footer>
</template>

<style scoped>
.site-footer {
  display: flex; align-items: center; justify-content: center; gap: 12px 22px;
  flex-wrap: wrap; padding: 22px 4px 10px; margin-top: 28px;
  border-top: 1px solid var(--line); color: var(--muted); font-size: 11.5px;
}
.foot-main { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.foot-name { color: var(--ink-soft); font-weight: 620; }
.foot-dot { opacity: .45; }
.foot-link { color: var(--muted); text-decoration: none; border-bottom: 1px solid transparent; }
.foot-link:hover { color: var(--accent); border-bottom-color: currentColor; }
</style>
