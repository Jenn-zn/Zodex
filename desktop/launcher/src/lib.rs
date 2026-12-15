//! Codex Switch 桌面端启动器纯逻辑
//!
//! 职责边界：配置解析（环境变量优先）、端口选择、随机令牌生成、后端就绪探测。
//! 所有业务逻辑（TOML 改写 / 加密存储 / 聚合路由 / 备份）都在 Go 后端（sidecar），
//! 本 crate 只做"拉起后端并让前端连得上"这一件事。
//! 零硬编码：任何端口 / 目录都可用 BASESWITCH_* 环境变量覆盖。

use std::env;
use std::io::{Read, Write};
use std::net::{Ipv4Addr, Ipv6Addr, TcpListener, TcpStream};
use std::time::{Duration, Instant};

pub const DEFAULT_API_PORT: u16 = 8420;
pub const DEFAULT_ROUTER_PORT: u16 = 8421;
/// 默认端口被占用时向后扫描的范围
pub const PORT_SCAN_RANGE: u16 = 50;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct LaunchConfig {
    /// REST API 端口（前端连接用）
    pub api_port: u16,
    /// 聚合端点端口（Codex 指向用）
    pub router_port: u16,
    /// Codex 配置目录（含 config.toml / auth.json）
    pub codex_home: String,
    /// 应用数据目录（providers / 日志 / 备份 / master.key）
    pub data_dir: String,
    /// 本次启动的随机访问令牌（前端 → 后端 API 鉴权）
    pub token: String,
}

impl LaunchConfig {
    pub fn api_base(&self) -> String {
        format!("http://127.0.0.1:{}/api", self.api_port)
    }
    pub fn router_endpoint(&self) -> String {
        format!("http://127.0.0.1:{}/v1", self.router_port)
    }
}

fn parse_port(get: &impl Fn(&str) -> Option<String>, key: &str, preferred: u16) -> u16 {
    if let Some(v) = get(key) {
        if let Ok(p) = v.parse::<u16>() {
            return p; // 显式指定：不扫描，占用就由后端报错暴露
        }
    }
    pick_free_port(preferred)
}

fn home_dir(get: &impl Fn(&str) -> Option<String>) -> String {
    get("USERPROFILE")
        .or_else(|| get("HOME"))
        .unwrap_or_else(|| ".".into())
}

/// 数据目录按平台约定（os 显式传入以便单测覆盖各平台分支）：
///   Windows → %APPDATA%\baseswitch
///   macOS   → ~/Library/Application Support/baseswitch
///   Linux   → $XDG_DATA_HOME/baseswitch，缺省 ~/.local/share/baseswitch
fn default_data_dir_for(os: &str, get: &impl Fn(&str) -> Option<String>) -> String {
    if let Some(appdata) = get("APPDATA") {
        return format!(r"{appdata}\baseswitch");
    }
    if os == "macos" {
        return format!("{}/Library/Application Support/baseswitch", home_dir(get));
    }
    if let Some(xdg) = get("XDG_DATA_HOME") {
        return format!("{xdg}/baseswitch");
    }
    format!("{}/.local/share/baseswitch", home_dir(get))
}

fn default_data_dir(get: &impl Fn(&str) -> Option<String>) -> String {
    default_data_dir_for(env::consts::OS, get)
}

/// 按目标平台拼路径（os 显式传入以便单测覆盖；Windows 用 \，其余用 /）
fn join_leaf(os: &str, home: &str, leaf: &str) -> String {
    let sep = if os == "windows" { '\\' } else { '/' };
    format!("{home}{sep}{leaf}")
}

/// 从注入的环境变量读取函数解析配置（测试可注入假环境）
pub fn resolve_config_from(get: impl Fn(&str) -> Option<String>) -> LaunchConfig {
    let api_port = parse_port(&get, "BASESWITCH_PORT", DEFAULT_API_PORT);
    let router_port = parse_port(&get, "BASESWITCH_ROUTER_PORT", DEFAULT_ROUTER_PORT);
    // 自动扫描可能让两个端口撞车：例如 Docker 已占用 8420/8421 时，
    // api 从 8420 扫到 8422，router 从 8421 也扫到 8422，后端两个监听互踩直接退出。
    // 撞车且路由端口非显式指定时，顺延到下一个空闲端口；
    // 用户显式指定相同端口则尊重其输入，由后端报错暴露。
    let router_port = if router_port == api_port && get("BASESWITCH_ROUTER_PORT").is_none() {
        pick_free_port(router_port.saturating_add(1))
    } else {
        router_port
    };
    LaunchConfig {
        api_port,
        router_port,
        // 分隔符按平台：直接 format!(r"{}\.codex") 会在 macOS 上拼出 /Users/t\.codex
        codex_home: env_or(&get, "BASESWITCH_CODEX_HOME", || {
            join_leaf(env::consts::OS, &home_dir(&get), ".codex")
        }),
        data_dir: env_or(&get, "BASESWITCH_DATA_DIR", || default_data_dir(&get)),
        token: env_or(&get, "BASESWITCH_TOKEN", gen_token),
    }
}

