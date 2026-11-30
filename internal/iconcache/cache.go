package iconcache

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed assets/*.png
var embeddedAssets embed.FS

const (
	maxIconBytes   = 1 << 20 // 1 MiB safety limit per icon
	fetchTimeout   = 5 * time.Second
	cacheFileExt   = ".img"
	fetchUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36"
)

// Cache downloads and caches remote reward icon assets on disk and serves them
// to the frontend as inline data URIs for instant, flicker-free rendering.
type Cache struct {
	dir        string
	httpClient *http.Client
	mu         sync.Mutex
}

// New creates an icon cache rooted at dir.
func New(dir string) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create icon cache dir: %w", err)
	}
	return &Cache{
		dir: dir,
		httpClient: &http.Client{
			Timeout: fetchTimeout,
		},
	}, nil
}

// Dir returns the directory where icons are stored.
func (c *Cache) Dir() string {
	if c == nil {
		return ""
	}
	return c.dir
}

// ResolveDataURI returns a data:<mime>;base64,... string for rawURL, using the
// on-disk cache when available or fetching and caching it once.
// On failure, it logs a warning and returns rawURL unchanged.
func (c *Cache) ResolveDataURI(ctx context.Context, rawURL string) string {
	if c == nil {
		return rawURL
	}
	u := strings.TrimSpace(rawURL)
	if u == "" || strings.HasPrefix(u, "data:") {
		return u
	}
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return u
	}

	// 1. Check built-in embedded official SKPORT icons first (0 network, 0 disk IO).
	if dataURI, ok := lookupEmbedded(u); ok {
		slog.Debug("icon embedded hit", "file", urlBasename(u))
		return dataURI
	}

	key := hashKey(u)
	cachePath := filepath.Join(c.dir, key+cacheFileExt)

	if raw, err := os.ReadFile(cachePath); err == nil && len(raw) > 0 {
		if mime, ok := detectImageMIME(raw); ok {
			slog.Debug("icon cache hit", "key", key[:12], "bytes", len(raw), "mime", mime)
			return encodeDataURI(mime, raw)
		}
		_ = os.Remove(cachePath)
	}

	raw, mime, err := c.fetchImage(ctx, u)
	if err != nil {
		slog.Warn("icon cache fetch failed, falling back to url", "key", key[:12], "err", err)
		return u
	}

	c.mu.Lock()
	writeErr := writeAtomic(cachePath, raw)
	c.mu.Unlock()
	if writeErr != nil {
		slog.Warn("icon cache write failed", "path", cachePath, "err", writeErr)
	} else {
		slog.Info("icon cached locally", "key", key[:12], "bytes", len(raw), "mime", mime, "path", cachePath)
	}

	return encodeDataURI(mime, raw)
}

// ResolveAll concurrently resolves a slice of URL pointers in place.
func (c *Cache) ResolveAll(ctx context.Context, targets []*string) {
	if c == nil || len(targets) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, ptr := range targets {
		if ptr == nil || strings.TrimSpace(*ptr) == "" {
			continue
		}
		wg.Add(1)
		go func(p *string) {
			defer wg.Done()
			*p = c.ResolveDataURI(ctx, *p)
		}(ptr)
	}
	wg.Wait()
}

func (c *Cache) fetchImage(ctx context.Context, rawURL string) ([]byte, string, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	client := c.httpClient
	if client == nil {
		client = &http.Client{Timeout: fetchTimeout}
	}

	resp, err := doGet(fetchCtx, client, rawURL)
	if err != nil && hasProxyEnv() {
		slog.Warn("icon proxy fetch failed, retrying direct", "err", err)
		direct := &http.Client{
			Timeout:   fetchTimeout,
			Transport: &http.Transport{Proxy: nil},
		}
		resp, err = doGet(fetchCtx, direct, rawURL)
	}
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("unexpected http status %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxIconBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(raw) == 0 || len(raw) > maxIconBytes {
		return nil, "", fmt.Errorf("invalid image size: %d bytes", len(raw))
	}

	mime, ok := detectImageMIME(raw)
	if !ok {
		return nil, "", fmt.Errorf("response is not a supported image (detected %s)", http.DetectContentType(raw))
	}
	return raw, mime, nil
}

func doGet(ctx context.Context, client *http.Client, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fetchUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/*,*/*;q=0.8")
	return client.Do(req)
}

func detectImageMIME(raw []byte) (string, bool) {
	mime := http.DetectContentType(raw)
	if strings.HasPrefix(mime, "image/") {
		return mime, true
	}
	return "", false
}

func encodeDataURI(mime string, raw []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

func urlBasename(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	base := path.Base(parsed.Path)
	if base == "." || base == "/" {
		return ""
	}
	return base
}

func lookupEmbedded(rawURL string) (string, bool) {
	base := urlBasename(rawURL)
	if base == "" {
		return "", false
	}
	raw, err := embeddedAssets.ReadFile("assets/" + base)
	if err != nil || len(raw) == 0 {
		return "", false
	}
	mime, ok := detectImageMIME(raw)
	if !ok {
		return "", false
	}
	return encodeDataURI(mime, raw), true
}

func hashKey(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:])
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func hasProxyEnv() bool {
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		if strings.TrimSpace(os.Getenv(k)) != "" {
			return true
		}
	}
	return false
}
