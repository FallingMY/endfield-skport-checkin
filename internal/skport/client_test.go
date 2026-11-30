package skport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"endfield-skport-checkin/internal/config"
)

// TestGenerateSignMatchesPython verifies byte-for-byte parity with tool_skport.py.
func TestGenerateSignMatchesPython(t *testing.T) {
	cases := []struct {
		name      string
		path      string
		method    string
		timestamp string
		query     string
		body      string
		token     string
		want      string
	}{
		{
			name:      "GET record",
			path:      AttendanceRecordPath,
			method:    http.MethodGet,
			timestamp: "1735689600",
			token:     "test-token-123",
			want:      "3b0245ee8ea2546ec62af103d186df8c",
		},
		{
			name:      "POST attendance empty body",
			path:      AttendancePath,
			method:    http.MethodPost,
			timestamp: "1735689600",
			token:     "test-token-123",
			want:      "484b26401c8d865b44cc4b428fcb5055",
		},
		{
			name:      "POST attendance with json body",
			path:      AttendancePath,
			method:    http.MethodPost,
			timestamp: "1735689600",
			body:      `{"a":1}`,
			token:     "test-token-123",
			want:      "b210cc4950e3694cfb04024448cd9409",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := GenerateSign(tc.path, tc.method, tc.timestamp, tc.query, tc.body, tc.token)
			if got != tc.want {
				t.Fatalf("GenerateSign() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClientRefreshAndSignIn(t *testing.T) {
	fixedNow := time.Date(2026, 11, 30, 10, 0, 0, 0, cnLocation)
	var refreshed config.Credentials
	var attendanceHits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case RefreshPath:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"token": "new-token-xyz",
					"cred":  "new-cred-xyz",
				},
			})
		case AttendancePath:
			hit := attendanceHits.Add(1)
			if hit == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"code":    10003,
					"message": "expired",
				})
				return
			}
			if r.Header.Get("cred") != "new-cred-xyz" {
				t.Errorf("expected refreshed cred, got %q", r.Header.Get("cred"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"awardIds": []map[string]any{{"id": "item_1"}},
					"resourceInfoMap": map[string]any{
						"item_1": map[string]any{"name": "嵌晶玉", "count": 50},
					},
				},
			})
		case AttendanceRecordPath:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"records": []map[string]any{
						{"ts": fixedNow.Unix(), "awardId": "item_1"},
					},
					"resourceInfoMap": map[string]any{
						"item_1": map[string]any{"name": "嵌晶玉", "count": 50},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
		Now:        func() time.Time { return fixedNow },
		OnRefresh: func(updated config.Credentials) error {
			refreshed = updated
			return nil
		},
	}

	creds := config.Credentials{
		Cred:   "old-cred",
		Token:  "old-token",
		GameID: "123456",
		Server: "2",
	}

	res, err := client.SignIn(context.Background(), creds, DefaultLanguage)
	if err != nil {
		t.Fatalf("SignIn() unexpected err: %v", err)
	}
	if res.AlreadySigned || len(res.Awards) != 1 || res.Awards[0].Name != "嵌晶玉" || res.Awards[0].Count != 50 {
		t.Fatalf("unexpected SignIn result: %+v", res)
	}
	if refreshed.Token != "new-token-xyz" || refreshed.Cred != "new-cred-xyz" {
		t.Fatalf("expected OnRefresh callback with new credentials, got %+v", refreshed)
	}

	status, err := client.CheckStatus(context.Background(), refreshed, DefaultLanguage)
	if err != nil {
		t.Fatalf("CheckStatus() unexpected err: %v", err)
	}
	if !status.SignedToday || status.TodayReward == nil || status.TodayReward.Name != "嵌晶玉" {
		t.Fatalf("unexpected CheckStatus result: %+v", status)
	}
}

func TestMockRetryScenario(t *testing.T) {
	mock := NewMockClient("retry")
	res, err := CheckStatusWithRetry(context.Background(), mock, config.Credentials{GameID: "1", Server: "2"}, DefaultLanguage, 4, 5*time.Millisecond)
	if err != nil {
		t.Fatalf("CheckStatusWithRetry() unexpected err: %v", err)
	}
	if res.SignedToday {
		t.Fatalf("expected unsigned after retry recovery, got %+v", res)
	}

	expiredMock := NewMockClient("expired")
	_, err = CheckStatusWithRetry(context.Background(), expiredMock, config.Credentials{GameID: "1", Server: "2"}, DefaultLanguage, 3, 5*time.Millisecond)
	if !errors.Is(err, ErrCredentialsExpired) {
		t.Fatalf("expected ErrCredentialsExpired, got %v", err)
	}
}

func TestFetchBindingRolesAndExchangeToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case GryphlineGrantPath:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": 0,
				"msg":    "OK",
				"data":   map[string]any{"code": "oauth-code-123"},
			})
		case GenerateCredByCodePath:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":    0,
				"message": "OK",
				"data":    map[string]any{"cred": "fresh-cred-32", "token": "fresh-token-32"},
			})
		case PlayerBindingPath:
			if r.Header.Get("sk-game-role") != "" {
				t.Errorf("expected no sk-game-role header on player/binding, got %q", r.Header.Get("sk-game-role"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":    0,
				"message": "OK",
				"data": map[string]any{
					"list": []map[string]any{
						{
							"appName": "其他游戏",
							"bindingList": []map[string]any{
								{"gameId": 1, "roles": []map[string]any{{"roleId": "999", "serverId": "2"}}},
							},
						},
						{
							"appName": "明日方舟终末地",
							"bindingList": []map[string]any{
								{
									"gameId": 3,
									"roles": []map[string]any{
										{"roleId": "1000000001", "serverId": "2", "nickname": "Endmin", "level": 59, "serverName": "Asia"},
										{"roleId": "8888888888", "serverId": "3", "nickname": "GlobalAlt", "level": 12, "serverName": "Americas/Europe"},
									},
								},
							},
						},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{
		BaseURL:      srv.URL,
		GryphlineURL: srv.URL,
		HTTPClient:   srv.Client(),
	}

	cred, token, err := client.ExchangeAccountToken(context.Background(), "acct-token-xyz")
	if err != nil {
		t.Fatalf("ExchangeAccountToken err: %v", err)
	}
	if cred != "fresh-cred-32" || token != "fresh-token-32" {
		t.Fatalf("unexpected exchanged creds: %q / %q", cred, token)
	}

	roles, err := client.FetchBindingRoles(context.Background(), cred, token, DefaultLanguage)
	if err != nil {
		t.Fatalf("FetchBindingRoles err: %v", err)
	}
	if len(roles) != 2 || roles[0].RoleID != "1000000001" || roles[0].Nickname != "Endmin" || roles[1].ServerID != "3" {
		t.Fatalf("unexpected roles: %+v", roles)
	}
}
