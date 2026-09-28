package backup

import (
	"encoding/json"
	"testing"
)

func TestMemberAuthRestoreKeepsSecurityStateCurrent(t *testing.T) {
	tables := map[string]json.RawMessage{"tenant_member_identity": json.RawMessage(`[{"status":"active"}]`), "tenant_member_sms_challenge": json.RawMessage(`[{"code_mac":"old"}]`), "auth_session_version": json.RawMessage(`[{"principal_type":"member","version":3},{"principal_type":"admin","version":4}]`)}
	if err := prepareMemberAuthRestore(tables); err != nil {
		t.Fatal(err)
	}
	if _, ok := tables["tenant_member_identity"]; ok {
		t.Fatal("restore would resurrect old identity state")
	}
	var rows []map[string]any
	if err := json.Unmarshal(tables["auth_session_version"], &rows); err != nil {
		t.Fatal(err)
	}
	if rows[0]["version"].(float64) <= 3 || rows[1]["version"].(float64) != 4 {
		t.Fatal("member restore session version was reused")
	}
}
