package skport

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	proxyCfgMu   sync.RWMutex
	proxyCfgMode = "system" // "system" | "manual" | "direct"
	proxyCfgURL  *url.URL
)

// DetectedProxy describes an auto-detected local or system proxy.
type DetectedProxy struct {
	URL    string `json:"url"`
	Source string `json:"source"` // "env" | "system" | "port_scan"
	Label  string `json:"label"`
	Proto  string `json:"proto"` // "http" | "socks5"
}

// SetProxyConfig updates the runtime outbound proxy policy used by the SKPORT HTTP client.
func SetProxyConfig(mode, rawURL string) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch mode {
	case "manual", "direct":
	default:
		mode = "system"
	}

	var parsed *url.URL
	if mode == "manual" {
		parsed = normalizeProxyURL(rawURL, "http")
	}

	proxyCfgMu.Lock()
	proxyCfgMode = mode
	proxyCfgURL = parsed
	proxyCfgMu.Unlock()
}

// NormalizeUserProxyURL validates and normalizes a user-supplied proxy address
// (e.g. "127.0.0.1:7897", "http://127.0.0.1:7897", "socks5://127.0.0.1:10808").
func NormalizeUserProxyURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u := normalizeProxyURL(raw, "http")
	if u == nil {
		return "", errors.New("代理地址格式无效，请使用如 http://127.0.0.1:7897 或 socks5://127.0.0.1:10808")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return "", fmt.Errorf("不支持的代理协议 %q（仅支持 http / https / socks5）", u.Scheme)
	}
	if u.Hostname() == "" || u.Port() == "" {
		return "", errors.New("代理地址缺少主机或端口（例如 127.0.0.1:7897）")
	}
	return u.String(), nil
}

// ResolveProxy resolves the outbound proxy for req according to SetProxyConfig:
//   - "direct": always bypass proxy
//   - "manual": use configured manual proxy URL
//   - "system": check env vars first, then OS system proxy (Windows Registry / macOS scutil)
func ResolveProxy(req *http.Request) (*url.URL, error) {
	proxyCfgMu.RLock()
	mode := proxyCfgMode
	manualURL := proxyCfgURL
	proxyCfgMu.RUnlock()

	switch mode {
	case "direct":
		return nil, nil
	case "manual":
		return manualURL, nil
	default:
		if u, err := http.ProxyFromEnvironment(req); err == nil && u != nil {
			return u, nil
		}
		return resolveOSProxy(req)
	}
}

type proxyPortCandidate struct {
	port  int
	label string
}

var commonLocalProxyPorts = []proxyPortCandidate{
	{7897, "Clash Verge / Mihomo"},
	{7890, "Clash / Mihomo"},
	{10808, "v2rayN / Xray"},
	{10809, "v2rayN HTTP"},
	{20171, "v2rayA"},
	{6152, "Surge"},
	{1087, "Shadowrocket / Shadowsocks"},
	{1080, "SOCKS5 / Shadowsocks"},
	{1081, "Shadowsocks"},
	{1082, "Local Proxy"},
	{8889, "Local Proxy"},
	{8080, "Local HTTP Proxy"},
}

// DetectLocalProxy discovers a working proxy by checking:
//  1. Environment proxy variables (HTTPS_PROXY / HTTP_PROXY)
//  2. OS system proxy settings (Windows Registry / macOS scutil)
//  3. Parallel probe of well-known localhost proxy ports with HTTP CONNECT / SOCKS5 verification
func DetectLocalProxy(ctx context.Context) *DetectedProxy {
	probeReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, DefaultBaseURL+AttendanceRecordPath, nil)

	// 1. Check env vars first (must be reachable on TCP).
	if u, err := http.ProxyFromEnvironment(probeReq); err == nil && u != nil {
		if dialableHostPort(u.Host, 250*time.Millisecond) {
			proto := strings.ToLower(u.Scheme)
			if strings.HasPrefix(proto, "socks") {
				proto = "socks5"
			} else {
				proto = "http"
			}
			return &DetectedProxy{
				URL:    u.String(),
				Source: "env",
				Label:  "Env Proxy",
				Proto:  proto,
			}
		}
	}

	// 2. Check OS system proxy (Windows Registry / macOS scutil).
	if u, err := resolveOSProxy(probeReq); err == nil && u != nil {
		if dialableHostPort(u.Host, 250*time.Millisecond) {
			proto := strings.ToLower(u.Scheme)
			if strings.HasPrefix(proto, "socks") {
				proto = "socks5"
			} else {
				proto = "http"
			}
			return &DetectedProxy{
				URL:    u.String(),
				Source: "system",
				Label:  "System Proxy",
				Proto:  proto,
			}
		}
	}

	// 3. Parallel scan of common local proxy ports with protocol handshake verification.
	results := make([]*DetectedProxy, len(commonLocalProxyPorts))
	var wg sync.WaitGroup
	for i, cand := range commonLocalProxyPorts {
		wg.Add(1)
		go func(idx int, c proxyPortCandidate) {
			defer wg.Done()
			addr := fmt.Sprintf("127.0.0.1:%d", c.port)
			if proto, ok := probeProxyAddress(ctx, addr); ok {
				scheme := "http"
				if proto == "socks5" {
					scheme = "socks5"
				}
				results[idx] = &DetectedProxy{
					URL:    fmt.Sprintf("%s://%s", scheme, addr),
					Source: "port_scan",
					Label:  c.label,
					Proto:  proto,
				}
			}
		}(i, cand)
	}
	wg.Wait()

	for _, r := range results {
		if r != nil {
			return r
		}
	}
	return nil
}

