package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"endfield-skport-checkin/internal/authcapture"
	"endfield-skport-checkin/internal/config"
	"endfield-skport-checkin/internal/iconcache"
	"endfield-skport-checkin/internal/logger"
	"endfield-skport-checkin/internal/skport"
	"endfield-skport-checkin/internal/statecache"
)

const (
	toastWidth   = 436
	toastHeight  = 336 // fixed transparent canvas height; card anchors to bottom and transitions smoothly
	toastMarginX = 4   // plus 12px stage shadow padding -> 16px visual gap from left edge
	toastMarginY = 8   // plus 12px stage shadow padding -> 20px visual gap above taskbar/Dock

	panelWidth  = 492
	panelHeight = 608
)

type mygoSecretBackend struct {
	mod mygo.SecretsModule
}

func (b mygoSecretBackend) Get(key string) ([]byte, error) {
	return b.mod.Get(key)
}

func (b mygoSecretBackend) Set(key string, value []byte) error {
	return b.mod.Set(key, value)
}

// BootstrapState is the synchronized state snapshot returned to both the
// bottom-left toast popup and the manual management panel.
type BootstrapState struct {
	ViewMode            string               `json:"viewMode"`   // "toast" | "panel"
	InitialTab          string               `json:"initialTab"` // "status" | "config" | "logs"
	AppVersion          string               `json:"appVersion"`
	RunMode             string               `json:"runMode"`    // "real" | "mock" | "dry-run"
	MockScenario        string               `json:"mockScenario,omitempty"`
	Autostart           bool                 `json:"autostart"`
	HasCredentials      bool                 `json:"hasCredentials"`
	AuthState           string               `json:"authState"` // unbound | unknown | valid | refreshed | expired | error
	Status              *skport.StatusResult `json:"status,omitempty"`
	LastSignIn          *skport.SignInResult `json:"lastSignIn,omitempty"`
	ToastActive         bool                 `json:"toastActive"`
	StatusFromCache     bool                 `json:"statusFromCache"`
	StatusExpiresAt     string               `json:"statusExpiresAt,omitempty"`
	InitError           string               `json:"initError,omitempty"`
	CredentialsExpired  bool                 `json:"credentialsExpired"`
	AutoCheckinDelaySec int                  `json:"autoCheckinDelaySec"`
	SignedNotifyMode    string               `json:"signedNotifyMode"`
	Language            string               `json:"language"`         // "system" | "zh_Hans" | "en_US"
	ResolvedLanguage    string               `json:"resolvedLanguage"` // "zh_Hans" | "en_US"
	ProxyMode           string               `json:"proxyMode"`        // "system" | "manual" | "direct"
	ProxyURL            string               `json:"proxyUrl"`
	OpenAtLogin         bool                 `json:"openAtLogin"`
	LogPath             string               `json:"logPath"`
	ConfigPath          string               `json:"configPath"`
	CachePath           string               `json:"cachePath"`
	EncryptionMode      string               `json:"encryptionMode"`
	Server              string               `json:"server"`
	GameID              string               `json:"gameId"`
	RoleNickname        string               `json:"roleNickname"`
	CredMasked          string               `json:"credMasked"`
	TokenMasked         string               `json:"tokenMasked"`
}

// SaveConfigInput carries user-edited settings from the frontend.
type SaveConfigInput struct {
	Cred                string `json:"cred"`
	Token               string `json:"token"`
	GameID              string `json:"gameId"`
	Server              string `json:"server"`
	RoleNickname        string `json:"roleNickname"`
	AutoCheckinDelaySec int    `json:"autoCheckinDelaySec"`
	SignedNotifyMode    string `json:"signedNotifyMode"`
	Language            string `json:"language"`
	OpenAtLogin         bool   `json:"openAtLogin"`
}

// SavePreferencesInput carries non-credential user preferences saved immediately on change.
type SavePreferencesInput struct {
	AutoCheckinDelaySec int    `json:"autoCheckinDelaySec"`
	SignedNotifyMode    string `json:"signedNotifyMode"`
	Language            string `json:"language"`
	ProxyMode           string `json:"proxyMode"`
	ProxyURL            string `json:"proxyUrl"`
	OpenAtLogin         bool   `json:"openAtLogin"`
}

// DetectProxyResult reports the outcome of one-click local/system proxy discovery.
type DetectProxyResult struct {
	Found     bool                  `json:"found"`
	Proxy     *skport.DetectedProxy `json:"proxy,omitempty"`
	Bootstrap BootstrapState        `json:"bootstrap"`
	Message   string                `json:"message"`
}

// SaveConfigResult reports save success plus optional immediate auth verification.
type SaveConfigResult struct {
	Bootstrap BootstrapState `json:"bootstrap"`
	Verified  bool           `json:"verified"`
	Message   string         `json:"message"`
}

// AuthCapturePayload is streamed to the frontend via AuthCaptureEvent during
// embedded SKPORT web login.
type AuthCapturePayload struct {
	Stage     string               `json:"stage"` // opened | fetching_roles | need_role_select | completed | cancelled | error
	Message   string               `json:"message,omitempty"`
	Roles     []skport.BindingRole `json:"roles,omitempty"`
	Bootstrap *BootstrapState      `json:"bootstrap,omitempty"`
}

// AuthCaptureEvent pushes live embedded login capture states to the management panel.
var AuthCaptureEvent = mygo.NewEvent[AuthCapturePayload]("auth-capture")

// StateSyncPayload pushes synchronized check-in status, rewards, and toast
// lifecycle updates to the management panel whenever the bottom-left card runs.
type StateSyncPayload struct {
	Bootstrap   BootstrapState       `json:"bootstrap"`
	LastSignIn  *skport.SignInResult `json:"lastSignIn,omitempty"`
	ToastActive bool                 `json:"toastActive"`
	SwitchTab   string               `json:"switchTab,omitempty"`
	Error       string               `json:"error,omitempty"`
}

// StateSyncEvent keeps the management panel synchronized with the bottom-left toast card.
var StateSyncEvent = mygo.NewEvent[StateSyncPayload]("state-sync")

