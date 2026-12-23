// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// MonitorAlertRule is the golang structure of table monitor_alert_rule for DAO operations like Where/Data.
type MonitorAlertRule struct {
	g.Meta          `orm:"table:monitor_alert_rule, do:true"`
	Id              any         //
	TenantId        any         //
	Name            any         //
	Metric          any         //
	Comparator      any         //
	Threshold       any         //
	WindowMinutes   any         //
	ConsecutiveHits any         //
	CooldownSeconds any         //
	Channels        *gjson.Json //
	Receivers       *gjson.Json //
	BotIds          *gjson.Json // 选了机器人渠道时的告警机器人（alert_bot）编号，都发
	BotUserIds      *gjson.Json // 选了机器人渠道时另外私信的后台账号编号，发送时账号已停用的不发
	SilencedUntil   *gtime.Time //
	CurrentHits     any         //
	LastEvaluatedAt *gtime.Time //
	LastNotifiedAt  *gtime.Time //
	Status          any         //
	Remark          any         //
	CreatedBy       any         //
	UpdatedBy       any         //
	DeletedBy       any         //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
	DeletedAt       *gtime.Time //
	ObservedSince   *gtime.Time // 观察起点：连续检查从这个时间开始，离线时长和排队时长不早于它算起，避免停机、维护结束后误报
}
