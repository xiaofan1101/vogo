// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleExecutionLog is the golang structure for table sys_rule_execution_log.
type SysRuleExecutionLog struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	RuleId       int64       `json:"rule_id"       orm:"rule_id"       description:""`
	EventType    string      `json:"event_type"    orm:"event_type"    description:""`
	Decision     string      `json:"decision"      orm:"decision"      description:""`
	Matched      bool        `json:"matched"       orm:"matched"       description:""`
	Input        *gjson.Json `json:"input"         orm:"input"         description:""`
	Output       *gjson.Json `json:"output"        orm:"output"        description:""`
	ActionResult *gjson.Json `json:"action_result" orm:"action_result" description:""`
	Error        string      `json:"error"         orm:"error"         description:""`
	Duration     int         `json:"duration"      orm:"duration"      description:""`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
}
