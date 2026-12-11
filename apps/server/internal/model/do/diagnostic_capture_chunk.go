// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// DiagnosticCaptureChunk is the golang structure of table diagnostic_capture_chunk for DAO operations like Where/Data.
type DiagnosticCaptureChunk struct {
	g.Meta    `orm:"table:diagnostic_capture_chunk, do:true"`
	TenantId  any         // 所属租户，与采集记录一致
	CaptureId any         // 所属采集记录编号
	Seq       any         // 分片序号，从 0 开始连续
	Data      []byte      // 分片内容，每片最大 256 KiB
	CreatedAt *gtime.Time //
}
