package store

type ReleaseFile struct {
	ID        int64  `json:"id"`
	FileName  string `json:"file_name"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Label     string `json:"label"`
	CreatedAt string `json:"created_at"`
}

type Release struct {
	ID          int64         `json:"id"`
	Version     string        `json:"version"`
	Notes       string        `json:"notes"`
	FileName    string        `json:"file_name,omitempty"`
	SHA256      string        `json:"sha256,omitempty"`
	Active      bool          `json:"active"`
	PublishedAt string        `json:"published_at"`
	Assets      []ReleaseFile `json:"assets"`
}

func (s *Store) scanRelease(scanner interface{ Scan(...any) error }, withAssets bool) (Release, error) {
	var r Release
	var active int
	err := scanner.Scan(&r.ID, &r.Version, &r.Notes, &r.FileName, &r.SHA256, &active, &r.PublishedAt)
	if err != nil {
		return r, err
	}
	r.Active = active != 0
	r.Assets = []ReleaseFile{}
	if withAssets {
		r.Assets, _ = s.ListReleaseFiles(r.ID)
	}
	return r, nil
}

const releaseCols = `id,version,notes,COALESCE(file_name,''),COALESCE(sha256,''),COALESCE(active,0),COALESCE(published_at,'')`

func (s *Store) LatestRelease() (Release, error) {
	r, err := s.scanRelease(s.DB.QueryRow(`SELECT `+releaseCols+` FROM releases WHERE active=1 ORDER BY id DESC LIMIT 1`), true)
	if err == nil {
		return r, nil
	}
	return s.scanRelease(s.DB.QueryRow(`SELECT `+releaseCols+` FROM releases ORDER BY id DESC LIMIT 1`), true)
}

func (s *Store) ListReleases() ([]Release, error) {
	rows, err := s.DB.Query(`SELECT ` + releaseCols + ` FROM releases ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Release{}
	for rows.Next() {
		r, err := s.scanRelease(rows, false)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range out {
		out[i].Assets, _ = s.ListReleaseFiles(out[i].ID)
	}
	return out, nil
}

func (s *Store) GetRelease(id int64) (Release, error) {
	return s.scanRelease(s.DB.QueryRow(`SELECT `+releaseCols+` FROM releases WHERE id=?`, id), true)
}

func (s *Store) EnsureRelease(version string) error {
	r, err := s.LatestRelease()
	if err == nil && r.Version != "" {
		if !r.Active {
			_, err = s.DB.Exec(`UPDATE releases SET active=1 WHERE id=?`, r.ID)
		}
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO releases(version,notes,active) VALUES(?,?,1)`, version, "初始版本：书签扫描与回传")
	return err
}

func (s *Store) CreateRelease(version, notes string) (int64, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE releases SET active=0`); err != nil {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO releases(version,notes,active) VALUES(?,?,1)`, version, notes)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *Store) UpdateRelease(id int64, version, notes string, active bool) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if active {
		if _, err = tx.Exec(`UPDATE releases SET active=0`); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`UPDATE releases SET version=?,notes=?,active=? WHERE id=?`, version, notes, boolInt(active), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ActivateRelease(id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE releases SET active=0`); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE releases SET active=1 WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteRelease(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM releases WHERE id=?`, id)
	return err
}

func (s *Store) ListReleaseFiles(releaseID int64) ([]ReleaseFile, error) {
	rows, err := s.DB.Query(`SELECT id,file_name,COALESCE(sha256,''),COALESCE(size,0),COALESCE(label,''),COALESCE(created_at,'') FROM release_files WHERE release_id=? ORDER BY id`, releaseID)
	if err != nil {
		return []ReleaseFile{}, err
	}
	defer rows.Close()
	out := []ReleaseFile{}
	for rows.Next() {
		var f ReleaseFile
		if err := rows.Scan(&f.ID, &f.FileName, &f.SHA256, &f.Size, &f.Label, &f.CreatedAt); err != nil {
			return out, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) AddReleaseFile(releaseID int64, file ReleaseFile) (int64, error) {
	res, err := s.DB.Exec(`INSERT INTO release_files(release_id,file_name,sha256,size,label) VALUES(?,?,?,?,?)`, releaseID, file.FileName, file.SHA256, file.Size, file.Label)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) GetReleaseFile(id int64) (ReleaseFile, error) {
	var f ReleaseFile
	err := s.DB.QueryRow(`SELECT id,file_name,COALESCE(sha256,''),COALESCE(size,0),COALESCE(label,''),COALESCE(created_at,'') FROM release_files WHERE id=?`, id).
		Scan(&f.ID, &f.FileName, &f.SHA256, &f.Size, &f.Label, &f.CreatedAt)
	return f, err
}

func (s *Store) DeleteReleaseFile(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM release_files WHERE id=?`, id)
	return err
}
