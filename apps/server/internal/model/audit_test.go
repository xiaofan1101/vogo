package model

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"
)

// 数据库驱动把 timestamptz 读成按会话时区的 *gtime.Time；扫描进审计信息后要保留时刻，不能变成不带时区的文字。
func TestAuditInfoSupportsFlatDatabaseColumnMapping(t *testing.T) {
	session := time.FixedZone("Asia/Shanghai", 8*3600)
	created := time.Date(2026, 9, 5, 10, 0, 0, 0, session)
	updated := time.Date(2026, 9, 5, 11, 0, 0, 0, session)
	var row struct{ AuditInfo }
	if err := gconv.Struct(map[string]any{
		"created_by": 11,
		"created_at": gtime.NewFromTime(created),
		"updated_by": 12,
		"updated_at": gtime.NewFromTime(updated),
	}, &row); err != nil {
		t.Fatal(err)
	}
	if row.CreatedBy != 11 || row.UpdatedBy != 12 {
		t.Fatalf("unexpected actor mapping: %#v", row.AuditInfo)
	}
	if row.CreatedAt == nil || !row.CreatedAt.Time.Equal(created) || row.UpdatedAt == nil || !row.UpdatedAt.Time.Equal(updated) {
		t.Fatalf("unexpected timestamp mapping: %#v", row.AuditInfo)
	}
}
