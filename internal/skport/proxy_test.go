package skport

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestParseWindowsProxyServer(t *testing.T) {
	cases := []struct {
		raw    string
		scheme string
		want   string
	}{
		{"127.0.0.1:7897", "https", "http://127.0.0.1:7897"},
		{"http://127.0.0.1:7890", "https", "http://127.0.0.1:7890"},
		{"http=127.0.0.1:7890;https=127.0.0.1:7897", "https", "http://127.0.0.1:7897"},
		{"http=127.0.0.1:7890;https=127.0.0.1:7897", "http", "http://127.0.0.1:7890"},
		{"http=127.0.0.1:7890", "https", "http://127.0.0.1:7890"},
		{"socks=127.0.0.1:7898", "https", "socks5://127.0.0.1:7898"},
		{"", "https", ""},
	}
	for _, tc := range cases {
		got := ParseWindowsProxyServer(tc.raw, tc.scheme)
		gotStr := ""
		if got != nil {
			gotStr = got.String()
		}
		if gotStr != tc.want {
			t.Errorf("ParseWindowsProxyServer(%q, %q) = %q, want %q", tc.raw, tc.scheme, gotStr, tc.want)
		}
	}
}

func TestShouldBypassHost(t *testing.T) {
	override := "localhost;127.*;10.*;*.local;<local>"
	if !ShouldBypassHost("localhost", override) {
		t.Error("expected localhost to bypass")
	}
	if !ShouldBypassHost("127.0.0.1", override) {
		t.Error("expected 127.0.0.1 to bypass")
	}
	if !ShouldBypassHost("intranet", override) {
		t.Error("expected single-label host to match <local>")
	}
	if !ShouldBypassHost("printer.local", override) {
		t.Error("expected printer.local to match *.local")
	}
	if ShouldBypassHost("zonai.skport.com", override) {
		t.Error("did not expect zonai.skport.com to bypass proxy")
	}
}

func TestSetProxyConfigModes(t *testing.T) {
	defer SetProxyConfig("system", "")

	req, _ := http.NewRequest(http.MethodGet, "https://zonai.skport.com/web/v1/game/endfield/attendance/record", nil)

	SetProxyConfig("manual", "127.0.0.1:7897")
	got, err := ResolveProxy(req)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7897" {
		t.Fatalf("expected manual http://127.0.0.1:7897, got %v err=%v", got, err)
	}

	SetProxyConfig("manual", "socks5://127.0.0.1:10808")
	got, err = ResolveProxy(req)
	if err != nil || got == nil || got.String() != "socks5://127.0.0.1:10808" {
		t.Fatalf("expected manual socks5://127.0.0.1:10808, got %v err=%v", got, err)
	}

	SetProxyConfig("direct", "http://127.0.0.1:7897")
	got, err = ResolveProxy(req)
	if err != nil || got != nil {
		t.Fatalf("expected nil proxy in direct mode, got %v err=%v", got, err)
	}
}

func TestProbeProxyAddressProtocols(t *testing.T) {
	ctx := context.Background()

	// 1. Fake HTTP CONNECT proxy
	httpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer httpLn.Close()
	go func() {
		for {
			c, err := httpLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				line, _ := bufio.NewReader(conn).ReadString('\n')
				if strings.HasPrefix(line, "CONNECT ") {
					_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
				}
			}(c)
		}
	}()
	if proto, ok := probeProxyAddress(ctx, httpLn.Addr().String()); !ok || proto != "http" {
		t.Fatalf("expected http proxy detection, got proto=%q ok=%v", proto, ok)
	}

	// 2. Fake SOCKS5 proxy
	socksLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socksLn.Close()
	go func() {
		for {
			c, err := socksLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				var buf [3]byte
				if _, err := io.ReadFull(conn, buf[:]); err == nil && buf[0] == 0x05 {
					_, _ = conn.Write([]byte{0x05, 0x00})
				}
			}(c)
		}
	}()
	if proto, ok := probeProxyAddress(ctx, socksLn.Addr().String()); !ok || proto != "socks5" {
		t.Fatalf("expected socks5 proxy detection, got proto=%q ok=%v", proto, ok)
	}

	// 3. Ordinary non-proxy HTTP server (returns 405 Method Not Allowed on CONNECT)
	webLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer webLn.Close()
	go func() {
		for {
			c, err := webLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = bufio.NewReader(conn).ReadString('\n')
				_, _ = io.WriteString(conn, "HTTP/1.1 405 Method Not Allowed\r\n\r\n")
			}(c)
		}
	}()
	if proto, ok := probeProxyAddress(ctx, webLn.Addr().String()); ok {
		t.Fatalf("expected non-proxy HTTP 405 server to be rejected, got proto=%q", proto)
	}
}
