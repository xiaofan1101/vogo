// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgentHeartbeat is the golang structure for table sys_compute_agent_heartbeat.
type SysComputeAgentHeartbeat struct {
	AgentId        string      `json:"agent_id"        orm:"agent_id"        description:""`
	TotalSlots     int         `json:"total_slots"     orm:"total_slots"     description:""`
	AvailableSlots int         `json:"available_slots" orm:"available_slots" description:""`
	Payload        *gjson.Json `json:"payload"         orm:"payload"         description:""`
	ReportedAt     *gtime.Time `json:"reported_at"     orm:"reported_at"     description:""`
}
