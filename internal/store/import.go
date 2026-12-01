package store

import "database/sql"

func (s *Store) EnsureCategory(name string) (int64, error) {
	var id int64
	err := s.DB.QueryRow(`SELECT id FROM categories WHERE name=? ORDER BY id LIMIT 1`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	return s.CreateCategory(name, "", false, 0)
}

func (s *Store) InsertImported(b Bookmark) (bool, error) {
	exists, err := s.URLExists(b.URL)
	if err != nil || exists {
		return false, err
	}
	var sort int
	if err := s.DB.QueryRow(`SELECT COALESCE(MAX(sort),0)+1 FROM bookmarks WHERE category_id=?`, b.CategoryID).Scan(&sort); err != nil {
		return false, err
	}
	if b.Source == "" {
		b.Source = "import"
	}
	_, err = s.DB.Exec(`INSERT INTO bookmarks(category_id,title,url,external_url,icon,description,sort,source) VALUES(?,?,?,?,?,?,?,?)`,
		b.CategoryID, b.Title, b.URL, b.ExternalURL, b.Icon, b.Description, sort, b.Source)
	return err == nil, err
}

func (s *Store) ClearAllBookmarks() error {
	_, err := s.DB.Exec(`DELETE FROM bookmarks`)
	return err
}

func (s *Store) ClearAllCategories() error {
	_, err := s.DB.Exec(`DELETE FROM categories`)
	return err
}

func (s *Store) InsertWithID(b Bookmark, oldID int64) error {
	var sort int
	if err := s.DB.QueryRow(`SELECT COALESCE(MAX(sort),0)+1 FROM bookmarks WHERE category_id=?`, b.CategoryID).Scan(&sort); err != nil {
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO bookmarks(id,category_id,title,url,external_url,icon,description,sort,source,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		oldID, b.CategoryID, b.Title, b.URL, b.ExternalURL, b.Icon, b.Description, sort, b.Source, b.CreatedAt, b.UpdatedAt)
	return err
}

func (s *Store) InsertCategoryWithID(c Category) error {
	p := 0
	if c.Private {
		p = 1
	}
	_, err := s.DB.Exec(`INSERT INTO categories(id,name,icon,sort,private,limit_count,created_at) VALUES(?,?,?,?,?,?,?)`, c.ID, c.Name, c.Icon, c.Sort, p, c.LimitCount, c.CreatedAt)
	return err
}
