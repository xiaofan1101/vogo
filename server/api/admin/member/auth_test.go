package member_test

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	smsloginv1 "vogo/api/admin/member/smslogin/v1"
)

func TestSMSRuleRequestValidation(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		minutes, attempts, interval int
		valid                       bool
	}{
		{"defaults", 5, 5, 60, true},
		{"minimum", 1, 1, 30, true},
		{"maximum", 30, 10, 300, true},
		{"missing rules", 0, 0, 0, false},
		{"long expiry", 31, 5, 60, false},
		{"too many attempts", 5, 11, 60, false},
		{"short interval", 5, 5, 29, false},
		{"long interval", 5, 5, 301, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := smsloginv1.UpdateReq{Config: smsloginv1.Config{
				CodeExpireMinutes: tc.minutes, MaxAttempts: tc.attempts, ResendIntervalSeconds: tc.interval,
			}}
			err := g.Validator().Data(request).Run(context.Background())
			if (err == nil) != tc.valid {
				t.Fatalf("validation result: %v", err)
			}
		})
	}
}
