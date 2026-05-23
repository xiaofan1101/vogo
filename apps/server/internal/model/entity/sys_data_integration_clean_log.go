// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDataIntegrationCleanLog is the golang structure for table sys_data_integration_clean_log.
type SysDataIntegrationCleanLog struct {
	Id             int64       `json:"id"               orm:"id"               description:""`
	TenantId       string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	SourceId       int64       `json:"source_id"        orm:"source_id"        description:""`
	SourceCode     string      `json:"source_code"      orm:"source_code"      description:""`
	EventType      string      `json:"event_type"       orm:"event_type"       description:""`
	Payload        *gjson.Json `json:"payload"          orm:"payload"          description:""`
	Decision       string      `json:"decision"         orm:"decision"         description:""`
	MatchedRuleIds *gjson.Json `json:"matched_rule_ids" orm:"matched_rule_ids" description:""`
	Status         string      `json:"status"           orm:"status"           description:""`
	Error          string      `json:"error"            orm:"error"            description:""`
	CreatedAt      *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
}
