package service

import (
	"testing"
	"time"
)

func TestValidatePasswordPolicy(t *testing.T) {
	policy := passwordPolicy{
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
		if err := validatePasswordPolicy(password, policy); err == nil {
			t.Fatalf("expected password %q to be rejected", password)
		}
	}
	if err := validatePasswordPolicy("StrongPass1!", policy); err != nil {
		t.Fatalf("expected strong password to pass: %v", err)
	}
}

func TestRoleValidityWindow(t *testing.T) {
	now := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)

	if !roleValidAt(now, nil, nil) {
		t.Fatal("role without validity boundaries should be active")
	}
	future := now.Add(time.Hour)
	if roleValidAt(now, &future, nil) {
		t.Fatal("role must not be active before valid_from")
	}
	past := now.Add(-time.Hour)
	if roleValidAt(now, nil, &past) {
		t.Fatal("role must not be active after valid_until")
	}
}

func TestValidateRoleValidityWindow(t *testing.T) {
	from := time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC)
	until := from.Add(-time.Minute)
	if err := validateRoleValidityWindow(&from, &until); err == nil {
		t.Fatal("valid_until before valid_from must be rejected")
	}
	until = from.Add(time.Minute)
	if err := validateRoleValidityWindow(&from, &until); err != nil {
		t.Fatalf("ordered validity window must pass: %v", err)
	}
}

func TestFieldPermissionProtectsSensitiveUserFields(t *testing.T) {
	permissions := newFieldPermissionSet([]string{"system:user:email"})
	if !permissions.Allows("system:user:email") {
		t.Fatal("configured email field permission should be allowed")
	}
	if permissions.Allows("system:user:phone") {
		t.Fatal("phone field should remain protected without permission")
	}
}

func TestRequestedIDsBelongToAllowedSet(t *testing.T) {
	if !requestedIDsAllowed([]int64{10, 10, 20}, []int64{10, 20}) {
		t.Fatal("duplicate requested IDs should be accepted when every unique ID is allowed")
	}
	if requestedIDsAllowed([]int64{10, 30}, []int64{10, 20}) {
		t.Fatal("an ID outside the allowed set must be rejected")
	}
}

func TestValidateOptionalPhone(t *testing.T) {
	for _, phone := range []string{"", "+60 12-345 6789"} {
		if err := validateOptionalPhone(phone); err != nil {
			t.Fatalf("expected %q to pass: %v", phone, err)
		}
	}
	for _, phone := range []string{"123", "12abc678"} {
		if err := validateOptionalPhone(phone); err == nil {
			t.Fatalf("expected %q to be rejected", phone)
		}
	}
}
