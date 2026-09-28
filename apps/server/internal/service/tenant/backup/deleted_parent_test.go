package backup

import (
	"encoding/json"
	"testing"

	"vogo/internal/tenancy"
)

func TestDeletedParentSnapshotsAreRewrittenDuringTenantRestore(t *testing.T) {
	seq := int64(7000)
	r := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	data, err := r.rewriteTableSet(map[string]json.RawMessage{
		"cms_page":      json.RawMessage(`[{"id":1,"tenant_id":"tenant_a","slug":"renamed"}]`),
		"cms_block":     json.RawMessage(`[{"id":2,"tenant_id":"tenant_a","page_slug":"old-name","delete_parent_id":1,"deleted_at":"2026-09-06T00:00:00Z"}]`),
		"sys_dict_type": json.RawMessage(`[{"id":3,"tenant_id":"tenant_a","type":"type"}]`),
		"sys_dict_data": json.RawMessage(`[{"id":4,"tenant_id":"tenant_a","dict_type":"type","delete_parent_id":3,"deleted_at":"2026-09-06T00:00:00Z"}]`),
	}, tenancy.TenantScopedTableNames())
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
