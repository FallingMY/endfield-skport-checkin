package skport

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"endfield-skport-checkin/internal/config"
	"endfield-skport-checkin/internal/logger"
)

const (
	DefaultBaseURL         = "https://zonai.skport.com"
	DefaultGryphlineURL    = "https://as.gryphline.com"
	GryphlineGrantPath     = "/user/oauth2/v2/grant"
	GryphlineAppCode       = "6eb76d4e13aa36e6"
	GenerateCredByCodePath = "/web/v1/user/auth/generate_cred_by_code"
	PlayerBindingPath      = "/api/v1/game/player/binding"
	AttendancePath         = "/web/v1/game/endfield/attendance"
	AttendanceRecordPath   = "/web/v1/game/endfield/attendance/record"
	RefreshPath            = "/web/v1/auth/refresh"
	EndfieldGameID         = 3
	DefaultPlatform        = "3"
	DefaultVName           = "1.0.0"
	DefaultLanguage        = "zh_Hans"
	DefaultUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36 Edg/147.0.0.0"
	defaultRequestTimeout  = 15 * time.Second
)

var (
	// ErrCredentialsExpired indicates HTTP 401 or SKPORT business code 10000/10003.
	ErrCredentialsExpired = errors.New("skport credentials expired")
	// cnLocation matches UTC+8 used by SKPORT daily reset logic.
	cnLocation = time.FixedZone("UTC+8", 8*3600)
)

// RewardItem represents an attendance reward item.
type RewardItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Icon  string `json:"icon,omitempty"`
}

// StatusResult describes today's attendance status.
type StatusResult struct {
	SignedToday  bool         `json:"signedToday"`
	TodayReward  *RewardItem  `json:"todayReward,omitempty"`
	TodayRewards []RewardItem `json:"todayRewards,omitempty"`
	CheckedAt    string       `json:"checkedAt"`
	Source       string       `json:"source"` // "real" | "mock" | "dry-run"
}

// SignInResult describes the outcome of a sign-in request.
type SignInResult struct {
	AlreadySigned  bool         `json:"alreadySigned"`
	DryRun         bool         `json:"dryRun"`
	Awards         []RewardItem `json:"awards,omitempty"`
	TomorrowAwards []RewardItem `json:"tomorrowAwards,omitempty"`
	Message        string       `json:"message"`
	SignedAt       string       `json:"signedAt"`
	Source         string       `json:"source"` // "real" | "mock" | "dry-run"
}

// Provider abstracts real, mock, and dry-run SKPORT operations.
type Provider interface {
	CheckStatus(ctx context.Context, creds config.Credentials, language string) (*StatusResult, error)
	SignIn(ctx context.Context, creds config.Credentials, language string) (*SignInResult, error)
}

// RefreshCallback is invoked when SKPORT returns refreshed credentials.
type RefreshCallback func(updated config.Credentials) error

// BindingRole represents an Arknights: Endfield character discovered via
// GET /api/v1/game/player/binding.
type BindingRole struct {
	RoleID     string `json:"roleId"`
	ServerID   string `json:"serverId"`
	ServerName string `json:"serverName"`
	Nickname   string `json:"nickname"`
	Level      int    `json:"level"`
	IsDefault  bool   `json:"isDefault"`
}

// Client is the production SKPORT HTTP client ported 1:1 from tool_skport.py.
type Client struct {
	BaseURL      string
	GryphlineURL string
	HTTPClient   *http.Client
	Now          func() time.Time
	OnRefresh    RefreshCallback
}

// NewClient constructs a Client pointing at zonai.skport.com.
// Leaving HTTPClient nil lets requestJSON/postSimpleJSON use the shared
// proxy-aware HTTP client (supporting system, manual, and direct proxy modes).
func NewClient(onRefresh RefreshCallback) *Client {
	return &Client{
		BaseURL:      DefaultBaseURL,
		GryphlineURL: DefaultGryphlineURL,
		Now:          time.Now,
		OnRefresh:    onRefresh,
	}
}

