// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// DiagnosticCapture is the golang structure for table diagnostic_capture.
type DiagnosticCapture struct {
	Id            int64       `json:"id"             orm:"id"             description:"采集编号（雪花编号）"`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:"所属租户；Server 实例的采集属于平台租户"`
	TargetType    string      `json:"target_type"    orm:"target_type"    description:"采集对象：server 是 Server 实例，agent 是本租户的 Agent"`
	TargetId      string      `json:"target_id"      orm:"target_id"      description:"Server 实例的雪花节点号，或 Agent 节点记录编号"`
	TargetName    string      `json:"target_name"    orm:"target_name"    description:"发起时的对象名称，对象删除后仍可显示"`
	ProfileTypes  *gjson.Json `json:"profile_types"  orm:"profile_types"  description:"所选剖析类型数组：cpu、heap、goroutine、mutex、block"`
	Seconds       int         `json:"seconds"        orm:"seconds"        description:"CPU、锁竞争、阻塞共用的采集时长（秒）；只选快照类型时为 0"`
	Status        string      `json:"status"         orm:"status"         description:"状态：pending 等待领取，collecting 采集中，done 已完成，failed 失败；过了期限未完成的按超时显示"`
	ErrorKey      string      `json:"error_key"      orm:"error_key"      description:"失败原因编码，读出时按查看人的语言翻译"`
	ErrorParams   *gjson.Json `json:"error_params"   orm:"error_params"   description:"失败原因编码的参数"`
	ErrorText     string      `json:"error_text"     orm:"error_text"     description:"采集端或 Agent 报回的失败原文"`
	Size          int64       `json:"size"           orm:"size"           description:"打包后 zip 的字节数，最大 32 MiB"`
	Sha256        string      `json:"sha_256"        orm:"sha256"         description:"打包后 zip 的 SHA-256 摘要"`
	ReceivedBytes int64       `json:"received_bytes" orm:"received_bytes" description:"Agent 回传中已收到的字节数"`
	NextSeq       int         `json:"next_seq"       orm:"next_seq"       description:"Agent 回传中下一片的序号"`
	Deadline      *gtime.Time `json:"deadline"       orm:"deadline"       description:"完成期限：等待领取、采集时长和回传余量之和"`
	StartedAt     *gtime.Time `json:"started_at"     orm:"started_at"     description:"对象领取并开始采集的时间"`
	FinishedAt    *gtime.Time `json:"finished_at"    orm:"finished_at"    description:"完成或失败的时间"`
	CreatedBy     int64       `json:"created_by"     orm:"created_by"     description:"发起人"`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"     orm:"updated_at"     description:""`
}
