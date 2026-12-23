// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysCronLog is the golang structure of table sys_cron_log for DAO operations like Where/Data.
type SysCronLog struct {
	g.Meta            `orm:"table:sys_cron_log, do:true"`
	Id                any         //
	TenantId          any         //
	TaskName          any         //
	InvokeTarget      any         //
	Status            any         // 执行状态: 0运行中/1成功/2失败/3排队中/4已取消/5结果未知
	Error             any         //
	TextParams        *gjson.Json // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	Duration          any         //
	StartedAt         *gtime.Time //
	FinishedAt        *gtime.Time //
	RetryOf           any         // 重试来源日志的历史引用，允许来源按保留期清理
	TaskId            any         // 任务定义历史快照引用，允许任务删除后保留
	DefinitionVersion any         // 领取执行所依据的任务定义版本
	TriggerKind       any         // 触发方式: scheduled/manual/retry
	RequestId         any         // 租户范围内唯一触发标识，防止重复排队
	ScheduledAt       *gtime.Time // 计划触发时刻，仅定时触发使用
	CreatedAt         *gtime.Time //
	LeaseOwner        any         // 当前执行租约标识
	LeaseUntil        *gtime.Time // 当前执行租约到期时间
	TimeoutAt         *gtime.Time // 本次执行截止时间
	CancelRequested   any         // 等待执行者观察的取消请求
	ConfirmedBy       any         // 人工确认结果未知执行的用户；0 表示未人工确认
	ConfirmedAt       *gtime.Time //
	ConfirmRemark     any         // 人工确认结果时填写的核对说明
	ServerNodeId      any         // 领取本次执行的 Server 节点号（server_node.node_id），节点号会被后来的进程复用，不作强关系
}
