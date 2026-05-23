// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgentFieldProfile is the golang structure for table sys_compute_agent_field_profile.
type SysComputeAgentFieldProfile struct {
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	TaskId       int64       `json:"task_id"       orm:"task_id"       description:""`
	FieldPath    string      `json:"field_path"    orm:"field_path"    description:""`
	FieldType    string      `json:"field_type"    orm:"field_type"    description:""`
	TypeStats    *gjson.Json `json:"type_stats"    orm:"type_stats"    description:""`
	SampleValues *gjson.Json `json:"sample_values" orm:"sample_values" description:""`
	Count        int64       `json:"count"         orm:"count"         description:""`
	NullCount    int64       `json:"null_count"    orm:"null_count"    description:""`
	AgentIds     *gjson.Json `json:"agent_ids"     orm:"agent_ids"     description:""`
	FirstSeenAt  *gtime.Time `json:"first_seen_at" orm:"first_seen_at" description:""`
	LastSeenAt   *gtime.Time `json:"last_seen_at"  orm:"last_seen_at"  description:""`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
}
