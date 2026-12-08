package system

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	phonevalidation "vogo/internal/validation/phone"
)

func TestValidatePasswordPolicy(t *testing.T) {
	policy := systemcredential.PasswordPolicy{
		MinLength:        10,
		RequireUppercase: true,
		RequireLowercase: true,
		RequireNumber:    true,
		RequireSpecial:   true,
	}

	for _, password := range []string{
		"Short1!",
		"nouppercase1!",
		"NOLOWERCASE1!",
		"NoNumber!!",
		"NoSpecial1",
	} {
		if err := systemcredential.ValidatePasswordPolicy(password, policy); err == nil {
			t.Fatalf("expected password %q to be rejected", password)
		}
	}
	if err := systemcredential.ValidatePasswordPolicy("StrongPass1!", policy); err != nil {
		t.Fatalf("expected strong password to pass: %v", err)
	}
}

func TestRoleValidityWindow(t *testing.T) {
	now := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)

	if !systemaccess.RoleValidAt(now, nil, nil) {
		t.Fatal("role without validity boundaries should be active")
	}
	future := now.Add(time.Hour)
	if systemaccess.RoleValidAt(now, &future, nil) {
		t.Fatal("role must not be active before valid_from")
	}
	past := now.Add(-time.Hour)
	if systemaccess.RoleValidAt(now, nil, &past) {
		t.Fatal("role must not be active after valid_until")
	}
}

func TestValidateRoleValidityWindow(t *testing.T) {
	from := time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC)
	until := from.Add(-time.Minute)
	if err := systemaccess.ValidateRoleValidityWindow(&from, &until); err == nil {
		t.Fatal("valid_until before valid_from must be rejected")
	}
	until = from.Add(time.Minute)
	if err := systemaccess.ValidateRoleValidityWindow(&from, &until); err != nil {
		t.Fatalf("ordered validity window must pass: %v", err)
	}
}

func TestAccountEffectiveStatusAt(t *testing.T) {
	now := time.Date(2026, 8, 12, 12, 0, 0, 0, time.UTC)
	future := gtime.NewFromTime(now.Add(time.Hour))
	past := gtime.NewFromTime(now.Add(-time.Hour))

	tests := []struct {
		name       string
		status     int
		validFrom  *gtime.Time
		validUntil *gtime.Time
		want       string
	}{
		{name: "permanent", status: consts.StatusEnabled, want: systemaccess.AccountEffectiveStatusActive},
		{name: "not started", status: consts.StatusEnabled, validFrom: future, want: systemaccess.AccountEffectiveStatusNotStarted},
		{name: "expired", status: consts.StatusEnabled, validUntil: past, want: systemaccess.AccountEffectiveStatusExpired},
		{name: "disabled", status: 2, want: systemaccess.AccountEffectiveStatusDisabled},
		{name: "valid from boundary", status: consts.StatusEnabled, validFrom: gtime.NewFromTime(now), want: systemaccess.AccountEffectiveStatusActive},
		{name: "valid until boundary", status: consts.StatusEnabled, validUntil: gtime.NewFromTime(now), want: systemaccess.AccountEffectiveStatusActive},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := systemaccess.AccountEffectiveStatusAt(now, test.status, test.validFrom, test.validUntil); got != test.want {
				t.Fatalf("got status %q, want %q", got, test.want)
			}
		})
	}
}

func TestAdminUserLockedAt(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	if systemauditlog.AdminUserLockedAt(now, nil) {
		t.Fatal("user without locked_until must be unlocked")
	}
	if systemauditlog.AdminUserLockedAt(now, gtime.NewFromTime(now)) {
		t.Fatal("lock must expire at the locked_until boundary")
	}
	if systemauditlog.AdminUserLockedAt(now, gtime.NewFromTime(now.Add(-time.Second))) {
		t.Fatal("past locked_until must be unlocked")
	}
	if !systemauditlog.AdminUserLockedAt(now, gtime.NewFromTime(now.Add(time.Second))) {
		t.Fatal("future locked_until must be locked")
	}
}

