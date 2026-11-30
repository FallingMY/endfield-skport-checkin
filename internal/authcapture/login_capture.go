package authcapture

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"endfield-skport-checkin/internal/logger"
	"endfield-skport-checkin/internal/skport"
)

const (
	SkportSignInURL  = "https://game.skport.com/endfield/sign-in"
	LoginSessionName = "skport-auth"
)

// preloadCaptureScript passively mirrors cred & token from SKPORT's own
// generate_cred_by_code / auth/refresh JSON responses into window.__efAuthCapture.
// The login page is NOT added to TrustedOrigins and cannot invoke Go RPCs.
const preloadCaptureScript = `(function () {
  if (window.__efCaptureInstalled) return;
  window.__efCaptureInstalled = true;
  window.__efAuthCapture = { cred: "", token: "" };

  function inspectPayload(url, data) {
    if (!url || !data || typeof data !== "object") return;
    if (url.indexOf("/web/v1/user/auth/generate_cred_by_code") === -1 &&
        url.indexOf("/web/v1/auth/refresh") === -1) {
      return;
    }
    var d = data.data && typeof data.data === "object" ? data.data : data;
    if (typeof d.cred === "string" && d.cred) window.__efAuthCapture.cred = d.cred;
    if (typeof d.token === "string" && d.token) window.__efAuthCapture.token = d.token;
    if (typeof d.newToken === "string" && d.newToken) window.__efAuthCapture.token = d.newToken;
  }

  var origFetch = window.fetch;
  if (typeof origFetch === "function") {
    window.fetch = function (input, init) {
      var url = typeof input === "string" ? input : (input && input.url) || "";
      return origFetch.apply(this, arguments).then(function (resp) {
        try {
          if (url.indexOf("zonai.skport.com") !== -1) {
            resp.clone().json().then(function (json) { inspectPayload(url, json); }).catch(function () {});
          }
        } catch (_) {}
        return resp;
      });
    };
  }

  var origOpen = XMLHttpRequest.prototype.open;
  var origSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.open = function (method, url) {
    this.__efUrl = typeof url === "string" ? url : "";
    return origOpen.apply(this, arguments);
  };
  XMLHttpRequest.prototype.send = function () {
    this.addEventListener("load", function () {
      try {
        if (this.__efUrl && this.__efUrl.indexOf("zonai.skport.com") !== -1 && this.responseText) {
          inspectPayload(this.__efUrl, JSON.parse(this.responseText));
        }
      } catch (_) {}
    });
    return origSend.apply(this, arguments);
  };
})();`

const readStorageScript = `(function () {
  var cap = window.__efAuthCapture || {};
  var cred = cap.cred || "";
  var token = cap.token || "";
  try {
    if (!cred) cred = localStorage.getItem("SK_OAUTH_CRED_KEY") || "";
    if (!token) token = localStorage.getItem("SK_OAUTH_CRED_TOKEN_KEY") || localStorage.getItem("SK_TOKEN_CACHE_KEY") || "";
  } catch (_) {}
  if (!cred) {
    try {
      var m = document.cookie.match(/(?:^|;\s*)SK_OAUTH_CRED_KEY=([^;]+)/);
      if (m) cred = decodeURIComponent(m[1]);
    } catch (_) {}
  }
  return JSON.stringify({ cred: cred, token: token, href: location.href });
})();`

// Result carries verified SKPORT credentials and discovered Endfield roles.
type Result struct {
	Cred  string
	Token string
	Roles []skport.BindingRole
}

// Callbacks notifies the host app of login capture lifecycle events.
type Callbacks struct {
	OnOpened        func()
	OnFetchingRoles func()
	OnSuccess       func(Result)
	OnCancelled     func()
	OnError         func(error)
}

// Manager owns the persistent login session and the single active login window.
type Manager struct {
	mu      sync.Mutex
	session *mygo.Session
	client  *skport.Client
	win     *mygo.Window
	cancel  context.CancelFunc
}

// NewManager initializes the persistent isolated login session ("skport-auth").
func NewManager(client *skport.Client) *Manager {
	return &Manager{
		session: mygo.NewSession(LoginSessionName),
		client:  client,
	}
}

// ClearSession wipes all cookies and storage in the isolated login session.
func (m *Manager) ClearSession() error {
	m.Close()
	if err := m.session.ClearData(mygo.SiteDataAll); err != nil {
		return err
	}
	slog.Info("cleared isolated skport login session data")
	return nil
}

// Close closes the active login window if one is open.
func (m *Manager) Close() {
	m.mu.Lock()
	win := m.win
	cancel := m.cancel
	m.win = nil
	m.cancel = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if win != nil {
		win.Close()
	}
}

