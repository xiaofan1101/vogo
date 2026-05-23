// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgentFieldProfile is the golang structure of table sys_compute_agent_field_profile for DAO operations like Where/Data.
type SysComputeAgentFieldProfile struct {
	g.Meta       `orm:"table:sys_compute_agent_field_profile, do:true"`
	TenantId     any         //
	TaskId       any         //
	FieldPath    any         //
	FieldType    any         //
	TypeStats    *gjson.Json //
	SampleValues *gjson.Json //
	Count        any         //
	NullCount    any         //
	AgentIds     *gjson.Json //
	FirstSeenAt  *gtime.Time //
	LastSeenAt   *gtime.Time //
	UpdatedAt    *gtime.Time //
}
