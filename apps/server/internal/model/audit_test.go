package model

import (
	"testing"

	"github.com/gogf/gf/v2/util/gconv"
)

func TestAuditInfoSupportsFlatDatabaseColumnMapping(t *testing.T) {
	var row struct{ AuditInfo }
	if err := gconv.Struct(map[string]any{
		"created_by": 11,
		"created_at": "2026-09-05 10:00:00",
		"updated_by": 12,
		"updated_at": "2026-09-05 11:00:00",
	}, &row); err != nil {
		t.Fatal(err)
	}
	if row.CreatedBy != 11 || row.UpdatedBy != 12 {
		t.Fatalf("unexpected actor mapping: %#v", row.AuditInfo)
	}
	if row.CreatedAt == "" || row.UpdatedAt == "" {
		t.Fatalf("unexpected timestamp mapping: %#v", row.AuditInfo)
	}
}
