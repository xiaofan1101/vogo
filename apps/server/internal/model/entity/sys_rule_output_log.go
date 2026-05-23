// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRuleOutputLog is the golang structure for table sys_rule_output_log.
type SysRuleOutputLog struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	SinkId    int64       `json:"sink_id"    orm:"sink_id"    description:""`
	SinkCode  string      `json:"sink_code"  orm:"sink_code"  description:""`
	SinkType  string      `json:"sink_type"  orm:"sink_type"  description:""`
	EventType string      `json:"event_type" orm:"event_type" description:""`
	Payload   *gjson.Json `json:"payload"    orm:"payload"    description:""`
	Status    string      `json:"status"     orm:"status"     description:""`
	Error     string      `json:"error"      orm:"error"      description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
