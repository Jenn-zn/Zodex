#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

// Zodex 桌面端入口（Tauri）
//
// 架构：内嵌 Go 后端 sidecar。
//   - 桌面壳启动时拉起打包在应用内的 baseswitch 后端进程（binaries/baseswitch-*）
//   - 前端在 webview 里通过 HTTP + 本次启动随机令牌访问它（见 get_bootstrap 命令）
//   - 业务逻辑全在 Go 后端（39 个单测覆盖），Rust 侧只管生命周期与连接下发
// 零硬编码：端口 / 数据目录 / Codex 目录均可被 BASESWITCH_* 环境变量覆盖（launcher crate）

mod commands;

use commands::AppState;
use launcher::LaunchConfig;
use std::sync::Mutex;
use tauri::menu::{MenuBuilder, MenuItemBuilder};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{Manager, RunEvent};
use tauri_plugin_shell::process::{CommandChild, CommandEvent};
type CommandReceiver = tauri::async_runtime::Receiver<CommandEvent>;
use tauri_plugin_shell::ShellExt;

/// 把悬浮窗缩成 48x48 正圆球窗口。
/// Windows 创建窗口时强制最小宽度约 135px（球窗会被拉成椭圆），
/// 但运行期 SetWindowPos 不受此限（已实测验证）；延迟到 WebView 初始化完成后执行。
#[cfg(windows)]
fn shrink_float_window(win: &tauri::WebviewWindow) {
    use windows::Win32::Foundation::HWND;
    use windows::Win32::UI::WindowsAndMessaging::{SetWindowPos, SWP_NOMOVE, SWP_NOZORDER};
    if let Ok(hwnd) = win.hwnd() {
        // 按当前 DPI 把 48 逻辑像素换算成物理像素
        let scale = win.scale_factor().unwrap_or(1.0);
        let d = (48.0 * scale).round().max(24.0) as i32;
        unsafe {
            let _ = SetWindowPos(HWND(hwnd.0 as *mut _), None, 0, 0, d, d, SWP_NOMOVE | SWP_NOZORDER);
        }
    }
}

#[cfg(not(windows))]
fn shrink_float_window(_win: &tauri::WebviewWindow) {}

/// 系统托盘（搜狗输入法式）：左键回主界面，右键菜单 主界面/悬浮窗/退出
fn setup_tray(app: &tauri::App) -> Result<(), Box<dyn std::error::Error>> {
    let show_main = MenuItemBuilder::with_id("show_main", "打开主界面").build(app)?;
    let show_float = MenuItemBuilder::with_id("show_float", "显示悬浮窗").build(app)?;
    let quit = MenuItemBuilder::with_id("quit", "退出 Zodex").build(app)?;
    let menu = MenuBuilder::new(app).items(&[&show_main, &show_float, &quit]).build()?;

    let tray = TrayIconBuilder::with_id("main-tray")
        .icon(app.default_window_icon().expect("应用图标缺失").clone())
        .tooltip("Zodex · Codex 多基模")
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, ev| match ev.id().as_ref() {
            "show_main" => {
                if let Some(w) = app.get_webview_window("main") {
                    let _ = w.show();
                    let _ = w.unminimize();
                    let _ = w.set_focus();
                }
            }
            "show_float" => {
                if let Some(w) = app.get_webview_window("float") {
                    let _ = w.show();
                }
            }
            "quit" => app.exit(0),
            _ => {}
        })
        .on_tray_icon_event(|tray, ev| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = ev
            {
                let app = tray.app_handle();
                if let Some(w) = app.get_webview_window("main") {
                    let _ = w.show();
                    let _ = w.unminimize();
                    let _ = w.set_focus();
                }
            }
        })
        .build(app)?;
    // 关键：TrayIcon 被 drop 会立即从托盘移除，必须交给 app 托管保持存活
    app.manage(tray);
    Ok(())
}

/// 拉起内嵌后端进程，返回（事件流, 子进程句柄）
fn spawn_backend(
    app: &tauri::App,
    cfg: &LaunchConfig,
) -> Result<(CommandReceiver, CommandChild), String> {
    std::fs::create_dir_all(&cfg.data_dir).map_err(|e| format!("创建数据目录失败: {e}"))?;

    app.shell()
        .sidecar("baseswitch")
        .map_err(|e| format!("找不到内嵌后端程序（binaries/baseswitch）: {e}"))?
        .env("BASESWITCH_PORT", cfg.api_port.to_string())
        .env("BASESWITCH_ROUTER_PORT", cfg.router_port.to_string())
        .env("BASESWITCH_DATA_DIR", &cfg.data_dir)
        .env("BASESWITCH_CODEX_HOME", &cfg.codex_home)
        .env("BASESWITCH_TOKEN", &cfg.token)
        .spawn()
        .map_err(|e| format!("启动内嵌后端失败: {e}"))
}