// BuildGameRole builds the sk-game-role header value: 3_{game_id}_{server}.
func BuildGameRole(gameID, server string) string {
	return fmt.Sprintf("3_%s_%s", strings.TrimSpace(gameID), strings.TrimSpace(server))
}

// signHeaderPayload strictly preserves key order: platform, timestamp, dId, vName.
type signHeaderPayload struct {
	Platform  string `json:"platform"`
	Timestamp string `json:"timestamp"`
	DID       string `json:"dId"`
	VName     string `json:"vName"`
}

// GenerateSign computes the SKPORT request signature matching tool_skport.py.
func GenerateSign(path, method, timestamp, query, body, token string) string {
	var b strings.Builder
	b.WriteString(path)
	if strings.EqualFold(method, http.MethodGet) {
		b.WriteString(query)
	} else {
		b.WriteString(body)
	}
	if timestamp != "" {
		b.WriteString(timestamp)
	}

	hdrJSON, _ := json.Marshal(signHeaderPayload{
		Platform:  DefaultPlatform,
		Timestamp: timestamp,
		DID:       "",
		VName:     DefaultVName,
	})
	b.Write(hdrJSON)

	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte(b.String()))
	hmacHex := hex.EncodeToString(mac.Sum(nil))

	sum := md5.Sum([]byte(hmacHex))
	return hex.EncodeToString(sum[:])
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return DefaultBaseURL
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return defaultSystemProxyClient
}

var defaultSystemProxyClient = newSystemProxyHTTPClient()

func newSystemProxyHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = ResolveProxy
	return &http.Client{
		Timeout:   defaultRequestTimeout,
		Transport: tr,
	}
}

func describeProxy(req *http.Request) string {
	if u, err := ResolveProxy(req); err == nil && u != nil {
		return u.Redacted()
	}
	return "direct"
}

type apiPayload struct {
	HTTPStatus int
	Code       *int
	Message    string
	Raw        string
	Data       map[string]any
	Full       map[string]any
}

func (p *apiPayload) codeOr(def int) int {
	if p == nil || p.Code == nil {
		return def
	}
	return *p.Code
}

func (p *apiPayload) formatError(prefix string) string {
	parts := []string{prefix}
	if p.Code != nil {
		parts = append(parts, fmt.Sprintf("code=%d", *p.Code))
	}
	if p.Message != "" {
		parts = append(parts, fmt.Sprintf("message=%s", p.Message))
	}
	if p.Raw != "" {
		parts = append(parts, fmt.Sprintf("raw=%s", truncate(p.Raw, 160)))
	}
	return strings.Join(parts, "; ")
}

func (p *apiPayload) formatFriendlyError(prefix, language string) string {
	if p != nil && p.HTTPStatus == http.StatusNotFound && p.codeOr(0) == -1 {
		if language == "en_US" {
			return "SKPORT returned an HTML 404 page (usually geo-blocked on a direct connection — make sure your system proxy is running and retry)"
		}
		return "SKPORT 返回 404 页面（通常为未走代理直连触发地区限制，请确认系统代理已开启后重试）"
	}
	return p.formatError(prefix)
}

