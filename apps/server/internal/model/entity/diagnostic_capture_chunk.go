// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// DiagnosticCaptureChunk is the golang structure for table diagnostic_capture_chunk.
type DiagnosticCaptureChunk struct {
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:"所属租户，与采集记录一致"`
	CaptureId int64       `json:"capture_id" orm:"capture_id" description:"所属采集记录编号"`
	Seq       int         `json:"seq"        orm:"seq"        description:"分片序号，从 0 开始连续"`
	Data      []byte      `json:"data"       orm:"data"       description:"分片内容，每片最大 256 KiB"`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
