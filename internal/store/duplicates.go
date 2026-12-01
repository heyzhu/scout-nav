package store

import (
	"fmt"
)

type DuplicateEntry struct {
	Kind       string `json:"kind"`
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	CategoryID int64  `json:"category_id"`
	Status     string `json:"status"`
}

type DuplicateGroup struct {
	Key   string           `json:"key"`
	Count int              `json:"count"`
	Items []DuplicateEntry `json:"items"`
}

func (s *Store) DuplicateGroups() ([]DuplicateGroup, error) {
	rows, err := s.DB.Query(`SELECT 'bookmark',id,title,url,category_id,'' FROM bookmarks
		UNION ALL
		SELECT 'inbox',id,title,url,0,status FROM inbox_items WHERE status<>'ignored'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := map[string][]DuplicateEntry{}
	for rows.Next() {
		var e DuplicateEntry
		if err := rows.Scan(&e.Kind, &e.ID, &e.Title, &e.URL, &e.CategoryID, &e.Status); err != nil {
			return nil, err
		}
		key := NormalizeURL(e.URL)
		if key == "" {
			continue
		}
		groups[key] = append(groups[key], e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []DuplicateGroup{}
	for key, items := range groups {
		if len(items) < 2 {
			continue
		}
		out = append(out, DuplicateGroup{Key: key, Count: len(items), Items: items})
	}
	return out, nil
}

func (s *Store) ResolveDuplicates(keep DuplicateEntry, remove []DuplicateEntry) (int, error) {
	groups, err := s.DuplicateGroups()
	if err != nil {
		return 0, err
	}
	var group *DuplicateGroup
	for i := range groups {
		for _, item := range groups[i].Items {
			if item.Kind == keep.Kind && item.ID == keep.ID {
				group = &groups[i]
				break
			}
		}
		if group != nil {
			break
		}
	}
	if group == nil {
		return 0, fmt.Errorf("保留项不存在或已处理")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	done := 0
	for _, target := range remove {
		if target.Kind == keep.Kind && target.ID == keep.ID {
			continue
		}
		valid := false
		for _, item := range group.Items {
			if item.Kind == target.Kind && item.ID == target.ID {
				valid = true
				break
			}
		}
		if !valid {
			continue
		}
		var res interface{ RowsAffected() (int64, error) }
		if target.Kind == "bookmark" {
			res, err = tx.Exec(`DELETE FROM bookmarks WHERE id=?`, target.ID)
		} else {
			res, err = tx.Exec(`DELETE FROM inbox_items WHERE id=?`, target.ID)
		}
		if err != nil {
			return done, err
		}
		n, _ := res.RowsAffected()
		done += int(n)
	}
	return done, tx.Commit()
}
