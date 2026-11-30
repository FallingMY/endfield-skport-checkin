package skport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"endfield-skport-checkin/internal/config"
	"endfield-skport-checkin/internal/logger"
)

var mockRewardPool = []RewardItem{
	{
		ID:    "endfield_attendance_1_2",
		Name:  "中级作战记录",
		Count: 2,
		Icon:  "https://static.skport.com/asset/endfield_attendance/921A397E2765462C009B939E0CD92606.png",
	},
	{
		ID:    "endfield_attendance_2_5",
		Name:  "初级认知载体",
		Count: 5,
		Icon:  "https://static.skport.com/asset/endfield_attendance/ed34d5a121dbc81da6f6991792ff97f6.png",
	},
	{
		ID:    "endfield_attendance_3_3",
		Name:  "高级作战记录",
		Count: 3,
		Icon:  "https://static.skport.com/asset/endfield_attendance/7f6ce8ae13546508255b89a4d8571fe3.png",
	},
	{
		ID:    "endfield_attendance_4_2",
		Name:  "武器检查装置",
		Count: 2,
		Icon:  "https://static.skport.com/asset/endfield_attendance/0dea0bc0fd87138df322e8a254a6999f.png",
	},
	{
		ID:    "endfield_attendance_5_2",
		Name:  "武器检查套组",
		Count: 2,
		Icon:  "https://static.skport.com/asset/endfield_attendance/90403112f070c14859d107b530ae5851.png",
	},
	{
		ID:    "endfield_attendance_6_3",
		Name:  "协议棱柱",
		Count: 3,
		Icon:  "https://static.skport.com/asset/endfield_attendance/0c1e8cf15711a7d59aa7d8786b533cf1.png",
	},
	{
		ID:    "endfield_attendance_7_3000",
		Name:  "折金票",
		Count: 3000,
		Icon:  "https://static.skport.com/asset/endfield_attendance/2a58a0e85f39092433842ccd62324785.png",
	},
	{
		ID:    "endfield_attendance_8_100",
		Name:  "嵌晶玉",
		Count: 100,
		Icon:  "https://static.skport.com/asset/endfield_attendance/8ed434a6cdb173c96ed0572115112f93.png",
	},
}

var mockRewardNamesEN = map[string]string{
	"endfield_attendance_1_2":    "Intermediate Combat Record",
	"endfield_attendance_2_5":    "Basic Cognitive Carrier",
	"endfield_attendance_3_3":    "Advanced Combat Record",
	"endfield_attendance_4_2":    "Arms Inspector",
	"endfield_attendance_5_2":    "Arms INSP Set",
	"endfield_attendance_6_3":    "Protoprism",
	"endfield_attendance_7_3000": "T-Creds",
	"endfield_attendance_8_100":  "Oroberyl",
}

func pickRandomRewards(language string) []RewardItem {
	count := 1 + rand.IntN(2) // randomly 1 or 2 items
	perm := rand.Perm(len(mockRewardPool))
	out := make([]RewardItem, 0, count)
	for i := 0; i < count; i++ {
		item := mockRewardPool[perm[i]]
		if language == "en_US" {
			if enName, ok := mockRewardNamesEN[item.ID]; ok {
				item.Name = enName
			}
		}
		out = append(out, item)
	}
	return out
}

// MockClient simulates SKPORT responses so UI and lifecycle flows can be
// tested unlimited times without consuming the daily check-in quota.
//
// Supported scenarios:
//   - "unsigned": not signed in yet -> SignIn succeeds with sample Endfield rewards
//   - "signed": already signed in today with sample reward
//   - "expired": returns ErrCredentialsExpired
//   - "retry": fails first 2 CheckStatus calls with network error, then returns unsigned
type MockClient struct {
	Scenario string
	attempts atomic.Int32
}

func NewMockClient(scenario string) *MockClient {
	return &MockClient{Scenario: scenario}
}

