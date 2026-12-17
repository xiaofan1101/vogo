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
	Keyword string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	JobId   int64  `json:"jobId,string"`
	Status  string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
}

type AlertRuleListRes struct {
	Items []AlertRuleItem `json:"items"`
	Total int             `json:"total"`
}

type AlertRuleSaveReq struct {
	g.Meta          `path:"/alert-rules/save" method:"post" tags:"任务中心" summary:"保存告警规则"`
	Id              int64    `json:"id,string"`
	Name            string   `json:"name" v:"required|max-length:128#job.alert_rule_name_required|job.alert_rule_name_too_long"`
	JobId           int64    `json:"jobId,string" dc:"关联任务 ID；0 或不传表示全局规则，匹配本租户所有任务，仅全部数据范围用户可保存；每个租户最多 100 条告警规则"`
	EventTypes      []string `json:"eventTypes" v:"required|max-length:2|foreach|length:0,16#job.alert_events_required|job.alert_events_too_many||job.alert_event_type_too_long"`
	Channel         string   `json:"channel" v:"required|in:inbox,email,webhook#job.alert_channel_required|job.alert_channel_invalid"`
	Receivers       []string `json:"receivers" v:"required|max-length:20|foreach|length:0,2048#job.alert_receivers_required|job.alert_receivers_too_many||job.alert_receiver_too_long" dc:"最多 20 个，每个不超过 2048 个字符；邮件接收人必须是本租户启用用户的邮箱"`
	CooldownSeconds int      `json:"cooldownSeconds" d:"300" v:"min:60|max:604800#job.alert_cooldown_too_short|job.alert_cooldown_too_long"`
	Enabled         bool     `json:"enabled"`
}

type AlertRuleSaveRes = IdRes

type AlertRuleDeleteReq struct {
	g.Meta `path:"/alert-rules/delete" method:"post" tags:"任务中心" summary:"删除告警规则"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#job.alert_rule_select_required|common.batch_limit"`
}

type AlertRuleDeleteRes = EmptyRes

type AlertRuleStatusReq struct {
	g.Meta  `path:"/alert-rules/status" method:"post" tags:"任务中心" summary:"启停告警规则"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#job.alert_rule_select_required|common.batch_limit"`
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
	Channel     string `json:"channel" v:"in:inbox,email,webhook#job.alert_channel_invalid"`
	Status      string `json:"status" v:"in:queued,sending,sent,failed,cancelled#common.status_invalid"`
	ExactTotal  bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type AlertEventListRes struct {
	Items       []AlertEventItem `json:"items"`
	Total       int              `json:"total"`
	TotalCapped bool             `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type AlertEventRetryReq struct {
	g.Meta `path:"/alert-events/retry" method:"post" tags:"任务中心" summary:"重试失败告警投递"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type AlertEventRetryRes = EmptyRes

type AlertEventCancelReq struct {
	g.Meta      `path:"/alert-events/cancel" method:"post" tags:"任务中心" summary:"取消待发送的告警投递"`
	Ids         []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	PendingOnly bool    `json:"pendingOnly" dc:"仅取消等待中的记录，多条时强制开启"`
}

type AlertEventCancelRes = EmptyRes
