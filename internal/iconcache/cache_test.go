package iconcache

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Valid 1x1 transparent PNG.
var samplePNG, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=",
)

func TestCacheHitAndMiss(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.png":
			hits.Add(1)
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(samplePNG)
		case "/bad":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>not an image</html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cache, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New() err: %v", err)
	}
	cache.httpClient = srv.Client()

	u := srv.URL + "/ok.png"
	first := cache.ResolveDataURI(context.Background(), u)
	if !strings.HasPrefix(first, "data:image/png;base64,") {
		t.Fatalf("expected PNG data URI, got %q", first)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 network fetch, got %d", hits.Load())
	}

	// Second call must hit local disk without touching the server.
	second := cache.ResolveDataURI(context.Background(), u)
	if second != first {
		t.Fatalf("cached result mismatch")
	}
	if hits.Load() != 1 {
		t.Fatalf("expected cache hit with 0 extra fetches, got %d fetches", hits.Load())
	}

	// Non-image response must not be cached and should fall back to original URL.
	badURL := srv.URL + "/bad"
	if got := cache.ResolveDataURI(context.Background(), badURL); got != badURL {
		t.Fatalf("expected fallback to raw URL on non-image, got %q", got)
	}

	// Embedded official SKPORT icons must resolve instantly with 0 network calls.
	embeddedURL := "https://static.skport.com/asset/endfield_attendance/8ed434a6cdb173c96ed0572115112f93.png"
	if got := cache.ResolveDataURI(context.Background(), embeddedURL); !strings.HasPrefix(got, "data:image/png;base64,") {
		t.Fatalf("expected embedded PNG data URI for Oroberyl icon, got %q", got)
	}
}
