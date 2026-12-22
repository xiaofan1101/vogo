package v1

import (
	jobcenterapi "vogo/api/admin/jobcenter"
)

type Item struct {
	jobcenterapi.AuditInfo
	Id              int64    `json:"id,string"`
	Name            string   `json:"name"`
	JobId           int64    `json:"jobId,string"`
	JobName         string   `json:"jobName"`
	EventTypes      []string `json:"eventTypes"`
	Channel         string   `json:"channel"`
	Receivers       []string `json:"receivers"`
	BotIds          []string `json:"botIds" dc:"选的告警机器人编号"`
	BotUserIds      []string `json:"botUserIds" dc:"另外私信的后台账号编号"`
	CooldownSeconds int      `json:"cooldownSeconds"`
	Status          string   `json:"status"`
}

type Fields struct {
	Name            string   `json:"name" v:"required|max-length:128#job.alert_rule_name_required|job.alert_rule_name_too_long"`
	JobId           int64    `json:"jobId,string" dc:"关联任务 ID；0 或不传表示全局规则，匹配本租户所有任务，仅全部数据范围用户可保存；每个租户最多 100 条告警规则"`
	EventTypes      []string `json:"eventTypes" v:"required|max-length:2|foreach|length:0,16#job.alert_events_required|job.alert_events_too_many||job.alert_event_type_too_long"`
	Channel         string   `json:"channel" v:"required|in:inbox,email,webhook,bot#job.alert_channel_required|job.alert_channel_invalid"`
	Receivers       []string `json:"receivers" v:"max-length:20|foreach|length:0,2048#job.alert_receivers_too_many||job.alert_receiver_too_long" dc:"机器人渠道不填，其他渠道必填；最多 20 个，每个不超过 2048 个字符；邮件接收人必须是本租户启用用户的邮箱"`
	BotIds          []int64  `json:"botIds" v:"max-length:20#alert_bot.selection_too_many" dc:"机器人渠道选的告警机器人，都发"`
	BotUserIds      []int64  `json:"botUserIds" v:"max-length:20#alert_bot.selection_too_many" dc:"机器人渠道另外私信的后台账号"`
	CooldownSeconds int      `json:"cooldownSeconds" d:"300" v:"min:60|max:604800#job.alert_cooldown_too_short|job.alert_cooldown_too_long"`
	Enabled         bool     `json:"enabled"`
}