func (m *MockClient) CheckStatus(ctx context.Context, creds config.Credentials, language string) (*StatusResult, error) {
	slog.Info("mock skport CheckStatus", "scenario", m.Scenario, "game_role", BuildGameRole(creds.GameID, creds.Server))
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(220 * time.Millisecond):
	}

	nowStr := time.Now().In(cnLocation).Format(time.RFC3339)
	switch m.Scenario {
	case "signed":
		rewards := pickRandomRewards(language)
		first := rewards[0]
		return &StatusResult{
			SignedToday:  true,
			TodayReward:  &first,
			TodayRewards: rewards,
			CheckedAt:    nowStr,
			Source:       "mock",
		}, nil
	case "expired":
		return nil, fmt.Errorf("%w: mock code=10003; message=token expired", ErrCredentialsExpired)
	case "retry":
		n := m.attempts.Add(1)
		if n <= 2 {
			return nil, errors.New("mock network unreachable: waiting for Wi-Fi")
		}
		return &StatusResult{
			SignedToday: false,
			CheckedAt:   nowStr,
			Source:      "mock",
		}, nil
	default: // "unsigned"
		return &StatusResult{
			SignedToday: false,
			CheckedAt:   nowStr,
			Source:      "mock",
		}, nil
	}
}

func (m *MockClient) SignIn(ctx context.Context, creds config.Credentials, language string) (*SignInResult, error) {
	slog.Info("mock skport SignIn", "scenario", m.Scenario, "game_role", BuildGameRole(creds.GameID, creds.Server))
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(350 * time.Millisecond):
	}

	nowStr := time.Now().In(cnLocation).Format(time.RFC3339)
	switch m.Scenario {
	case "signed":
		msg := "今日已完成签到（Mock）"
		if language == "en_US" {
			msg = "Already checked in today (Mock)"
		}
		return &SignInResult{
			AlreadySigned: true,
			Awards:        pickRandomRewards(language),
			Message:       msg,
			SignedAt:      nowStr,
			Source:        "mock",
		}, nil
	case "expired":
		return nil, fmt.Errorf("%w: mock code=10003; message=token expired", ErrCredentialsExpired)
	default:
		msg := "今日签到成功（Mock）"
		if language == "en_US" {
			msg = "Daily check-in succeeded (Mock)"
		}
		return &SignInResult{
			AlreadySigned: false,
			Awards:        pickRandomRewards(language),
			Message:       msg,
			SignedAt:      nowStr,
			Source:        "mock",
		}, nil
	}
}

// DryRunClient delegates CheckStatus to the real Client, but logs and simulates
// SignIn without sending POST /web/v1/game/endfield/attendance.
type DryRunClient struct {
	Real *Client
}

func NewDryRunClient(real *Client) *DryRunClient {
	return &DryRunClient{Real: real}
}

func (d *DryRunClient) CheckStatus(ctx context.Context, creds config.Credentials, language string) (*StatusResult, error) {
	res, err := d.Real.CheckStatus(ctx, creds, language)
	if res != nil {
		res.Source = "dry-run"
	}
	return res, err
}

func (d *DryRunClient) SignIn(ctx context.Context, creds config.Credentials, language string) (*SignInResult, error) {
	ts := fmt.Sprintf("%d", time.Now().Unix())
	sign := GenerateSign(AttendancePath, "POST", ts, "", "", creds.Token)
	slog.Info("dry-run skport SignIn skipped real POST",
		"path", AttendancePath,
		"cred", logger.MaskSecret(creds.Cred),
		"token", logger.MaskSecret(creds.Token),
		"game_role", BuildGameRole(creds.GameID, creds.Server),
		"timestamp", ts,
		"sign", sign,
	)
	name := "演练模式（未发送真实 POST）"
	msg := "Dry-Run 完成：签名与请求已记录日志，未消耗今日签到"
	if language == "en_US" {
		name = "Dry-Run Preview (No real POST sent)"
		msg = "Dry-Run complete: signature & request logged without consuming daily check-in"
	}
	return &SignInResult{
		AlreadySigned: false,
		DryRun:        true,
		Awards: []RewardItem{
			{ID: "dryrun-preview", Name: name, Count: 1},
		},
		Message:  msg,
		SignedAt: time.Now().In(cnLocation).Format(time.RFC3339),
		Source:   "dry-run",
	}, nil
}
