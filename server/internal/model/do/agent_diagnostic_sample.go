// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentDiagnosticSample is the golang structure of table agent_diagnostic_sample for DAO operations like Where/Data.
type AgentDiagnosticSample struct {
	g.Meta               `orm:"table:agent_diagnostic_sample, do:true"`
	Id                   any         //
	TenantId             any         //
	RuntimeEnvironmentId any         //
	NodeId               any         //
	AgentType            any         //
	CollectedAt          *gtime.Time //
	CpuPercent           any         //
	MemoryBytes          any         //
	HeapBytes            any         //
	DiskFreeBytes        any         //
	Goroutines           any         //
	GcPauseNs            any         //
	OpenFds              any         //
	RunningTasks         any         //
	QueueDepth           any         //
	SpoolBytes           any         //
	OutboxItems          any         //
	DeadLetterItems      any         //
	ReconnectCount       any         //
	WebsocketRttMs       any         //
	HandlerMetrics       *gjson.Json //
	CreatedAt            *gtime.Time //
}
