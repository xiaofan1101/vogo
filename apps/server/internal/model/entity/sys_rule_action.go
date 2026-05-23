// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleAction is the golang structure for table sys_rule_action.
type SysRuleAction struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	RuleId       int64       `json:"rule_id"       orm:"rule_id"       description:""`
	ActionType   string      `json:"action_type"   orm:"action_type"   description:""`
	ActionParams *gjson.Json `json:"action_params" orm:"action_params" description:""`
	Sort         int         `json:"sort"          orm:"sort"          description:""`
	Status       int         `json:"status"        orm:"status"        description:""`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:""`
	UpdatedBy    int64       `json:"updated_by"    orm:"updated_by"    description:""`
	DeletedBy    int64       `json:"deleted_by"    orm:"deleted_by"    description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
	DeletedAt    *gtime.Time `json:"deleted_at"    orm:"deleted_at"    description:""`
}
