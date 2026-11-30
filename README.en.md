<p align="center">
  <img src="resources/icon.png" width="112" height="112" alt="Endfield SKPORT Check-In Icon" />
</p>

<h1 align="center">Endfield SKPORT Check-In</h1>

<p align="center">
  A lightweight, ephemeral cross-platform desktop utility (macOS / Windows) for <em>Arknights: Endfield</em> SKPORT daily check-in.
</p>

<p align="center">
  <a href="./README.md">简体中文</a> · <strong>English</strong>
</p>

---

## Key Features

- **Zero Background Residency**: No system tray daemon or idle background process. On OS login it checks attendance once, handles check-in, and exits cleanly; closing the settings panel terminates the process immediately.
- **Zero-F12 Official Sign-In**: Opens an isolated persistent browser session (`skport-auth`) to the official SKPORT page, automatically captures credentials, discovers bound Endfield characters (auto-binds a single character or shows a picker for multiple), supports third-party OAuth popups, and provides one-click session clearing.
- **Encrypted Local Credential Storage**: `SK_OAUTH_CRED_KEY` and `SK_TOKEN_CACHE_KEY` are encrypted at rest with **AES-256-GCM**. The 256-bit master key is stored in **macOS Keychain / Windows Credential Manager** (with a `0600` `.vault.key` fallback on headless setups). All logs mask sensitive tokens.
- **Industrial Bottom-Left Check-In Card**:
  - On OS login, slides out a frameless card at the primary display's bottom-left with a 10-second auto-countdown (hover to pause), renders embedded official reward icons upon completion, and exits automatically.
  - Clicking **Check In Now** in the management panel summons the same bottom-left card and live-syncs the signed state and all obtained rewards back to the panel with a 5-minute TTL cache (invalidated on UTC+8 midnight or credential changes).
  - Configurable already-signed behavior: **Popup / Native OS Notification / Silent Exit**.
- **Bilingual i18n**: Supports **System / 简体中文 / English**, switching both the UI and SKPORT's `sk-language` API header (so in-game reward names match your language).

## Installation & Quick Start

1. Download the macOS `.dmg` or Windows installer / `.exe` from **GitHub Releases**.
2. Open the app → switch to **Settings** → click **Sign In via SKPORT**.
3. Log into your SKPORT account; credentials are encrypted locally and your Endfield character is bound automatically.
4. Enable **Check & Sign In at Login** and save.

> **macOS unsigned app note**: If Gatekeeper warns on first launch, allow it under *System Settings → Privacy & Security* or run:
> ```bash
> xattr -dr com.apple.quarantine /Applications/endfield-skport-checkin.app
> ```

## Development & Building

Requirements: **Go 1.27+** (see `go.mod`) and **Node.js 22+** (`npm`). Built with [MyGo](https://github.com/egoist/mygo) (zero-CGO) + Vite + TypeScript.

```bash
npm install
npm run dev          # Hot-reload web UI + MyGo desktop window
npm test             # Run all Go unit tests
npm run build:web    # TypeScript check + Vite bundle
npm run build        # Build native package for current OS (.app/.dmg or .exe)
npm run build:win    # Cross-compile Windows amd64 without CGO
```

### Debug & Dry-Run Flags

```bash
# Offline mock scenarios (no network requests, real config untouched)
./build/darwin-arm64/endfield-skport-checkin.app/Contents/MacOS/endfield-skport-checkin -mock=unsigned
./build/darwin-arm64/endfield-skport-checkin.app/Contents/MacOS/endfield-skport-checkin -autostart -mock=signed
./build/darwin-arm64/endfield-skport-checkin.app/Contents/MacOS/endfield-skport-checkin -autostart -mock=expired

# Real status check & login without sending real sign-in POST
./build/darwin-arm64/endfield-skport-checkin.app/Contents/MacOS/endfield-skport-checkin -dry-run -debug
```

## CI & Automated Releases

- [`.github/workflows/ci.yml`](./.github/workflows/ci.yml): Runs TypeScript checks, Vite production build, `go test -v ./...`, and Windows `CGO_ENABLED=0` cross-compilation on every push and PR.
- [`.github/workflows/release.yml`](./.github/workflows/release.yml): Triggered by pushing a `v*` tag (e.g., `v0.1.0`) or via `workflow_dispatch`; builds macOS (`arm64` & `amd64` `.dmg`) and Windows (`amd64` NSIS installer & `.exe`) and publishes them to a draft GitHub Release.

## Acknowledgements

- Special thanks to **[endfield-ui](https://github.com/icaruszezen/endfield-ui)** by [@icaruszezen](https://github.com/icaruszezen) — the industrial visual language, color tokens, zero-scale horizontal dialog shell, and completion banner motion in this app were inspired by its *Arknights: Endfield* design system documentation and components.

## Disclaimer & License

Unofficial community utility; not affiliated with Hypergryph, GRYPHLINE, or SKPORT. Licensed under the [MIT License](./LICENSE).
