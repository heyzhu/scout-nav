use serde::{Deserialize, Serialize};
use std::collections::HashSet;
use std::fs;
use std::path::{Path, PathBuf};
use std::time::{SystemTime, UNIX_EPOCH};

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct BookmarkItem {
    pub folder_path: Vec<String>,
    pub title: String,
    pub url: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct BrowserProfile {
    pub name: String,
    pub profile: String,
    /// 该配置对应的登录账号（来自 Local State 的 profile.info_cache）
    #[serde(default)]
    pub account: Option<String>,
    pub bookmarks: Vec<BookmarkItem>,
    pub folders: Vec<String>,
    pub error: Option<String>,
}

pub fn scan() -> Vec<BrowserProfile> {
    let mut out = Vec::new();
    let mut seen = HashSet::new();

    for (name, root) in chromium_roots() {
        scan_chromium_root(&name, &root, &mut seen, &mut out);
    }
    for (name, root) in chromium_discovered() {
        scan_chromium_root(&name, &root, &mut seen, &mut out);
    }
    for (name, root) in firefox_roots() {
        scan_firefox_root(&name, &root, &mut seen, &mut out);
    }
    for (name, root) in firefox_discovered() {
        scan_firefox_root(&name, &root, &mut seen, &mut out);
    }

    out.sort_by(|a, b| {
        a.name.to_lowercase().cmp(&b.name.to_lowercase())
            .then(a.profile.cmp(&b.profile))
    });
    out
}

fn error_profile(name: &str, profile: &str, err: &str) -> BrowserProfile {
    BrowserProfile {
        name: name.to_string(),
        profile: profile.to_string(),
        account: None,
        bookmarks: Vec::new(),
        folders: Vec::new(),
        error: Some(err.to_string()),
    }
}

fn local_path(parts: &[&str]) -> Option<PathBuf> {
    let mut p = dirs::data_local_dir()?;
    for part in parts { p = p.join(part); }
    Some(p)
}

fn roaming_path(parts: &[&str]) -> Option<PathBuf> {
    let mut p = dirs::data_dir()?;
    for part in parts { p = p.join(part); }
    Some(p)
}

fn push_path(list: &mut Vec<(String, PathBuf)>, name: &str, path: Option<PathBuf>) {
    if let Some(path) = path {
        if path.is_dir() {
            list.push((name.to_string(), path));
        }
    }
}

fn chromium_roots() -> Vec<(String, PathBuf)> {
    let mut list = Vec::new();
    push_path(&mut list, "Chrome", local_path(&["Google", "Chrome", "User Data"]));
    push_path(&mut list, "Edge", local_path(&["Microsoft", "Edge", "User Data"]));
    push_path(&mut list, "Brave", local_path(&["BraveSoftware", "Brave-Browser", "User Data"]));
    push_path(&mut list, "Vivaldi", local_path(&["Vivaldi", "User Data"]));
    push_path(&mut list, "Chromium", local_path(&["Chromium", "User Data"]));
    push_path(&mut list, "Thorium", local_path(&["Thorium", "User Data"]));
    push_path(&mut list, "Yandex", local_path(&["Yandex", "YandexBrowser", "User Data"]));
    push_path(&mut list, "Cent Browser", local_path(&["CentBrowser", "User Data"]));
    push_path(&mut list, "360 极速浏览器", local_path(&["360Chrome", "Chrome", "User Data"]));
    push_path(&mut list, "360 极速浏览器 X", local_path(&["360ChromeX", "Chrome", "User Data"]));
    push_path(&mut list, "360 安全浏览器", local_path(&["360se6", "User Data"]));
    push_path(&mut list, "QQ 浏览器", local_path(&["Tencent", "QQBrowser", "User Data"]));
    push_path(&mut list, "搜狗浏览器", local_path(&["SogouExplorer", "User Data"]));
    push_path(&mut list, "2345 浏览器", local_path(&["2345Explorer", "User Data"]));
    push_path(&mut list, "Slimjet", local_path(&["Slimjet", "User Data"]));
    push_path(&mut list, "Opera", roaming_path(&["Opera Software", "Opera Stable"]));
    push_path(&mut list, "Opera GX", roaming_path(&["Opera Software", "Opera GX Stable"]));
    // 国产浏览器也常把配置目录放在 Roaming 下
    push_path(&mut list, "360 安全浏览器", roaming_path(&["360se6", "User Data"]));
    push_path(&mut list, "QQ 浏览器", roaming_path(&["Tencent", "QQBrowser", "User Data"]));
    push_path(&mut list, "搜狗浏览器", roaming_path(&["SogouExplorer", "User Data"]));
    push_path(&mut list, "2345 浏览器", roaming_path(&["2345Explorer", "User Data"]));
    push_path(&mut list, "360 极速浏览器", roaming_path(&["360Chrome", "Chrome", "User Data"]));
    list
}

fn friendly_name(dir_name: &str) -> String {
    match dir_name.to_lowercase().as_str() {
        "chrome" => "Chrome".to_string(),
        "edge" => "Edge".to_string(),
        "brave-browser" => "Brave".to_string(),
        "vivaldi" => "Vivaldi".to_string(),
        "chromium" => "Chromium".to_string(),
        "thorium" => "Thorium".to_string(),
        "yandexbrowser" => "Yandex".to_string(),
        "centbrowser" => "Cent Browser".to_string(),
        "360chrome" => "360 极速浏览器".to_string(),
        "360chromex" => "360 极速浏览器 X".to_string(),
        "qqbrowser" => "QQ 浏览器".to_string(),
        "sogouexplorer" => "搜狗浏览器".to_string(),
        "2345explorer" => "2345 浏览器".to_string(),
        "slimjet" => "Slimjet".to_string(),
        "opera stable" => "Opera".to_string(),
        "opera gx stable" => "Opera GX".to_string(),
        other => {
            if other.is_empty() { "Chromium".to_string() }
            else { dir_name.to_string() }
        }
    }
}

fn looks_like_chromium(root: &Path) -> bool {
    let has = |p: &Path| p.is_file();
    has(&root.join("Bookmarks"))
        || has(&root.join("Bookmarks.bak"))
        || has(&root.join("Default").join("Bookmarks"))
        || has(&root.join("Default").join("Bookmarks.bak"))
}

fn chromium_discovered() -> Vec<(String, PathBuf)> {
    let mut out = Vec::new();
    // 国产浏览器（360 / QQ / 搜狗 / 2345）有的把配置放 Roaming，两处都扫
    for base in [dirs::data_local_dir(), dirs::data_dir()].into_iter().flatten() {
        discover_chromium_in(&base, &mut out);
    }
    out
}

fn discover_chromium_in(base: &Path, out: &mut Vec<(String, PathBuf)>) {
    let mut visited = 0usize;
    let Ok(entries) = fs::read_dir(base) else { return };
    for entry in entries.flatten() {
        if visited > 260 {
            break;
        }
        let dir = entry.path();
        if !dir.is_dir() {
            continue;
        }
        let dir_name = dir.file_name().unwrap_or_default().to_string_lossy().to_string();
        if dir_name.starts_with('.') || dir_name.eq_ignore_ascii_case("Packages") {
            continue;
        }

        visited += 1;
        let direct = dir.join("User Data");
        if looks_like_chromium(&direct) {
            out.push((friendly_name(&dir_name), direct));
        }

        let Ok(children) = fs::read_dir(&dir) else { continue };
        for child in children.flatten().take(24) {
            let sub = child.path();
            if !sub.is_dir() {
                continue;
            }
            let candidate = sub.join("User Data");
            if looks_like_chromium(&candidate) {
                let sub_name = sub.file_name().unwrap_or_default().to_string_lossy().to_string();
                out.push((friendly_name(&sub_name), candidate));
            }
            // 第三层：某些套壳浏览器多一层目录（如 360ChromeX/Chrome/User Data 已在固定表内）
            if let Ok(grand) = fs::read_dir(&sub) {
                for g in grand.flatten().take(12) {
                    let gp = g.path();
                    if !gp.is_dir() {
                        continue;
                    }
                    let deep = gp.join("User Data");
                    if looks_like_chromium(&deep) {
                        let gname = gp.file_name().unwrap_or_default().to_string_lossy().to_string();
                        out.push((friendly_name(&gname), deep));
                    }
                }
            }
        }
    }
}

fn scan_chromium_root(name: &str, root: &Path, seen: &mut HashSet<String>, out: &mut Vec<BrowserProfile>) {
    if !root.is_dir() {
        return;
    }
    let key = root.to_string_lossy().to_lowercase();
    if !seen.insert(key) {
        return;
    }
    match chromium_profiles(name, root) {
        Ok(profiles) => out.extend(profiles),
        Err(e) => out.push(error_profile(name, "本机", &e)),
    }
}

fn chromium_profiles(name: &str, root: &Path) -> Result<Vec<BrowserProfile>, String> {
    let accounts = chromium_accounts(root);
    let mut targets: Vec<(PathBuf, String)> = Vec::new();
    let mut pushed: HashSet<String> = HashSet::new();

    // 少数套壳浏览器把 Bookmarks 直接放在配置根目录
    if root.join("Bookmarks").is_file() || root.join("Bookmarks.bak").is_file() {
        pushed.insert(root.to_string_lossy().to_lowercase());
        targets.push((root.to_path_buf(), "Default".to_string()));
    }

    // 始终枚举子配置目录：登录多账号时书签分散在 Default / Profile 1 / Profile 2 …
    if let Ok(entries) = fs::read_dir(root) {
        for entry in entries.flatten() {
            let dir = entry.path();
            if !dir.is_dir() {
                continue;
            }
            if !dir.join("Bookmarks").is_file() && !dir.join("Bookmarks.bak").is_file() {
                continue;
            }
            let profile = dir.file_name().unwrap_or_default().to_string_lossy().to_string();
            if profile.starts_with('.')
                || profile.eq_ignore_ascii_case("System Profile")
                || profile.eq_ignore_ascii_case("Snapshot")
            {
                continue;
            }
            let key = dir.to_string_lossy().to_lowercase();
            if !pushed.insert(key) {
                continue;
            }
            targets.push((dir, profile));
        }
    }

    let mut out = Vec::new();
    for (dir, profile) in targets {
        let account = accounts.get(&profile).cloned();
        match read_chromium(&dir) {
            Ok(items) => {
                let folders = folder_list(&items);
                out.push(BrowserProfile {
                    name: name.to_string(),
                    profile,
                    account,
                    bookmarks: items,
                    folders,
                    error: None,
                });
            }
            Err(e) => {
                let mut p = error_profile(name, &profile, &e);
                p.account = account;
                out.push(p);
            }
        }
    }
    Ok(out)
}

/// 读取 User Data/Local State 中的 profile.info_cache，得到「配置目录 → 登录账号」。
fn chromium_accounts(root: &Path) -> std::collections::HashMap<String, String> {
    let mut map = std::collections::HashMap::new();
    let Ok(text) = fs::read_to_string(root.join("Local State")) else {
        return map;
    };
    let Ok(json) = serde_json::from_str::<serde_json::Value>(&text) else {
        return map;
    };
    let Some(cache) = json
        .get("profile")
        .and_then(|v| v.get("info_cache"))
        .and_then(|v| v.as_object())
    else {
        return map;
    };
    for (dir, info) in cache {
        let user = info.get("user_name").and_then(|v| v.as_str()).unwrap_or("");
        let label = info.get("name").and_then(|v| v.as_str()).unwrap_or("");
        let text = if !user.is_empty() { user } else { label };
        if !text.is_empty() {
            map.insert(dir.clone(), text.to_string());
        }
    }
    map
}

/// 读取书签：优先 Bookmarks，内容为空或读取失败时回退到 Bookmarks.bak。
fn read_chromium(dir: &Path) -> Result<Vec<BookmarkItem>, String> {
    let primary = dir.join("Bookmarks");
    let backup = dir.join("Bookmarks.bak");
    let first = if primary.is_file() {
        Some(parse_chromium(&primary))
    } else {
        None
    };
    match first {
        Some(Ok(items)) if !items.is_empty() => Ok(items),
        Some(Ok(empty)) => {
            if backup.is_file() {
                if let Ok(items) = parse_chromium(&backup) {
                    if !items.is_empty() {
                        return Ok(items);
                    }
                }
            }
            Ok(empty)
        }
        Some(Err(e)) => {
            if backup.is_file() {
                if let Ok(items) = parse_chromium(&backup) {
                    if !items.is_empty() {
                        return Ok(items);
                    }
                }
            }
            Err(e)
        }
        None => {
            if backup.is_file() {
                parse_chromium(&backup)
            } else {
                Err("未找到 Bookmarks 文件".to_string())
            }
        }
    }
}

fn folder_list(items: &[BookmarkItem]) -> Vec<String> {
    let mut folders: Vec<String> = items
        .iter()
        .map(|i| i.folder_path.join(" / "))
        .filter(|s| !s.is_empty())
        .collect();
    folders.sort();
    folders.dedup();
    folders
}

fn parse_chromium(path: &Path) -> Result<Vec<BookmarkItem>, String> {
    let text = fs::read_to_string(path).map_err(|e| format!("读取书签失败: {}", e))?;
    let root: serde_json::Value = serde_json::from_str(&text).map_err(|e| format!("解析书签失败: {}", e))?;
    let mut out = Vec::new();
    fn walk(node: &serde_json::Value, path: &mut Vec<String>, out: &mut Vec<BookmarkItem>) {
        let kind = node.get("type").and_then(|v| v.as_str()).unwrap_or("");
        match kind {
            "folder" => {
                let name = node.get("name").and_then(|v| v.as_str()).unwrap_or("");
                path.push(name.to_string());
                if let Some(children) = node.get("children").and_then(|v| v.as_array()) {
                    for child in children {
                        walk(child, path, out);
                    }
                }
                path.pop();
            }
            "url" => {
                let url = node.get("url").and_then(|v| v.as_str()).unwrap_or("");
                if url.starts_with("http://") || url.starts_with("https://") {
                    let title = node.get("name").and_then(|v| v.as_str()).unwrap_or(url);
                    out.push(BookmarkItem {
                        folder_path: path.clone(),
                        title: title.to_string(),
                        url: url.to_string(),
                    });
                }
            }
            _ => {
                if let Some(obj) = node.as_object() {
                    for (key, value) in obj {
                        if key == "checksum" {
                            continue;
                        }
                        walk(value, path, out);
                    }
                }
            }
        }
    }
    walk(&root, &mut Vec::new(), &mut out);
    Ok(out)
}

fn firefox_roots() -> Vec<(String, PathBuf)> {
    let mut list = Vec::new();
    push_path(&mut list, "Firefox", roaming_path(&["Mozilla", "Firefox", "Profiles"]));
    push_path(&mut list, "Waterfox", roaming_path(&["Waterfox", "Profiles"]));
    push_path(&mut list, "LibreWolf", roaming_path(&["LibreWolf", "Profiles"]));
    push_path(&mut list, "Floorp", roaming_path(&["Floorp", "Profiles"]));
    push_path(&mut list, "Zen", roaming_path(&["zen", "Profiles"]));
    push_path(&mut list, "SeaMonkey", roaming_path(&["Mozilla", "SeaMonkey", "Profiles"]));
    push_path(&mut list, "Pulse", roaming_path(&["Pulse", "Profiles"]));
    list
}

fn firefox_discovered() -> Vec<(String, PathBuf)> {
    let Some(base) = dirs::data_dir() else { return Vec::new() };
    let mut out = Vec::new();
    let mut visited = 0usize;
    let Ok(entries) = fs::read_dir(&base) else { return out };
    for entry in entries.flatten() {
        if visited > 200 { break; }
        let dir = entry.path();
        if !dir.is_dir() { continue; }
        let dir_name = dir.file_name().unwrap_or_default().to_string_lossy().to_string();
        if dir_name.starts_with('.') { continue; }
        visited += 1;
        for candidate in [dir.join("Profiles"), dir.join("Firefox").join("Profiles")] {
            if has_firefox_profile(&candidate) {
                out.push((friendly_name(&dir_name), candidate));
            }
        }
        let Ok(children) = fs::read_dir(&dir) else { continue };
        for child in children.flatten().take(16) {
            let sub = child.path();
            if !sub.is_dir() { continue; }
            let candidate = sub.join("Profiles");
            if has_firefox_profile(&candidate) {
                let sub_name = sub.file_name().unwrap_or_default().to_string_lossy().to_string();
                out.push((friendly_name(&sub_name), candidate));
            }
        }
    }
    out
}

fn has_firefox_profile(root: &Path) -> bool {
    if !root.is_dir() { return false; }
    if root.join("places.sqlite").is_file() { return true; }
    fs::read_dir(root)
        .map(|entries| entries.flatten().any(|e| e.path().join("places.sqlite").is_file()))
        .unwrap_or(false)
}

fn scan_firefox_root(name: &str, root: &Path, seen: &mut HashSet<String>, out: &mut Vec<BrowserProfile>) {
    if !root.is_dir() {
        return;
    }
    let key = root.to_string_lossy().to_lowercase();
    if !seen.insert(key) {
        return;
    }
    match firefox_profiles(name, root) {
        Ok(profiles) => out.extend(profiles),
        Err(e) => out.push(error_profile(name, "本机", &e)),
    }
}

fn firefox_profiles(name: &str, root: &Path) -> Result<Vec<BrowserProfile>, String> {
    let mut targets: Vec<(PathBuf, String)> = Vec::new();
    if root.join("places.sqlite").is_file() {
        targets.push((root.to_path_buf(), "Default".to_string()));
    } else {
        let entries = fs::read_dir(root).map_err(|e| e.to_string())?;
        for entry in entries.flatten() {
            let dir = entry.path();
            if !dir.is_dir() || !dir.join("places.sqlite").is_file() {
                continue;
            }
            let profile = dir.file_name().unwrap_or_default().to_string_lossy().to_string();
            targets.push((dir, profile));
        }
    }

    let mut out = Vec::new();
    for (dir, profile) in targets {
        let stamp = SystemTime::now().duration_since(UNIX_EPOCH).unwrap_or_default().as_nanos();
        let tmp = std::env::temp_dir().join(format!("scout-places-{}-{}.sqlite", std::process::id(), stamp));
        let db = dir.join("places.sqlite");
        if let Err(e) = fs::copy(&db, &tmp) {
            out.push(error_profile(name, &profile, &format!("复制数据库失败: {}", e)));
            continue;
        }
        for suffix in ["-wal", "-shm"] {
            let src = PathBuf::from(format!("{}{}", db.display(), suffix));
            if src.is_file() {
                let dst = PathBuf::from(format!("{}{}", tmp.display(), suffix));
                let _ = fs::copy(src, dst);
            }
        }
        let result = read_firefox(&tmp);
        let _ = fs::remove_file(&tmp);
        let _ = fs::remove_file(format!("{}-wal", tmp.display()));
        let _ = fs::remove_file(format!("{}-shm", tmp.display()));
        match result {
            Ok(items) => {
                let folders = folder_list(&items);
                out.push(BrowserProfile {
                    name: name.to_string(),
                    profile,
                    account: None,
                    bookmarks: items,
                    folders,
                    error: None,
                });
            }
            Err(e) => out.push(error_profile(name, &profile, &e)),
        }
    }
    Ok(out)
}

fn read_firefox(path: &Path) -> Result<Vec<BookmarkItem>, String> {
    use rusqlite::OpenFlags;
    let conn = rusqlite::Connection::open_with_flags(path, OpenFlags::SQLITE_OPEN_READ_ONLY)
        .map_err(|e| format!("打开数据库失败: {}", e))?;
    let sql = "WITH RECURSIVE tree(id,type,title,parent,path,fk) AS (\
        SELECT id,type,COALESCE(title,''),parent,'',fk FROM moz_bookmarks WHERE parent=0 \
        UNION ALL \
        SELECT b.id,b.type,COALESCE(b.title,''),b.parent, \
        CASE WHEN t.path='' THEN COALESCE(b.title,'') ELSE t.path || ' / ' || COALESCE(b.title,'') END, b.fk \
        FROM moz_bookmarks b JOIN tree t ON b.parent=t.id \
    ) SELECT t.path,COALESCE(p.title,t.title),p.url FROM tree t \
        JOIN moz_places p ON t.fk=p.id WHERE t.type=1 AND p.url LIKE 'http%'";
    let mut stmt = conn.prepare(sql).map_err(|e| format!("查询失败: {}", e))?;
    let rows = stmt
        .query_map([], |row| {
            let path: String = row.get(0)?;
            let title: String = row.get(1)?;
            let url: String = row.get(2)?;
            Ok((path, title, url))
        })
        .map_err(|e| e.to_string())?;
    let mut out = Vec::new();
    for row in rows {
        if let Ok((path, title, url)) = row {
            out.push(BookmarkItem {
                folder_path: path.split(" / ").map(|s| s.to_string()).filter(|s| !s.is_empty()).collect(),
                title,
                url,
            });
        }
    }
    Ok(out)
}
