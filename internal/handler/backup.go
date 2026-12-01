package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"scout-nav/internal/store"
)

type FullBackup struct {
	Version       int                         `json:"version"`
	ExportedAt    string                      `json:"exported_at"`
	Categories    []store.Category            `json:"categories"`
	Bookmarks     []store.Bookmark            `json:"bookmarks"`
	Inbox         []store.InboxItem           `json:"inbox"`
	Settings      map[string]string           `json:"settings"`
	Releases      []store.Release             `json:"releases"`
	UIPreferences map[string]string           `json:"ui_preferences,omitempty"`
	InboxMerges   []store.InboxMergeBackup    `json:"inbox_merges,omitempty"`
}

type BackupHandler struct {
	st     *store.Store
	dbPath string
}

func NewBackupHandler(st *store.Store, dbPath string) *BackupHandler {
	return &BackupHandler{st: st, dbPath: dbPath}
}

func (h *BackupHandler) Export(w http.ResponseWriter, _ *http.Request) {
	b := FullBackup{Version: 1, ExportedAt: time.Now().Format(time.RFC3339), Settings: map[string]string{}, UIPreferences: map[string]string{}}
	var err error
	if b.Categories, err = h.st.ListCategories(); err != nil { writeErr(w, 500, "读取分类失败"); return }
	if b.Bookmarks, err = h.st.ListBookmarks(""); err != nil { writeErr(w, 500, "读取书签失败"); return }
	if b.Inbox, err = h.st.ListInbox("all", "", ""); err != nil { writeErr(w, 500, "读取收件箱失败"); return }
	if b.UIPreferences, err = h.st.GetUiPreferences(); err != nil { writeErr(w, 500, "读取界面偏好失败"); return }
	if b.InboxMerges, err = h.st.ListInboxMergeBackup(); err != nil { writeErr(w, 500, "读取合并记录失败"); return }
	rows, err := h.st.DB.Query(`SELECT key,COALESCE(value,'') FROM settings`)
	if err != nil { writeErr(w, 500, "读取设置失败"); return }
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err == nil { b.Settings[k] = v }
	}
	rows.Close()
	rrows, err := h.st.DB.Query(`SELECT id,version,notes,COALESCE(file_name,''),COALESCE(sha256,''),COALESCE(published_at,'') FROM releases ORDER BY id`)
	if err != nil { writeErr(w, 500, "读取版本信息失败"); return }
	for rrows.Next() {
		var r store.Release
		if err := rrows.Scan(&r.ID, &r.Version, &r.Notes, &r.FileName, &r.SHA256, &r.PublishedAt); err == nil { b.Releases = append(b.Releases, r) }
	}
	rrows.Close()
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil { writeErr(w, 500, "生成备份失败"); return }
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="scout-backup-%s.json"`, time.Now().Format("20060102")))
	_, _ = w.Write(data)
}

func (h *BackupHandler) Restore(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil { writeErr(w, 400, "上传失败"); return }
	fh, _, err := r.FormFile("file")
	if err != nil { writeErr(w, 400, "请选择备份文件"); return }
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, 32<<20))
	if err != nil { writeErr(w, 400, "读取备份失败"); return }
	var b FullBackup
	if err := json.Unmarshal(data, &b); err != nil || b.Version != 1 {
		writeErr(w, 400, "备份文件格式不正确")
		return
	}
	safety := h.safetyCopy()
	if err := h.restore(&b); err != nil {
		writeErr(w, 500, "恢复失败，原数据库备份位于 "+safety)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "safety_backup": safety})
}

func (h *BackupHandler) safetyCopy() string {
	dir := filepath.Join(filepath.Dir(h.dbPath), "backups")
	_ = os.MkdirAll(dir, 0o755)
	dst := filepath.Join(dir, fmt.Sprintf("scout-%s.db", time.Now().Format("20060102-150405")))
	_, _ = h.st.DB.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	if data, err := os.ReadFile(h.dbPath); err == nil {
		_ = os.WriteFile(dst, data, 0o644)
	}
	return dst
}

func (h *BackupHandler) restore(b *FullBackup) error {
	tx, err := h.st.DB.Begin()
	if err != nil { return err }
	defer tx.Rollback()
	for _, table := range []string{"bookmarks", "categories", "inbox_items", "upload_batches", "settings", "releases", "ui_preferences", "inbox_merges"} {
		if _, err := tx.Exec(`DELETE FROM ` + table); err != nil { return err }
	}
	for _, c := range b.Categories {
		if _, err := tx.Exec(`INSERT INTO categories(id,name,icon,sort,created_at) VALUES(?,?,?,?,?)`, c.ID, c.Name, c.Icon, c.Sort, c.CreatedAt); err != nil { return err }
	}
	for _, m := range b.Bookmarks {
		if _, err := tx.Exec(`INSERT INTO bookmarks(id,category_id,title,url,icon,description,sort,source,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			m.ID, m.CategoryID, m.Title, m.URL, m.Icon, m.Description, m.Sort, m.Source, m.CreatedAt, m.UpdatedAt); err != nil { return err }
	}
	for _, it := range b.Inbox {
		if _, err := tx.Exec(`INSERT INTO inbox_items(id,hostname,browser_name,profile,folder_path,title,url,status,target_category_id,duplicate,raw_json,uploaded_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
			it.ID, it.Hostname, it.BrowserName, it.Profile, it.FolderPath, it.Title, it.URL, it.Status, it.TargetCategoryID, boolFor(it.Duplicate), "{}", it.UploadedAt); err != nil { return err }
	}
	for k, v := range b.Settings {
		if _, err := tx.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, k, v); err != nil { return err }
	}
	for _, rel := range b.Releases {
		if _, err := tx.Exec(`INSERT INTO releases(id,version,notes,file_name,sha256,published_at) VALUES(?,?,?,?,?,?)`,
			rel.ID, rel.Version, rel.Notes, rel.FileName, rel.SHA256, rel.PublishedAt); err != nil { return err }
	}
	for k, v := range b.UIPreferences {
		if _, err := tx.Exec(`INSERT INTO ui_preferences(key,value) VALUES(?,?)`, k, v); err != nil { return err }
	}
	for _, m := range b.InboxMerges {
		if _, err := tx.Exec(`INSERT INTO inbox_merges(kept_id,merged_id,merged_at) VALUES(?,?,?)`, m.KeptID, m.MergedID, m.MergedAt); err != nil { return err }
	}
	return tx.Commit()
}

func boolFor(v bool) int {
	if v { return 1 }
	return 0
}