// Start opens the embedded SKPORT sign-in window and polls for verified
// credentials. Known-expired credentials are ignored until the user signs in
// again and yields a fresh valid pair.
func (m *Manager) Start(language string, cb Callbacks) error {
	m.mu.Lock()
	if m.win != nil {
		existing := m.win
		m.mu.Unlock()
		existing.Focus()
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "登录 SKPORT · 自动获取终末地凭据",
		URL:       SkportSignInURL,
		Width:     1000,
		Height:    700,
		MinWidth:  780,
		MinHeight: 560,
		Page: mygo.PageOptions{
			Session:       m.session,
			PreloadScript: preloadCaptureScript,
			UserAgent:     skport.DefaultUserAgent,
		},
	})

	// Allow official OAuth popups (same isolated session) triggered by user click.
	if page := win.Page(); page != nil {
		page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
			if !req.UserInitiated {
				return nil
			}
			w := req.Width
			h := req.Height
			if w <= 0 {
				w = 540
			}
			if h <= 0 {
				h = 660
			}
			return &mygo.WindowOptions{
				Title:  "SKPORT 账号授权",
				Width:  w,
				Height: h,
				Page: mygo.PageOptions{
					Session:   m.session,
					UserAgent: skport.DefaultUserAgent,
				},
			}
		})
	}

	m.win = win
	m.cancel = cancel
	m.mu.Unlock()

	completed := false
	var doneMu sync.Mutex
	markDone := func() bool {
		doneMu.Lock()
		defer doneMu.Unlock()
		if completed {
			return false
		}
		completed = true
		return true
	}

	win.OnClosed(func() {
		m.mu.Lock()
		if m.win == win {
			m.win = nil
			m.cancel = nil
		}
		m.mu.Unlock()
		cancel()
		if markDone() && cb.OnCancelled != nil {
			slog.Info("embedded skport login window closed by user")
			cb.OnCancelled()
		}
	})

	if cb.OnOpened != nil {
		cb.OnOpened()
	}
	slog.Info("opened embedded skport login window", "url", SkportSignInURL)

	go m.pollUntilCaptured(ctx, win, language, markDone, cb)
	return nil
}

func (m *Manager) pollUntilCaptured(
	ctx context.Context,
	win *mygo.Window,
	language string,
	markDone func() bool,
	cb Callbacks,
) {
	ticker := time.NewTicker(650 * time.Millisecond)
	defer ticker.Stop()

	failedPairs := map[string]bool{}
	triedAcctTokens := map[string]bool{}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		cred, token, acctToken := m.probeCredentials(ctx, win)

		// Fallback: exchange ACCOUNT_TOKEN cookie if page hasn't populated cred/token yet.
		if (cred == "" || token == "") && acctToken != "" && !triedAcctTokens[acctToken] {
			triedAcctTokens[acctToken] = true
			if exCred, exTok, err := m.client.ExchangeAccountToken(ctx, acctToken); err == nil {
				cred, token = exCred, exTok
			} else {
				slog.Debug("account_token exchange skipped/failed", "err", err)
			}
		}

		if cred == "" || token == "" {
			continue
		}

		pairKey := cred + ":" + token
		if failedPairs[pairKey] {
			continue
		}

		slog.Info("captured candidate skport credentials from login window, verifying via player/binding",
			"cred", logger.MaskSecret(cred),
			"token", logger.MaskSecret(token),
		)
		if cb.OnFetchingRoles != nil {
			cb.OnFetchingRoles()
		}

		roles, err := m.client.FetchBindingRoles(ctx, cred, token, language)
		if err != nil {
			if errors.Is(err, skport.ErrCredentialsExpired) {
				// Stale credentials left over in persistent storage: ignore and keep waiting
				// for the user to finish signing in again.
				slog.Warn("captured stale/expired credentials in persistent login session, waiting for fresh sign-in")
				failedPairs[pairKey] = true
				continue
			}
			slog.Error("failed to verify captured credentials via player/binding", "err", err)
			failedPairs[pairKey] = true
			if cb.OnError != nil {
				cb.OnError(err)
			}
			continue
		}

		if !markDone() {
			return
		}

		// Close login window cleanly without firing OnCancelled.
		m.Close()

		if cb.OnSuccess != nil {
			cb.OnSuccess(Result{
				Cred:  cred,
				Token: token,
				Roles: roles,
			})
		}
		return
	}
}

func (m *Manager) probeCredentials(ctx context.Context, win *mygo.Window) (cred, token, acctToken string) {
	// 1. Evaluate page storage & preload capture cache on game.skport.com.
	if page := win.Page(); page != nil {
		evalCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		val, err := page.EvalContext(evalCtx, readStorageScript)
		cancel()
		if err == nil {
			if rawStr, ok := val.(string); ok && strings.HasPrefix(rawStr, "{") {
				var parsed struct {
					Cred  string `json:"cred"`
					Token string `json:"token"`
					Href  string `json:"href"`
				}
				if json.Unmarshal([]byte(rawStr), &parsed) == nil {
					cred = strings.TrimSpace(parsed.Cred)
					token = strings.TrimSpace(parsed.Token)
				}
			}
		}
	}

	// 2. Inspect isolated session cookies for SK_OAUTH_CRED_KEY and ACCOUNT_TOKEN.
	if cookies, err := m.session.Cookies.List(mygo.CookieFilter{Domain: "skport.com"}); err == nil {
		for _, c := range cookies {
			switch c.Name {
			case "SK_OAUTH_CRED_KEY":
				if cred == "" && strings.TrimSpace(c.Value) != "" {
					cred = strings.TrimSpace(c.Value)
				}
			case "ACCOUNT_TOKEN":
				if acctToken == "" && strings.TrimSpace(c.Value) != "" {
					acctToken = strings.TrimSpace(c.Value)
				}
			}
		}
	}
	if acctToken == "" {
		if cookies, err := m.session.Cookies.List(mygo.CookieFilter{Domain: "gryphline.com"}); err == nil {
			for _, c := range cookies {
				if c.Name == "ACCOUNT_TOKEN" && strings.TrimSpace(c.Value) != "" {
					acctToken = strings.TrimSpace(c.Value)
					break
				}
			}
		}
	}

	return cred, token, acctToken
}
