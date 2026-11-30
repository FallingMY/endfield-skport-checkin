<p align="center">
  <img src="resources/icon.png" width="112" height="112" alt="Endfield SKPORT Check-In Icon" />
</p>

<h1 align="center">Endfield SKPORT Check-In</h1>

<p align="center">
  面向《明日方舟：终末地》（Arknights: Endfield）SKPORT 国际服每日签到的超轻量跨平台桌面工具（macOS / Windows）
</p>

<p align="center">
  <strong>简体中文</strong> · <a href="./README.en.md">English</a>
</p>

---

## 核心特性

- **用完即退，零后台驻留**：不常驻系统托盘、不跑后台守护进程。开机自启仅在系统登录时触发一次，完成后自动退出；手动打开管理面板，关闭窗口即彻底结束进程。
- **零 F12 一键官方登录**：内置隔离持久化会话窗口（`skport-auth`），直接登录官方 SKPORT 网页即可自动捕获凭据并拉取终末地绑定角色（单角色自动绑定，多角色列表选择），支持第三方 OAuth 弹窗与一键清除会话。
- **本地加密与系统密钥库保护**：`SK_OAUTH_CRED_KEY` 与 `SK_TOKEN_CACHE_KEY` 全部经 **AES-256-GCM** 加密落盘，主密钥优先存入 **macOS Keychain / Windows Credential Manager**（无系统密钥库环境自动降级为 `0600` 权限 `.vault.key`），所有运行日志自动脱敏。
- **工业风左下角卡片体验**：
  - 开机未签到时在主屏左下角弹出无边框透明卡片，支持 10 秒自动倒计时（鼠标悬停暂停），签到后展示当日奖励（已内置全部官方材料图标）并自动收回退出。
  - 配置面板内点击「立即签到」同样唤起左下角卡片执行，并实时将已签到状态与全部奖励同步回面板，持久化缓存 5 分钟（跨 UTC+8 零点或切换账号自动失效）。
  - 已签到时支持「短弹窗 / 系统原生通知 / 静默退出」三种模式。
- **多语言支持（i18n）**：支持 **跟随系统 / 简体中文 / English**，切换时同步更新界面文案与 SKPORT 接口的 `sk-language` 请求头（奖励名称随之切换）。

## 安装与使用

### 方式一：直接下载预编译包（推荐）

前往 GitHub **Releases** 页面下载对应平台安装包：

- **macOS (Apple Silicon / Intel)**：下载 `.dmg`，将 `endfield-skport-checkin.app` 拖入「应用程序」文件夹。
  > 首次运行未签名包时，如系统提示无法验证开发者，可在「系统设置 → 隐私与安全性」中点击「仍要打开」，或执行：
  > ```bash
  > xattr -dr com.apple.quarantine /Applications/endfield-skport-checkin.app
  > ```
- **Windows (x64)**：下载 `-setup-amd64.exe` 安装包或便携 `.exe` 直接运行。

### 方式二：首次配置步骤

1. 打开应用，切换到 **「凭据设置」** 标签页。
2. 点击 **「打开官方页面登录」**，在弹出的 SKPORT 官方页面完成登录。
3. 登录成功后自动捕获凭据、加密保存并绑定你的终末地角色（若账号下有多个角色，点击选择即可）。
4. 按需勾选 **「开机自动检查并签到」**，调整倒计时秒数与已签到提示方式，点击保存即可。

## 本地开发与构建

环境要求：**Go 1.27+**（见 `go.mod`）、**Node.js 22+**（`npm`）。基于 [MyGo](https://github.com/egoist/mygo)（零 CGO）与 Vite + TypeScript 构建。

```bash
# 安装前端依赖
npm install

# 开发模式（Vite 热重载 + MyGo 窗口）
npm run dev

# 运行全部 Go 单元测试
npm test

# 类型检查与前端构建
npm run build:web

# 构建当前平台发布包（macOS .app + .dmg / Windows .exe）
npm run build

# 交叉构建 Windows amd64（可在 macOS / Linux 上无 CGO 执行）
npm run build:win
```

### 调试与演练参数

```bash
# 离线 Mock 演练（不触网、不修改本地真实凭据）
./build/darwin-arm64/endfield-skport-checkin.app/Contents/MacOS/endfield-skport-checkin -mock=unsigned
./build/darwin-arm64/endfield-skport-checkin.app/Contents/MacOS/endfield-skport-checkin -autostart -mock=signed
./build/darwin-arm64/endfield-skport-checkin.app/Contents/MacOS/endfield-skport-checkin -autostart -mock=expired

# 真实环境 Dry-Run（真实查询状态与登录，但跳过签到 POST，零消耗）
./build/darwin-arm64/endfield-skport-checkin.app/Contents/MacOS/endfield-skport-checkin -dry-run -debug
```

## 自动化发布（GitHub Actions）

仓库已内置两套工作流：

- [`.github/workflows/ci.yml`](./.github/workflows/ci.yml)：在 `push` / `pull_request` 时自动运行前端类型检查、Vite 构建、Go 全量单元测试以及 Windows 交叉编译校验。
- [`.github/workflows/release.yml`](./.github/workflows/release.yml)：推送 `v*` 标签（如 `git tag v0.1.0 && git push origin v0.1.0`）或在 Actions 页面手动触发时，自动并行构建 **macOS (`arm64` + `amd64` `.dmg`)** 与 **Windows (`amd64` 安装包 + `.exe`)** 并上传到草稿 Release。

## 自定义应用图标

仓库在 [`docs/icon-template-1024.svg`](./docs/icon-template-1024.svg) 提供了带 macOS 超椭圆与安全边距参考线的骨架模板。将你绘制的 `1024×1024` 透明底 PNG 覆盖到 `resources/icon.png`，再执行 `npm run build` 即可自动生成 macOS `.icns` 与 Windows `.exe` 图标。

## 本地数据路径

| 数据 | macOS | Windows |
| :--- | :--- | :--- |
| 加密配置 | `~/Library/Application Support/endfield-skport-checkin/config.json` | `%APPDATA%\endfield-skport-checkin\config.json` |
| 状态缓存（5 分钟 TTL） | `~/Library/Caches/endfield-skport-checkin/status_cache.json` | `%LOCALAPPDATA%\endfield-skport-checkin\status_cache.json` |
| 运行日志（凭据已脱敏） | `~/Library/Logs/endfield-skport-checkin/endfield-checkin.log` | `%LOCALAPPDATA%\endfield-skport-checkin\logs\endfield-checkin.log` |

## 致谢

- 特别感谢开源项目 **[endfield-ui](https://github.com/icaruszezen/endfield-ui)**（by [@icaruszezen](https://github.com/icaruszezen)）：本应用的工业风视觉规范、色彩体系、无缩放水平展开弹窗与完成横幅动效均受其《明日方舟：终末地》设计系统文档与组件体系启发。

## 声明与协议

本项目为玩家自制开源辅助工具，与鹰角网络（Hypergryph / GRYPHLINE）及 SKPORT 无官方关联。以 [MIT License](./LICENSE) 开源。
