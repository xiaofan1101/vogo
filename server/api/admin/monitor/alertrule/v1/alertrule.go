package v1

import (
	monitorapi "vogo/api/admin/monitor"
)

type MonitorAlertRuleItem struct {
	monitorapi.AuditInfo
	Id              int64    `json:"id,string"`
	Name            string   `json:"name"`
	Metric          string   `json:"metric"`
	Comparator      string   `json:"comparator"`
	Threshold       float64  `json:"threshold"`
	WindowMinutes   int      `json:"windowMinutes"`
	ConsecutiveHits int      `json:"consecutiveHits"`
	CooldownSeconds int      `json:"cooldownSeconds"`
	Channels        []string `json:"channels"`
	Receivers       []string `json:"receivers"`
	BotIds          []string `json:"botIds" dc:"选的告警机器人编号"`
	BotUserIds      []string `json:"botUserIds" dc:"另外私信的后台账号编号"`
	SilencedUntil   string   `json:"silencedUntil"`
	Status          int      `json:"status"`
	Remark          string   `json:"remark"`
}

type Fields struct {
	Name            string   `json:"name" v:"required|max-length:128#monitor.rule_name_required|monitor.rule_name_too_long"`
	Metric          string   `json:"metric" v:"required|max-length:64#monitor.metric_required|monitor.metric_unsupported"`
	Comparator      string   `json:"comparator" v:"required|max-length:8#monitor.comparator_required|monitor.comparator_unsupported"`
	Threshold       float64  `json:"threshold"`
	WindowMinutes   int      `json:"windowMinutes" v:"min:1|max:1440#monitor.window_minutes_invalid|monitor.window_minutes_invalid"`
	ConsecutiveHits int      `json:"consecutiveHits" v:"min:1|max:60#monitor.consecutive_hits_invalid|monitor.consecutive_hits_invalid"`
	CooldownSeconds int      `json:"cooldownSeconds" v:"min:60|max:604800#monitor.cooldown_too_short|monitor.cooldown_too_long"`
	Channels        []string `json:"channels" v:"required|max-length:4|foreach|length:0,16#monitor.channel_empty|monitor.channels_too_many||monitor.channel_unsupported"`
	// Receivers 新增时必填；修改时 keepReceivers 为 true 可以不填（每个渠道都要有接收人，服务里检查）。
	Receivers     []string `json:"receivers" v:"max-length:20|foreach|length:0,2048#monitor.receivers_too_many||monitor.receiver_too_long"`
	BotIds        []int64  `json:"botIds" v:"max-length:20#alert_bot.selection_too_many" dc:"渠道含机器人时选的告警机器人，都发"`
	BotUserIds    []int64  `json:"botUserIds" v:"max-length:20#alert_bot.selection_too_many" dc:"渠道含机器人时另外私信的后台账号"`
	SilencedUntil string   `json:"silencedUntil" v:"max-length:40#monitor.silenced_until_invalid"`
	Status        int      `json:"status" v:"in:1,2#common.status_invalid"`
	Remark        string   `json:"remark" v:"max-length:1000#monitor.rule_remark_too_long"`
}
