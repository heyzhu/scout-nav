package store

import (
	"fmt"
	"strings"
)

// ── 采集端运行日志 ──────────────────────────────────────────

type AgentLog struct {
	ID           int64  `json:"id"`
	AgentType    string `json:"agent_type"`
	AgentVersion string `json:"agent_version"`
	Hostname     string `json:"hostname"`
	Level        string `json:"level"`
	Message      string `json:"message"`
	CreatedAt    string `json:"created_at"`
}

type AgentLogEntry struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

// InsertAgentLogs 批量写入采集端日志。单条消息截断到 2000 字，
// 防止异常端把日志表撑爆；非法级别归一到 info。
func (s *Store) InsertAgentLogs(agentType, version, hostname string, entries []AgentLogEntry) (int, error) {
	if len(entries) == 0 {
		return 0, nil
	}
	if len(entries) > 100 {
		entries = entries[:100]
	}
	if agentType != "extension" && agentType != "tauri" {
		agentType = "unknown"
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	done := 0
	for _, e := range entries {
		msg := strings.TrimSpace(e.Message)
		if msg == "" {
			continue
		}
		if len(msg) > 2000 {
			msg = msg[:2000]
		}
		level := strings.ToLower(strings.TrimSpace(e.Level))
		if level != "warn" && level != "error" {
			level = "info"
		}
		if _, err := tx.Exec(`INSERT INTO agent_logs(agent_type,agent_version,hostname,level,message) VALUES(?,?,?,?,?)`,
			agentType, version, hostname, level, msg); err != nil {
			return done, err
		}
		done++
	}
	return done, tx.Commit()
}

type AgentLogFilter struct {
	AgentType string
	Level     string
	Hostname  string
	Since     string
	Limit     int
}

// ListAgentLogs 供后台只读日志视图使用。
func (s *Store) ListAgentLogs(f AgentLogFilter) ([]AgentLog, error) {
	q := `SELECT id,agent_type,COALESCE(agent_version,''),COALESCE(hostname,''),level,COALESCE(message,''),created_at FROM agent_logs WHERE 1=1`
	args := []any{}
	if f.AgentType != "" && f.AgentType != "all" {
		q += ` AND agent_type=?`
		args = append(args, f.AgentType)
	}
	if f.Level != "" && f.Level != "all" {
		q += ` AND level=?`
		args = append(args, f.Level)
	}
	if f.Hostname != "" {
		q += ` AND hostname LIKE ?`
		args = append(args, "%"+f.Hostname+"%")
	}
	if f.Since != "" {
		q += ` AND created_at>=?`
		args = append(args, f.Since)
	}
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	q += ` ORDER BY created_at DESC,id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentLog{}
	for rows.Next() {
		var l AgentLog
		if err := rows.Scan(&l.ID, &l.AgentType, &l.AgentVersion, &l.Hostname, &l.Level, &l.Message, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) ClearAgentLogs() error {
	_, err := s.DB.Exec(`DELETE FROM agent_logs`)
	return err
}

// ── 界面偏好 ────────────────────────────────────────────────

func (s *Store) GetUiPreferences() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT key,COALESCE(value,'') FROM ui_preferences`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetUiPreferences 只更新白名单内的键，避免客户端塞任意数据。
func (s *Store) SetUiPreferences(values map[string]string) error {
	allowed := map[string]bool{"columns": true, "palette": true}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range values {
		if !allowed[k] {
			continue
		}
		if len(v) > 256 {
			v = v[:256]
		}
		if _, err := tx.Exec(`INSERT INTO ui_preferences(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ── 收件箱重复合并 ──────────────────────────────────────────

type InboxDuplicateItem struct {
	ID         int64  `json:"id"`
	Hostname   string `json:"hostname"`
	Browser    string `json:"browser"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	FolderPath string `json:"folder_path"`
	Status     string `json:"status"`
}

type InboxDuplicateGroup struct {
	Key   string               `json:"key"`
	Count int                  `json:"count"`
	Items []InboxDuplicateItem `json:"items"`
}

// InboxDuplicates 只聚合未忽略的收件箱项，按归一化 URL 分组。
// 与首页的 /api/duplicates 不同：这里不混入正式书签，合并只在收件箱内部进行。
func (s *Store) InboxDuplicates() ([]InboxDuplicateGroup, error) {
	rows, err := s.DB.Query(`SELECT id,hostname,browser_name,title,url,folder_path,status FROM inbox_items WHERE status<>'ignored'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := map[string][]InboxDuplicateItem{}
	for rows.Next() {
		var it InboxDuplicateItem
		if err := rows.Scan(&it.ID, &it.Hostname, &it.Browser, &it.Title, &it.URL, &it.FolderPath, &it.Status); err != nil {
			return nil, err
		}
		key := NormalizeURL(it.URL)
		if key == "" {
			continue
		}
		groups[key] = append(groups[key], it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []InboxDuplicateGroup{}
	for key, items := range groups {
		if len(items) < 2 {
			continue
		}
		out = append(out, InboxDuplicateGroup{Key: key, Count: len(items), Items: items})
	}
	return out, nil
}

// MergeInboxDuplicates 把多余项合并到保留项：写 inbox_merges 可追溯记录，
// 被合并项置为 ignored。校验所有 id 同组，避免跨 URL 误合并。
func (s *Store) MergeInboxDuplicates(keptID int64, mergedIDs []int64) (int, error) {
	if keptID <= 0 || len(mergedIDs) == 0 {
		return 0, fmt.Errorf("请指定保留项与要合并的条目")
	}
	groups, err := s.InboxDuplicates()
	if err != nil {
		return 0, err
	}
	var group *InboxDuplicateGroup
	for i := range groups {
		for _, it := range groups[i].Items {
			if it.ID == keptID {
				group = &groups[i]
				break
			}
		}
		if group != nil {
			break
		}
	}
	if group == nil {
		return 0, fmt.Errorf("保留项不存在或已忽略")
	}
	valid := map[int64]bool{}
	for _, it := range group.Items {
		valid[it.ID] = true
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	done := 0
	seen := map[int64]bool{}
	for _, id := range mergedIDs {
		if id == keptID || seen[id] || !valid[id] {
			continue
		}
		seen[id] = true
		if _, err := tx.Exec(`INSERT INTO inbox_merges(kept_id,merged_id) VALUES(?,?)`, keptID, id); err != nil {
			return done, err
		}
		res, err := tx.Exec(`UPDATE inbox_items SET status='ignored',target_category_id=NULL WHERE id=?`, id)
		if err != nil {
			return done, err
		}
		n, _ := res.RowsAffected()
		done += int(n)
	}
	return done, tx.Commit()
}

// InboxMergeBackup 用于备份恢复时保留合并追溯记录。
type InboxMergeBackup struct {
	KeptID    int64  `json:"kept_id"`
	MergedID  int64  `json:"merged_id"`
	MergedAt  string `json:"merged_at"`
}

// ListInboxMergeBackup 导出用于备份的合并记录。
func (s *Store) ListInboxMergeBackup() ([]InboxMergeBackup, error) {
	rows, err := s.DB.Query(`SELECT kept_id,merged_id,COALESCE(merged_at,'') FROM inbox_merges ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboxMergeBackup{}
	for rows.Next() {
		var m InboxMergeBackup
		if err := rows.Scan(&m.KeptID, &m.MergedID, &m.MergedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListInboxMerges 供界面追溯展示。
func (s *Store) ListInboxMerges() ([]map[string]any, error) {
	rows, err := s.DB.Query(`SELECT m.kept_id,m.merged_id,m.merged_at,k.title,k.url FROM inbox_merges m
		LEFT JOIN inbox_items k ON k.id=m.kept_id ORDER BY m.id DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var kept, merged int64
		var at string
		var title, url *string
		if err := rows.Scan(&kept, &merged, &at, &title, &url); err != nil {
			return nil, err
		}
		t, u := "", ""
		if title != nil {
			t = *title
		}
		if url != nil {
			u = *url
		}
		out = append(out, map[string]any{"kept_id": kept, "merged_id": merged, "merged_at": at, "kept_title": t, "kept_url": u})
	}
	return out, rows.Err()
}
