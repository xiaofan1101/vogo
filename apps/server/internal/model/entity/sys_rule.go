// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysRule is the golang structure for table sys_rule.
type SysRule struct {
	Id                  int64       `json:"id"                   orm:"id"                   description:""`
	TenantId            string      `json:"tenant_id"            orm:"tenant_id"            description:""`
	SetId               int64       `json:"set_id"               orm:"set_id"               description:""`
	Scope               string      `json:"scope"                orm:"scope"                description:""`
	Name                string      `json:"name"                 orm:"name"                 description:""`
	Code                string      `json:"code"                 orm:"code"                 description:""`
	EventType           string      `json:"event_type"           orm:"event_type"           description:""`
	DecisionType        string      `json:"decision_type"        orm:"decision_type"        description:""`
	Decision            string      `json:"decision"             orm:"decision"             description:""`
	ConditionExpression string      `json:"condition_expression" orm:"condition_expression" description:""`
	ConditionJson       *gjson.Json `json:"condition_json"       orm:"condition_json"       description:""`
	Priority            int         `json:"priority"             orm:"priority"             description:""`
	StopOnMatch         bool        `json:"stop_on_match"        orm:"stop_on_match"        description:""`
	Status              int         `json:"status"               orm:"status"               description:""`
	Remark              string      `json:"remark"               orm:"remark"               description:""`
	CreatedBy           int64       `json:"created_by"           orm:"created_by"           description:""`
	UpdatedBy           int64       `json:"updated_by"           orm:"updated_by"           description:""`
	DeletedBy           int64       `json:"deleted_by"           orm:"deleted_by"           description:""`
	CreatedAt           *gtime.Time `json:"created_at"           orm:"created_at"           description:""`
	UpdatedAt           *gtime.Time `json:"updated_at"           orm:"updated_at"           description:""`
	DeletedAt           *gtime.Time `json:"deleted_at"           orm:"deleted_at"           description:""`
}
