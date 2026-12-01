export interface Category {
  id: number
  name: string
  icon: string
  sort: number
  private: boolean
  limit_count: number
  created_at: string
}

export interface CategoryDraft {
  name: string
  icon: string
  private: boolean
  limit_count: number
}

export interface SiteInfo {
  name: string
  license: string
  repo_url: string
  feedback_url: string
  version: string
}

export interface Bookmark {
  id: number
  category_id: number
  title: string
  url: string
  external_url: string
  icon: string
  /** 服务端派生的图标地址（图标存在 icon 字段时由接口改写而来） */
  icon_url?: string
  description: string
  sort: number
  source: string
  created_at: string
  updated_at: string
}

export interface AuthStatus {
  setup: boolean
  authenticated: boolean
}

export interface ToastItem {
  id: number
  text: string
  kind: 'ok' | 'error'
}

export interface InboxItem {
  id: number
  hostname: string
  browser_name: string
  profile: string
  folder_path: string
  title: string
  url: string
  status: 'pending' | 'filed' | 'ignored'
  target_category_id: number | null
  duplicate: number
  uploaded_at: string
}

export interface InboxStats {
  pending: number
  filed: number
  ignored: number
  total: number
  sources: { hostname: string; browser_name: string; count: number }[]
}

export interface ReleaseFile {
  id: number
  file_name: string
  sha256: string
  size: number
  label: string
  created_at: string
}

export interface Release {
  id: number
  version: string
  notes: string
  file_name?: string
  sha256?: string
  active: boolean
  published_at: string
  assets: ReleaseFile[]
}

export interface Appearance {
  theme: 'light' | 'dark'
  style: 'minimal' | 'glass' | 'business' | 'anime'
  background: string
  tile_width: number
}

export interface DuplicateEntry {
  kind: 'bookmark' | 'inbox'
  id: number
  title: string
  url: string
  category_id: number
  status: string
}

export interface DuplicateGroup {
  key: string
  count: number
  items: DuplicateEntry[]
}

export interface LinkCheckItem {
  id: number
  title: string
  url: string
  /** ok 正常；dead 确认失效；warn 连不上但无法确认；skip 内网跳过 */
  status: 'ok' | 'dead' | 'warn' | 'skip'
  http_code: number
  checked_at: string
}

export interface LinkStatus {
  state: { running: boolean; total: number; done: number; started_at: string }
  dead: number
  items: LinkCheckItem[]
}

// ── 增量模块类型 ──────────────────────────────────────────

export interface InboxDuplicateItem {
  id: number
  hostname: string
  browser: string
  title: string
  url: string
  folder_path: string
  status: string
}

export interface InboxDuplicateGroup {
  key: string
  count: number
  items: InboxDuplicateItem[]
}

export interface InboxMergeRecord {
  kept_id: number
  merged_id: number
  merged_at: string
  kept_title: string
  kept_url: string
}

export interface AgentLog {
  id: number
  agent_type: string
  agent_version: string
  hostname: string
  level: 'info' | 'warn' | 'error'
  message: string
  created_at: string
}
