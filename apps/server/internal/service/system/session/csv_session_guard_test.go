package session

import (
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	systemaccess "vogo/internal/service/system/access"
)

func TestValidateAdminCSVExportActorState(t *testing.T) {
	if err := validateAdminCSVExportActorState(1, 7, 7, systemaccess.AccountEffectiveStatusActive); err != nil {
		t.Fatalf("active current session must remain authorized: %v", err)
	}

	tests := []struct {
		name            string
		actorId         int64
		currentVersion  int64
		expectedVersion int64
		effectiveStatus string
	}{
		{name: "deleted actor", actorId: 0, currentVersion: 7, expectedVersion: 7, effectiveStatus: systemaccess.AccountEffectiveStatusActive},
		{name: "missing authority", actorId: 1, currentVersion: 0, expectedVersion: 7, effectiveStatus: systemaccess.AccountEffectiveStatusActive},
		{name: "revoked session", actorId: 1, currentVersion: 8, expectedVersion: 7, effectiveStatus: systemaccess.AccountEffectiveStatusActive},
		{name: "disabled actor", actorId: 1, currentVersion: 7, expectedVersion: 7, effectiveStatus: systemaccess.AccountEffectiveStatusDisabled},
		{name: "expired actor", actorId: 1, currentVersion: 7, expectedVersion: 7, effectiveStatus: systemaccess.AccountEffectiveStatusExpired},
		{name: "not started actor", actorId: 1, currentVersion: 7, expectedVersion: 7, effectiveStatus: systemaccess.AccountEffectiveStatusNotStarted},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateAdminCSVExportActorState(
				test.actorId,
				test.currentVersion,
				test.expectedVersion,
				test.effectiveStatus,
			)
			if err == nil {
				t.Fatal("invalid actor state must stop CSV staging")
			}
			if code := gerror.Code(err).Code(); code != consts.CodeNotLoggedIn {
				t.Fatalf("invalid actor state must be reported as an expired session, got code %d", code)
			}
		})
	}
}
