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
	Keyword string `json:"keyword"`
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
	Name            string   `json:"name" v:"required#规则名称不能为空"`
	JobId           int64    `json:"jobId,string"`
	EventTypes      []string `json:"eventTypes" v:"required#告警事件不能为空"`
	Channel         string   `json:"channel" v:"required|in:inbox,email,webhook#告警渠道不能为空|告警渠道无效"`
	Receivers       []string `json:"receivers" v:"required#告警接收人不能为空" dc:"最多 20 个；邮件接收人必须是本租户启用用户的邮箱"`
	CooldownSeconds int      `json:"cooldownSeconds" d:"300" v:"min:60|max:604800#告警静默时间不能小于 60 秒|告警静默时间不能超过 604800 秒"`
	Enabled         bool     `json:"enabled"`
}

type AlertRuleSaveRes = IdRes

type AlertRuleDeleteReq struct {
	g.Meta `path:"/alert-rules/delete" method:"post" tags:"任务中心" summary:"删除告警规则"`
	Ids    []int64 `json:"ids" v:"required#请选择告警规则"`
}

type AlertRuleDeleteRes = EmptyRes

type AlertRuleStatusReq struct {
	g.Meta  `path:"/alert-rules/status" method:"post" tags:"任务中心" summary:"启停告警规则"`
	Ids     []int64 `json:"ids" v:"required#请选择告警规则"`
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
