package system

import (
	"testing"
	"time"
)

func TestManagedAPITokenSecretAndRotation(t *testing.T) {
	first, key, hash, err := NewManagedAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	if key == "" || first == hash || !verifyManagedAPIToken(first, hash) {
		t.Fatal("token must use a one-way digest")
	}
	if parsed, err := managedAPITokenKey(first); err != nil || parsed != key {
		t.Fatal("token key mismatch")
	}
	second, _, _, err := NewManagedAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	if verifyManagedAPIToken(second, hash) {
		t.Fatal("rotated/unrelated token accepted")
	}
	for _, value := range []string{"", "*", "Bearer " + first, "legacy-token", first + "x"} {
		if _, err := managedAPITokenKey(value); err == nil {
			t.Fatalf("invalid token format accepted: length %d", len(value))
		}
	}
}

func TestManagedAPIAccessDefaultsToDeny(t *testing.T) {
	now := time.Now()
	base := managedAPIGate{Registered: true, GroupActive: true, EndpointActive: true, Mode: "token", TokenActive: true, RoleAllowed: true}
	if !base.allows(now) {
		t.Fatal("explicitly authorized request denied")
	}
	for _, mutate := range []func(*managedAPIGate){
		func(g *managedAPIGate) { g.Registered = false },
		func(g *managedAPIGate) { g.GroupActive = false },
		func(g *managedAPIGate) { g.EndpointActive = false },
		func(g *managedAPIGate) { g.Mode = "unknown" },
		func(g *managedAPIGate) { g.TokenActive = false },
		func(g *managedAPIGate) { g.RoleAllowed = false },
		func(g *managedAPIGate) { expired := now.Add(-time.Second); g.ExpiresAt = &expired },
	} {
		candidate := base
		mutate(&candidate)
		if candidate.allows(now) {
			t.Fatal("incomplete authorization accepted")
		}
	}
	base.Mode = "public"
	base.TokenActive = false
	base.RoleAllowed = false
	if !base.allows(now) {
		t.Fatal("explicit public registration should not require a token")
	}
	base.GroupActive = false
	if base.allows(now) {
		t.Fatal("public mode bypassed a disabled group")
	}
}
