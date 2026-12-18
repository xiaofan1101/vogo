package member

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/model/entity"
)

func TestSecurityGateAndSessionSnapshot(t *testing.T) {
	now := time.Now()
	m := entity.TenantMember{Id: 42, Status: 1, LocalLoginEnabled: true, PasswordChangeRequestId: 88, MfaRequired: true}
	if memberPasswordRequired(m, 0) || memberPasswordRequired(m, 87) || !memberPasswordRequired(m, 88) {
		t.Fatal("request must affect only matching logins")
	}
	m.LocalLoginEnabled = false
	if memberPasswordRequired(m, 88) {
		t.Fatal("a passwordless login cannot be asked for an old password")
	}
	m.LockedUntil = gtime.New(now.Add(time.Minute))
	if memberAvailable(m, now) {
		t.Fatal("locked member accepted")
	}
	if !memberAvailable(m, now.Add(time.Hour)) {
		t.Fatal("lock did not expire")
	}
	m.ValidUntil = gtime.New(now.Add(2 * time.Minute))
	if memberAvailable(m, now.Add(time.Hour)) {
		t.Fatal("expired member accepted")
	}
	for _, path := range []string{"/api/v1/member/checkin", "/api/v1/member/profile/update", "/api/v1/member/mfa/disable", "/api/v1/member/security"} {
		if setupPathAllowed(path, true, true) || setupPathAllowed(path, false, true) {
			t.Fatalf("unrestricted path %s", path)
		}
	}
	if !setupPathAllowed("/api/v1/member/password/change", true, true) || setupPathAllowed("/api/v1/member/mfa/setup", true, true) || !setupPathAllowed("/api/v1/member/mfa/setup", false, true) {
		t.Fatal("wrong setup order")
	}
}
