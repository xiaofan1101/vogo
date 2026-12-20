package v1

import (
	monitorapi "vogo/api/admin/monitor"
)

// Item 定时任务项
type Item struct {
	monitorapi.AuditInfo
	Id             int64  `json:"id,string"`
	Name           string `json:"name"`
	GroupName      string `json:"groupName"`
	InvokeTarget   string `json:"invokeTarget"`
	CronExpression string `json:"cronExpression"`
	MisfirePolicy  int    `json:"misfirePolicy"`
	Concurrent     bool   `json:"concurrent"`
	Status         int    `json:"status"`
	Remark         string `json:"remark"`
	// NextTriggerAt 是下一次计划执行时间，停用或没有计划时为空。
	NextTriggerAt string `json:"nextTriggerAt"`
	// LastRunStatus 是最近一次执行的状态，从未执行时为 null；状态值与执行日志一致。
	LastRunStatus *int   `json:"lastRunStatus"`
	LastRunAt     string `json:"lastRunAt"`
	LastRunError  string `json:"lastRunError"`
}

type Fields struct {
	Name           string `json:"name" v:"required|max-length:128#cron.name_required|cron.name_too_long"`
	GroupName      string `json:"groupName" d:"default" v:"max-length:64#cron.group_too_long"`
	InvokeTarget   string `json:"invokeTarget" v:"required|max-length:512#cron.invoke_target_required|cron.invoke_target_too_long"`
	CronExpression string `json:"cronExpression" v:"required|max-length:64#cron.expression_required|cron.expression_too_long"`
	MisfirePolicy  int    `json:"misfirePolicy" d:"1" v:"in:0,1#cron.misfire_policy_invalid"`
	Concurrent     bool   `json:"concurrent"`
	Status         int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
	Remark         string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