// AppService exposes typed RPC methods to the MyGo webview frontend.
type AppService struct {
	mu              sync.RWMutex
	store           *config.Store
	icons           *iconcache.Cache
	stateCache      *statecache.Store
	realClient      *skport.Client
	provider        skport.Provider
	authCapture     *authcapture.Manager
	runMode         string
	mockScenario    string
	autostart       bool
	viewMode        string
	initialTab      string
	switching       bool
	authState       statecache.AuthState
	initStatus      *skport.StatusResult
	lastSignIn      *skport.SignInResult
	statusFromCache bool
	statusExpiresAt time.Time
	initErr         string
	initExpired     bool
	pendingCred     string
	pendingToken    string
	refreshedFlag   atomic.Bool
	panelWin        *mygo.Window
	toastWin        *mygo.Window
	toastFromPanel  bool
}

func tr(lang, zh, en string) string {
	if lang == "en_US" {
		return en
	}
	return zh
}

func (s *AppService) resolvedLanguage(cfg config.AppConfig) string {
	return config.ResolveLanguage(cfg.Language, mygo.App.PreferredLanguages())
}

// SetLanguage updates the saved language preference ("system" | "zh_Hans" | "en_US")
// immediately and returns the refreshed BootstrapState.
func (s *AppService) SetLanguage(lang string) (BootstrapState, error) {
	cfg, err := s.store.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	cfg.Language = config.NormalizeLanguage(lang)
	if err := s.store.Save(cfg); err != nil {
		return BootstrapState{}, err
	}
	slog.Info("language preference updated", "language", cfg.Language, "resolved", s.resolvedLanguage(cfg))
	s.emitStateSync("", "")
	return s.GetBootstrap(), nil
}

// SavePreferences immediately persists non-credential preferences (delay,
// already-signed notify mode, language, proxy, open-at-login) without re-validating credentials.
func (s *AppService) SavePreferences(in SavePreferencesInput) (BootstrapState, error) {
	cfg, err := s.store.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	if in.AutoCheckinDelaySec >= 3 && in.AutoCheckinDelaySec <= 60 {
		cfg.AutoCheckinDelaySec = in.AutoCheckinDelaySec
	}
	switch in.SignedNotifyMode {
	case "popup", "native", "silent":
		cfg.SignedNotifyMode = in.SignedNotifyMode
	}
	if strings.TrimSpace(in.Language) != "" {
		cfg.Language = config.NormalizeLanguage(in.Language)
	}
	if strings.TrimSpace(in.ProxyMode) != "" {
		cfg.ProxyMode = config.NormalizeProxyMode(in.ProxyMode)
	}
	if cfg.ProxyMode == "manual" {
		normURL, normErr := skport.NormalizeUserProxyURL(in.ProxyURL)
		if normErr != nil {
			return BootstrapState{}, normErr
		}
		cfg.ProxyURL = normURL
	} else if strings.TrimSpace(in.ProxyURL) != "" {
		if normURL, normErr := skport.NormalizeUserProxyURL(in.ProxyURL); normErr == nil {
			cfg.ProxyURL = normURL
		}
	}
	if err := s.store.Save(cfg); err != nil {
		slog.Error("failed to save preferences", "err", err)
		return BootstrapState{}, err
	}
	skport.SetProxyConfig(cfg.ProxyMode, cfg.ProxyURL)
	if in.OpenAtLogin != mygo.App.OpenAtLogin() {
		if err := mygo.App.SetOpenAtLogin(in.OpenAtLogin); err != nil {
			slog.Warn("SetOpenAtLogin failed", "open_at_login", in.OpenAtLogin, "err", err)
		}
	}
	slog.Info("preferences auto-saved",
		"delay_sec", cfg.AutoCheckinDelaySec,
		"signed_notify_mode", cfg.SignedNotifyMode,
		"language", cfg.Language,
		"proxy_mode", cfg.ProxyMode,
		"proxy_url", cfg.ProxyURL,
		"open_at_login", in.OpenAtLogin,
	)
	return s.GetBootstrap(), nil
}

