package backup

import (
	"context"
	"encoding/json"
	"testing"

	"vogo/internal/snapshot"
)

func TestEmployeeRestoreRequiresCompleteAccountRelationships(t *testing.T) {
	tables := map[string]json.RawMessage{
		"admin_user":              json.RawMessage(`[{"id":1}]`),
		"admin_employee":          json.RawMessage(`[{"id":3,"user_id":1,"primary_identity_id":null,"merged_into_id":0}]`),
		"admin_external_identity": json.RawMessage(`[]`),
	}
	if err := validateEmployeeRestoreLinks(tables); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{`[]`, `[{"id":3,"primary_identity_id":null}]`, `[{"id":3,"user_id":2,"primary_identity_id":null}]`, `[{"id":3,"user_id":1,"primary_identity_id":9}]`} {
		tables["admin_employee"] = json.RawMessage(invalid)
		if err := validateEmployeeRestoreLinks(tables); err == nil {
			t.Fatal("incomplete personnel backup accepted")
		}
	}
	tables["admin_employee"] = json.RawMessage(`[{"id":3,"user_id":1,"primary_identity_id":9,"merged_into_id":0}]`)
	tables["admin_external_identity"] = json.RawMessage(`[{"id":9,"user_id":1,"employee_id":3}]`)
	if err := validateEmployeeRestoreLinks(tables); err != nil {
		t.Fatal(err)
	}
	tables["admin_external_identity"] = json.RawMessage(`[{"id":9,"user_id":2,"employee_id":3}]`)
	if err := validateEmployeeRestoreLinks(tables); err == nil {
		t.Fatal("mismatching directory account accepted")
	}
}

func TestEmployeeRestoreRewritesOrganizationAndAccountSeparately(t *testing.T) {
	r := newTenantRestoreRewriter("source", "target", func() int64 { return 900 })
	r.idMaps["admin_employee"] = map[string]interface{}{"3": int64(103)}
	r.idMaps["admin_user"] = map[string]interface{}{"1": int64(101)}
	r.idMaps["admin_dept"] = map[string]interface{}{"2": int64(102)}
	raw, err := r.rewriteRows(context.Background(), "admin_employee", json.RawMessage(`[{"id":3,"tenant_id":"source","user_id":1,"primary_identity_id":null,"primary_dept_id":2,"merged_into_id":0}]`))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := snapshot.DecodeRestoreRows(raw)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.RestoreInt64(rows[0]["user_id"]) != 101 || snapshot.RestoreInt64(rows[0]["primary_dept_id"]) != 102 || rows[0]["primary_identity_id"] != nil {
		t.Fatal("restore changed local ownership or retained foreign IDs")
	}
}
