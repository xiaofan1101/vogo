package v1

import (
	"vogo/api/admin/bot"
	"vogo/api/admin/common"
)

// Item 是一条告警机器人，不含密钥和地址。
type Item struct {
	common.AuditInfo
	Id     int64          `json:"id,string"`
	Name   string         `json:"name"`
	Status int            `json:"status"`
	Remark string         `json:"remark"`
	Config bot.ConfigView `json:"config"`
}

// Option 是告警规则里可选的告警机器人。
type Option struct {
	Id       int64  `json:"id,string"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Status   int    `json:"status"`
	HasApp   bool   `json:"hasApp" dc:"启用了机器人应用，可以私信"`
}

type Fields struct {
	Name   string         `json:"name" v:"required|max-length:100#alert_bot.name_invalid|alert_bot.name_invalid"`
	Status int            `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Remark string         `json:"remark" v:"max-length:500#alert_bot.remark_too_long"`
	Config bot.ConfigForm `json:"config"`
}
