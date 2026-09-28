package backup

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"vogo/internal/security/directory"
	"vogo/internal/security/jobpayload"
	systemservice "vogo/internal/service/system"
	"vogo/internal/snapshot"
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
	source, _ := snapshot.DecodeRestoreRows(tables["admin_identity_source"])
	if snapshot.RestoreInt64(source[0]["status"]) != 2 || snapshot.RestoreInt64(source[0]["version"]) != 6 {
		t.Fatal("restored source retained authority")
	}
	identity, _ := snapshot.DecodeRestoreRows(tables["admin_external_identity"])
	if snapshot.RestoreInt64(identity[0]["source_version"]) != 0 || identity[0]["status"] != "revoked" {
		t.Fatal("restore resurrected identity")
	}
	runs, _ := snapshot.DecodeRestoreRows(tables["admin_identity_sync_run"])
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

func TestIdentityOrganizationRestoreRewritesNestedDepartmentIDs(t *testing.T) {
	r := newTenantRestoreRewriter("old", "new", func() int64 { return 900 })
	r.idMaps["admin_dept"] = map[string]interface{}{"11": int64(111), "12": int64(112)}
	row := map[string]interface{}{"kind": "ldap", "settings": map[string]interface{}{"organization": map[string]interface{}{"mode": "mapped", "rootDeptId": "11", "mappings": []interface{}{map[string]interface{}{"externalId": "upstream-stable", "deptId": "12"}}}}}
	if err := r.rewriteIdentityOrganization("admin_identity_source", row); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(row["settings"])
	var cfg directory.Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal("restored config no longer decodes", err)
	}
	if cfg.Organization.RootDeptID != 111 || cfg.Organization.Mappings[0].DeptID != 112 || cfg.Organization.Mappings[0].ExternalID != "upstream-stable" {
		t.Fatal("cross-tenant organization mapping retained", string(raw))
	}
}

func TestIdentityOrganizationRestoreRequiresCurrentConfiguration(t *testing.T) {
	r := newTenantRestoreRewriter("source", "target", func() int64 { return 900 })
	row := map[string]interface{}{"kind": "ldap", "settings": map[string]interface{}{}}
	if err := r.rewriteIdentityOrganization("admin_identity_source", row); err == nil {
		t.Fatal("restore silently accepted directory configuration without organization")
	}
	row["kind"] = "oidc"
	if err := r.rewriteIdentityOrganization("admin_identity_source", row); err != nil {
		t.Fatal("login-only source unexpectedly requires an organization", err)
	}
}

func TestIdentityEmployeeRestoreRekeysWithoutCreatingLogin(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("h", 32))
	key, err := jobpayload.Key(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	payload, err := jobpayload.EncryptJSONObject(key, "old", int64(1), systemservice.IdentityEmployeePurpose, map[string]any{"id": "employee", "email": "employee@example.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]map[string]any{{"id": 1, "tenant_id": "old", "external_id": "employee", "user_id": nil, "snapshot": payload}, {"id": 2, "tenant_id": "old", "external_id": "login-only", "snapshot": map[string]any{}}})
	if err != nil {
		t.Fatal(err)
	}
	seq := int64(100)
	r := newTenantRestoreRewriter("old", "new", func() int64 { seq++; return seq })
	r.jobPayloadKey = key
	result, err := r.rewriteRows("admin_external_identity", raw)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := snapshot.DecodeRestoreRows(result)
	if err != nil {
		t.Fatal(err)
	}
	row := rows[0]
	if row["user_id"] != nil || snapshot.RestoreInt64(row["source_version"]) != 0 || strings.Contains(string(result), "employee@example.invalid") {
		t.Fatal("restore created authority or exposed profile")
	}
	value, _, err := jobpayload.DecryptJSONObject(key, "new", snapshot.RestoreInt64(row["id"]), systemservice.IdentityEmployeePurpose, snapshot.RestoreJSONObject(row["snapshot"]))
	if err != nil || value["id"] != "employee" {
		t.Fatal("employee profile not rebound to restored tenant")
	}
	if _, _, err = jobpayload.DecryptJSONObject(key, "old", int64(1), systemservice.IdentityEmployeePurpose, snapshot.RestoreJSONObject(row["snapshot"])); err == nil {
		t.Fatal("old tenant can decrypt restored employee")
	}
	if len(snapshot.RestoreJSONObject(rows[1]["snapshot"])) != 0 {
		t.Fatal("login-only identity unexpectedly gained an employee profile")
	}
}