func (c *Client) requestJSON(
	ctx context.Context,
	method string,
	path string,
	creds config.Credentials,
	bodyText string,
	query string,
	language string,
	contentType string,
	retryTag string,
) (*apiPayload, error) {
	if language == "" {
		language = DefaultLanguage
	}
	if contentType == "" {
		contentType = "application/json;charset=UTF-8"
	}

	ts := strconv.FormatInt(c.now().Unix(), 10)
	sign := GenerateSign(path, method, ts, query, bodyText, creds.Token)
	gameRole := BuildGameRole(creds.GameID, creds.Server)

	fullURL := c.baseURL() + path
	if query != "" {
		fullURL += "?" + query
	}

	var reqBody io.Reader
	if strings.EqualFold(method, http.MethodPost) && bodyText != "" {
		reqBody = bytes.NewBufferString(bodyText)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, reqBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", "https://game.skport.com")
	req.Header.Set("Referer", "https://game.skport.com/")
	req.Header.Set("cred", creds.Cred)
	req.Header.Set("sign", sign)
	req.Header.Set("timestamp", ts)
	req.Header.Set("vname", DefaultVName)
	req.Header.Set("platform", DefaultPlatform)
	req.Header.Set("sk-language", language)
	if creds.GameID != "" && creds.Server != "" {
		req.Header.Set("sk-game-role", gameRole)
	}

	proxyUsed := "custom"
	if c.HTTPClient == nil {
		proxyUsed = describeProxy(req)
	}

	start := time.Now()
	resp, err := c.httpClient().Do(req)
	if err != nil && c.HTTPClient == nil && proxyUsed != "direct" && !strings.HasSuffix(retryTag, "_direct") {
		slog.Warn("skport proxy request failed, retrying direct connection",
			"method", method,
			"path", path,
			"proxy", proxyUsed,
			"err", err,
		)
		directClient := &http.Client{
			Timeout:   defaultRequestTimeout,
			Transport: &http.Transport{Proxy: nil},
		}
		var directBody io.Reader
		if strings.EqualFold(method, http.MethodPost) && bodyText != "" {
			directBody = bytes.NewBufferString(bodyText)
		}
		if directReq, rErr := http.NewRequestWithContext(ctx, method, fullURL, directBody); rErr == nil {
			directReq.Header = req.Header.Clone()
			if dResp, dErr := directClient.Do(directReq); dErr == nil {
				resp = dResp
				err = nil
				proxyUsed = "direct_fallback"
				retryTag += "_direct"
			} else {
				err = dErr
			}
		}
	}
	if err != nil {
		slog.Error("skport http request failed",
			"method", method,
			"path", path,
			"proxy", proxyUsed,
			"cred", logger.MaskSecret(creds.Cred),
			"token", logger.MaskSecret(creds.Token),
			"game_role", gameRole,
			"duration_ms", time.Since(start).Milliseconds(),
			"err", err,
		)
		return nil, err
	}
	defer resp.Body.Close()

	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	rawStr := string(rawBytes)

	out := &apiPayload{
		HTTPStatus: resp.StatusCode,
	}

	var decoded map[string]any
	if err := json.Unmarshal(rawBytes, &decoded); err != nil {
		neg := -1
		out.Code = &neg
		out.Message = fmt.Sprintf("非 JSON 响应，HTTP=%d", resp.StatusCode)
		out.Raw = truncate(rawStr, 500)
	} else {
		out.Full = decoded
		if v, ok := asInt(decoded["code"]); ok {
			out.Code = &v
		}
		if s, ok := decoded["message"].(string); ok {
			out.Message = s
		}
		if d, ok := decoded["data"].(map[string]any); ok {
			out.Data = d
		}
	}

	slog.Info("skport http response",
		"method", method,
		"path", path,
		"tag", retryTag,
		"proxy", proxyUsed,
		"http_status", resp.StatusCode,
		"biz_code", out.codeOr(-999),
		"biz_message", out.Message,
		"content_type", contentType,
		"duration_ms", time.Since(start).Milliseconds(),
		"raw_excerpt", truncate(strings.ReplaceAll(rawStr, "\n", "\\n"), 300),
	)

	// Retry once with plain application/json if server rejects charset Content-Type.
	if strings.EqualFold(method, http.MethodPost) &&
		resp.StatusCode == http.StatusBadRequest &&
		strings.Contains(out.Message, "Content-Type") &&
		contentType != "application/json" {
		slog.Warn("skport content-type fallback retry",
			"path", path,
			"from", contentType,
			"to", "application/json",
		)
		return c.requestJSON(ctx, method, path, creds, bodyText, query, language, "application/json", retryTag+"_ct_retry")
	}

	return out, nil
}

func shouldRefresh(p *apiPayload) bool {
	return p.HTTPStatus == http.StatusUnauthorized || p.codeOr(0) == 10003
}

func (c *Client) refreshCredentials(ctx context.Context, creds config.Credentials, language string) (config.Credentials, bool) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		p, err := c.requestJSON(ctx, method, RefreshPath, creds, "", "", language, "", "refresh_"+strings.ToLower(method))
		if err != nil {
			continue
		}
		if p.HTTPStatus == http.StatusUnauthorized || p.codeOr(-1) != 0 {
			continue
		}
		newToken := extractFirstString(p, "token", "newToken", "authToken")
		if newToken == "" {
			continue
		}
		newCred := extractFirstString(p, "cred", "newCred")
		if newCred == "" {
			newCred = creds.Cred
		}
		updated := creds
		updated.Cred = newCred
		updated.Token = newToken
		slog.Info("skport credentials refreshed",
			"method", method,
			"cred", logger.MaskSecret(updated.Cred),
			"token", logger.MaskSecret(updated.Token),
		)
		return updated, true
	}
	return creds, false
}

