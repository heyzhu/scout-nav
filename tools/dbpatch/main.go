// dbpatch 一次性运维工具：把指定版本的客户端安装包登记为线上最新版本。
//
// 用法（容器内执行）：dbpatch 0.4.2
// 逻辑幂等：重复执行只会刷新文件校验和与 active 标记，不会产生重复行。
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func sha256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func labelOf(name string) string {
	switch {
	case strings.Contains(name, "portable"):
		return "免安装版"
	case strings.Contains(name, "setup"):
		return "安装包"
	default:
		return ""
	}
}

func main() {
	version := "0.4.2"
	if len(os.Args) > 1 {
		version = os.Args[1]
	}
	notes := strings.TrimSpace(os.Getenv("PATCH_NOTES"))

	dbPath := envOr("DB_PATH", "/app/data/scout.db")
	dlDir := envOr("DOWNLOAD_DIR", "/app/data/downloads")

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		fmt.Println("打开数据库失败:", err)
		os.Exit(1)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, p := range []string{"PRAGMA busy_timeout=10000", "PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON"} {
		if _, err := db.Exec(p); err != nil {
			fmt.Println("设置 PRAGMA 失败:", p, err)
			os.Exit(1)
		}
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS release_files (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		release_id INTEGER NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
		file_name TEXT NOT NULL,
		sha256 TEXT DEFAULT '',
		size INTEGER DEFAULT 0,
		label TEXT DEFAULT '',
		created_at TEXT DEFAULT (datetime('now')))`); err != nil {
		fmt.Println("准备 release_files 表失败:", err)
		os.Exit(1)
	}

	matches, err := filepath.Glob(filepath.Join(dlDir, "scout-agent-"+version+"-*"))
	if err != nil {
		fmt.Println("扫描下载目录失败:", err)
		os.Exit(1)
	}
	sort.Strings(matches)

	tx, err := db.Begin()
	if err != nil {
		fmt.Println("开启事务失败:", err)
		os.Exit(1)
	}
	defer tx.Rollback()

	var releaseID int64
	var existingNotes string
	err = tx.QueryRow(`SELECT id, COALESCE(notes,'') FROM releases WHERE version=? ORDER BY id DESC LIMIT 1`, version).
		Scan(&releaseID, &existingNotes)
	switch {
	case err == sql.ErrNoRows:
		if notes == "" {
			notes = "客户端 " + version
		}
		res, err := tx.Exec(`INSERT INTO releases(version,notes,active) VALUES(?,?,0)`, version, notes)
		if err != nil {
			fmt.Println("新建版本失败:", err)
			os.Exit(1)
		}
		releaseID, _ = res.LastInsertId()
		fmt.Printf("新建版本 %s -> id=%d\n", version, releaseID)
	case err != nil:
		fmt.Println("查询版本失败:", err)
		os.Exit(1)
	default:
		fmt.Printf("版本 %s 已存在 -> id=%d\n", version, releaseID)
		if notes != "" && existingNotes != notes {
			if _, err := tx.Exec(`UPDATE releases SET notes=? WHERE id=?`, notes, releaseID); err != nil {
				fmt.Println("更新说明失败:", err)
				os.Exit(1)
			}
			fmt.Println("已更新版本说明")
		}
	}

	var primaryName, primaryHash string
	for _, path := range matches {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		name := filepath.Base(path)
		sum, size, err := sha256File(path)
		if err != nil {
			fmt.Println("计算校验和失败:", name, err)
			continue
		}
		label := labelOf(name)
		var fid int64
		err = tx.QueryRow(`SELECT id FROM release_files WHERE release_id=? AND file_name=?`, releaseID, name).Scan(&fid)
		switch {
		case err == sql.ErrNoRows:
			if _, err := tx.Exec(`INSERT INTO release_files(release_id,file_name,sha256,size,label) VALUES(?,?,?,?,?)`,
				releaseID, name, sum, size, label); err != nil {
				fmt.Println("登记文件失败:", name, err)
				os.Exit(1)
			}
			fmt.Printf("登记文件 %s (%s, %.1f MB)\n  sha256=%s\n", name, label, float64(size)/1048576, sum)
		case err != nil:
			fmt.Println("查询文件失败:", name, err)
			os.Exit(1)
		default:
			if _, err := tx.Exec(`UPDATE release_files SET sha256=?,size=?,label=? WHERE id=?`, sum, size, label, fid); err != nil {
				fmt.Println("更新文件失败:", name, err)
				os.Exit(1)
			}
			fmt.Printf("刷新文件 %s (%s, %.1f MB)\n  sha256=%s\n", name, label, float64(size)/1048576, sum)
		}
		if strings.Contains(name, "setup") || primaryName == "" {
			primaryName, primaryHash = name, sum
			if strings.Contains(name, "setup") {
				break
			}
		}
	}

	if primaryName != "" {
		if _, err := tx.Exec(`UPDATE releases SET file_name=?, sha256=? WHERE id=?`, primaryName, primaryHash, releaseID); err != nil {
			fmt.Println("更新主文件失败:", err)
			os.Exit(1)
		}
	}

	if _, err := tx.Exec(`UPDATE releases SET active=0`); err != nil {
		fmt.Println("重置激活状态失败:", err)
		os.Exit(1)
	}
	if _, err := tx.Exec(`UPDATE releases SET active=1 WHERE id=?`, releaseID); err != nil {
		fmt.Println("设置激活版本失败:", err)
		os.Exit(1)
	}

	if err := tx.Commit(); err != nil {
		fmt.Println("提交失败:", err)
		os.Exit(1)
	}

	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM release_files WHERE release_id=?`, releaseID).Scan(&total); err != nil {
		fmt.Println("统计文件失败:", err)
	}
	fmt.Printf("完成：版本 %s 已设为最新，共登记 %d 个文件\n", version, total)
}
