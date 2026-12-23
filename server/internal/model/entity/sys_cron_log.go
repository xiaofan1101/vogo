// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysCronLog is the golang structure for table sys_cron_log.
type SysCronLog struct {
	Id                int64       `json:"id"                 orm:"id"                 description:""`
	TenantId          string      `json:"tenant_id"          orm:"tenant_id"          description:""`
	TaskName          string      `json:"task_name"          orm:"task_name"          description:""`
	InvokeTarget      string      `json:"invoke_target"      orm:"invoke_target"      description:""`
	Status            int         `json:"status"             orm:"status"             description:"执行状态: 0运行中/1成功/2失败/3排队中/4已取消/5结果未知"`
	Error             string      `json:"error"              orm:"error"              description:""`
	TextParams        *gjson.Json `json:"text_params"        orm:"text_params"        description:"error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染"`
	Duration          int         `json:"duration"           orm:"duration"           description:""`
	StartedAt         *gtime.Time `json:"started_at"         orm:"started_at"         description:""`
	FinishedAt        *gtime.Time `json:"finished_at"        orm:"finished_at"        description:""`
	RetryOf           int64       `json:"retry_of"           orm:"retry_of"           description:"重试来源日志的历史引用，允许来源按保留期清理"`
	TaskId            int64       `json:"task_id"            orm:"task_id"            description:"任务定义历史快照引用，允许任务删除后保留"`
	DefinitionVersion int64       `json:"definition_version" orm:"definition_version" description:"领取执行所依据的任务定义版本"`
	TriggerKind       string      `json:"trigger_kind"       orm:"trigger_kind"       description:"触发方式: scheduled/manual/retry"`
	RequestId         string      `json:"request_id"         orm:"request_id"         description:"租户范围内唯一触发标识，防止重复排队"`
	ScheduledAt       *gtime.Time `json:"scheduled_at"       orm:"scheduled_at"       description:"计划触发时刻，仅定时触发使用"`
	CreatedAt         *gtime.Time `json:"created_at"         orm:"created_at"         description:""`
	LeaseOwner        string      `json:"lease_owner"        orm:"lease_owner"        description:"当前执行租约标识"`
	LeaseUntil        *gtime.Time `json:"lease_until"        orm:"lease_until"        description:"当前执行租约到期时间"`
	TimeoutAt         *gtime.Time `json:"timeout_at"         orm:"timeout_at"         description:"本次执行截止时间"`
	CancelRequested   bool        `json:"cancel_requested"   orm:"cancel_requested"   description:"等待执行者观察的取消请求"`
	ConfirmedBy       int64       `json:"confirmed_by"       orm:"confirmed_by"       description:"人工确认结果未知执行的用户；0 表示未人工确认"`
	ConfirmedAt       *gtime.Time `json:"confirmed_at"       orm:"confirmed_at"       description:""`
	ConfirmRemark     string      `json:"confirm_remark"     orm:"confirm_remark"     description:"人工确认结果时填写的核对说明"`
	ServerNodeId      int         `json:"server_node_id"     orm:"server_node_id"     description:"领取本次执行的 Server 节点号（server_node.node_id），节点号会被后来的进程复用，不作强关系"`
}
