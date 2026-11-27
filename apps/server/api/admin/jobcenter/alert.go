package jobcenter

import "github.com/gogf/gf/v2/frame/g"

type AlertRuleItem struct {
	AuditInfo
	Id              int64    `json:"id,string"`
	Name            string   `json:"name"`
	JobId           int64    `json:"jobId,string"`
	JobName         string   `json:"jobName"`
	EventTypes      []string `json:"eventTypes"`
	Channel         string   `json:"channel"`
	Receivers       []string `json:"receivers"`
	CooldownSeconds int      `json:"cooldownSeconds"`
	Status          string   `json:"status"`
}

type AlertRuleListReq struct {
	g.Meta `path:"/alert-rules" method:"get" tags:"任务中心" summary:"告警规则列表"`
	PageReq
	Keyword string `json:"keyword" v:"max-length:100#搜索关键字不能超过100个字符"`
	JobId   int64  `json:"jobId,string"`
	Status  string `json:"status" v:"in:disabled,enabled"`
}

type AlertRuleListRes struct {
	Items []AlertRuleItem `json:"items"`
	Total int             `json:"total"`
}

type AlertRuleSaveReq struct {
	g.Meta          `path:"/alert-rules/save" method:"post" tags:"任务中心" summary:"保存告警规则"`
	Id              int64    `json:"id,string"`
	Name            string   `json:"name" v:"required|max-length:128#规则名称不能为空|规则名称不能超过128个字符"`
	JobId           int64    `json:"jobId,string" dc:"关联任务 ID；0 或不传表示全局规则，匹配本租户所有任务，仅全部数据范围用户可保存；每个租户最多 100 条告警规则"`
	EventTypes      []string `json:"eventTypes" v:"required|max-length:2|foreach|length:0,16#告警事件不能为空|告警事件最多选择2个||告警事件类型不能超过16个字符"`
	Channel         string   `json:"channel" v:"required|in:inbox,email,webhook#告警渠道不能为空|告警渠道无效"`
	Receivers       []string `json:"receivers" v:"required|max-length:20|foreach|length:0,2048#告警接收人不能为空|每条告警规则最多20个接收人||告警接收人不能超过2048个字符" dc:"最多 20 个，每个不超过 2048 个字符；邮件接收人必须是本租户启用用户的邮箱"`
	CooldownSeconds int      `json:"cooldownSeconds" d:"300" v:"min:60|max:604800#告警静默时间不能小于 60 秒|告警静默时间不能超过 604800 秒"`
	Enabled         bool     `json:"enabled"`
}

type AlertRuleSaveRes = IdRes

type AlertRuleDeleteReq struct {
	g.Meta `path:"/alert-rules/delete" method:"post" tags:"任务中心" summary:"删除告警规则"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#请选择告警规则|单次批量操作最多支持100项"`
}

type AlertRuleDeleteRes = EmptyRes

type AlertRuleStatusReq struct {
	g.Meta  `path:"/alert-rules/status" method:"post" tags:"任务中心" summary:"启停告警规则"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#请选择告警规则|单次批量操作最多支持100项"`
	Enabled bool    `json:"enabled"`
}

type AlertRuleStatusRes = EmptyRes

type AlertEventItem struct {
	Id           int64  `json:"id,string"`
	RuleId       int64  `json:"ruleId,string"`
	RuleName     string `json:"ruleName"`
	JobId        int64  `json:"jobId,string"`
	JobCode      string `json:"jobCode"`
	JobName      string `json:"jobName"`
	ExecutionId  int64  `json:"executionId,string"`
	EventType    string `json:"eventType"`
	Channel      string `json:"channel"`
	Receiver     string `json:"receiver"`
	Status       string `json:"status"`
	RetryCount   int    `json:"retryCount"`
	ScheduledAt  string `json:"scheduledAt"`
	SentAt       string `json:"sentAt"`
	ErrorMessage string `json:"errorMessage"`
	CreatedAt    string `json:"createdAt"`
}

type AlertEventListReq struct {
	g.Meta `path:"/alert-events" method:"get" tags:"任务中心" summary:"告警投递记录列表"`
	PageReq
	RuleId      int64  `json:"ruleId,string"`
	JobId       int64  `json:"jobId,string"`
	ExecutionId int64  `json:"executionId,string"`
	Channel     string `json:"channel" v:"in:inbox,email,webhook"`
	Status      string `json:"status" v:"in:queued,sending,sent,failed,cancelled"`
}

type AlertEventListRes struct {
	Items []AlertEventItem `json:"items"`
	Total int              `json:"total"`
}

type AlertEventRetryReq struct {
	g.Meta `path:"/alert-events/retry" method:"post" tags:"任务中心" summary:"重试失败告警投递"`
	Id     int64 `json:"id,string" v:"required#告警投递记录 ID 不能为空"`
}

type AlertEventRetryRes = EmptyRes

type AlertEventCancelReq struct {
	g.Meta `path:"/alert-events/cancel" method:"post" tags:"任务中心" summary:"取消待发送的告警投递"`
	Id     int64 `json:"id,string" v:"required#告警投递记录 ID 不能为空"`
}

type AlertEventCancelRes = EmptyRes
