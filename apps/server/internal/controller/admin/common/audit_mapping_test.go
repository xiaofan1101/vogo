package common

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	commonApi "vogo/api/admin/common"
	"vogo/internal/model"
)

// 各列表的审计时间都经 MapAuditInfo 转给前端：数据库按会话时区读出的时间要转成 UTC 的 RFC 3339，
// 没有时间（例如继承的平台字典清空了审计信息）时返回空字符串。
func TestMapAuditInfoFormatsUTCRFC3339(t *testing.T) {
	session := time.FixedZone("Asia/Shanghai", 8*3600)
	got := MapAuditInfo(model.AuditInfo{
		CreatedBy: 1, CreatedByName: "Alice", CreatedAt: gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, session)),
		UpdatedBy: 2, UpdatedByName: "Bob", UpdatedAt: gtime.NewFromTime(time.Date(2026, 12, 10, 0, 5, 0, 0, session)),
	})
	want := commonApi.AuditInfo{
		CreatedBy: 1, CreatedByName: "Alice", CreatedAt: "2026-12-09T03:30:47Z",
		UpdatedBy: 2, UpdatedByName: "Bob", UpdatedAt: "2026-12-09T16:05:00Z",
	}
	if got != want {
		t.Fatalf("MapAuditInfo() = %#v, want %#v", got, want)
	}
	if empty := MapAuditInfo(model.AuditInfo{}); empty.CreatedAt != "" || empty.UpdatedAt != "" {
		t.Fatalf("missing audit times must stay empty, got %#v", empty)
	}
}
