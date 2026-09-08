package service

import (
	"encoding/json"
	"testing"
)

func TestIdentityRestoreNeverReactivatesAuthority(t *testing.T) {
	tables := map[string]json.RawMessage{
		"admin_identity_source":   json.RawMessage(`[{"id":1,"status":1,"version":5}]`),
		"admin_external_identity": json.RawMessage(`[{"id":2,"source_version":5,"valid_until":"2099-01-01T00:00:00Z","status":"revoked"}]`),
		"admin_identity_ticket":   json.RawMessage(`[{"id":3,"expires_at":"2099-01-01T00:00:00Z"}]`),
		"admin_identity_sync_run": json.RawMessage(`[{"id":4,"status":"running","snapshot":{"ciphertext":"unused"}}]`),
	}
	if err := prepareIdentityRestore(tables); err != nil {
		t.Fatal(err)
	}
	source, _ := decodeRestoreRows(tables["admin_identity_source"])
	if restoreInt64(source[0]["status"]) != 2 || restoreInt64(source[0]["version"]) != 6 {
		t.Fatal("restored source retained authority")
	}
	identity, _ := decodeRestoreRows(tables["admin_external_identity"])
	if restoreInt64(identity[0]["source_version"]) != 0 || identity[0]["status"] != "revoked" {
		t.Fatal("restore resurrected identity")
	}
	runs, _ := decodeRestoreRows(tables["admin_identity_sync_run"])
	if runs[0]["status"] != "failed" {
		t.Fatal("restore resumed stale sync work")
	}
	var snapshot map[string]any
	raw, _ := json.Marshal(runs[0]["snapshot"])
	_ = json.Unmarshal(raw, &snapshot)
	if len(snapshot) != 0 {
		t.Fatal("restore retained executable preview")
	}
}