func (c *Client) requestWithRefresh(
	ctx context.Context,
	method string,
	path string,
	creds *config.Credentials,
	language string,
) (*apiPayload, error) {
	p, err := c.requestJSON(ctx, method, path, *creds, "", "", language, "", "first")
	if err != nil {
		return nil, err
	}
	if !shouldRefresh(p) {
		return p, nil
	}

	slog.Warn("skport auth expired, attempting refresh",
		"http_status", p.HTTPStatus,
		"biz_code", p.codeOr(-999),
	)
	updated, ok := c.refreshCredentials(ctx, *creds, language)
	if !ok {
		return p, fmt.Errorf("%w: %s", ErrCredentialsExpired, p.formatError("SKPORT refresh 失败"))
	}
	*creds = updated
	if c.OnRefresh != nil {
		if saveErr := c.OnRefresh(updated); saveErr != nil {
			slog.Error("failed to persist refreshed skport credentials", "err", saveErr)
		}
	}

	return c.requestJSON(ctx, method, path, *creds, "", "", language, "", "after_refresh")
}

// CheckStatus queries GET /web/v1/game/endfield/attendance/record and determines
// whether today (UTC+8) has already been signed in.
func (c *Client) CheckStatus(ctx context.Context, creds config.Credentials, language string) (*StatusResult, error) {
	p, err := c.requestWithRefresh(ctx, http.MethodGet, AttendanceRecordPath, &creds, language)
	if err != nil {
		return nil, err
	}
	if p.codeOr(0) == 10000 || p.codeOr(0) == 10003 {
		return nil, fmt.Errorf("%w: %s", ErrCredentialsExpired, p.formatError("SKPORT 凭据已过期"))
	}
	if p.HTTPStatus >= 400 || p.codeOr(-1) != 0 {
		return nil, errors.New(p.formatFriendlyError("SKPORT 状态查询失败", language))
	}

	signed, rewards := parseTodayStatusFromRecord(p.Data, c.now())
	var first *RewardItem
	if len(rewards) > 0 {
		r := rewards[0]
		first = &r
	}
	return &StatusResult{
		SignedToday:  signed,
		TodayReward:  first,
		TodayRewards: rewards,
		CheckedAt:    c.now().In(cnLocation).Format(time.RFC3339),
		Source:       "real",
	}, nil
}

