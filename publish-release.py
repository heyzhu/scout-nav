#!/usr/bin/env python3
"""把 Windows 客户端安装包复制到下载目录并登记为最新版本。"""
import argparse
import hashlib
import json
import shutil
import sqlite3
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent


def tauri_version() -> str:
    config = ROOT / "agent" / "src-tauri" / "tauri.conf.json"
    try:
        return json.loads(config.read_text(encoding="utf-8")).get("version", "0.2.0")
    except (OSError, ValueError):
        return "0.2.0"


def sha256_of(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def main() -> int:
    parser = argparse.ArgumentParser(description="发布斥候客户端安装包")
    parser.add_argument("installer", help=".msi / .exe 安装包路径")
    parser.add_argument("--version", default=tauri_version(), help="版本号，默认取 tauri.conf.json")
    parser.add_argument("--notes", default="", help="更新说明")
    parser.add_argument("--label", default="", help="文件标签，例如 免安装版 / 安装包")
    parser.add_argument("--db", default=str(ROOT / "data" / "scout.db"), help="数据库路径")
    parser.add_argument("--download-dir", default=str(ROOT / "data" / "downloads"), help="安装包目录")
    args = parser.parse_args()

    src = Path(args.installer).expanduser().resolve()
    if not src.is_file():
        print(f"安装包不存在：{src}", file=sys.stderr)
        return 1

    dst_dir = Path(args.download_dir).expanduser().resolve()
    dst_dir.mkdir(parents=True, exist_ok=True)
    dst = dst_dir / src.name
    if dst != src:
        shutil.copy2(src, dst)

    checksum = sha256_of(dst)
    db = Path(args.db).expanduser().resolve()
    db.parent.mkdir(parents=True, exist_ok=True)
    conn = sqlite3.connect(db, timeout=10)
    try:
        conn.execute("PRAGMA busy_timeout=5000")
        conn.execute(
            """CREATE TABLE IF NOT EXISTS releases (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                version TEXT NOT NULL,
                notes TEXT DEFAULT '',
                file_name TEXT,
                sha256 TEXT,
                active INTEGER NOT NULL DEFAULT 0,
                published_at TEXT DEFAULT (datetime('now'))
            )"""
        )
        cols = [row[1] for row in conn.execute("PRAGMA table_info(releases)")]
        if "active" not in cols:
            conn.execute("ALTER TABLE releases ADD COLUMN active INTEGER NOT NULL DEFAULT 0")
        conn.execute(
            """CREATE TABLE IF NOT EXISTS release_files (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                release_id INTEGER NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
                file_name TEXT NOT NULL,
                sha256 TEXT DEFAULT '',
                size INTEGER DEFAULT 0,
                label TEXT DEFAULT '',
                created_at TEXT DEFAULT (datetime('now'))
            )"""
        )
        conn.execute("UPDATE releases SET active=0")
        cur = conn.execute(
            "INSERT INTO releases(version,notes,file_name,sha256,active) VALUES(?,?,?,?,1)",
            (args.version, args.notes, src.name, checksum),
        )
        conn.execute(
            "INSERT INTO release_files(release_id,file_name,sha256,size,label) VALUES(?,?,?,?,?)",
            (cur.lastrowid, src.name, checksum, dst.stat().st_size, args.label),
        )
        conn.commit()
    finally:
        conn.close()

    print(f"已发布 {args.version}: {dst.name}")
    print(f"SHA-256: {checksum}")
    print(f"数据库: {db}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
