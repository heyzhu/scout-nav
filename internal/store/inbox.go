package store

import (
	"database/sql"
	"fmt"
	"strings"
)

type InboxItem struct {
	ID              int64  `json:"id"`
	Hostname        string `json:"hostname"`
	BrowserName     string `json:"browser_name"`
	Profile         string `json:"profile"`
	FolderPath      string `json:"folder_path"`
	Title           string `json:"title"`
	URL             string `json:"url"`
	Status          string `json:"status"`
	TargetCategoryID *int64 `json:"target_category_id"`
	Duplicate       bool   `json:"duplicate"`
	UploadedAt      string `json:"uploaded_at"`
}

type UploadBrowser struct {
	Name    string       `json:"name"`
	Profile string       `json:"profile"`
	Items   []UploadItem `json:"items"`
}

type UploadItem struct {
	FolderPath []string `json:"folder_path"`
	Title      string   `json:"title"`
	URL        string   `json:"url"`
}

const inboxCols = `id,hostname,browser_name,profile,folder_path,title,url,status,target_category_id,duplicate,uploaded_at`

func scanInbox(row interface{ Scan(...any) error }) (InboxItem, error) {
	var it InboxItem
	var dup int
	var target sql.NullInt64
	err := row.Scan(&it.ID, &it.Hostname, &it.BrowserName, &it.Profile, &it.FolderPath, &it.Title, &it.URL, &it.Status, &target, &dup, &it.UploadedAt)
	if target.Valid {
		it.TargetCategoryID = &target.Int64
	}
	it.Duplicate = dup != 0
	return it, err
}

func (s *Store) InsertImportedInbox(folder, title, url, icon string) (bool, error) {
	norm := NormalizeURL(url)
	if norm == "" {
		return false, fmt.Errorf("无效地址")
	}
	rows, err := s.DB.Query(`SELECT url FROM bookmarks UNION ALL SELECT url FROM inbox_items WHERE status<>'ignored'`)
	if err != nil {
		return false, err
	}
	known := false
	for rows.Next() {
		var existing string
		if err := rows.Scan(&existing); err != nil {
			rows.Close()
			return false, err
		}
		if NormalizeURL(existing) == norm {
			known = true
			break
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	raw := ""
	if icon != "" {
		raw = `{"icon":` + `"` + strings.ReplaceAll(icon, `"`, `\"`) + `"` + `}`
	}
	_, err = s.DB.Exec(`INSERT INTO inbox_items(hostname,browser_name,profile,folder_path,title,url,status,duplicate,raw_json) VALUES('文件导入','导入','',?,?,?,'pending',?,?)`,
		folder, title, url, boolInt(known), raw)
	return known, err
}

func (s *Store) InsertUpload(hostname string, browsers []UploadBrowser) (added, duplicates int, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	known := map[string]bool{}
	rows, err := tx.Query(`SELECT url FROM bookmarks UNION ALL SELECT url FROM inbox_items WHERE status<>'ignored'`)
	if err != nil {
		return 0, 0, err
	}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return 0, 0, err
		}
		known[NormalizeURL(u)] = true
	}
	rows.Close()

	for _, b := range browsers {
		res, err := tx.Exec(`INSERT INTO upload_batches(hostname,browser_name,profile,item_count) VALUES(?,?,?,?)`,
			hostname, b.Name, b.Profile, len(b.Items))
		if err != nil {
			return 0, 0, err
		}
		_ = res
		for _, item := range b.Items {
			norm := NormalizeURL(item.URL)
			dup := known[norm]
			known[norm] = true
			_, err := tx.Exec(`INSERT INTO inbox_items(hostname,browser_name,profile,folder_path,title,url,status,duplicate,raw_json) VALUES(?,?,?,?,?,?,'pending',?,?)`,
				hostname, b.Name, b.Profile, strings.Join(item.FolderPath, " / "), item.Title, item.URL, boolInt(dup), `{"folder_path":`+toJSON(item.FolderPath)+`}`)
			if err != nil {
				return 0, 0, err
			}
			added++
			if dup {
				duplicates++
			}
		}
	}
	return added, duplicates, tx.Commit()
}