func dialableHostPort(hostPort string, timeout time.Duration) bool {
	if hostPort == "" {
		return false
	}
	conn, err := net.DialTimeout("tcp", hostPort, timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// probeProxyAddress verifies that addr is listening AND speaks either HTTP
// CONNECT proxy protocol or SOCKS5 (rejecting ordinary local web servers).
func probeProxyAddress(ctx context.Context, addr string) (string, bool) {
	dialer := &net.Dialer{Timeout: 180 * time.Millisecond}

	// Fast TCP check first.
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", false
	}
	// Test HTTP CONNECT handshake on this open connection.
	_ = conn.SetDeadline(time.Now().Add(450 * time.Millisecond))
	connectReq := "CONNECT zonai.skport.com:443 HTTP/1.1\r\nHost: zonai.skport.com:443\r\nProxy-Connection: close\r\n\r\n"
	if _, wErr := io.WriteString(conn, connectReq); wErr == nil {
		br := bufio.NewReader(conn)
		if line, rErr := br.ReadString('\n'); rErr == nil {
			upper := strings.ToUpper(strings.TrimSpace(line))
			// HTTP proxy responds with 200 Connection Established or 407 Proxy Auth Required.
			if strings.HasPrefix(upper, "HTTP/1.") && (strings.Contains(upper, " 200") || strings.Contains(upper, " 407")) {
				_ = conn.Close()
				return "http", true
			}
		}
	}
	_ = conn.Close()

	// Fallback: test 3-byte SOCKS5 greeting (version=5, nmethods=1, method=0x00 no-auth).
	sConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", false
	}
	defer sConn.Close()
	_ = sConn.SetDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := sConn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return "", false
	}
	var reply [2]byte
	if _, err := io.ReadFull(sConn, reply[:]); err != nil {
		return "", false
	}
	if reply[0] == 0x05 && (reply[1] == 0x00 || reply[1] == 0x02) {
		return "socks5", true
	}
	return "", false
}

// ParseWindowsProxyServer parses the Windows Registry ProxyServer value, which
// may be either a single host:port ("127.0.0.1:7897"), a full URL
// ("http://127.0.0.1:7897"), or semicolon-delimited per-scheme mappings
// ("http=127.0.0.1:7897;https=127.0.0.1:7897;socks=127.0.0.1:7898").
func ParseWindowsProxyServer(raw, targetScheme string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	targetScheme = strings.ToLower(strings.TrimSpace(targetScheme))
	if targetScheme == "" {
		targetScheme = "https"
	}

	if !strings.Contains(raw, "=") {
		return normalizeProxyURL(raw, "http")
	}

	byScheme := map[string]string{}
	for _, entry := range strings.Split(raw, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			byScheme[k] = v
		}
	}

	if v := byScheme[targetScheme]; v != "" {
		return normalizeProxyURL(v, "http")
	}
	if v := byScheme["https"]; v != "" {
		return normalizeProxyURL(v, "http")
	}
	if v := byScheme["http"]; v != "" {
		return normalizeProxyURL(v, "http")
	}
	if v := byScheme["socks"]; v != "" {
		return normalizeProxyURL(v, "socks5")
	}
	return nil
}

func normalizeProxyURL(raw, defaultScheme string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if !strings.Contains(raw, "://") {
		raw = defaultScheme + "://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil
	}
	return u
}

// ShouldBypassHost checks whether host matches a semicolon-delimited Windows
// ProxyOverride list (e.g. "localhost;127.*;10.*;*.local;<local>").
func ShouldBypassHost(host, override string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	override = strings.TrimSpace(override)
	if override == "" {
		return false
	}

	for _, rule := range strings.Split(override, ";") {
		rule = strings.ToLower(strings.TrimSpace(rule))
		if rule == "" {
			continue
		}
		if rule == "<local>" {
			if !strings.Contains(host, ".") {
				return true
			}
			continue
		}
		if matchWildcard(host, rule) {
			return true
		}
	}
	return false
}

func matchWildcard(s, pattern string) bool {
	if pattern == "*" {
		return true
	}
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return s == pattern
	}
	if parts[0] != "" && !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = strings.TrimPrefix(s, parts[0])
	last := parts[len(parts)-1]
	if last != "" && !strings.HasSuffix(s, last) {
		return false
	}
	if last != "" {
		s = s[:len(s)-len(last)]
	}
	for _, mid := range parts[1 : len(parts)-1] {
		if mid == "" {
			continue
		}
		idx := strings.Index(s, mid)
		if idx < 0 {
			return false
		}
		s = s[idx+len(mid):]
	}
	return true
}
