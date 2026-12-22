package model

import "github.com/gogf/gf/v2/os/gtime"

// AuditInfo contains the current creator and last-modifier metadata for a mutable record.
// 时间按 *gtime.Time 读出：数据库按会话时区返回 timestamptz，扫描成 string 会丢掉时区；
// 给前端的接口用 viewtime.Format 转成 UTC 的 RFC 3339（见 controller/admin/common 的 MapAuditInfo）。
type AuditInfo struct {
	CreatedBy     int64       `json:"created_by"`
	CreatedByName string      `json:"created_by_name"`
	CreatedAt     *gtime.Time `json:"created_at"`
	UpdatedBy     int64       `json:"updated_by"`
	UpdatedByName string      `json:"updated_by_name"`
	UpdatedAt     *gtime.Time `json:"updated_at"`
}