/// 从真实进程环境解析配置
pub fn resolve_config() -> LaunchConfig {
    resolve_config_from(|k| env::var(k).ok().filter(|v| !v.is_empty()))
}

fn env_or(
    get: &impl Fn(&str) -> Option<String>,
    key: &str,
    def: impl FnOnce() -> String,
) -> String {
    get(key).unwrap_or_else(def)
}

/// 端口是否空闲
/// 判定 = 没有服务在应答 且 后端同款监听能绑定成功。
/// 不能只做 bind 探测：com.docker.backend 以 SO_REUSEADDR 占用端口时，
/// Windows 允许 IPv4 二次 bind 成功（行为未定义），
/// 而后端 Go 的双栈监听（[::]:port）仍会 bind 失败直接退出——
/// 因此先 connect 探测存量服务，再按 Go 的监听方式试绑定。
pub fn port_free(port: u16) -> bool {
    let timeout = Duration::from_millis(150);
    // 1) 有服务应答即占用（覆盖 Docker Desktop / WSL2 转发场景）
    for host in [
        std::net::IpAddr::V4(Ipv4Addr::LOCALHOST),
        std::net::IpAddr::V6(Ipv6Addr::LOCALHOST),
    ] {
        if TcpStream::connect_timeout(&std::net::SocketAddr::from((host, port)), timeout).is_ok() {
            return false;
        }
    }
    // 2) 与后端 Go ListenAndServe(":port") 相同的双栈通配绑定试占
    TcpListener::bind((Ipv6Addr::UNSPECIFIED, port)).is_ok()
        && TcpListener::bind((Ipv4Addr::UNSPECIFIED, port)).is_ok()
}

/// 从偏好端口起向后扫描第一个空闲端口
pub fn pick_free_port(preferred: u16) -> u16 {
    (preferred..preferred.saturating_add(PORT_SCAN_RANGE))
        .find(|&p| port_free(p))
        .unwrap_or(preferred)
}

/// 生成随机访问令牌：bst-<32 hex>（128 位熵）
pub fn gen_token() -> String {
    let mut b = [0u8; 16];
    getrandom::getrandom(&mut b).expect("系统随机源不可用");
    let hex: String = b.iter().map(|x| format!("{x:02x}")).collect();
    format!("bst-{hex}")
}

/// 轮询等待后端就绪（GET /api/status 带令牌，期望 200）
pub fn probe_ready(api_port: u16, token: &str, timeout: Duration) -> bool {
    let deadline = Instant::now() + timeout;
    while Instant::now() < deadline {
        if http_status_ok(api_port, token) {
            return true;
        }
        std::thread::sleep(Duration::from_millis(120));
    }
    false
}

