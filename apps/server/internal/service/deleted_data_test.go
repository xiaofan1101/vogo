package service

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDeletedParentSnapshotsAreRewrittenDuringTenantRestore(t *testing.T) {
	seq := int64(7000)
	r := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	data, err := r.rewriteTableSet(map[string]json.RawMessage{
		"cms_page":      json.RawMessage(`[{"id":1,"tenant_id":"tenant_a","slug":"renamed"}]`),
		"cms_block":     json.RawMessage(`[{"id":2,"tenant_id":"tenant_a","page_slug":"old-name","delete_parent_id":1,"deleted_at":"2026-09-06T00:00:00Z"}]`),
		"sys_dict_type": json.RawMessage(`[{"id":3,"tenant_id":"tenant_a","type":"type"}]`),
		"sys_dict_data": json.RawMessage(`[{"id":4,"tenant_id":"tenant_a","dict_type":"type","delete_parent_id":3,"deleted_at":"2026-09-06T00:00:00Z"}]`),
	}, tenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"cms_block", "cms_page"}, {"sys_dict_data", "sys_dict_type"}} {
		child := decodeTestRestoreRows(t, data[pair[0]])[0]
		parent := decodeTestRestoreRows(t, data[pair[1]])[0]
		if child["delete_parent_id"] != parent["id"] {
			t.Fatalf("%s lost parent snapshot during tenant ID remapping", pair[0])
		}
	}
}

func TestDeletedDataMutationRequiresViewAndAction(t *testing.T) {
	for _, action := range []string{"restore", "purge"} {
		want := []string{"system:user:deleted:list", "system:user:deleted:" + action}
		if got := deletedDataRequiredCodes("system:user", action); !reflect.DeepEqual(got, want) {
			t.Fatalf("permission conjunction: got %v, want %v", got, want)
		}
	}
}

func TestDeletedDataCatalogDoesNotExposeSecrets(t *testing.T) {
	for resource, definition := range deletedDataResources {
		for _, field := range definition.fields {
			switch field {
			case "password", "email", "phone", "secret_hash", "token_id", "value", "field_permissions":
				t.Fatalf("resource %s exposes a sensitive field without the field-permission mapper: %s", resource, field)
			}
		}
	}
}

func TestDeletedDataButtonsFollowPackageBusinessScope(t *testing.T) {
	rows := []tenantMenuSeedRow{
		{Id: 1, AuthCode: "system:user:list"},
		{Id: 2, AuthCode: "system:user:deleted:list"},
		{Id: 3, AuthCode: "system:user:deleted:restore"},
		{Id: 4, AuthCode: "system:role:deleted:purge"},
	}
	allowed := buildTenantSeedMenuAllowSet(rows, []int64{1})
	if !allowed[2] || !allowed[3] || allowed[4] {
		t.Fatalf("package availability = %v", allowed)
	}
	for _, code := range []string{"system:user:deleted:list", "system:user:deleted:restore", "system:user:deleted:purge"} {
		if !isDeletedDataPermission(code) {
			t.Fatalf("must require explicit role grant: %s", code)
		}
	}
}