/// 把后端 stdout/stderr 落一份到数据目录，方便排查
fn drain_backend_logs(mut rx: CommandReceiver, log_path: std::path::PathBuf) {
    use std::io::Write;
    tauri::async_runtime::spawn(async move {
        let mut file = std::fs::OpenOptions::new()
            .create(true)
            .append(true)
            .open(log_path)
            .ok();
        while let Some(ev) = rx.recv().await {
            let line = match ev {
                CommandEvent::Stdout(bytes) => String::from_utf8_lossy(&bytes).into_owned(),
                CommandEvent::Stderr(bytes) => String::from_utf8_lossy(&bytes).into_owned(),
                CommandEvent::Terminated(status) => {
                    format!("[sidecar] 后端进程退出，code={:?}\n", status.code)
                }
                _ => continue,
            };
            if let Some(f) = file.as_mut() {
                let _ = f.write_all(line.as_bytes());
            }
        }
    });
}

fn main() {
    let cfg = launcher::resolve_config();

    tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        // 浮球右键菜单事件（托盘菜单走 setup_tray 里自己的 handler）
        .on_menu_event(|app, ev| match ev.id().as_ref() {
            "nav_overview" | "nav_tuning" | "nav_settings" => {
                let path = match ev.id().as_ref() {
                    "nav_tuning" => "/tuning",
                    "nav_settings" => "/settings",
                    _ => "/",
                };
                if let Some(w) = app.get_webview_window("main") {
                    let _ = w.show();
                    let _ = w.unminimize();
                    let _ = w.set_focus();
                    let _ = tauri::Emitter::emit(&w, "navigate", path);
                }
            }
            "hide_float" => {
                if let Some(w) = app.get_webview_window("float") {
                    let _ = w.hide();
                }
            }
            "quit_app" => app.exit(0),
            _ => {}
        })
        .invoke_handler(tauri::generate_handler![
            commands::get_bootstrap,
            commands::float_hide,
            commands::float_show,
            commands::focus_main,
            commands::float_start_drag,
            commands::float_context_menu,
        ])
        .setup(move |app| {
            let (rx, child) = spawn_backend(app, &cfg).map_err(std::io::Error::other)?;
            drain_backend_logs(rx, std::path::Path::new(&cfg.data_dir).join("backend.log"));
            app.manage(AppState {
                cfg,
                child: Mutex::new(Some(child)),
            });
            setup_tray(app)?;
            // 悬浮窗初始隐藏：先立即缩成 48x48，再显示，避免 Windows 创建窗口时强制最小宽度造成椭圆闪现。
            if let Some(float_win) = app.get_webview_window("float") {
                shrink_float_window(&float_win);
                let _ = float_win.show();
                // 个别 WebView 初始化后还会同步一次尺寸，再校正一次（窗口始终可见且保持正圆）。
                let fw = float_win.clone();
                std::thread::spawn(move || {
                    std::thread::sleep(std::time::Duration::from_millis(1500));
                    shrink_float_window(&fw);
                });
            }
            // 主窗口关闭 = 最小化到托盘（软件继续在后台跑，悬浮窗/托盘可用；
            // 真正退出走托盘菜单或悬浮窗 ✕）
            if let Some(main_win) = app.get_webview_window("main") {
                let w = main_win.clone();
                main_win.on_window_event(move |ev| {
                    if let tauri::WindowEvent::CloseRequested { api, .. } = ev {
                        api.prevent_close();
                        let _ = w.hide();
                    }
                });
            }
            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("error while running Zodex desktop")
        .run(|app, event| {
            // 退出时杀掉后端子进程，不留孤儿
            if matches!(event, RunEvent::ExitRequested { .. } | RunEvent::Exit) {
                let state = app.state::<AppState>();
                let mut guard = state.child.lock().unwrap();
                if let Some(child) = guard.take() {
                    let _ = child.kill();
                }
            }
        });
}
