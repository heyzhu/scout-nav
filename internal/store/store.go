package store

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

type Store struct{ DB *sql.DB }

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{"PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL"} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, err
		}
	}
	s := &Store{DB: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func checkAffected(res sql.Result, msg string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			icon TEXT DEFAULT '',
			sort INTEGER NOT NULL DEFAULT 0,
			created_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS bookmarks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
			title TEXT NOT NULL,
			url TEXT NOT NULL,
			icon TEXT DEFAULT '',
			description TEXT DEFAULT '',
			sort INTEGER NOT NULL DEFAULT 0,
			source TEXT DEFAULT 'manual',
			created_at TEXT DEFAULT (datetime('now')),
			updated_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE IF NOT EXISTS inbox_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			hostname TEXT NOT NULL,
			browser_name TEXT NOT NULL,
			profile TEXT NOT NULL DEFAULT '',
			folder_path TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			url TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			target_category_id INTEGER,
			raw_json TEXT,
			duplicate INTEGER NOT NULL DEFAULT 0,
			uploaded_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS upload_batches (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			hostname TEXT NOT NULL,
			browser_name TEXT NOT NULL,
			profile TEXT NOT NULL DEFAULT '',
			item_count INTEGER NOT NULL DEFAULT 0,
			uploaded_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX IF NOT EXISTS idx_inbox_status ON inbox_items(status)`,
		`CREATE INDEX IF NOT EXISTS idx_inbox_source ON inbox_items(hostname, browser_name, profile)`,
		`CREATE TABLE IF NOT EXISTS favicons (
			url TEXT PRIMARY KEY,
			icon_path TEXT,
			fetched_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS link_checks (
			url TEXT PRIMARY KEY,
			status TEXT,
			checked_at TEXT DEFAULT (datetime('now')),
			http_code INTEGER
		)`,
		`CREATE TABLE IF NOT EXISTS releases (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			version TEXT NOT NULL,
			notes TEXT DEFAULT '',
			file_name TEXT,
			sha256 TEXT,
			active INTEGER NOT NULL DEFAULT 0,
			published_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE IF NOT EXISTS release_files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			release_id INTEGER NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
			file_name TEXT NOT NULL,
			sha256 TEXT DEFAULT '',
			size INTEGER DEFAULT 0,
			label TEXT DEFAULT '',
			created_at TEXT DEFAULT (datetime('now'))
		)`,
		// 增量模块：采集端运行日志（扩展 / Tauri 上报，便于排查）
		`CREATE TABLE IF NOT EXISTS agent_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_type TEXT NOT NULL,
			agent_version TEXT,
			hostname TEXT,
			level TEXT NOT NULL DEFAULT 'info',
			message TEXT,
			created_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_logs_created ON agent_logs(created_at)`,
		// 增量模块：单用户界面偏好（布局列数等）
		`CREATE TABLE IF NOT EXISTS ui_preferences (
			key TEXT PRIMARY KEY,
			value TEXT
		)`,
		// 增量模块：重复合并记录（被合并项指向保留项，可追溯）
		`CREATE TABLE IF NOT EXISTS inbox_merges (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			kept_id INTEGER NOT NULL,
			merged_id INTEGER NOT NULL,
			merged_at TEXT DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX IF NOT EXISTS idx_inbox_merges_kept ON inbox_merges(kept_id)`,
	}
	for _, stmt := range stmts {
		if _, err := s.DB.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	for _, alter := range []string{
		`ALTER TABLE categories ADD COLUMN private INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE categories ADD COLUMN limit_count INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE bookmarks ADD COLUMN external_url TEXT DEFAULT ''`,
	} {
		_, _ = s.DB.Exec(alter)
	}
	if err := s.migrateReleaseCompat(); err != nil {
		return err
	}
	return nil
}

func (s *Store) migrateReleaseCompat() error {
	rows, err := s.DB.Query(`PRAGMA table_info(releases)`)
	if err != nil {
		return err
	}
	hasActive := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "active" {
			hasActive = true
		}
	}
	rows.Close()
	if !hasActive {
		if _, err := s.DB.Exec(`ALTER TABLE releases ADD COLUMN active INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	if _, err := s.DB.Exec(`UPDATE releases SET active=1 WHERE id=(SELECT MAX(id) FROM releases) AND NOT EXISTS (SELECT 1 FROM releases WHERE active=1)`); err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO release_files(release_id,file_name,sha256,size,label)
		SELECT id,file_name,sha256,0,'安装包' FROM releases
		WHERE COALESCE(file_name,'')<>'' AND NOT EXISTS (SELECT 1 FROM release_files WHERE release_id=releases.id)`)
	return err
}

func (s *Store) GetSetting(key string) (string, bool, error) {
	var v string
	err := s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// ResetLinkChecksOnUpgrade 在检测算法升级后清空旧结果：
// 老版本把 403/超时误判成失效，不清掉会一直显示错误的红色数字。
func (s *Store) ResetLinkChecksOnUpgrade(version string) {
	cur, ok, err := s.GetSetting("link_check.version")
	if err != nil || (ok && cur == version) {
		return
	}
	if _, err := s.DB.Exec(`DELETE FROM link_checks`); err != nil {
		return
	}
	_ = s.SetSetting("link_check.version", version)
}

// UpgradeLicenseDefault 把旧的默认许可证文案升到新默认值。
//
// 以前 site.license 的默认值是硬编码的「保留所有权利」，用户只要在设置页
// 保存过一次，这条默认值就会落进 settings 表，之后改代码里的默认值也不生效。
// 本函数只精确匹配那一句旧默认文案，用户自己填的其它值一律不动。
func (s *Store) UpgradeLicenseDefault(now string) {
	_, _ = s.DB.Exec(`UPDATE settings SET value=? WHERE key='site.license' AND value='保留所有权利'`, now)
}

// NormalizeURL 用于去重：去协议差异、末尾斜杠、常见跟踪参数与锚点。
func NormalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return strings.ToLower(raw)
	}
	u.Fragment = ""
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	q := u.Query()
	for _, k := range []string{"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "gclid", "fbclid"} {
		q.Del(k)
	}
	u.RawQuery = q.Encode()
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}
