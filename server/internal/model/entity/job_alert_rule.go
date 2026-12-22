// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobAlertRule is the golang structure for table job_alert_rule.
type JobAlertRule struct {
	Id              int64       `json:"id"               orm:"id"               description:""`
	TenantId        string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	JobId           int64       `json:"job_id"           orm:"job_id"           description:"关联任务 ID；0 表示全局规则，匹配本租户所有任务"`
	Name            string      `json:"name"             orm:"name"             description:""`
	EventTypes      *gjson.Json `json:"event_types"      orm:"event_types"      description:""`
	Channel         string      `json:"channel"          orm:"channel"          description:""`
	Receivers       *gjson.Json `json:"receivers"        orm:"receivers"        description:""`
	BotIds          *gjson.Json `json:"bot_ids"          orm:"bot_ids"          description:"渠道为机器人时选的告警机器人（alert_bot）编号，都发"`
	BotUserIds      *gjson.Json `json:"bot_user_ids"     orm:"bot_user_ids"     description:"渠道为机器人时另外私信的后台账号编号，发送时账号已停用的不发"`
	CooldownSeconds int         `json:"cooldown_seconds" orm:"cooldown_seconds" description:""`
	Status          string      `json:"status"           orm:"status"           description:""`
	CreatedBy       int64       `json:"created_by"       orm:"created_by"       description:""`
	UpdatedBy       int64       `json:"updated_by"       orm:"updated_by"       description:""`
	DeletedBy       int64       `json:"deleted_by"       orm:"deleted_by"       description:""`
	CreatedAt       *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
	DeletedAt       *gtime.Time `json:"deleted_at"       orm:"deleted_at"       description:""`
}
