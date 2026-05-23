// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysSecurityEvent is the golang structure for table sys_security_event.
type SysSecurityEvent struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	EventType     string      `json:"event_type"      orm:"event_type"      description:""`
	AttackType    string      `json:"attack_type"     orm:"attack_type"     description:""`
	RiskLevel     string      `json:"risk_level"      orm:"risk_level"      description:""`
	RiskScore     int         `json:"risk_score"      orm:"risk_score"      description:""`
	SourceIp      string      `json:"source_ip"       orm:"source_ip"       description:""`
	Username      string      `json:"username"        orm:"username"        description:""`
	UserId        int64       `json:"user_id"         orm:"user_id"         description:""`
	Path          string      `json:"path"            orm:"path"            description:""`
	Method        string      `json:"method"          orm:"method"          description:""`
	UserAgent     string      `json:"user_agent"      orm:"user_agent"      description:""`
	Evidence      *gjson.Json `json:"evidence"        orm:"evidence"        description:""`
	Status        string      `json:"status"          orm:"status"          description:""`
	MatchedRuleId int64       `json:"matched_rule_id" orm:"matched_rule_id" description:""`
	HandledBy     int64       `json:"handled_by"      orm:"handled_by"      description:""`
	HandledRemark string      `json:"handled_remark"  orm:"handled_remark"  description:""`
	HandledAt     *gtime.Time `json:"handled_at"      orm:"handled_at"      description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
}
