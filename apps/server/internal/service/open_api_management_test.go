package service

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestManagedAPITokenSecretAndRotation(t *testing.T) {
	first, key, hash, err := newManagedAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	if key == "" || first == hash || !verifyManagedAPIToken(first, hash) {
		t.Fatal("token must use a one-way digest")
	}
	if parsed, err := managedAPITokenKey(first); err != nil || parsed != key {
		t.Fatal("token key mismatch")
	}
	second, _, _, err := newManagedAPIToken()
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

func TestManagedAPIRestoreDoesNotResurrectAccess(t *testing.T) {
	token, key, hash, err := newManagedAPIToken()
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]json.RawMessage{
		"open_api_token":        json.RawMessage(fmt.Sprintf(`[{"id":1,"status":1,"token_key":%q,"secret_hash":%q}]`, key, hash)),
		"open_api_registration": json.RawMessage(`[{"id":2,"status":1,"public_key":"pub_old","auth_mode":"public"}]`),
	}
	if err := prepareManagedAPIRestore(tables); err != nil {
		t.Fatal(err)
	}
	tokens, err := decodeRestoreRows(tables["open_api_token"])
	if err != nil {
		t.Fatal(err)
	}
	if restoreInt64(tokens[0]["status"]) != 2 || verifyManagedAPIToken(token, stringFromJSON(tokens[0]["secret_hash"])) || stringFromJSON(tokens[0]["token_key"]) == key {
		t.Fatal("restore revived a credential")
	}
	registrations, _ := decodeRestoreRows(tables["open_api_registration"])
	if restoreInt64(registrations[0]["status"]) != 2 || stringFromJSON(registrations[0]["public_key"]) == "pub_old" {
		t.Fatal("restore revived a public publication")
	}
}
