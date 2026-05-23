// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgentHeartbeat is the golang structure of table sys_compute_agent_heartbeat for DAO operations like Where/Data.
type SysComputeAgentHeartbeat struct {
	g.Meta         `orm:"table:sys_compute_agent_heartbeat, do:true"`
	AgentId        any         //
	TotalSlots     any         //
	AvailableSlots any         //
	Payload        *gjson.Json //
	ReportedAt     *gtime.Time //
}
