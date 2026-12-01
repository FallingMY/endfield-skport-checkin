package skport

import (
	"net/http"
	"net/url"
	"strings"
)

// ResolveProxy resolves the outbound proxy for req by checking:
//  1. Standard environment variables (HTTPS_PROXY / HTTP_PROXY / ALL_PROXY / NO_PROXY)
//  2. OS-level system proxy settings (Windows Registry Internet Settings / macOS scutil --proxy)
func ResolveProxy(req *http.Request) (*url.URL, error) {
	if u, err := http.ProxyFromEnvironment(req); err == nil && u != nil {
		return u, nil
	}
	return resolveOSProxy(req)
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