// DetectProxy probes system proxy settings and common local proxy ports
// (Clash/Mihomo, v2rayN, Surge, Shadowsocks, etc.), automatically filling and
// saving the discovered proxy into manual mode when found.
func (s *AppService) DetectProxy() (*DetectProxyResult, error) {
	cfg, err := s.store.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	lang := s.resolvedLanguage(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	detected := skport.DetectLocalProxy(ctx)
	if detected == nil {
		slog.Info("local proxy auto-detection found no active proxy")
		return &DetectProxyResult{
			Found:     false,
			Bootstrap: s.GetBootstrap(),
			Message:   tr(lang, "未检测到运行中的本地代理端口，请确认代理客户端已启动或手动填写", "No active local proxy detected. Ensure your proxy client is running or enter one manually."),
		}, nil
	}

	cfg.ProxyMode = "manual"
	cfg.ProxyURL = detected.URL
	if err := s.store.Save(cfg); err != nil {
		return nil, err
	}
	skport.SetProxyConfig(cfg.ProxyMode, cfg.ProxyURL)

	slog.Info("auto-detected and saved local proxy",
		"url", detected.URL,
		"source", detected.Source,
		"label", detected.Label,
		"proto", detected.Proto,
	)
	return &DetectProxyResult{
		Found:     true,
		Proxy:     detected,
		Bootstrap: s.GetBootstrap(),
		Message: tr(
			lang,
			fmt.Sprintf("已识别并填入：%s（%s）", detected.URL, detected.Label),
			fmt.Sprintf("Detected & applied: %s (%s)", detected.URL, detected.Label),
		),
	}, nil
}

// OpenExternalURL opens an https:// URL in the user's default browser.
func (s *AppService) OpenExternalURL(rawURL string) error {
	u := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(u, "https://") {
		return errors.New("only https:// links are allowed")
	}
	return mygo.Shell.OpenExternal(u)
}

// GetBootstrap returns the current synchronized application state.
func (s *AppService) GetBootstrap() BootstrapState {
	cfg, err := s.store.Load()
	if err != nil {
		slog.Error("failed to load config for bootstrap", "err", err)
		cfg = config.DefaultConfig()
	}

	hasCreds := cfg.Credentials.IsComplete() || s.runMode == "mock"

	// Hydrate from 5-minute persistent cache if in-memory state hasn't been loaded yet.
	s.mu.Lock()
	if hasCreds && s.initStatus == nil && s.initErr == "" && s.stateCache != nil {
		if cached := s.stateCache.GetFresh(cfg.Credentials); cached != nil && cached.Status != nil {
			s.resolveStatusIcons(context.Background(), cached.Status)
			s.initStatus = cached.Status
			s.authState = cached.AuthState
			s.statusFromCache = true
			s.statusExpiresAt = cached.ExpiresAt
			s.initErr = cached.LastError
			s.initExpired = cached.AuthState == statecache.AuthExpired
			slog.Info("hydrated check-in status from 5m cache",
				"signed_today", cached.Status.SignedToday,
				"auth_state", cached.AuthState,
				"expires_at", cached.ExpiresAt.Format(time.RFC3339),
			)
		}
	}

	tab := s.initialTab
	if tab == "" {
		tab = "status"
	}
	auth := s.authState
	if !hasCreds {
		auth = statecache.AuthUnbound
	} else if auth == "" {
		auth = statecache.AuthUnknown
	}

	fromCache := s.statusFromCache
	var expiresStr string
	if !s.statusExpiresAt.IsZero() {
		if time.Now().Before(s.statusExpiresAt) {
			expiresStr = s.statusExpiresAt.Format(time.RFC3339)
		} else {
			fromCache = false
		}
	}

	resolvedLang := s.resolvedLanguage(cfg)
	encMode := "AES-256-GCM"
	switch s.store.KeySource() {
	case "os-keychain":
		encMode = tr(resolvedLang, "系统密钥库 + AES-256-GCM", "OS Keychain + AES-256-GCM")
	case "local-vault":
		encMode = tr(resolvedLang, "本地密钥 + AES-256-GCM", "Local Vault Key + AES-256-GCM")
	}

	appVer := strings.TrimSpace(mygo.App.Version())
	if appVer == "" {
		appVer = "0.1.3"
	}

	out := BootstrapState{
		ViewMode:            s.viewMode,
		InitialTab:          tab,
		AppVersion:          appVer,
		RunMode:             s.runMode,
		MockScenario:        s.mockScenario,
		Autostart:           s.autostart,
		HasCredentials:      hasCreds,
		AuthState:           string(auth),
		Status:              s.initStatus,
		LastSignIn:          s.lastSignIn,
		ToastActive:         s.toastWin != nil && !s.toastWin.IsDestroyed(),
		StatusFromCache:     fromCache,
		StatusExpiresAt:     expiresStr,
		InitError:           s.initErr,
		CredentialsExpired:  s.initExpired || auth == statecache.AuthExpired,
		AutoCheckinDelaySec: cfg.AutoCheckinDelaySec,
		SignedNotifyMode:    cfg.SignedNotifyMode,
		Language:            config.NormalizeLanguage(cfg.Language),
		ResolvedLanguage:    resolvedLang,
		ProxyMode:           config.NormalizeProxyMode(cfg.ProxyMode),
		ProxyURL:            cfg.ProxyURL,
		OpenAtLogin:         mygo.App.OpenAtLogin(),
		LogPath:             logger.Path(),
		ConfigPath:          s.store.Path(),
		CachePath:           s.icons.Dir(),
		EncryptionMode:      encMode,
		Server:              cfg.Credentials.Server,
		GameID:              cfg.Credentials.GameID,
		RoleNickname:        cfg.Credentials.RoleNickname,
		CredMasked:          logger.MaskSecret(cfg.Credentials.Cred),
		TokenMasked:         logger.MaskSecret(cfg.Credentials.Token),
	}
	s.mu.Unlock()
	return out
}

// StartWebLogin opens the embedded SKPORT login window (persistent isolated
// session) and streams progress via AuthCaptureEvent.
func (s *AppService) StartWebLogin() error {
	cfg, err := s.store.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	lang := s.resolvedLanguage(cfg)

	if s.runMode == "mock" {
		s.emitCapture(AuthCapturePayload{
			Stage:   "opened",
			Message: tr(lang, "演练模式：模拟官方页面登录...", "Mock mode: simulating official SKPORT sign-in..."),
		})
		go func() {
			time.Sleep(450 * time.Millisecond)
			s.emitCapture(AuthCapturePayload{
				Stage:   "fetching_roles",
				Message: tr(lang, "正在查询终末地绑定角色...", "Fetching bound Endfield characters..."),
			})
			time.Sleep(350 * time.Millisecond)
			s.mu.Lock()
			s.pendingCred = "mock-captured-cred-1234567890"
			s.pendingToken = "mock-captured-token-abcdefghij"
			s.mu.Unlock()
			s.emitCapture(AuthCapturePayload{
				Stage:   "need_role_select",
				Message: tr(lang, "检测到 2 个终末地角色，请选择要签到的角色", "Found 2 Endfield characters. Select one to bind."),
				Roles: []skport.BindingRole{
					{RoleID: "1000000001", ServerID: "2", ServerName: "Asia", Nickname: tr(lang, "管理员", "Endministrator"), Level: 59, IsDefault: true},
					{RoleID: "8123456789", ServerID: "3", ServerName: "Americas / Europe", Nickname: "TalosAlt", Level: 28},
				},
			})
		}()
		return nil
	}

	return s.authCapture.Start(lang, authcapture.Callbacks{
		OnOpened: func() {
			s.emitCapture(AuthCapturePayload{
				Stage:   "opened",
				Message: tr(lang, "请在弹出的官方页面完成登录，成功后将自动捕获凭据与角色", "Complete sign-in in the official window. Credentials and role will be captured automatically."),
			})
		},
		OnFetchingRoles: func() {
			s.emitCapture(AuthCapturePayload{
				Stage:   "fetching_roles",
				Message: tr(lang, "已捕获凭据，正在验证并拉取终末地角色列表...", "Credentials captured. Verifying and fetching Endfield characters..."),
			})
		},
		OnSuccess: func(res authcapture.Result) {
			s.mu.Lock()
			s.pendingCred = res.Cred
			s.pendingToken = res.Token
			s.mu.Unlock()

			if len(res.Roles) == 1 {
				r := res.Roles[0]
				saved, saveErr := s.ApplyCapturedRole(r.RoleID, r.ServerID, r.Nickname)
				if saveErr != nil {
					s.emitCapture(AuthCapturePayload{
						Stage:   "error",
						Message: tr(lang, "自动保存角色失败：", "Failed to save character: ") + saveErr.Error(),
					})
					return
				}
				label := r.RoleID
				if r.Nickname != "" {
					label = fmt.Sprintf("%s (%s)", r.Nickname, r.ServerName)
				}
				s.emitCapture(AuthCapturePayload{
					Stage:     "completed",
					Message:   tr(lang, "登录成功，已加密保存凭据并自动绑定角色：", "Signed in, encrypted credentials saved & bound: ") + label,
					Bootstrap: &saved.Bootstrap,
				})
				return
			}

			if len(res.Roles) > 1 {
				s.emitCapture(AuthCapturePayload{
					Stage:   "need_role_select",
					Message: tr(lang, fmt.Sprintf("登录成功，发现 %d 个终末地角色，请点击选择", len(res.Roles)), fmt.Sprintf("Signed in! Found %d Endfield characters — pick one below", len(res.Roles))),
					Roles:   res.Roles,
				})
				return
			}

			// 0 Endfield roles found: still save encrypted cred/token so user only needs to enter Game ID manually.
			latest, _ := s.store.Load()
			latest.Credentials.Cred = res.Cred
			latest.Credentials.Token = res.Token
			_ = s.store.Save(latest)
			boot := s.GetBootstrap()
			s.emitCapture(AuthCapturePayload{
				Stage:     "error",
				Message:   tr(lang, "已加密保存 cred 与 token，但未查询到终末地角色，请在下方手动区补填角色 ID", "Credentials encrypted & saved, but no Endfield character was found. Enter Game ID manually below."),
				Bootstrap: &boot,
			})
		},
		OnCancelled: func() {
			s.emitCapture(AuthCapturePayload{
				Stage:   "cancelled",
				Message: tr(lang, "已关闭登录窗口", "Login window closed"),
			})
		},
		OnError: func(err error) {
			s.emitCapture(AuthCapturePayload{
				Stage:   "error",
				Message: tr(lang, "凭据验证失败：", "Credential verification failed: ") + err.Error(),
			})
		},
	})
}

// ApplyCapturedRole binds a chosen role with the freshly captured (or existing)
// credentials, encrypts them to config.json, and immediately verifies status.
func (s *AppService) ApplyCapturedRole(roleID, serverID, nickname string) (*SaveConfigResult, error) {
	s.mu.Lock()
	cred := s.pendingCred
	token := s.pendingToken
	s.pendingCred = ""
	s.pendingToken = ""
	s.mu.Unlock()

	if s.runMode == "mock" {
		boot := s.GetBootstrap()
		boot.GameID = roleID
		boot.Server = serverID
		boot.RoleNickname = nickname
		boot.CredMasked = logger.MaskSecret(cred)
		boot.TokenMasked = logger.MaskSecret(token)
		boot.AuthState = string(statecache.AuthValid)
		label := roleID
		if nickname != "" {
			label = fmt.Sprintf("%s (%s)", nickname, roleID)
		}
		return &SaveConfigResult{
			Bootstrap: boot,
			Verified:  true,
			Message:   tr(boot.ResolvedLanguage, "演练模式：已模拟绑定角色 "+label+"（未写入真实配置）", "Mock mode: bound "+label+" (real config untouched)"),
		}, nil
	}

	cfg, err := s.store.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	if cred == "" {
		cred = cfg.Credentials.Cred
	}
	if token == "" {
		token = cfg.Credentials.Token
	}

	return s.SaveConfig(SaveConfigInput{
		Cred:                cred,
		Token:               token,
		GameID:              roleID,
		Server:              serverID,
		RoleNickname:        nickname,
		AutoCheckinDelaySec: cfg.AutoCheckinDelaySec,
		SignedNotifyMode:    cfg.SignedNotifyMode,
		Language:            cfg.Language,
		OpenAtLogin:         mygo.App.OpenAtLogin(),
	})
}

// FetchRolesForManual queries bound Endfield roles using either newly typed
// cred/token or the currently saved encrypted credentials.
func (s *AppService) FetchRolesForManual(cred, token string) ([]skport.BindingRole, error) {
	if s.runMode == "mock" {
		return []skport.BindingRole{
			{RoleID: "1000000001", ServerID: "2", ServerName: "Asia", Nickname: "管理员", Level: 59, IsDefault: true},
		}, nil
	}
	cfg, err := s.store.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	c := strings.TrimSpace(cred)
	t := strings.TrimSpace(token)
	if c == "" {
		c = cfg.Credentials.Cred
	}
	if t == "" {
		t = cfg.Credentials.Token
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	roles, err := s.realClient.FetchBindingRoles(ctx, c, t, s.resolvedLanguage(cfg))
	if err != nil {
		return nil, err
	}
	if len(roles) > 1 && c != "" && t != "" {
		s.mu.Lock()
		s.pendingCred = c
		s.pendingToken = t
		s.mu.Unlock()
	}
	return roles, nil
}

// ClearLoginSession wipes the persistent isolated skport-auth web session.
func (s *AppService) ClearLoginSession() error {
	if s.authCapture == nil {
		return nil
	}
	return s.authCapture.ClearSession()
}

func (s *AppService) emitCapture(payload AuthCapturePayload) {
	s.mu.RLock()
	win := s.panelWin
	s.mu.RUnlock()
	if win != nil && !win.IsDestroyed() {
		_ = AuthCaptureEvent.Emit(win, payload)
	}
}

func (s *AppService) emitStateSync(errMsg, switchTab string) {
	s.mu.RLock()
	win := s.panelWin
	lastSignIn := s.lastSignIn
	toastActive := s.toastWin != nil && !s.toastWin.IsDestroyed()
	s.mu.RUnlock()
	if win == nil || win.IsDestroyed() {
		return
	}
	boot := s.GetBootstrap()
	_ = StateSyncEvent.Emit(win, StateSyncPayload{
		Bootstrap:   boot,
		LastSignIn:  lastSignIn,
		ToastActive: toastActive,
		SwitchTab:   switchTab,
		Error:       errMsg,
	})
}

// CheckStatus queries today's SKPORT attendance status.
// When force is false and a 5-minute cached status exists for the current
// credentials, it returns the cached status without issuing a network request.
func (s *AppService) CheckStatus(force bool) (*skport.StatusResult, error) {
	cfg, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	lang := s.resolvedLanguage(cfg)
	if s.runMode != "mock" && !cfg.Credentials.IsComplete() {
		s.mu.Lock()
		s.authState = statecache.AuthUnbound
		s.mu.Unlock()
		return nil, errors.New(tr(lang, "尚未配置 SKPORT 凭据，请先点击「打开官方页面登录」或手动填写", "SKPORT credentials not configured yet. Sign in via the official page or enter them manually."))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if !force && s.stateCache != nil {
		if cached := s.stateCache.GetFresh(cfg.Credentials); cached != nil && cached.Status != nil {
			s.resolveStatusIcons(ctx, cached.Status)
			s.mu.Lock()
			s.initStatus = cached.Status
			s.authState = cached.AuthState
			s.statusFromCache = true
			s.statusExpiresAt = cached.ExpiresAt
			s.initErr = ""
			s.initExpired = false
			s.mu.Unlock()
			slog.Info("CheckStatus served from 5m cache",
				"signed_today", cached.Status.SignedToday,
				"expires_at", cached.ExpiresAt.Format(time.RFC3339),
			)
			return cached.Status, nil
		}
	}

	s.refreshedFlag.Store(false)
	res, err := s.provider.CheckStatus(ctx, cfg.Credentials, lang)
	if err != nil {
		isExpired := errors.Is(err, skport.ErrCredentialsExpired)
		s.mu.Lock()
		s.initErr = err.Error()
		s.initExpired = isExpired
		s.statusFromCache = false
		if isExpired {
			s.authState = statecache.AuthExpired
		} else {
			s.authState = statecache.AuthError
		}
		s.mu.Unlock()
		slog.Error("CheckStatus failed", "expired", isExpired, "err", err)
		return nil, err
	}

	s.resolveStatusIcons(ctx, res)
	auth := statecache.AuthValid
	if s.refreshedFlag.Swap(false) {
		auth = statecache.AuthRefreshed
	}

	latestCfg, loadErr := s.store.Load()
	if loadErr == nil {
		cfg = latestCfg
	}

	var expiresAt time.Time
	if s.stateCache != nil {
		snap := s.stateCache.Put(cfg.Credentials, auth, res, "")
		expiresAt = snap.ExpiresAt
	}

	s.mu.Lock()
	s.initStatus = res
	if force && !res.SignedToday {
		s.lastSignIn = nil
	}
	s.authState = auth
	s.statusFromCache = false
	s.statusExpiresAt = expiresAt
	s.initErr = ""
	s.initExpired = false
	s.mu.Unlock()
	return res, nil
}

// SignInNow executes the SKPORT daily attendance request and caches the signed
// state for 5 minutes so reopening the panel does not immediately re-query.
func (s *AppService) SignInNow() (*skport.SignInResult, error) {
	cfg, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	lang := s.resolvedLanguage(cfg)
	if s.runMode != "mock" && !cfg.Credentials.IsComplete() {
		return nil, errors.New(tr(lang, "尚未配置 SKPORT 凭据，请先登录或填写", "SKPORT credentials not configured yet."))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	s.refreshedFlag.Store(false)
	res, err := s.provider.SignIn(ctx, cfg.Credentials, lang)
	if err != nil {
		isExpired := errors.Is(err, skport.ErrCredentialsExpired)
		s.mu.Lock()
		s.initErr = err.Error()
		s.initExpired = isExpired
		if isExpired {
			s.authState = statecache.AuthExpired
		} else {
			s.authState = statecache.AuthError
		}
		s.mu.Unlock()
		slog.Error("SignInNow failed", "expired", isExpired, "err", err)
		s.emitStateSync(err.Error(), "")
		return nil, err
	}

	s.resolveSignInIcons(ctx, res)
	auth := statecache.AuthValid
	if s.refreshedFlag.Swap(false) {
		auth = statecache.AuthRefreshed
	}

	latestCfg, loadErr := s.store.Load()
	if loadErr == nil {
		cfg = latestCfg
	}

	var cachedStatus *skport.StatusResult
	if !res.DryRun {
		awards := res.Awards
		if len(awards) == 0 {
			awards = res.TomorrowAwards
		}
		cachedStatus = &skport.StatusResult{
			SignedToday:  true,
			TodayRewards: awards,
			CheckedAt:    res.SignedAt,
			Source:       res.Source,
		}
		if len(awards) > 0 {
			reward := awards[0]
			cachedStatus.TodayReward = &reward
		}
	}

	var expiresAt time.Time
	if s.stateCache != nil && cachedStatus != nil {
		snap := s.stateCache.Put(cfg.Credentials, auth, cachedStatus, "")
		expiresAt = snap.ExpiresAt
	}

	s.mu.Lock()
	s.lastSignIn = res
	if cachedStatus != nil {
		s.initStatus = cachedStatus
		s.statusExpiresAt = expiresAt
		s.statusFromCache = false
	}
	s.authState = auth
	s.initErr = ""
	s.initExpired = false
	s.mu.Unlock()

	slog.Info("SignInNow completed",
		"already_signed", res.AlreadySigned,
		"dry_run", res.DryRun,
		"source", res.Source,
		"auth_state", auth,
		"awards", len(res.Awards),
	)
	s.emitStateSync("", "")
	return res, nil
}

// SaveConfig validates and persists encrypted credentials and preferences.
func (s *AppService) SaveConfig(in SaveConfigInput) (*SaveConfigResult, error) {
	cfg, err := s.store.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	oldCreds := cfg.Credentials

	if v := strings.TrimSpace(in.Cred); v != "" {
		cfg.Credentials.Cred = v
	}
	if v := strings.TrimSpace(in.Token); v != "" {
		cfg.Credentials.Token = v
	}
	if v := strings.TrimSpace(in.GameID); v != "" {
		cfg.Credentials.GameID = v
	}
	if v := strings.TrimSpace(in.Server); v != "" {
		cfg.Credentials.Server = v
	}
	if v := strings.TrimSpace(in.RoleNickname); v != "" {
		cfg.Credentials.RoleNickname = v
	}

	if cfg.Credentials.Cred != "" || cfg.Credentials.Token != "" || cfg.Credentials.GameID != "" {
		if err := cfg.Credentials.Validate(); err != nil {
			return nil, err
		}
	}

	if in.AutoCheckinDelaySec >= 3 && in.AutoCheckinDelaySec <= 60 {
		cfg.AutoCheckinDelaySec = in.AutoCheckinDelaySec
	}
	switch in.SignedNotifyMode {
	case "popup", "native", "silent":
		cfg.SignedNotifyMode = in.SignedNotifyMode
	}
	if strings.TrimSpace(in.Language) != "" {
		cfg.Language = config.NormalizeLanguage(in.Language)
	}
	lang := s.resolvedLanguage(cfg)

	if err := s.store.Save(cfg); err != nil {
		slog.Error("failed to save config", "err", err)
		return nil, err
	}

	if in.OpenAtLogin != mygo.App.OpenAtLogin() {
		if err := mygo.App.SetOpenAtLogin(in.OpenAtLogin); err != nil {
			slog.Warn("SetOpenAtLogin failed", "open_at_login", in.OpenAtLogin, "err", err)
		}
	}

	credsChanged := oldCreds.Cred != cfg.Credentials.Cred ||
		oldCreds.Token != cfg.Credentials.Token ||
		oldCreds.GameID != cfg.Credentials.GameID ||
		oldCreds.Server != cfg.Credentials.Server

	if credsChanged {
		if s.stateCache != nil {
			s.stateCache.Clear()
		}
		s.mu.Lock()
		s.initStatus = nil
		s.lastSignIn = nil
		s.initErr = ""
		s.initExpired = false
		s.statusFromCache = false
		s.statusExpiresAt = time.Time{}
		if cfg.Credentials.IsComplete() {
			s.authState = statecache.AuthUnknown
		} else {
			s.authState = statecache.AuthUnbound
		}
		s.mu.Unlock()
	}

	slog.Info("config saved (encrypted)",
		"creds_changed", credsChanged,
		"key_source", s.store.KeySource(),
		"game_id", cfg.Credentials.GameID,
		"server", cfg.Credentials.Server,
		"cred", logger.MaskSecret(cfg.Credentials.Cred),
		"token", logger.MaskSecret(cfg.Credentials.Token),
		"delay_sec", cfg.AutoCheckinDelaySec,
		"signed_notify_mode", cfg.SignedNotifyMode,
		"open_at_login", in.OpenAtLogin,
	)

	res := &SaveConfigResult{
		Verified: false,
		Message:  tr(lang, "配置已加密保存", "Settings saved (encrypted)"),
	}

	s.mu.RLock()
	needVerify := (credsChanged || s.initExpired || s.authState == statecache.AuthExpired) && (cfg.Credentials.IsComplete() || s.runMode == "mock")
	s.mu.RUnlock()

	if needVerify {
		if _, checkErr := s.CheckStatus(true); checkErr != nil {
			if errors.Is(checkErr, skport.ErrCredentialsExpired) {
				res.Message = tr(lang, "配置已保存，但凭据校验已过期", "Settings saved, but credentials have expired")
			} else {
				res.Message = tr(lang, "配置已保存，状态校验失败：", "Settings saved, status verification failed: ") + checkErr.Error()
			}
		} else {
			res.Verified = true
			res.Message = tr(lang, "配置已加密保存 · 凭据校验有效", "Settings saved (encrypted) · Credentials verified")
		}
	}

	res.Bootstrap = s.GetBootstrap()
	return res, nil
}

// GetRecentLogs returns the last N lines of the application log file.
func (s *AppService) GetRecentLogs(lines int) []string {
	if lines <= 0 || lines > 200 {
		lines = 40
	}
	return logger.TailLines(lines)
}

// LaunchCheckinToast summons the bottom-left frameless check-in card from the
// management panel without closing the panel. Results sync back via StateSyncEvent.
func (s *AppService) LaunchCheckinToast() error {
	s.mu.RLock()
	existing := s.toastWin
	s.mu.RUnlock()
	if existing != nil && !existing.IsDestroyed() {
		existing.Show()
		existing.Focus()
		return nil
	}

	slog.Info("summoning bottom-left check-in toast from management panel")
	openToastWindow(s, true)
	s.emitStateSync("", "")
	return nil
}

// CloseToast closes the bottom-left toast card. When summoned from an open
// management panel it only closes the toast; in standalone autostart mode it quits the app.
func (s *AppService) CloseToast(reason string) {
	s.mu.RLock()
	toast := s.toastWin
	panel := s.panelWin
	fromPanel := s.toastFromPanel
	s.mu.RUnlock()

	if fromPanel || (panel != nil && !panel.IsDestroyed()) {
		slog.Info("closing panel-summoned toast card", "reason", reason)
		if toast != nil && !toast.IsDestroyed() {
			toast.Close()
		}
		return
	}
	s.QuitApp(reason)
}

// SwitchToPanel replaces the frameless toast with a full native manual
// management window focused on targetTab ("status" | "config" | "logs").
// If the management panel is already open, it focuses the panel and switches tabs.
func (s *AppService) SwitchToPanel(targetTab string) {
	if targetTab == "" {
		targetTab = "config"
	}

	s.mu.Lock()
	existingPanel := s.panelWin
	oldToast := s.toastWin
	s.mu.Unlock()

	if existingPanel != nil && !existingPanel.IsDestroyed() {
		existingPanel.Show()
		existingPanel.Focus()
		if oldToast != nil && !oldToast.IsDestroyed() {
			oldToast.Close()
		}
		s.emitStateSync("", targetTab)
		slog.Info("focused existing manual panel window from toast", "tab", targetTab)
		return
	}

	s.mu.Lock()
	s.viewMode = "panel"
	s.initialTab = targetTab
	s.switching = true
	s.mu.Unlock()

	if runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
	}

	openManualPanel(s)

	if oldToast != nil && !oldToast.IsDestroyed() {
		oldToast.Close()
	}
	s.mu.Lock()
	s.switching = false
	s.mu.Unlock()

	slog.Info("switched from toast to manual panel window", "tab", targetTab)
}

// QuitApp logs the reason and terminates the process completely (no background).
func (s *AppService) QuitApp(reason string) {
	if s.authCapture != nil {
		s.authCapture.Close()
	}
	slog.Info("application exiting", "reason", reason)
	logger.Close()
	mygo.App.Quit()
}

func (s *AppService) resolveStatusIcons(ctx context.Context, status *skport.StatusResult) {
	if s.icons == nil || status == nil {
		return
	}
	targets := make([]*string, 0, 1+len(status.TodayRewards))
	if status.TodayReward != nil && status.TodayReward.Icon != "" {
		targets = append(targets, &status.TodayReward.Icon)
	}
	for i := range status.TodayRewards {
		if status.TodayRewards[i].Icon != "" {
			targets = append(targets, &status.TodayRewards[i].Icon)
		}
	}
	if len(targets) > 0 {
		s.icons.ResolveAll(ctx, targets)
	}
}

func (s *AppService) resolveSignInIcons(ctx context.Context, res *skport.SignInResult) {
	if s.icons == nil || res == nil {
		return
	}
	targets := make([]*string, 0, len(res.Awards)+len(res.TomorrowAwards))
	for i := range res.Awards {
		targets = append(targets, &res.Awards[i].Icon)
	}
	for i := range res.TomorrowAwards {
		targets = append(targets, &res.TomorrowAwards[i].Icon)
	}
	s.icons.ResolveAll(ctx, targets)
}

func resolveAppDirs() (dataDir, logDir, cacheDir string) {
	if d, err := mygo.App.Path(mygo.PathUserData); err == nil && d != "" {
		dataDir = d
	}
	if l, err := mygo.App.Path(mygo.PathLogs); err == nil && l != "" {
		logDir = l
	}
	if c, err := mygo.App.Path(mygo.PathCache); err == nil && c != "" {
		cacheDir = c
	}
	if dataDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base = "."
		}
		dataDir = filepath.Join(base, "endfield-skport-checkin")
	}
	if logDir == "" {
		logDir = filepath.Join(dataDir, "logs")
	}
	if cacheDir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			base = dataDir
		}
		cacheDir = filepath.Join(base, "endfield-skport-checkin")
	}
	return dataDir, logDir, cacheDir
}

