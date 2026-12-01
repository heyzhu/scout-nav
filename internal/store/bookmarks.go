package store

import "strings"

type Bookmark struct {
	ID          int64  `json:"id"`
	CategoryID  int64  `json:"category_id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	ExternalURL string `json:"external_url"`
	Icon        string `json:"icon"`
	// IconURL 仅出现在接口响应里：图标是 data URI 时改写成图片地址，
	// 避免每条书签带几十 KB 的 base64 把列表接口撑到 MB 级。
	IconURL     string `json:"icon_url,omitempty"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
	Source      string `json:"source"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

func scanBookmark(row interface{ Scan(...any) error }) (Bookmark, error) {
	var b Bookmark
	err := row.Scan(&b.ID, &b.CategoryID, &b.Title, &b.URL, &b.ExternalURL, &b.Icon, &b.Description, &b.Sort, &b.Source, &b.CreatedAt, &b.UpdatedAt)
	return b, err
}

const bookmarkCols = `id,category_id,title,url,external_url,icon,description,sort,source,created_at,updated_at`

func (s *Store) ListBookmarks(search string) ([]Bookmark, error) {
	q := `SELECT ` + bookmarkCols + ` FROM bookmarks`
	args := []any{}
	if strings.TrimSpace(search) != "" {
		q += ` WHERE title LIKE ? OR url LIKE ?`
		like := "%" + strings.TrimSpace(search) + "%"
		args = append(args, like, like)
	}
	q += ` ORDER BY category_id,sort,id`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bookmark{}
	for rows.Next() {
		b, err := scanBookmark(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) ListPublicBookmarks() ([]Bookmark, error) {
	rows, err := s.DB.Query(`SELECT ` + bookmarkCols + ` FROM bookmarks WHERE category_id IN (SELECT id FROM categories WHERE private=0) ORDER BY category_id,sort,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bookmark{}
	for rows.Next() {
		b, err := scanBookmark(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) GetBookmark(id int64) (Bookmark, error) {
	return scanBookmark(s.DB.QueryRow(`SELECT `+bookmarkCols+` FROM bookmarks WHERE id=?`, id))
}

func (s *Store) CreateBookmark(b Bookmark) (int64, error) {
	if b.Source == "" {
		b.Source = "manual"
	}
	var sort int
	if err := s.DB.QueryRow(`SELECT COALESCE(MAX(sort),0)+1 FROM bookmarks WHERE category_id=?`, b.CategoryID).Scan(&sort); err != nil {
		return 0, err
	}
	res, err := s.DB.Exec(`INSERT INTO bookmarks(category_id,title,url,external_url,icon,description,sort,source) VALUES(?,?,?,?,?,?,?,?)`,
		b.CategoryID, b.Title, b.URL, b.ExternalURL, b.Icon, b.Description, sort, b.Source)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateBookmark(b Bookmark) error {
	res, err := s.DB.Exec(`UPDATE bookmarks SET category_id=?,title=?,url=?,external_url=?,icon=?,description=?,updated_at=datetime('now') WHERE id=?`,
		b.CategoryID, b.Title, b.URL, b.ExternalURL, b.Icon, b.Description, b.ID)
	if err != nil {
		return err
	}
	return checkAffected(res, "书签不存在")
}

func (s *Store) DeleteBookmark(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM bookmarks WHERE id=?`, id)
	if err != nil {
		return err
	}
	return checkAffected(res, "书签不存在")
}

func (s *Store) ReorderBookmarks(categoryID int64, ids []int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, id := range ids {
		if _, err := tx.Exec(`UPDATE bookmarks SET sort=? WHERE id=? AND category_id=?`, i, id, categoryID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) URLExists(raw string) (bool, error) {
	norm := NormalizeURL(raw)
	rows, err := s.DB.Query(`SELECT url FROM bookmarks`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return false, err
		}
		if NormalizeURL(u) == norm {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) CountBookmarks() (int64, error) {
	var n int64
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM bookmarks`).Scan(&n)
	return n, err
}
