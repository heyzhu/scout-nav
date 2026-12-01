package store

type Category struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Icon       string `json:"icon"`
	Sort       int    `json:"sort"`
	Private    bool   `json:"private"`
	LimitCount int    `json:"limit_count"`
	CreatedAt  string `json:"created_at"`
}

const categoryCols = `id,name,icon,sort,private,limit_count,created_at`

func scanCategory(row interface{ Scan(...any) error }) (Category, error) {
	var c Category
	var private, limit int
	err := row.Scan(&c.ID, &c.Name, &c.Icon, &c.Sort, &private, &limit, &c.CreatedAt)
	c.Private = private != 0
	c.LimitCount = limit
	return c, err
}

func (s *Store) ListCategories() ([]Category, error) {
	return s.listCategories(false)
}

func (s *Store) ListPublicCategories() ([]Category, error) {
	return s.listCategories(true)
}

func (s *Store) listCategories(publicOnly bool) ([]Category, error) {
	q := `SELECT ` + categoryCols + ` FROM categories`
	if publicOnly {
		q += ` WHERE private=0`
	}
	q += ` ORDER BY sort,id`
	rows, err := s.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetCategory(id int64) (Category, error) {
	return scanCategory(s.DB.QueryRow(`SELECT `+categoryCols+` FROM categories WHERE id=?`, id))
}

func (s *Store) CreateCategory(name, icon string, private bool, limit int) (int64, error) {
	var sort int
	_ = s.DB.QueryRow(`SELECT COALESCE(MAX(sort),0)+1 FROM categories`).Scan(&sort)
	p, l := 0, limit
	if private {
		p = 1
	}
	res, err := s.DB.Exec(`INSERT INTO categories(name,icon,sort,private,limit_count) VALUES(?,?,?,?,?)`, name, icon, sort, p, l)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateCategory(id int64, name, icon string, private bool, limit int) error {
	p := 0
	if private {
		p = 1
	}
	res, err := s.DB.Exec(`UPDATE categories SET name=?,icon=?,private=?,limit_count=? WHERE id=?`, name, icon, p, limit, id)
	if err != nil {
		return err
	}
	return checkAffected(res, "分类不存在")
}

func (s *Store) DeleteCategory(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM categories WHERE id=?`, id)
	if err != nil {
		return err
	}
	return checkAffected(res, "分类不存在")
}

func (s *Store) ReorderCategories(ids []int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, id := range ids {
		if _, err := tx.Exec(`UPDATE categories SET sort=? WHERE id=?`, i, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