func TestValidateManualUserLock(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	future := gtime.NewFromTime(now.Add(time.Hour))
	past := gtime.NewFromTime(now.Add(-time.Second))

	if err := validateManualUserLock(now, 10, 10, future); err == nil {
		t.Fatal("current user must not be allowed to lock itself")
	}
	for _, lockedUntil := range []*gtime.Time{nil, gtime.NewFromTime(now), past} {
		if err := validateManualUserLock(now, 10, 11, lockedUntil); err == nil {
			t.Fatalf("non-future locked_until must be rejected: %v", lockedUntil)
		}
	}
	if err := validateManualUserLock(now, 10, 11, future); err != nil {
		t.Fatalf("future locked_until must be accepted: %v", err)
	}
}

func TestRoleEffectiveStatusAt(t *testing.T) {
	now := time.Date(2026, 8, 12, 12, 0, 0, 0, time.UTC)
	future := gtime.NewFromTime(now.Add(time.Hour))
	past := gtime.NewFromTime(now.Add(-time.Hour))

	tests := []struct {
		name       string
		status     int
		validFrom  *gtime.Time
		validUntil *gtime.Time
		want       string
	}{
		{name: "permanent", status: consts.StatusEnabled, want: systemaccess.AccountEffectiveStatusActive},
		{name: "not started", status: consts.StatusEnabled, validFrom: future, want: systemaccess.AccountEffectiveStatusNotStarted},
		{name: "expired", status: consts.StatusEnabled, validUntil: past, want: systemaccess.AccountEffectiveStatusExpired},
		{name: "disabled", status: 2, want: systemaccess.AccountEffectiveStatusDisabled},
		{name: "valid from boundary", status: consts.StatusEnabled, validFrom: gtime.NewFromTime(now), want: systemaccess.AccountEffectiveStatusActive},
		{name: "valid until boundary", status: consts.StatusEnabled, validUntil: gtime.NewFromTime(now), want: systemaccess.AccountEffectiveStatusActive},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := systemaccess.RoleEffectiveStatusAt(now, test.status, test.validFrom, test.validUntil); got != test.want {
				t.Fatalf("got status %q, want %q", got, test.want)
			}
		})
	}
}

func TestValidateAccountValidityWindow(t *testing.T) {
	from := gtime.NewFromTime(time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC))
	until := from.Add(-time.Minute)
	if err := systemaccess.ValidateAccountValidityWindow(from, until); err == nil {
		t.Fatal("valid_until before valid_from must be rejected")
	}
	until = from.Add(time.Minute)
	if err := systemaccess.ValidateAccountValidityWindow(from, until); err != nil {
		t.Fatalf("ordered account validity window must pass: %v", err)
	}
}

func TestCapAccountLifetimeSeconds(t *testing.T) {
	if got := systemauth.CapAccountLifetimeSeconds(120, nil); got != 120 {
		t.Fatalf("permanent account lifetime should keep configured ttl, got %d", got)
	}

	future := gtime.NewFromTime(time.Now().Add(5 * time.Second))
	if got := systemauth.CapAccountLifetimeSeconds(120, future); got < 3 || got > 5 {
		t.Fatalf("account expiry should cap configured ttl, got %d", got)
	}

	past := gtime.NewFromTime(time.Now().Add(-time.Second))
	if got := systemauth.CapAccountLifetimeSeconds(120, past); got > 0 {
		t.Fatalf("expired account must not receive a positive ttl, got %d", got)
	}
}

func TestFieldPermissionProtectsSensitiveUserFields(t *testing.T) {
	permissions := systemaccess.NewFieldPermissionSet([]string{"system:user:email"})
	if got := permissions.Mode("system:user", "email"); got != systemaccess.FieldPermissionHidden {
		t.Fatalf("unversioned field permission codes must be ignored, got %q", got)
	}
	if got := permissions.Mode("system:user", "phone"); got != systemaccess.FieldPermissionHidden {
		t.Fatalf("unconfigured sensitive field must keep its hidden default, got %q", got)
	}

	permissions = systemaccess.NewFieldPermissionSet([]string{"system:user.email:editable"})
	if got := permissions.Mode("system:user", "email"); got != systemaccess.FieldPermissionEditable {
		t.Fatalf("explicit editable mode must be honored, got %q", got)
	}
}

