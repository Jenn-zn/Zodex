// IPC 命令：前端首屏调用 get_bootstrap 获取内嵌后端的连接信息。
// 业务命令（供应商 CRUD / 应用路由 / 备份等）不再走 IPC——
// 前端拿到 apiBase + token 后直接走 HTTP，与 Docker 部署共用同一条链路。

use launcher::LaunchConfig;
use serde_json::{json, Value};
use std::sync::Mutex;
use std::time::Duration;
use tauri::{AppHandle, Manager, State};
use tauri_plugin_shell::process::CommandChild;

pub struct AppState {
    pub cfg: LaunchConfig,
    pub child: Mutex<Option<CommandChild>>,
}

/// 等待内嵌后端就绪（最长 12 秒），返回 { apiBase, token, routerEndpoint, ... }
#[tauri::command]
pub fn get_bootstrap(state: State<AppState>) -> Result<Value, String> {
    let cfg = &state.cfg;
    if !launcher::probe_ready(cfg.api_port, &cfg.token, Duration::from_secs(12)) {
        return Err(format!(
            "内嵌后端启动超时（端口 {}）。请查看数据目录下的 backend.log：{}",
            cfg.api_port, cfg.data_dir
        ));
    }
    // 探测带本次启动的随机令牌，foreign 进程占用端口不会误报为就绪
    Ok(json!({
        "apiBase": cfg.api_base(),
        "routerEndpoint": cfg.router_endpoint(),
        "token": cfg.token,
        "codexHome": cfg.codex_home,
        "dataDir": cfg.data_dir,
    }))
}

// ---------- 悬浮窗控制（小圆球） ----------

/// 隐藏悬浮窗。找回途径：系统托盘菜单「显示悬浮窗」或主界面悬浮窗按钮。
#[tauri::command]
pub fn float_hide(app: AppHandle) -> Result<(), String> {
    let float = app.get_webview_window("float").ok_or("悬浮窗不存在")?;
    float.hide().map_err(|e| e.to_string())
}

/// 从主界面唤出悬浮窗
#[tauri::command]
pub fn float_show(app: AppHandle) -> Result<(), String> {
    let win = app.get_webview_window("float").ok_or("悬浮窗不存在")?;
    win.show().map_err(|e| e.to_string())?;
    win.set_focus().map_err(|e| e.to_string())
}

/// 唤出主界面（悬浮窗按钮触发）
#[tauri::command]
pub fn focus_main(app: AppHandle) -> Result<(), String> {
    if let Some(win) = app.get_webview_window("main") {
        win.show().map_err(|e| e.to_string())?;
        win.unminimize().map_err(|e| e.to_string())?;
        win.set_focus().map_err(|e| e.to_string())?;
    }
    Ok(())
}

/// 悬浮窗右键菜单：总览 / 参数调优 / 设置 / 隐藏浮球 / 退出程序
#[tauri::command]
pub fn float_context_menu(app: AppHandle) -> Result<(), String> {
    use tauri::menu::{MenuBuilder, MenuItemBuilder};
    let win = app.get_webview_window("float").ok_or("悬浮窗不存在")?;
    let overview = MenuItemBuilder::with_id("nav_overview", "总览").build(&app).map_err(|e| e.to_string())?;
    let tuning = MenuItemBuilder::with_id("nav_tuning", "参数调优").build(&app).map_err(|e| e.to_string())?;
    let settings = MenuItemBuilder::with_id("nav_settings", "设置").build(&app).map_err(|e| e.to_string())?;
    let hide = MenuItemBuilder::with_id("hide_float", "隐藏浮球（托盘菜单可唤回）").build(&app).map_err(|e| e.to_string())?;
    let quit = MenuItemBuilder::with_id("quit_app", "退出程序").build(&app).map_err(|e| e.to_string())?;
    let menu = MenuBuilder::new(&app)
        .items(&[&overview, &tuning, &settings, &hide, &quit])
        .build()
        .map_err(|e| e.to_string())?;
    win.popup_menu(&menu).map_err(|e| e.to_string())
}

/// 悬浮窗拖拽：前端 mousedown 时调用，交给系统做窗口拖动
///（data-tauri-drag-region 在透明窗 + React 场景下不可靠，改手动触发）
#[tauri::command]
pub fn float_start_drag(app: AppHandle) -> Result<(), String> {
    app.get_webview_window("float")
        .ok_or("悬浮窗不存在")?
        .start_dragging()
        .map_err(|e| e.to_string())
}
