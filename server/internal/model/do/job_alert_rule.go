// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// JobAlertRule is the golang structure of table job_alert_rule for DAO operations like Where/Data.
type JobAlertRule struct {
	g.Meta          `orm:"table:job_alert_rule, do:true"`
	Id              any         //
	TenantId        any         //
	JobId           any         // 关联任务 ID；0 表示全局规则，匹配本租户所有任务
	Name            any         //
	EventTypes      *gjson.Json //
	Channel         any         //
	Receivers       *gjson.Json //
	BotIds          *gjson.Json // 渠道为机器人时选的告警机器人（alert_bot）编号，都发
	BotUserIds      *gjson.Json // 渠道为机器人时另外私信的后台账号编号，发送时账号已停用的不发
	CooldownSeconds any         //
	Status          any         //
	CreatedBy       any         //
	UpdatedBy       any         //
	DeletedBy       any         //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
	DeletedAt       *gtime.Time //
}
