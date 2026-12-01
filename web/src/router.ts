import { createRouter, createWebHistory } from 'vue-router'
import { APP_BASE } from './base'
import { useAppStore } from './stores/app'

const router = createRouter({
  history: createWebHistory(APP_BASE),
  routes: [
    { path: '/login', component: () => import('./views/LoginView.vue') },
    // 客户端下载并入首页弹窗，旧链接保留可用
    { path: '/download', redirect: { path: '/', query: { dl: '1' } } },
    { path: '/', component: () => import('./views/HomeView.vue') },
    {
      path: '/admin',
      component: () => import('./views/AdminLayout.vue'),
      redirect: '/admin/settings',
      children: [
        { path: 'settings', component: () => import('./views/AdminSettingsView.vue') },
        { path: 'inbox', component: () => import('./views/InboxView.vue') },
        { path: 'data', component: () => import('./views/AdminDataView.vue') },
        { path: 'logs', component: () => import('./views/AdminLogsView.vue') },
        { path: 'releases', component: () => import('./views/AdminReleasesView.vue') },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

router.beforeEach(async (to) => {
  const store = useAppStore()
  await store.init()
  if (to.path === '/' || to.path === '/login' || to.path === '/download') return true
  if (!store.status.authenticated) return '/login'
  return true
})

export default router
