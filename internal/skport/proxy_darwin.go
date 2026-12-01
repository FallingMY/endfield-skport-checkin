//go:build darwin

package skport

import (
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type macProxySnapshot struct {
	fetchedAt  time.Time
	httpURL    *url.URL
	httpsURL   *url.URL
	socksURL   *url.URL
	exceptions []string
}

var (
	macProxyMu   sync.Mutex
	macProxySnap macProxySnapshot
)

// resolveOSProxy reads macOS System Proxy settings via `scutil --proxy` (cached
// for 2 seconds) so GUI apps launched from Finder or LaunchAgent inherit system
// proxy settings even when HTTP_PROXY env vars are absent.
func resolveOSProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	snap := getMacProxySnapshot()
	host := strings.ToLower(req.URL.Hostname())
	for _, ex := range snap.exceptions {
		if matchWildcard(host, ex) {
			return nil, nil
		}
	}
	scheme := strings.ToLower(req.URL.Scheme)
	if scheme == "https" && snap.httpsURL != nil {
		return snap.httpsURL, nil
	}
	if snap.httpURL != nil {
		return snap.httpURL, nil
	}
	if snap.httpsURL != nil {
		return snap.httpsURL, nil
	}
	return snap.socksURL, nil
}

func getMacProxySnapshot() macProxySnapshot {
	macProxyMu.Lock()
	defer macProxyMu.Unlock()
	if time.Since(macProxySnap.fetchedAt) < 2*time.Second {
		return macProxySnap
	}

	snap := macProxySnapshot{fetchedAt: time.Now()}
	out, err := exec.Command("/usr/sbin/scutil", "--proxy").Output()
	if err != nil {
		macProxySnap = snap
		return snap
	}

	kv := map[string]string{}
	inExceptions := false
	for _, rawLine := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "ExceptionsList") {
			inExceptions = true
			continue
		}
		if inExceptions {
			if line == "}" {
				inExceptions = false
				continue
			}
			if _, val, ok := strings.Cut(line, ":"); ok {
				val = strings.ToLower(strings.TrimSpace(val))
				if val != "" {
					snap.exceptions = append(snap.exceptions, val)
				}
			}
			continue
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}

	if kv["HTTPEnable"] == "1" && kv["HTTPProxy"] != "" && kv["HTTPPort"] != "" {
		snap.httpURL = normalizeProxyURL(kv["HTTPProxy"]+":"+kv["HTTPPort"], "http")
	}
	if kv["HTTPSEnable"] == "1" && kv["HTTPSProxy"] != "" && kv["HTTPSPort"] != "" {
		snap.httpsURL = normalizeProxyURL(kv["HTTPSProxy"]+":"+kv["HTTPSPort"], "http")
	}
	if kv["SOCKSEnable"] == "1" && kv["SOCKSProxy"] != "" && kv["SOCKSPort"] != "" {
		snap.socksURL = normalizeProxyURL(kv["SOCKSProxy"]+":"+kv["SOCKSPort"], "socks5")
	}

	macProxySnap = snap
	return snap
}
