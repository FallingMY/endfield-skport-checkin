# Changelog

All notable changes to **Endfield SKPORT Check-In** are documented in this file.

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