// SignIn calls POST /web/v1/game/endfield/attendance.
func (c *Client) SignIn(ctx context.Context, creds config.Credentials, language string) (*SignInResult, error) {
	p, err := c.requestWithRefresh(ctx, http.MethodPost, AttendancePath, &creds, language)
	if err != nil {
		return nil, err
	}

	nowStr := c.now().In(cnLocation).Format(time.RFC3339)

	// 10001 = already signed in today
	if p.codeOr(-1) == 10001 {
		res := &SignInResult{
			AlreadySigned: true,
			Message:       "今日已完成签到",
			SignedAt:      nowStr,
			Source:        "real",
		}
		if recPayload, recErr := c.requestWithRefresh(ctx, http.MethodGet, AttendanceRecordPath, &creds, language); recErr == nil && recPayload.codeOr(-1) == 0 {
			if _, rewards := parseTodayStatusFromRecord(recPayload.Data, c.now()); len(rewards) > 0 {
				res.Awards = rewards
			}
		}
		return res, nil
	}

	if p.codeOr(-1) == 0 {
		res := &SignInResult{
			AlreadySigned: false,
			Message:       "今日签到成功",
			SignedAt:      nowStr,
			Source:        "real",
		}
		if p.Data != nil {
			resMap, _ := p.Data["resourceInfoMap"].(map[string]any)
			res.Awards = extractAwards(p.Data["awardIds"], resMap)
			res.TomorrowAwards = extractAwards(p.Data["tomorrowAwardIds"], resMap)
			if len(res.Awards) == 0 && len(res.TomorrowAwards) == 0 {
				if hasToday, ok := p.Data["hasToday"].(bool); ok && hasToday {
					res.AlreadySigned = true
					res.Message = "今日已完成签到"
				}
			}
		}
		return res, nil
	}

	if p.codeOr(0) == 10000 || p.codeOr(0) == 10003 {
		return nil, fmt.Errorf("%w: %s", ErrCredentialsExpired, p.formatError("SKPORT 凭据已过期"))
	}
	return nil, errors.New(p.formatFriendlyError("SKPORT 签到失败", language))
}

// FetchBindingRoles queries GET /api/v1/game/player/binding using cred & token
// and returns all bound Arknights: Endfield (gameId=3) roles.
func (c *Client) FetchBindingRoles(ctx context.Context, cred, token, language string) ([]BindingRole, error) {
	creds := config.Credentials{
		Cred:  strings.TrimSpace(cred),
		Token: strings.TrimSpace(token),
	}
	if creds.Cred == "" || creds.Token == "" {
		return nil, errors.New("缺少 cred 或 token，无法查询绑定角色")
	}

	p, err := c.requestJSON(ctx, http.MethodGet, PlayerBindingPath, creds, "", "", language, "", "binding")
	if err != nil {
		return nil, err
	}
	if p.HTTPStatus == http.StatusUnauthorized || p.codeOr(0) == 10000 || p.codeOr(0) == 10003 {
		return nil, fmt.Errorf("%w: %s", ErrCredentialsExpired, p.formatError("SKPORT 角色列表查询鉴权失败"))
	}
	if p.HTTPStatus >= 400 || p.codeOr(-1) != 0 {
		return nil, errors.New(p.formatFriendlyError("SKPORT 角色列表查询失败", language))
	}

	roles := parseEndfieldBindingRoles(p.Data)
	slog.Info("fetched skport endfield binding roles", "count", len(roles))
	return roles, nil
}

