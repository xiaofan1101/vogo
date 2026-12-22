// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// DiagnosticCapture is the golang structure of table diagnostic_capture for DAO operations like Where/Data.
type DiagnosticCapture struct {
	g.Meta        `orm:"table:diagnostic_capture, do:true"`
	Id            any         // 采集编号（雪花编号）
	TenantId      any         // 所属租户；Server 实例的采集属于平台租户
	TargetType    any         // 采集对象：server 是 Server 实例，agent 是本租户的 Agent
	TargetId      any         // Server 实例的雪花节点号，或 Agent 节点记录编号
	TargetName    any         // 发起时的对象名称，对象删除后仍可显示
	ProfileTypes  *gjson.Json // 所选剖析类型数组：cpu、heap、goroutine、mutex、block
	Seconds       any         // CPU、锁竞争、阻塞共用的采集时长（秒）；只选快照类型时为 0
	Status        any         // 状态：pending 等待领取，collecting 采集中，done 已完成，failed 失败；过了期限未完成的按超时显示
	ErrorKey      any         // 失败原因编码，读出时按查看人的语言翻译
	ErrorParams   *gjson.Json // 失败原因编码的参数
	ErrorText     any         // 采集端或 Agent 报回的失败原文
	Size          any         // 打包后 zip 的字节数，最大 32 MiB
	Sha256        any         // 打包后 zip 的 SHA-256 摘要
	ReceivedBytes any         // Agent 回传中已收到的字节数
	NextSeq       any         // Agent 回传中下一片的序号
	Deadline      *gtime.Time // 完成期限：等待领取、采集时长和回传余量之和
	StartedAt     *gtime.Time // 对象领取并开始采集的时间
	FinishedAt    *gtime.Time // 完成或失败的时间
	CreatedBy     any         // 发起人
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
}