func TestFieldPermissionUsesStrictestConfiguredMode(t *testing.T) {
	permissions := systemaccess.NewFieldPermissionSet([]string{
		"member:tenant-member.points:editable",
		"member:tenant-member.points:readonly",
		"member:tenant-member.points:hidden",
	})
	if got := permissions.Mode("member:tenant-member", "points"); got != systemaccess.FieldPermissionHidden {
		t.Fatalf("hidden must win across roles, got %q", got)
	}
	if permissions.CanView("member:tenant-member", "points") {
		t.Fatal("hidden field must not be visible")
	}
	if permissions.CanEdit("member:tenant-member", "points") {
		t.Fatal("hidden field must not be editable")
	}

	permissions = systemaccess.NewFieldPermissionSet([]string{"member:tenant-member.points:readonly"})
	if !permissions.CanView("member:tenant-member", "points") || permissions.CanEdit("member:tenant-member", "points") {
		t.Fatal("readonly field must be visible but not editable")
	}

	permissions = systemaccess.NewFieldPermissionSet([]string{"*"})
	if !permissions.CanEdit("system:user", "phone") {
		t.Fatal("platform super wildcard must keep all registered fields editable")
	}
}

func TestMergeFieldPermissionsAppliesEachRoleDefaultBeforeChoosingStrictest(t *testing.T) {
	permissions := systemaccess.MergeFieldPermissionSets([][]string{
		{"system:user.email:editable", "member:tenant-member.points:editable"},
		{"member:tenant-member.points:readonly"},
	})
	if got := permissions.Mode("system:user", "email"); got != systemaccess.FieldPermissionHidden {
		t.Fatalf("a role without sensitive user email access must keep the merged mode hidden, got %q", got)
	}
	if got := permissions.Mode("member:tenant-member", "points"); got != systemaccess.FieldPermissionReadonly {
		t.Fatalf("readonly must win over editable across roles, got %q", got)
	}
}

func TestMergeFieldPermissionsPreservesCurrentRestrictions(t *testing.T) {
	permissions := systemaccess.MergeFieldPermissionSets([][]string{
		{"system:dept.leaderUserId:editable"},
		{"system:dept.leaderUserId:hidden"},
	})
	if permissions.CanView("system:dept", "leaderUserId") || permissions.CanEdit("system:dept", "leaderUserId") {
		t.Fatal("merging roles lost a field restriction")
	}
}

func TestFieldPermissionWildcardDetection(t *testing.T) {
	if !systemaccess.HasFieldPermissionWildcard([]string{" system:user.email:readonly ", " * "}) {
		t.Fatal("trimmed wildcard must be detected")
	}
	if systemaccess.HasFieldPermissionWildcard([]string{"system:user.email:editable"}) {
		t.Fatal("ordinary field permissions must not be treated as wildcard")
	}
}

func TestValidateFieldPermissionCodesRejectsUnknownValues(t *testing.T) {
	valid := []string{"system:user.email:editable", "system:user.phone:readonly", "member:tenant-member.balance:hidden"}
	if err := systemaccess.ValidateFieldPermissionCodes(valid); err != nil {
		t.Fatalf("registered field permission codes must pass: %v", err)
	}
	if err := systemaccess.ValidateFieldPermissionCodes([]string{"system:user.password:editable"}); err == nil {
		t.Fatal("unregistered field permission must be rejected")
	}
	if err := systemaccess.ValidateFieldPermissionCodes([]string{"system:user:email"}); err == nil {
		t.Fatal("unversioned field permission code must be rejected")
	}
}

func TestRequestedIDsBelongToAllowedSet(t *testing.T) {
	if !systemaccess.RequestedIDsAllowed([]int64{10, 10, 20}, []int64{10, 20}) {
		t.Fatal("duplicate requested IDs should be accepted when every unique ID is allowed")
	}
	if systemaccess.RequestedIDsAllowed([]int64{10, 30}, []int64{10, 20}) {
		t.Fatal("an ID outside the allowed set must be rejected")
	}
}

func TestValidateOptionalPhone(t *testing.T) {
	for _, phone := range []string{"", "+60 12-345 6789"} {
		if err := phonevalidation.ValidateOptionalPhone(phone); err != nil {
			t.Fatalf("expected %q to pass: %v", phone, err)
		}
	}
	for _, phone := range []string{"123", "12abc678"} {
		if err := phonevalidation.ValidateOptionalPhone(phone); err == nil {
			t.Fatalf("expected %q to be rejected", phone)
		}
	}
}