func toJSON(v []string) string {
	var b strings.Builder
	b.WriteString("[")
	for i, s := range v {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`"` + strings.ReplaceAll(s, `"`, `\"`) + `"`)
	}
	b.WriteString("]")
	return b.String()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *Store) ListInbox(status, hostname, browser string) ([]InboxItem, error) {
	q := `SELECT ` + inboxCols + ` FROM inbox_items WHERE 1=1`
	args := []any{}
	if status != "" && status != "all" {
		q += ` AND status=?`
		args = append(args, status)
	}
	if hostname != "" {
		q += ` AND hostname=?`
		args = append(args, hostname)
	}
	if browser != "" {
		q += ` AND browser_name=?`
		args = append(args, browser)
	}
	q += ` ORDER BY uploaded_at DESC,id DESC`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboxItem{}
	for rows.Next() {
		it, err := scanInbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) GetInbox(id int64) (InboxItem, error) {
	return scanInbox(s.DB.QueryRow(`SELECT `+inboxCols+` FROM inbox_items WHERE id=?`, id))
}

func (s *Store) FileIntoBookmarks(id int64, categoryID int64) (int64, error) {
	it, err := s.GetInbox(id)
	if err != nil {
		return 0, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var sort int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sort),0)+1 FROM bookmarks WHERE category_id=?`, categoryID).Scan(&sort); err != nil {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO bookmarks(category_id,title,url,description,sort,source) VALUES(?,?,?,?,?,'agent')`,
		categoryID, it.Title, it.URL, it.FolderPath, sort)
	if err != nil {
		return 0, err
	}
	bookmarkID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`UPDATE inbox_items SET status='filed',target_category_id=? WHERE id=?`, categoryID, id); err != nil {
		return 0, err
	}
	return bookmarkID, tx.Commit()
}

func (s *Store) SetInboxStatus(id int64, status string, categoryID *int64) error {
	res, err := s.DB.Exec(`UPDATE inbox_items SET status=?,target_category_id=? WHERE id=?`, status, categoryID, id)
	if err != nil {
		return err
	}
	return checkAffected(res, "条目不存在")
}

func (s *Store) BatchInbox(ids []int64, action string, categoryID int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	done := 0
	for _, id := range ids {
		switch action {
		case "file":
			if _, err := s.FileIntoBookmarks(id, categoryID); err != nil {
				continue
			}
		case "ignore":
			if err := s.SetInboxStatus(id, "ignored", nil); err != nil {
				continue
			}
		case "restore":
			if err := s.SetInboxStatus(id, "pending", nil); err != nil {
				continue
			}
		case "delete":
			if _, err := s.DB.Exec(`DELETE FROM inbox_items WHERE id=?`, id); err != nil {
				continue
			}
		default:
			return 0, fmt.Errorf("未知操作")
		}
		done++
	}
	return done, nil
}

// AutoResolveDuplicates 一键处理重复：导航页已有的收件箱项全部忽略；
// 导航页没有的保留最早一条，其余忽略。不改动导航页数据，可重复执行。
func (s *Store) AutoResolveDuplicates() (int, error) {
	groups, err := s.DuplicateGroups()
	if err != nil {
		return 0, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	ignored := 0
	for _, g := range groups {
		hasBookmark := false
		inbox := make([]DuplicateEntry, 0, len(g.Items))
		for _, it := range g.Items {
			if it.Kind == "bookmark" {
				hasBookmark = true
			} else {
				inbox = append(inbox, it)
			}
		}
		if len(inbox) == 0 {
			continue
		}
		drop := inbox
		if !hasBookmark {
			// 导航页没有：保留 id 最小（最早入库）的一条
			for i := 1; i < len(inbox); i++ {
				for j := i; j > 0 && inbox[j].ID < inbox[j-1].ID; j-- {
					inbox[j], inbox[j-1] = inbox[j-1], inbox[j]
				}
			}
			drop = inbox[1:]
		}
		for _, it := range drop {
			if _, err := tx.Exec(`UPDATE inbox_items SET status='ignored' WHERE id=? AND status<>'ignored'`, it.ID); err != nil {
				return 0, err
			}
			ignored++
		}
	}
	return ignored, tx.Commit()
}

type SourceCount struct {
	Hostname    string `json:"hostname"`
	BrowserName string `json:"browser_name"`
	Count       int    `json:"count"`
}

type InboxStats struct {
	Pending   int           `json:"pending"`
	Filed     int           `json:"filed"`
	Ignored   int           `json:"ignored"`
	Total     int           `json:"total"`
	Sources   []SourceCount `json:"sources"`
}

func (s *Store) InboxStats() (InboxStats, error) {
	var st InboxStats
	for _, row := range []struct {
		status string
		dst    *int
	}{{"pending", &st.Pending}, {"filed", &st.Filed}, {"ignored", &st.Ignored}} {
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM inbox_items WHERE status=?`, row.status).Scan(row.dst); err != nil {
			return st, err
		}
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM inbox_items`).Scan(&st.Total); err != nil {
		return st, err
	}
	rows, err := s.DB.Query(`SELECT hostname,browser_name,COUNT(*) FROM inbox_items GROUP BY hostname,browser_name ORDER BY COUNT(*) DESC`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	st.Sources = []SourceCount{}
	for rows.Next() {
		var sc SourceCount
		if err := rows.Scan(&sc.Hostname, &sc.BrowserName, &sc.Count); err != nil {
			return st, err
		}
		st.Sources = append(st.Sources, sc)
	}
	return st, rows.Err()
}
