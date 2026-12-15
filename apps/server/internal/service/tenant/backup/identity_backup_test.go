package backup

import (
	"encoding/json"
	"testing"
)

func TestIdentityRestoreNeverReactivatesAuthority(t *testing.T) {
	tables := map[string]json.RawMessage{
		"admin_identity_source":   json.RawMessage(`[{"id":1,"status":1,"version":5}]`),
		"admin_external_identity": json.RawMessage(`[{"id":2,"source_version":5,"valid_until":"2099-01-01T00:00:00Z","status":"revoked"}]`),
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
}