func bottomLeftPosition(w, h int) (int, int) {
	primary := mygo.Screen.PrimaryDisplay()
	work := primary.WorkArea
	if work.Width <= 0 || work.Height <= 0 {
		work = primary.Bounds
	}

	x := work.X + toastMarginX
	y := work.Y + work.Height - h - toastMarginY

	if maxX := work.X + work.Width - w; x > maxX {
		x = max(work.X, maxX)
	}
	if y < work.Y {
		y = work.Y + toastMarginY
	}
	if x == 0 && y == 0 {
		x = 1
	}

	slog.Debug("positioned toast on primary display bottom-left",
		"display", primary.Label,
		"primary", primary.Primary,
		"scale", primary.ScaleFactor,
		"work_x", work.X,
		"work_y", work.Y,
		"work_w", work.Width,
		"work_h", work.Height,
		"toast_x", x,
		"toast_y", y,
		"toast_w", w,
		"toast_h", h,
	)
	return x, y
}

func main() {
	// During `mygo generate` / `mygo build`, MyGo runs the binary solely to emit
	// TypeScript RPC bindings; skip touching user config/log directories.
	if os.Getenv("MYGO_GENERATE") != "" {
		mygo.Bind(&AppService{})
		if err := mygo.App.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "mygo generate run error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	flagAutostart := flag.Bool("autostart", false, "run in startup toast check-in mode")
	flagMock := flag.String("mock", "", "mock scenario: unsigned | signed | expired | retry")
	flagDryRun := flag.Bool("dry-run", false, "check real status but skip real POST sign-in")
	flagDebug := flag.Bool("debug", false, "enable debug logging")
	flag.Parse()

	dataDir, logDir, cacheDir := resolveAppDirs()
	logPath, logErr := logger.Init(logDir, *flagDebug)
	if logErr != nil {
		fmt.Fprintf(os.Stderr, "logger init failed: %v\n", logErr)
	}
	defer logger.Close()

	// Fallback for `go run .`: `mygo build` sets production=1 (IsDev()==false)
	// and embeds ./dist via -overlay; `mygo dev` sets MYGO_DEV_URL. Plain
	// `go run .` has IsDev()==true and MYGO_DEV_URL=="", so mount ./dist.
	if mygo.IsDev() && os.Getenv("MYGO_DEV_URL") == "" {
		if _, statErr := os.Stat(filepath.Join("dist", "index.html")); statErr == nil {
			mygo.SetFrontend(os.DirFS("dist"))
			slog.Debug("mounted local ./dist frontend for go run")
		}
	}

	secretBackend := mygoSecretBackend{mod: mygo.Secrets.Service("com.endfield.skport.checkin")}
	store, err := config.NewStore(dataDir, secretBackend)
	if err != nil {
		slog.Error("config store init failed", "err", err)
		os.Exit(1)
	}

	icons, iconErr := iconcache.New(filepath.Join(cacheDir, "icons"))
	if iconErr != nil {
		slog.Warn("icon cache init failed, falling back to remote URLs", "err", iconErr)
	}

	runMode := "real"
	mockScenario := strings.TrimSpace(*flagMock)
	if mockScenario != "" {
		runMode = "mock"
	} else if *flagDryRun {
		runMode = "dry-run"
	}

	sc, scErr := statecache.NewStore(cacheDir, runMode == "real")
	if scErr != nil {
		slog.Warn("state cache init failed", "err", scErr)
	}

	svc := &AppService{
		store:        store,
		icons:        icons,
		stateCache:   sc,
		runMode:      runMode,
		mockScenario: mockScenario,
	}

	realClient := skport.NewClient(func(updated config.Credentials) error {
		svc.refreshedFlag.Store(true)
		cfg, loadErr := store.Load()
		if loadErr != nil {
			cfg = config.DefaultConfig()
		}
		cfg.Credentials.Cred = updated.Cred
		cfg.Credentials.Token = updated.Token
		return store.Save(cfg)
	})
	svc.realClient = realClient
	svc.authCapture = authcapture.NewManager(realClient)

	switch runMode {
	case "mock":
		svc.provider = skport.NewMockClient(mockScenario)
	case "dry-run":
		svc.provider = skport.NewDryRunClient(realClient)
	default:
		svc.provider = realClient
	}

	mygo.Bind(svc)

	mygo.App.WhenReady(func() {
		if !mygo.App.RequestSingleInstanceLock() {
			slog.Warn("another instance is already running, exiting")
			mygo.App.Quit()
			return
		}

		if initCfg, loadErr := store.Load(); loadErr == nil {
			skport.SetProxyConfig(initCfg.ProxyMode, initCfg.ProxyURL)
		}

		isAutostart := *flagAutostart || mygo.App.WasOpenedAtLogin()
		svc.mu.Lock()
		svc.autostart = isAutostart
		if isAutostart {
			svc.viewMode = "toast"
		} else {
			svc.viewMode = "panel"
		}
		svc.mu.Unlock()

		slog.Info("endfield-skport-checkin ready",
			"autostart", isAutostart,
			"run_mode", runMode,
			"mock", mockScenario,
			"os", runtime.GOOS,
			"arch", runtime.GOARCH,
			"log_path", logPath,
			"config_path", store.Path(),
		)

		if isAutostart {
			if runtime.GOOS == "darwin" {
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
			}
			go runAutostartFlow(svc)
			return
		}

		openManualPanel(svc)
	})

	if err := mygo.App.Run(); err != nil {
		slog.Error("mygo app run error", "err", err)
		os.Exit(1)
	}
}

func runAutostartFlow(svc *AppService) {
	cfg, err := svc.store.Load()
	if err != nil {
		slog.Error("autostart load config failed", "err", err)
		cfg = config.DefaultConfig()
	}

	if svc.runMode != "mock" && !cfg.Credentials.IsComplete() {
		svc.mu.Lock()
		svc.authState = statecache.AuthUnbound
		svc.mu.Unlock()
		slog.Info("autostart skipped status check: credentials not configured")
		openToastWindow(svc, false)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()

	if svc.stateCache != nil {
		if cached := svc.stateCache.GetFresh(cfg.Credentials); cached != nil && cached.Status != nil {
			svc.resolveStatusIcons(ctx, cached.Status)
			svc.mu.Lock()
			svc.initStatus = cached.Status
			svc.authState = cached.AuthState
			svc.statusFromCache = true
			svc.statusExpiresAt = cached.ExpiresAt
			svc.mu.Unlock()
			slog.Info("autostart status served from 5m cache",
				"signed_today", cached.Status.SignedToday,
				"expires_at", cached.ExpiresAt.Format(time.RFC3339),
			)
			handleAutostartStatusResult(svc, cfg, cached.Status, nil)
			return
		}
	}

	retryBase := 2 * time.Second
	maxAttempts := 6
	if svc.runMode == "mock" {
		retryBase = 300 * time.Millisecond
		maxAttempts = 4
	}

	svc.refreshedFlag.Store(false)
	status, err := skport.CheckStatusWithRetry(ctx, svc.provider, cfg.Credentials, svc.resolvedLanguage(cfg), maxAttempts, retryBase)
	if err != nil {
		isExpired := errors.Is(err, skport.ErrCredentialsExpired)
		svc.mu.Lock()
		svc.initErr = err.Error()
		svc.initExpired = isExpired
		if isExpired {
			svc.authState = statecache.AuthExpired
		} else {
			svc.authState = statecache.AuthError
		}
		svc.mu.Unlock()
		slog.Error("autostart status check failed", "expired", isExpired, "err", err)
		openToastWindow(svc, false)
		return
	}

	svc.resolveStatusIcons(ctx, status)
	auth := statecache.AuthValid
	if svc.refreshedFlag.Swap(false) {
		auth = statecache.AuthRefreshed
	}
	if latestCfg, loadErr := svc.store.Load(); loadErr == nil {
		cfg = latestCfg
	}

	var expiresAt time.Time
	if svc.stateCache != nil {
		snap := svc.stateCache.Put(cfg.Credentials, auth, status, "")
		expiresAt = snap.ExpiresAt
	}

	svc.mu.Lock()
	svc.initStatus = status
	svc.authState = auth
	svc.statusFromCache = false
	svc.statusExpiresAt = expiresAt
	svc.mu.Unlock()

	slog.Info("autostart status check succeeded",
		"signed_today", status.SignedToday,
		"auth_state", auth,
		"source", status.Source,
	)

	handleAutostartStatusResult(svc, cfg, status, nil)
}

func handleAutostartStatusResult(svc *AppService, cfg config.AppConfig, status *skport.StatusResult, err error) {
	if err == nil && status != nil && status.SignedToday {
		switch cfg.SignedNotifyMode {
		case "silent":
			slog.Info("already signed today (silent mode), exiting immediately")
			mygo.App.Quit()
			return
		case "native":
			lang := svc.resolvedLanguage(cfg)
			body := tr(lang, "今日已完成终末地每日签到", "Already completed today's Endfield daily check-in")
			if status.TodayReward != nil {
				body = tr(
					lang,
					fmt.Sprintf("今日奖励：%s ×%d", status.TodayReward.Name, status.TodayReward.Count),
					fmt.Sprintf("Today's reward: %s ×%d", status.TodayReward.Name, status.TodayReward.Count),
				)
			}
			n := mygo.NewNotification(mygo.NotificationOptions{
				Title: tr(lang, "Endfield SKPORT 签到", "Endfield SKPORT Check-In"),
				Body:  body,
			})
			if nErr := n.Show(); nErr != nil {
				slog.Warn("native notification failed, falling back to toast", "err", nErr)
			} else {
				slog.Info("native notification sent for already-signed state, exiting")
				time.Sleep(350 * time.Millisecond)
				mygo.App.Quit()
				return
			}
		}
	}

	openToastWindow(svc, false)
}

func openToastWindow(svc *AppService, fromPanel bool) {
	x, y := bottomLeftPosition(toastWidth, toastHeight)
	url := "/?view=toast"
	if fromPanel {
		url = "/?view=toast&from=panel"
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Endfield SKPORT Check-In",
		URL:             url,
		X:               x,
		Y:               y,
		Width:           toastWidth,
		Height:          toastHeight,
		Frameless:       true,
		Transparent:     true,
		Panel:           runtime.GOOS == "darwin", // On Windows 11, Panel triggers DWMWCP_ROUND which draws an outer border + shadow around transparent windows.
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableResize:   true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableShadow:   true,
		CornerRadius:    0,
		BackgroundColor: "#00000000",
	})
	configureToastWindowPlatform(win)
	win.OnClosed(func() {
		svc.mu.Lock()
		isFromPanel := svc.toastFromPanel
		hasPanel := svc.panelWin != nil && !svc.panelWin.IsDestroyed()
		isSwitching := svc.switching || svc.viewMode == "panel"
		if svc.toastWin == win {
			svc.toastWin = nil
			svc.toastFromPanel = false
		}
		svc.mu.Unlock()

		if isFromPanel || hasPanel || isSwitching {
			slog.Debug("toast window closed while panel active")
			svc.emitStateSync("", "")
			return
		}
		slog.Info("toast window closed, quitting app")
		logger.Close()
		mygo.App.Quit()
	})

	svc.mu.Lock()
	svc.toastWin = win
	svc.toastFromPanel = fromPanel
	svc.mu.Unlock()
}

func openManualPanel(svc *AppService) {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "ENDFIELD // SKPORT CHECK-IN",
		URL:             "/?view=panel",
		Width:           panelWidth,
		Height:          panelHeight,
		MinWidth:        440,
		MinHeight:       520,
		DisableMaximize: true,
		BackgroundColor: "#ffffff",
	})
	win.OnClosed(func() {
		if svc.authCapture != nil {
			svc.authCapture.Close()
		}
		svc.mu.Lock()
		toast := svc.toastWin
		svc.toastWin = nil
		svc.toastFromPanel = false
		svc.panelWin = nil
		svc.mu.Unlock()
		if toast != nil && !toast.IsDestroyed() {
			toast.Close()
		}
		slog.Info("manual panel window closed, quitting app")
		logger.Close()
		mygo.App.Quit()
	})

	svc.mu.Lock()
	svc.panelWin = win
	svc.mu.Unlock()
}