fn http_status_ok(port: u16, token: &str) -> bool {
    // connect 也要限时：Windows 下连接被拒可能阻塞秒级
    let addr = std::net::SocketAddr::from((Ipv4Addr::LOCALHOST, port));
    let Ok(mut s) = TcpStream::connect_timeout(&addr, Duration::from_millis(200)) else {
        return false;
    };
    let _ = s.set_read_timeout(Some(Duration::from_millis(600)));
    let _ = s.set_write_timeout(Some(Duration::from_millis(600)));
    let req = format!(
        "GET /api/status HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\nAuthorization: Bearer {token}\r\nConnection: close\r\n\r\n"
    );
    if s.write_all(req.as_bytes()).is_err() {
        return false;
    }
    let mut buf = [0u8; 128];
    match s.read(&mut buf) {
        Ok(n) => String::from_utf8_lossy(&buf[..n]).starts_with("HTTP/1.1 200"),
        Err(_) => false,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::collections::HashMap;

    fn fake_env(pairs: &[(&str, &str)]) -> impl Fn(&str) -> Option<String> {
        let map: HashMap<String, String> = pairs
            .iter()
            .map(|(k, v)| (k.to_string(), v.to_string()))
            .collect();
        move |k| map.get(k).cloned()
    }

    #[test]
    fn defaults_apply_when_env_empty() {
        let cfg = resolve_config_from(fake_env(&[("USERPROFILE", r"C:\Users\t")]));
        assert_eq!(cfg.codex_home, r"C:\Users\t\.codex");
        assert!(cfg.data_dir.contains("baseswitch"));
        assert!(cfg.token.starts_with("bst-"));
        assert_eq!(cfg.api_base(), format!("http://127.0.0.1:{}/api", cfg.api_port));
        assert_eq!(cfg.router_endpoint(), format!("http://127.0.0.1:{}/v1", cfg.router_port));
    }

    #[test]
    fn env_overrides_win() {
        let cfg = resolve_config_from(fake_env(&[
            ("BASESWITCH_PORT", "9999"),
            ("BASESWITCH_ROUTER_PORT", "9998"),
            ("BASESWITCH_CODEX_HOME", r"D:\x\.codex"),
            ("BASESWITCH_DATA_DIR", r"D:\x\data"),
            ("BASESWITCH_TOKEN", "fixed-token"),
        ]));
        assert_eq!(cfg.api_port, 9999);
        assert_eq!(cfg.router_port, 9998);
        assert_eq!(cfg.codex_home, r"D:\x\.codex");
        assert_eq!(cfg.data_dir, r"D:\x\data");
        assert_eq!(cfg.token, "fixed-token");
    }

    #[test]
    fn appdata_preferred_for_data_dir() {
        let cfg = resolve_config_from(fake_env(&[
            ("APPDATA", r"C:\Users\t\AppData\Roaming"),
            ("USERPROFILE", r"C:\Users\t"),
        ]));
        assert_eq!(cfg.data_dir, r"C:\Users\t\AppData\Roaming\baseswitch");
    }

    #[test]
    fn macos_data_dir_uses_application_support() {
        // macOS 上没有 APPDATA/XDG，数据目录必须落在 ~/Library/Application Support
        let dir = default_data_dir_for("macos", &fake_env(&[("HOME", "/Users/t")]));
        assert_eq!(dir, "/Users/t/Library/Application Support/baseswitch");
        // Linux 仍走 XDG / .local/share
        let dir = default_data_dir_for("linux", &fake_env(&[("HOME", "/home/t")]));
        assert_eq!(dir, "/home/t/.local/share/baseswitch");
        let dir = default_data_dir_for(
            "linux",
            &fake_env(&[("HOME", "/home/t"), ("XDG_DATA_HOME", "/xdg")]),
        );
        assert_eq!(dir, "/xdg/baseswitch");
        // codex_home 拼接：macOS 用正斜杠，Windows 用反斜杠（任何机器上都能验两种行为）
        assert_eq!(join_leaf("macos", "/Users/t", ".codex"), "/Users/t/.codex");
        assert_eq!(join_leaf("windows", r"C:\Users\t", ".codex"), r"C:\Users\t\.codex");
        let cfg = resolve_config_from(fake_env(&[("HOME", "/Users/t")]));
        assert!(cfg.codex_home.ends_with(".codex"));
    }

    #[test]
    fn token_is_random_and_shaped() {
        let a = gen_token();
        let b = gen_token();
        assert_ne!(a, b, "两次令牌不应相同");
        assert_eq!(a.len(), 4 + 32);
        assert!(a[4..].chars().all(|c| c.is_ascii_hexdigit()));
    }

    #[test]
    fn api_and_router_ports_never_collide() {
        // 无论本机 8420/8421 是否被占用（Docker 在跑时双双被占），
        // 自动扫描出的 api 与 router 端口都不得相同——否则后端双监听互踩退出
        let cfg = resolve_config_from(fake_env(&[("USERPROFILE", r"C:\Users\t")]));
        assert_ne!(
            cfg.api_port, cfg.router_port,
            "api({}) 与 router({}) 端口撞车",
            cfg.api_port, cfg.router_port
        );
        // 显式指定时尊重用户输入（即使相同也原样传递，由后端报错）
        let explicit = resolve_config_from(fake_env(&[
            ("BASESWITCH_PORT", "9999"),
            ("BASESWITCH_ROUTER_PORT", "9999"),
        ]));
        assert_eq!(explicit.api_port, 9999);
        assert_eq!(explicit.router_port, 9999);
    }

    #[test]
    fn occupied_port_is_not_free_and_scanner_skips_it() {
        let holder = TcpListener::bind((Ipv4Addr::LOCALHOST, 0)).unwrap();
        let port = holder.local_addr().unwrap().port();
        assert!(!port_free(port));
        assert_ne!(pick_free_port(port), port, "应跳过被占用端口");
        // 通配绑定占用也必须被识别（connect 探测覆盖，
        // 防止 Docker/WSL2 转发场景下 bind 探测误判空闲）
        let wild = TcpListener::bind((Ipv4Addr::UNSPECIFIED, 0)).unwrap();
        let wport = wild.local_addr().unwrap().port();
        assert!(!port_free(wport), "0.0.0.0 占用应判为不空闲");
    }

    #[test]
    fn probe_ready_against_stub_server() {
        // 起一个桩后端：校验 Authorization 后回 200
        let listener = TcpListener::bind((Ipv4Addr::LOCALHOST, 0)).unwrap();
        let port = listener.local_addr().unwrap().port();
        std::thread::spawn(move || {
            while let Ok((mut s, _)) = listener.accept() {
                let mut buf = [0u8; 2048];
                let n = s.read(&mut buf).unwrap_or(0);
                let text = String::from_utf8_lossy(&buf[..n]);
                let resp = if text.contains("Authorization: Bearer good-token") {
                    "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}"
                } else {
                    "HTTP/1.1 401 Unauthorized\r\nContent-Length: 0\r\n\r\n"
                };
                let _ = s.write_all(resp.as_bytes());
            }
        });
        assert!(probe_ready(port, "good-token", Duration::from_secs(2)));
        assert!(!probe_ready(port, "bad-token", Duration::from_millis(500)));
    }

    #[test]
    fn probe_ready_times_out_when_nothing_listens() {
        // 找一个空闲端口直接探测，应快速超时返回 false
        let free = pick_free_port(18320);
        let t0 = Instant::now();
        assert!(!probe_ready(free, "t", Duration::from_millis(300)));
        assert!(t0.elapsed() < Duration::from_secs(2));
    }
}
