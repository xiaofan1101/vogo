package backup

import (
	"encoding/json"
	"testing"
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
