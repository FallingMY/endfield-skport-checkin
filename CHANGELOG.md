# Changelog

All notable changes to **Endfield SKPORT Check-In** are documented in this file.

## [v0.1.4] - 2026-12-01

### 中文更新说明
- **更新应用图标**：替换全新的高分辨率正式应用图标（同步覆盖 macOS `.app` / `.icns`、Windows `.exe` 图标、「关于」页与仓库 README 图标）。

### English Release Notes
- **Updated app icon**: Replaced the application icon across macOS `.app`/`.icns`, Windows `.exe`, the in-app About page, and README documentation.

---

## [v0.1.3] - 2026-12-01

### 中文更新说明
- **修复系统代理未实际生效的问题**：修复 `skport.NewClient()` 覆盖默认 `HTTPClient` 导致请求落入 `proxy=custom`、绕过 Windows / macOS 系统代理自动感知的回归缺陷。
- **新增网络代理配置与一键自动识别端口**：设置页新增「网络代理」三段切换（跟随系统 / 手动 / 直连）；切到「手动」后可自定义 HTTP / HTTPS / SOCKS5 代理地址，或点击「自动识别」并发探测系统代理与常见本地代理端口（Clash / Mihomo、v2rayN、Surge、Shadowsocks 等），通过真实 HTTP CONNECT / SOCKS5 握手验证后自动填入并持久化。
- **对齐 `endfield-ui` 表单与动效规范**：手动地址行与校验反馈采用 `0fr ↔ 1fr` 平滑展开收起、标准点阵浅灰按钮与旋转小方块加载态、输入框非法地址红底线 + 菱形错误图标及就近状态反馈。

### English Release Notes
- **Fix system proxy bypass (`proxy=custom`)**: Fixed `skport.NewClient()` instantiating a default `http.Client` that bypassed `defaultSystemProxyClient` and OS system proxy resolution on Windows & macOS.
- **Add Network Proxy settings & one-click local port auto-detection**: Added a 3-way **Network Proxy** selector (`System / Manual / Direct`) in Settings. Manual mode supports custom `http` / `https` / `socks5` proxy URLs and an **Auto-Detect** action that probes OS/env proxies and common local proxy ports in parallel using real HTTP CONNECT / SOCKS5 protocol handshakes before auto-filling and saving.
- **Refined proxy UI per `endfield-ui` specs**: Added smooth `0fr ↔ 1fr` collapse transitions, aligned height `light` button with square spinner loading indicator, invalid input red underline + diamond error icon, and inline field feedback.

---

## [v0.1.2] - 2026-12-01

### 中文更新说明
- **新增 Windows / macOS 系统代理自动感知**：支持自动读取 Windows 注册表系统代理（`Internet Settings` 中的 `ProxyEnable` / `ProxyServer` / `ProxyOverride`）与 macOS 系统代理（`scutil --proxy`），关闭 TUN 仅开系统代理时也能正常访问 SKPORT 接口；同时开机自启重试增至 6 次，实时重读系统代理以兼容代理软件延迟启动。
- **修复 Windows GUI 日志丢失**：修复 Windows 无控制台模式下 `os.Stderr` 无效句柄导致 `io.MultiWriter` 中断、日志文件未写入的问题，并在全部窗口退出路径补齐日志刷盘。
- **优化诊断日志与 404 报错提示**：每条请求日志新增 `proxy=` 字段显示实际代理或直连状态；遇到 SKPORT 返回 HTML 404（常见于未走代理直连触发地区限制）时，界面展示清晰易读的中文/英文提示，不再直接平铺原始 HTML。

### English Release Notes
- **Automatic OS system proxy detection (Windows & macOS)**: Reads live Windows Registry system proxy (`ProxyEnable`, `ProxyServer`, `ProxyOverride`) and macOS `scutil --proxy` settings (with env var precedence), so check-in works reliably under standard System Proxy mode as well as TUN mode. Autostart retry window increased to 6 attempts to survive delayed proxy startup on boot.
- **Fix missing logs on Windows GUI builds**: Replaced `io.MultiWriter(os.Stderr, file)` with a fault-tolerant writer that writes to the log file first and ignores invalid `stderr` handles under `-H windowsgui`, plus explicit log flush on all window close paths.
- **Improved diagnostics & HTML 404 error formatting**: Added `proxy=<url|direct>` to SKPORT HTTP logs and replaced raw HTML 404 dumps in the UI alert with a clear geo-block / proxy hint.

---

## [v0.1.1] - 2026-11-30

### 中文更新说明
- **修复 Windows 透明弹窗外框与阴影**：移除 Windows 11 下左下角签到卡片外围的透明圆角边框与系统阴影，同时保持不出现在任务栏与 Alt+Tab 中。
- **设置页偏好项改动即保存**：界面语言、自动签到倒计时、已签到提示方式与开机自启开关均改为改动即刻自动保存；原全局保存按钮收窄为「保存并校验凭据」并折叠进「手动填写凭据（高级 / 兜底）」区域。
- **「日志」页升级为「关于」页**：展示应用图标、当前版本、MIT 协议、GitHub 仓库 / 版本 / Issues 快捷链接与非官方免责声明；将诊断日志改为默认折叠，并移除冗余的图标缓存路径文本。
- **修复面板动画重播**：修复在面板内触发左下角卡片签到后，卡片 3 秒关闭时面板完成横幅动画二次重播的问题。

### English Release Notes
- **Fix Windows transparent toast border & shadow**: Removed the Windows 11 DWM rounded outer border and drop shadow around the bottom-left transparent check-in card while keeping it hidden from the taskbar and Alt+Tab.
- **Instant auto-save in Settings**: Language, auto check-in countdown delay, already-signed notification mode, and launch-at-login now save immediately on change. The save button has been scoped to **Save & Verify Credentials** inside the collapsible manual credentials section.
- **Replaced Logs tab with About page**: Added a clean About card with app icon, version badge, license, GitHub links (Repo / Releases / Issues), and disclaimer. Diagnostic logs are now collapsible beneath the card, and the icon cache path line has been removed.
- **Fix duplicate completion animation**: Prevented the management panel from replaying the completion banner animation when the summoned bottom-left check-in card auto-closes.

---

## [v0.1.0] - 2026-11-30

- 首个跨平台版本（macOS Apple Silicon / Intel & Windows x64）。
- 零后台驻留架构、免 F12 内置官方页面登录与自动角色发现、OS Keychain / Windows Credential Manager + AES-256-GCM 本地加密、左下角工业风签到卡片、5 分钟状态缓存以及简中/英文/跟随系统多语言支持。
