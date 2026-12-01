package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 预置在镜像里的客户端文件名形如 scout-agent-0.4.3-x64-setup.exe。
var seedVersionRe = regexp.MustCompile(`scout-agent-(\d+\.\d+\.\d+)`)

// SeedReleaseFiles 把镜像内预置的客户端产物登记为发布版本。
//
// 容器用命名卷挂载 /data 时，镜像里 /data 的内容会被卷盖住，所以产物放在
// /app/seed（SEED_DIR），首次启动时复制到 DOWNLOAD_DIR 并写入数据库：
// 用户拉起镜像后 /download 立刻就能下载，不必再手工上传。
// 这个函数是幂等的：重启、已有同名文件、已登记过的记录都会被跳过。
func (s *Store) SeedReleaseFiles(seedDir, downloadDir string) (int, error) {
	if strings.TrimSpace(seedDir) == "" {
		return 0, nil
	}
	entries, err := os.ReadDir(seedDir)
	if err != nil {
		return 0, nil // 没有预置目录：正常部署，静默跳过
	}

	byVersion := map[string][]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".zip") && !strings.HasSuffix(lower, ".exe") && !strings.HasSuffix(lower, ".msi") {
			continue
		}
		m := seedVersionRe.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		byVersion[m[1]] = append(byVersion[m[1]], name)
	}
	if len(byVersion) == 0 {
		return 0, nil
	}
	if err := os.MkdirAll(downloadDir, 0o755); err != nil {
		return 0, err
	}

	versions := make([]string, 0, len(byVersion))
	for v := range byVersion {
		versions = append(versions, v)
	}
	sort.Slice(versions, func(i, j int) bool { return compareVersion(versions[i], versions[j]) < 0 })

	added := 0
	for _, v := range versions {
		id, err := s.releaseIDByVersion(v)
		if err != nil {
			return added, err
		}
		if id == 0 {
			res, err := s.DB.Exec(`INSERT INTO releases(version,notes,active) VALUES(?,?,0)`, v, "镜像内置客户端")
			if err != nil {
				return added, err
			}
			if id, err = res.LastInsertId(); err != nil {
				return added, err
			}
		}
		for _, name := range byVersion[v] {
			exists, err := s.releaseFileExists(id, name)
			if err != nil {
				return added, err
			}
			if exists {
				continue
			}
			src := filepath.Join(seedDir, name)
			dst := filepath.Join(downloadDir, name)
			if _, err := os.Stat(dst); err != nil {
				if err := copyFile(src, dst); err != nil {
					return added, err
				}
			}
			size, sum, err := fileSum(dst)
			if err != nil {
				return added, err
			}
			if _, err := s.AddReleaseFile(id, ReleaseFile{FileName: name, SHA256: sum, Size: size, Label: seedLabel(name)}); err != nil {
				return added, err
			}
			added++
		}
	}

	// 一个 active 都没有时，把最新的预置版本点亮，保证 /download 有内容。
	// 另一种情况：AGENT_VERSION 与预置产物版本不一致时，EnsureRelease 会先建一个
	// 空版本并置为 active，此时整库没有任何发布文件，也要把预置版本点亮，否则
	// /download 会显示一个「有新版本但没有文件」的空壳。
	var activeFiles int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM release_files`).Scan(&activeFiles)
	if added > 0 && activeFiles <= added {
		_, _ = s.DB.Exec(`UPDATE releases SET active=0`)
		_, _ = s.DB.Exec(`UPDATE releases SET active=1 WHERE id=(SELECT id FROM releases WHERE version=? ORDER BY id DESC LIMIT 1)`, versions[len(versions)-1])
	}
	return added, nil
}

func (s *Store) releaseIDByVersion(version string) (int64, error) {
	var id int64
	err := s.DB.QueryRow(`SELECT id FROM releases WHERE version=? ORDER BY id DESC LIMIT 1`, version).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) releaseFileExists(releaseID int64, name string) (bool, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM release_files WHERE release_id=? AND file_name=?`, releaseID, name).Scan(&n)
	return n > 0, err
}

func seedLabel(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return "免安装 ZIP"
	case strings.HasSuffix(lower, ".msi"):
		return "安装包 MSI"
	default:
		return "安装包 EXE"
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err = out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func fileSum(path string) (int64, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

func compareVersion(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x = atoiSafe(pa[i])
		}
		if i < len(pb) {
			y = atoiSafe(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}