// ExchangeAccountToken exchanges a Gryphline ACCOUNT_TOKEN cookie for SKPORT
// cred & token via /user/oauth2/v2/grant -> /web/v1/user/auth/generate_cred_by_code.
func (c *Client) ExchangeAccountToken(ctx context.Context, accountToken string) (cred string, token string, err error) {
	accountToken = strings.TrimSpace(accountToken)
	if accountToken == "" {
		return "", "", errors.New("account token 为空")
	}

	gryphBase := c.GryphlineURL
	if gryphBase == "" {
		gryphBase = DefaultGryphlineURL
	}
	gryphBase = strings.TrimRight(gryphBase, "/")

	// Step 1: POST /user/oauth2/v2/grant
	grantReqBody, _ := json.Marshal(map[string]any{
		"token":   accountToken,
		"appCode": GryphlineAppCode,
		"type":    0,
	})
	grantResp, err := c.postSimpleJSON(ctx, gryphBase+GryphlineGrantPath, grantReqBody)
	if err != nil {
		return "", "", fmt.Errorf("gryphline grant failed: %w", err)
	}
	if status, ok := asInt(grantResp["status"]); !ok || status != 0 {
		return "", "", fmt.Errorf("gryphline grant rejected: status=%v msg=%v", grantResp["status"], grantResp["msg"])
	}
	grantData, _ := grantResp["data"].(map[string]any)
	oauthCode, _ := grantData["code"].(string)
	if oauthCode == "" {
		return "", "", errors.New("gryphline grant 未返回 oauth code")
	}

	// Step 2: POST /web/v1/user/auth/generate_cred_by_code
	credReqBody, _ := json.Marshal(map[string]any{
		"kind": 1,
		"code": oauthCode,
	})
	credResp, err := c.postSimpleJSON(ctx, c.baseURL()+GenerateCredByCodePath, credReqBody)
	if err != nil {
		return "", "", fmt.Errorf("generate_cred_by_code failed: %w", err)
	}
	if code, ok := asInt(credResp["code"]); !ok || code != 0 {
		return "", "", fmt.Errorf("generate_cred_by_code rejected: code=%v message=%v", credResp["code"], credResp["message"])
	}
	credData, _ := credResp["data"].(map[string]any)
	cred, _ = credData["cred"].(string)
	token, _ = credData["token"].(string)
	if cred == "" || token == "" {
		return "", "", errors.New("generate_cred_by_code 未返回完整 cred/token")
	}

	slog.Info("exchanged account_token for skport cred & token",
		"cred", logger.MaskSecret(cred),
		"token", logger.MaskSecret(token),
	)
	return cred, token, nil
}

