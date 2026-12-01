package skport

import "testing"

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
