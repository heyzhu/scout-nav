import { withBase } from '../base'
import type { AgentLog, Appearance, AuthStatus, Bookmark, Category, DuplicateEntry, DuplicateGroup, InboxDuplicateGroup, InboxItem, InboxMergeRecord, InboxStats, LinkStatus, Release, SiteInfo } from '../types'

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const res = await fetch(withBase(path), {
    credentials: 'same-origin',
    ...options,
    headers: options.body instanceof FormData
      ? options.headers
      : { 'Content-Type': 'application/json', ...(options.headers || {}) },
  })
  if (res.status === 401) {
    if (location.pathname !== withBase('/login')) location.href = withBase('/login')
    throw new Error('登录已失效，请重新登录')
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error((data as { error?: string }).error || `请求失败 (${res.status})`)
  return data as T
}

const json = (method: string, body?: unknown): RequestInit => ({
  method,
  body: body === undefined ? undefined : JSON.stringify(body),
})

export const api = {
  status: () => request<AuthStatus>('/api/auth/status'),
  setup: (code: string, confirm: string) => request<{ ok: boolean }>('/api/auth/setup', json('POST', { code, confirm })),
  login: (code: string) => request<{ ok: boolean }>('/api/auth/login', json('POST', { code })),
  logout: () => request<{ ok: boolean }>('/api/auth/logout', json('POST')),
  password: (oldCode: string, newCode: string) => request<{ ok: boolean }>('/api/auth/password', json('POST', { old: oldCode, new: newCode })),

  categories: () => request<Category[]>('/api/categories'),
  publicCategories: () => request<Category[]>('/api/public/categories'),
  createCategory: (body: { name: string; icon: string; private?: boolean; limit_count?: number }) => request<Category>('/api/categories', json('POST', body)),
  updateCategory: (id: number, body: { name: string; icon: string; private?: boolean; limit_count?: number }) => request<Category>(`/api/categories/${id}`, json('PUT', body)),
  deleteCategory: (id: number) => request<{ ok: boolean }>(`/api/categories/${id}`, { method: 'DELETE' }),
  reorderCategories: (ids: number[]) => request<{ ok: boolean }>('/api/categories', json('PUT', { ids })),

  bookmarks: (q = '') => request<Bookmark[]>(`/api/bookmarks${q ? `?q=${encodeURIComponent(q)}` : ''}`),
  publicBookmarks: () => request<Bookmark[]>('/api/public/bookmarks'),
  createBookmark: (b: Partial<Bookmark>) => request<Bookmark>('/api/bookmarks', json('POST', b)),
  updateBookmark: (id: number, b: Partial<Bookmark>) => request<Bookmark>(`/api/bookmarks/${id}`, json('PUT', b)),
  preview: (url: string) => request<{ url: string; title: string; icon: string }>(`/api/bookmarks/preview?url=${encodeURIComponent(url)}`),
  deleteBookmark: (id: number) => request<{ ok: boolean }>(`/api/bookmarks/${id}`, { method: 'DELETE' }),
  reorderBookmarks: (category_id: number, ids: number[]) => request<{ ok: boolean }>('/api/bookmarks', json('PUT', { category_id, ids })),

  import: async (file: File, targetCategoryId = 0, replace = false) => {
    const form = new FormData()
    form.append('file', file)
    form.append('target_category_id', String(targetCategoryId))
    form.append('replace', replace ? '1' : '0')
    return request<{ added: number; skipped: number }>('/api/import', { method: 'POST', body: form })
  },
  exportUrl: (format: 'html' | 'json') => `/api/export?format=${format}`,

  inbox: (status = 'pending') => request<InboxItem[]>(`/api/inbox?status=${encodeURIComponent(status)}`),
  inboxStats: () => request<InboxStats>('/api/inbox/stats'),
  patchInbox: (id: number, action: 'file' | 'ignore' | 'restore', target_category_id?: number) =>
    request<{ ok: boolean }>(`/api/inbox/${id}`, json('PATCH', { action, target_category_id })),
  batchInbox: (ids: number[], action: 'file' | 'ignore' | 'restore' | 'delete', target_category_id?: number) =>
    request<{ done: number }>('/api/inbox/batch', json('POST', { ids, action, target_category_id })),
  inboxDedupe: () => request<{ ignored: number }>('/api/inbox/dedupe', json('POST')),
  inboxDuplicates: () => request<InboxDuplicateGroup[]>('/api/inbox/duplicates'),
  inboxMerge: (kept_id: number, merged_ids: number[]) =>
    request<{ merged: number }>('/api/inbox/merge', json('POST', { kept_id, merged_ids })),
  inboxMerges: () => request<InboxMergeRecord[]>('/api/inbox/merges'),

  appearance: () => request<Appearance>('/api/appearance'),
  updateAppearance: (body: Partial<Appearance>) => request<Appearance>('/api/appearance', json('PUT', body)),
  site: () => request<SiteInfo>('/api/site'),
  updateSite: (body: { name?: string }) => request<SiteInfo>('/api/site', json('PUT', body)),
  uploadBackground: (file: File) => {
    const form = new FormData()
    form.append('file', file)
    return request<{ url: string }>('/api/appearance/background', { method: 'POST', body: form })
  },
  duplicates: () => request<DuplicateGroup[]>('/api/duplicates'),
  resolveDuplicates: (keep: DuplicateEntry, remove: DuplicateEntry[]) =>
    request<{ deleted: number }>('/api/duplicates/resolve', json('POST', { keep, remove })),

  latestRelease: () => request<Release>('/api/releases/latest'),
  adminReleases: () => request<Release[]>('/api/releases'),
  createRelease: (version: string, notes: string) =>
    request<Release>('/api/releases', json('POST', { version, notes })),
  updateRelease: (id: number, body: { version: string; notes: string; active: boolean }) =>
    request<Release>(`/api/releases/${id}`, json('PUT', body)),
  activateRelease: (id: number) => request<Release>(`/api/releases/${id}/activate`, json('POST')),
  deleteRelease: (id: number) => request<{ ok: boolean }>(`/api/releases/${id}`, { method: 'DELETE' }),
  uploadRelease: (form: FormData) => request<{ release: Release; file_id: number }>('/api/releases/upload', { method: 'POST', body: form }),
  deleteReleaseFile: (id: number) => request<{ ok: boolean }>(`/api/release-files/${id}`, { method: 'DELETE' }),

  fetchFavicon: (id: number) => request<{ ok: boolean }>(`/api/bookmarks/${id}/favicon`, json('POST')),
  fetchAllFavicons: () => request<{ running: boolean; total: number; done: number; found: number }>('/api/bookmarks/favicon-all', json('POST')),
  faviconStatus: () => request<{ running: boolean; total: number; done: number; found: number }>('/api/bookmarks/favicon-status'),
  checkLinks: () => request<{ running: boolean; total: number; done: number; started_at: string }>('/api/bookmarks/check-links', json('POST')),
  linkStatus: () => request<LinkStatus>('/api/bookmarks/link-status'),

  uiPreferences: () => request<Record<string, string>>('/api/ui/preferences'),
  saveUiPreferences: (body: Record<string, string>) => request<{ ok: boolean }>('/api/ui/preferences', json('PUT', body)),
  agentLogs: (q: { agent_type?: string; level?: string; hostname?: string; since?: string; limit?: number } = {}) => {
    const parts = Object.entries(q).filter(([, v]) => v !== undefined && v !== '').map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`)
    return request<AgentLog[]>(`/api/agent/logs${parts.length ? '?' + parts.join('&') : ''}`)
  },
  clearAgentLogs: () => request<{ ok: boolean }>('/api/agent/logs', { method: 'DELETE' }),

  backupUrl: () => '/api/backup',
  restoreBackup: (file: File) => {
    const form = new FormData()
    form.append('file', file)
    return request<{ ok: boolean; safety_backup: string }>('/api/backup/restore', { method: 'POST', body: form })
  },
}
