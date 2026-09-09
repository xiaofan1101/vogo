package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"vogo/internal/security/jobpayload"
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

func TestIdentityEmployeeRestoreRekeysWithoutCreatingLogin(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("h", 32))
	key, err := jobpayload.Key(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	payload, err := jobpayload.EncryptJSONObject(key, "old", int64(1), identityEmployeePurpose, map[string]any{"id": "employee", "email": "employee@example.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]map[string]any{{"id": 1, "tenant_id": "old", "external_id": "employee", "user_id": nil, "snapshot": payload}, {"id": 2, "tenant_id": "old", "external_id": "legacy", "snapshot": map[string]any{}}})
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
	rows, err := decodeRestoreRows(result)
	if err != nil {
		t.Fatal(err)
	}
	row := rows[0]
	if row["user_id"] != nil || restoreInt64(row["source_version"]) != 0 || strings.Contains(string(result), "employee@example.invalid") {
		t.Fatal("restore created authority or exposed profile")
	}
	value, _, err := jobpayload.DecryptJSONObject(key, "new", restoreInt64(row["id"]), identityEmployeePurpose, restoreJSONObject(row["snapshot"]))
	if err != nil || value["id"] != "employee" {
		t.Fatal("employee profile not rebound to restored tenant")
	}
	if _, _, err = jobpayload.DecryptJSONObject(key, "old", int64(1), identityEmployeePurpose, restoreJSONObject(row["snapshot"])); err == nil {
		t.Fatal("old tenant can decrypt restored employee")
	}
	if len(restoreJSONObject(rows[1]["snapshot"])) != 0 {
		t.Fatal("legacy login identity unexpectedly gained an HR profile")
	}
}