func (c *Client) postSimpleJSON(ctx context.Context, fullURL string, body []byte) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", "https://game.skport.com")
	req.Header.Set("Referer", "https://game.skport.com/")

	proxyUsed := "custom"
	if c.HTTPClient == nil {
		proxyUsed = describeProxy(req)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil && c.HTTPClient == nil && proxyUsed != "direct" {
		direct := &http.Client{Timeout: defaultRequestTimeout, Transport: &http.Transport{Proxy: nil}}
		if dReq, rErr := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(body)); rErr == nil {
			dReq.Header = req.Header.Clone()
			if dResp, dErr := direct.Do(dReq); dErr == nil {
				resp = dResp
				err = nil
			} else {
				err = dErr
			}
		}
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("non-json response HTTP=%d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	return out, nil
}

func parseEndfieldBindingRoles(data map[string]any) []BindingRole {
	if data == nil {
		return nil
	}
	list, _ := data["list"].([]any)
	seen := map[string]bool{}
	var roles []BindingRole

	addRole := func(rm map[string]any) {
		if rm == nil {
			return
		}
		roleID := strings.TrimSpace(fmt.Sprint(rm["roleId"]))
		serverID := strings.TrimSpace(fmt.Sprint(rm["serverId"]))
		if roleID == "" || roleID == "<nil>" || (serverID != "2" && serverID != "3") {
			return
		}
		key := roleID + "_" + serverID
		if seen[key] {
			return
		}
		seen[key] = true
		nick, _ := rm["nickname"].(string)
		serverName, _ := rm["serverName"].(string)
		if serverName == "" {
			if serverID == "3" {
				serverName = "Americas / Europe"
			} else {
				serverName = "Asia"
			}
		}
		level, _ := asInt(rm["level"])
		isDef, _ := rm["isDefault"].(bool)
		roles = append(roles, BindingRole{
			RoleID:     roleID,
			ServerID:   serverID,
			ServerName: serverName,
			Nickname:   nick,
			Level:      level,
			IsDefault:  isDef,
		})
	}

	for _, appRaw := range list {
		appObj, ok := appRaw.(map[string]any)
		if !ok {
			continue
		}
		bindings, _ := appObj["bindingList"].([]any)
		for _, bRaw := range bindings {
			bObj, ok := bRaw.(map[string]any)
			if !ok {
				continue
			}
			gid, _ := asInt(bObj["gameId"])
			if gid != EndfieldGameID {
				continue
			}
			if roleList, ok := bObj["roles"].([]any); ok {
				for _, rRaw := range roleList {
					if rm, ok := rRaw.(map[string]any); ok {
						addRole(rm)
					}
				}
			}
			if defRole, ok := bObj["defaultRole"].(map[string]any); ok {
				addRole(defRole)
			}
		}
	}
	return roles
}

// CheckStatusWithRetry wraps Provider.CheckStatus with exponential-like retry
// to survive delayed Wi-Fi connections right after system boot.
func CheckStatusWithRetry(
	ctx context.Context,
	provider Provider,
	creds config.Credentials,
	language string,
	maxAttempts int,
	baseDelay time.Duration,
) (*StatusResult, error) {
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		res, err := provider.CheckStatus(ctx, creds, language)
		if err == nil {
			if attempt > 1 {
				slog.Info("skport status check recovered after retry", "attempt", attempt)
			}
			return res, nil
		}
		lastErr = err
		// Do not retry auth expiration errors.
		if errors.Is(err, ErrCredentialsExpired) {
			return nil, err
		}
		if attempt < maxAttempts {
			wait := baseDelay * time.Duration(attempt)
			slog.Warn("skport status check failed, retrying",
				"attempt", attempt,
				"max_attempts", maxAttempts,
				"wait_ms", wait.Milliseconds(),
				"err", err,
			)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
	}
	return nil, lastErr
}

func parseTodayStatusFromRecord(data map[string]any, now time.Time) (bool, []RewardItem) {
	if data == nil {
		return false, nil
	}
	records, _ := data["records"].([]any)
	resMap, _ := data["resourceInfoMap"].(map[string]any)

	todayY, todayM, todayD := now.In(cnLocation).Date()
	var rewards []RewardItem

	for _, item := range records {
		rec, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tsVal, ok := parseTimestamp(rec["ts"])
		if !ok {
			continue
		}
		if tsVal > 9999999999 {
			tsVal /= 1000
		}
		recY, recM, recD := time.Unix(tsVal, 0).In(cnLocation).Date()
		if recY == todayY && recM == todayM && recD == todayD {
			awardID := fmt.Sprint(rec["awardId"])
			rewards = append(rewards, lookupReward(awardID, resMap))
		}
	}
	return len(rewards) > 0, rewards
}

func extractAwards(rawList any, resMap map[string]any) []RewardItem {
	items, ok := rawList.([]any)
	if !ok || len(items) == 0 {
		return nil
	}
	out := make([]RewardItem, 0, len(items))
	for _, entry := range items {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		id := fmt.Sprint(m["id"])
		if id == "" || id == "<nil>" {
			continue
		}
		out = append(out, lookupReward(id, resMap))
	}
	return out
}

func lookupReward(id string, resMap map[string]any) RewardItem {
	reward := RewardItem{
		ID:   id,
		Name: id,
	}
	if resMap == nil {
		return reward
	}
	info, ok := resMap[id].(map[string]any)
	if !ok {
		return reward
	}
	if name, ok := info["name"].(string); ok && name != "" {
		reward.Name = name
	}
	if count, ok := asInt(info["count"]); ok {
		reward.Count = count
	}
	if icon, ok := info["icon"].(string); ok && icon != "" {
		reward.Icon = icon
	}
	return reward
}

func extractFirstString(p *apiPayload, keys ...string) string {
	if p == nil {
		return ""
	}
	for _, k := range keys {
		if p.Data != nil {
			if s, ok := p.Data[k].(string); ok && s != "" {
				return s
			}
		}
	}
	for _, k := range keys {
		if p.Full != nil {
			if s, ok := p.Full[k].(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func parseTimestamp(v any) (int64, bool) {
	switch t := v.(type) {
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n, err == nil
	case float64:
		return int64(t), true
	case int64:
		return t, true
	case int:
		return int64(t), true
	default:
		return 0, false
	}
}

func asInt(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case int64:
		return int(t), true
	case json.Number:
		n, err := t.Int64()
		return int(n), err == nil
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		return n, err == nil
	default:
		return 0, false
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
