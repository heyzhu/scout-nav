mod scanner;

use serde::{Deserialize, Serialize};
use std::fs;
use std::path::PathBuf;
use std::time::Duration;
use tauri::menu::{Menu, MenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{command, AppHandle, Emitter, Manager, WindowEvent};

const AGENT_VERSION: &str = "0.4.3";

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Config {
    pub server_url: String,
    pub access_code: String,
    #[serde(default = "default_sync")]
    pub sync_interval: String,
}

fn default_sync() -> String { "off".to_string() }

#[derive(Debug, Serialize, Deserialize)]
pub struct UploadPayload {
    pub agent_version: String,
    pub hostname: String,
    pub browsers: Vec<BrowserPayload>,
}

#[derive(Debug, Serialize, Deserialize)]
pub struct BrowserPayload {
    pub name: String,
    pub profile: String,
    pub items: Vec<scanner::BookmarkItem>,
}

#[derive(Debug, Serialize)]
pub struct UploadResult {
    pub received: usize,
    pub duplicates: usize,
    pub ok: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ReleaseInfo {
    pub version: String,
    #[serde(default)]
    pub notes: String,
    #[serde(default)]
    pub file_name: String,
    #[serde(default)]
    pub published_at: String,
}

fn config_path(app: &AppHandle) -> Result<PathBuf, String> {
    let dir = app.path().app_config_dir().map_err(|e| e.to_string())?;
    fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    Ok(dir.join("config.json"))
}

fn cache_path(app: &AppHandle) -> Result<PathBuf, String> {
    let dir = app.path().app_data_dir().map_err(|e| e.to_string())?;
    fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    Ok(dir.join("pending-upload.json"))
}

fn base_url(raw: &str) -> Result<String, String> {
    let base = raw.trim().trim_end_matches('/');
    if base.is_empty() {
        return Err("请填写服务端地址".to_string());
    }
    if !base.starts_with("http://") && !base.starts_with("https://") {
        return Err("服务端地址需以 http:// 或 https:// 开头".to_string());
    }
    Ok(base.to_string())
}

fn http_client() -> Result<reqwest::Client, String> {
    reqwest::Client::builder()
        .connect_timeout(Duration::from_secs(6))
        .timeout(Duration::from_secs(30))
        .build()
        .map_err(|e| format!("网络客户端初始化失败：{}", e))
}

async fn error_body(res: reqwest::Response) -> String {
    let status = res.status();
    let text = res.text().await.unwrap_or_default();
    let text = text.trim();
    if text.is_empty() {
        format!("服务端返回 {}", status)
    } else {
        format!("服务端返回 {}：{}", status, text.chars().take(180).collect::<String>())
    }
}

#[command]
fn get_config(app: AppHandle) -> Result<Config, String> {
    let path = config_path(&app)?;
    if !path.exists() {
        return Ok(Config { server_url: String::new(), access_code: String::new(), sync_interval: "off".to_string() });
    }
    let text = fs::read_to_string(path).map_err(|e| format!("读取配置失败：{}", e))?;
    serde_json::from_str(&text).map_err(|e| format!("配置格式错误：{}", e))
}

#[command]
fn save_config(app: AppHandle, config: Config) -> Result<(), String> {
    let text = serde_json::to_string_pretty(&config).map_err(|e| e.to_string())?;
    fs::write(config_path(&app)?, text).map_err(|e| format!("保存配置失败：{}", e))
}

#[command]
fn hostname() -> String {
    std::env::var("COMPUTERNAME")
        .or_else(|_| std::env::var("HOSTNAME"))
        .unwrap_or_else(|_| "unknown-host".to_string())
}

#[command]
async fn ping(server_url: String, access_code: String) -> Result<String, String> {
    let base = base_url(&server_url)?;
    if access_code.trim().is_empty() {
        return Err("请填写导航页面的访问码".to_string());
    }
    let res = http_client()?
        .post(format!("{}/api/agent/ping", base))
        .json(&serde_json::json!({ "agent_version": AGENT_VERSION, "access_code": access_code.trim() }))
        .send()
        .await
        .map_err(|e| format!("无法连接服务端：{}，请检查地址、端口和防火墙", e))?;
    if !res.status().is_success() {
        return Err(error_body(res).await);
    }
    let body: serde_json::Value = res.json().await.map_err(|e| format!("服务端响应解析失败：{}", e))?;
    Ok(body.get("version").and_then(|v| v.as_str()).unwrap_or("unknown").to_string())
}

#[command]
async fn latest_release(server_url: String) -> Result<ReleaseInfo, String> {
    let base = base_url(&server_url)?;
    let res = http_client()?
        .get(format!("{}/api/releases/latest", base))
        .send()
        .await
        .map_err(|e| format!("无法检查版本：{}", e))?;
    if !res.status().is_success() {
        return Err(error_body(res).await);
    }
    res.json().await.map_err(|e| format!("版本信息解析失败：{}", e))
}

#[command]
fn scan_browsers() -> Result<Vec<scanner::BrowserProfile>, String> {
    Ok(scanner::scan())
}

#[command]
async fn upload(server_url: String, access_code: String, mut payload: serde_json::Value) -> Result<UploadResult, String> {
    let base = base_url(&server_url)?;
    if let Some(obj) = payload.as_object_mut() {
        obj.insert("access_code".to_string(), serde_json::Value::String(access_code.trim().to_string()));
    }
    let res = http_client()?
        .post(format!("{}/api/agent/bookmarks", base))
        .json(&payload)
        .send()
        .await
        .map_err(|e| format!("上传失败：{}，请检查地址、端口和防火墙", e))?;
    if !res.status().is_success() {
        return Err(error_body(res).await);
    }
    let body: serde_json::Value = res.json().await.map_err(|e| format!("服务端响应解析失败：{}", e))?;
    Ok(UploadResult {
        received: body.get("received").and_then(|v| v.as_u64()).unwrap_or(0) as usize,
        duplicates: body.get("duplicates").and_then(|v| v.as_u64()).unwrap_or(0) as usize,
        ok: true,
    })
}

/// 采集端运行日志上报：与扩展共用 /api/agent/logs，字段保持一致。
/// 上报失败不影响主流程，由前端吞掉错误。
#[command]
async fn report_logs(server_url: String, access_code: String, logs: Vec<serde_json::Value>) -> Result<usize, String> {
    let base = base_url(&server_url)?;
    let body = serde_json::json!({
        "agent_type": "tauri",
        "agent_version": AGENT_VERSION,
        "hostname": hostname(),
        "access_code": access_code.trim(),
        "logs": logs,
    });
    let res = http_client()?
        .post(format!("{}/api/agent/logs", base))
        .json(&body)
        .send()
        .await
        .map_err(|e| format!("日志上报失败：{}", e))?;
    if !res.status().is_success() {
        return Err(error_body(res).await);
    }
    let out: serde_json::Value = res.json().await.map_err(|e| e.to_string())?;
    Ok(out.get("received").and_then(|v| v.as_u64()).unwrap_or(0) as usize)
}

#[command]
fn cache_result(app: AppHandle, payload: String) -> Result<(), String> {
    fs::write(cache_path(&app)?, payload).map_err(|e| e.to_string())
}

#[command]
fn load_cache(app: AppHandle) -> Result<Option<String>, String> {
    let path = cache_path(&app)?;
    if !path.exists() {
        return Ok(None);
    }
    Ok(Some(fs::read_to_string(path).map_err(|e| e.to_string())?))
}

#[command]
fn clear_cache(app: AppHandle) -> Result<(), String> {
    let path = cache_path(&app)?;
    if path.exists() {
        fs::remove_file(path).map_err(|e| e.to_string())?;
    }
    Ok(())
}

fn uploaded_path(app: &AppHandle) -> Result<PathBuf, String> {
    let dir = app.path().app_data_dir().map_err(|e| e.to_string())?;
    fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    Ok(dir.join("uploaded.json"))
}

/// 读取本机已上传的书签指纹，用于增量上传。
#[command]
fn load_uploaded(app: AppHandle) -> Result<Vec<String>, String> {
    let path = uploaded_path(&app)?;
    if !path.exists() {
        return Ok(Vec::new());
    }
    let text = fs::read_to_string(path).map_err(|e| e.to_string())?;
    serde_json::from_str::<Vec<String>>(&text).map_err(|e| e.to_string())
}

/// 写入已上传指纹（客户端侧维护，服务端不参与）。
#[command]
fn save_uploaded(app: AppHandle, keys: Vec<String>) -> Result<(), String> {
    let mut list = load_uploaded(app.clone())?;
    let mut seen: std::collections::HashSet<String> = list.iter().cloned().collect();
    for k in keys {
        if seen.insert(k.clone()) {
            list.push(k);
        }
    }
    let text = serde_json::to_string(&list).map_err(|e| e.to_string())?;
    fs::write(uploaded_path(&app)?, text).map_err(|e| e.to_string())
}

#[command]
fn clear_uploaded(app: AppHandle) -> Result<(), String> {
    let path = uploaded_path(&app)?;
    if path.exists() {
        fs::remove_file(path).map_err(|e| e.to_string())?;
    }
    Ok(())
}

/// 弹系统「另存为」对话框并写入文本文件。
/// 内容由前端生成（HTML / JSON 均与服务端导入器对齐），这里只负责落盘，
/// 避免在 Rust 里再维护一套转义与格式逻辑。
/// 用户取消时返回 None，前端据此静默处理。
#[command]
async fn save_text_file(app: AppHandle, default_name: String, content: String) -> Result<Option<String>, String> {
    use tauri_plugin_dialog::DialogExt;

    let name = default_name.trim().to_string();
    let name = if name.is_empty() { "scout-bookmarks.txt".to_string() } else { name };
    // 用扩展名决定过滤器，避免用户手改成无后缀文件
    let ext = name.rsplit('.').next().map(|s| s.to_ascii_lowercase()).unwrap_or_default();
    let (label, filters): (&str, Vec<&str>) = match ext.as_str() {
        "html" | "htm" => ("网页书签文件", vec!["html"]),
        "json" => ("JSON 备份文件", vec!["json"]),
        _ => ("文本文件", vec!["txt"]),
    };

    let (tx, rx) = std::sync::mpsc::channel::<Option<tauri_plugin_dialog::FilePath>>();
    app.dialog()
        .file()
        .set_file_name(&name)
        .add_filter(label, &filters)
        .save_file(move |picked| {
            let _ = tx.send(picked);
        });

    // 回调在主线程事件循环里触发，这里阻塞的是命令所在的异步线程，不会死锁。
    let picked = rx
        .recv_timeout(Duration::from_secs(600))
        .map_err(|_| "保存对话框已超时，请重试".to_string())?;
    let Some(fp) = picked else { return Ok(None) };
    let path = fp.into_path().map_err(|e| format!("无法解析保存路径：{}", e))?;
    fs::write(&path, content.as_bytes()).map_err(|e| format!("写入文件失败：{}", e))?;
    Ok(Some(path.to_string_lossy().to_string()))
}


fn show_main(app: &AppHandle) {
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.unminimize();
        let _ = w.show();
        let _ = w.set_focus();
    }
}

/// 托盘：关闭窗口只是隐藏到右下角，右键图标可打开面板 / 立即同步 / 退出。
fn setup_tray(app: &AppHandle) -> tauri::Result<()> {
    let open = MenuItem::with_id(app, "open", "打开面板", true, None::<&str>)?;
    let sync = MenuItem::with_id(app, "sync", "立即同步", true, None::<&str>)?;
    let quit = MenuItem::with_id(app, "quit", "退出", true, None::<&str>)?;
    let menu = Menu::with_items(app, &[&open, &sync, &quit])?;

    let mut builder = TrayIconBuilder::with_id("main")
        .tooltip("斥候 · 书签回传")
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, event| match event.id.as_ref() {
            "open" => show_main(app),
            "sync" => {
                show_main(app);
                // 前端负责真正扫描与上传，这里只负责唤起并通知。
                let _ = app.emit("tray-sync", ());
            }
            "quit" => app.exit(0),
            _ => {}
        })
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. } = event {
                show_main(tray.app_handle());
            }
        });

    if let Some(icon) = app.default_window_icon() {
        builder = builder.icon(icon.clone());
    }
    builder.build(app)?;
    Ok(())
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            if let Err(e) = setup_tray(app.handle()) {
                eprintln!("托盘初始化失败: {e}");
            }
            Ok(())
        })
        .on_window_event(|window, event| {
            if let WindowEvent::CloseRequested { api, .. } = event {
                // 点右上角叉号时缩到托盘，保留后台定时同步。
                api.prevent_close();
                let _ = window.hide();
            }
        })
        .invoke_handler(tauri::generate_handler![
            get_config, save_config, hostname, ping, latest_release, scan_browsers,
            upload, report_logs, cache_result, load_cache, clear_cache,
            load_uploaded, save_uploaded, clear_uploaded, save_text_file
        ])
        .run(tauri::generate_context!())
        .expect("斥候启动失败");
}
