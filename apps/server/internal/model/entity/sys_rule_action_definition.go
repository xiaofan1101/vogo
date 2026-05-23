// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleActionDefinition is the golang structure for table sys_rule_action_definition.
type SysRuleActionDefinition struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	Scope        string      `json:"scope"         orm:"scope"         description:""`
	ActionType   string      `json:"action_type"   orm:"action_type"   description:""`
	ExecutorType string      `json:"executor_type" orm:"executor_type" description:""`
	ActionGroup  string      `json:"action_group"  orm:"action_group"  description:""`
	Title        string      `json:"title"         orm:"title"         description:""`
	Description  string      `json:"description"   orm:"description"   description:""`
	AsyncOnly    bool        `json:"async_only"    orm:"async_only"    description:""`
	ParamSchema  *gjson.Json `json:"param_schema"  orm:"param_schema"  description:""`
	ConfigSchema *gjson.Json `json:"config_schema" orm:"config_schema" description:""`
	Status       int         `json:"status"        orm:"status"        description:""`
	Remark       string      `json:"remark"        orm:"remark"        description:""`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:""`
	UpdatedBy    int64       `json:"updated_by"    orm:"updated_by"    description:""`
	DeletedBy    int64       `json:"deleted_by"    orm:"deleted_by"    description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
	UpdatedAt    *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
	DeletedAt    *gtime.Time `json:"deleted_at"    orm:"deleted_at"    description:""`
}
