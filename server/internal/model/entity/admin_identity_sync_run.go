// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentitySyncRun is the golang structure for table admin_identity_sync_run.
type AdminIdentitySyncRun struct {
	Id            int64       `json:"id"             orm:"id"             description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:"可信租户上下文，显式查询条件与强制 RLS 同时生效"`
	SourceId      int64       `json:"source_id"      orm:"source_id"      description:"同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除"`
	SourceVersion int64       `json:"source_version" orm:"source_version" description:"本次身份验证或同步绑定的来源配置版本"`
	Mode          string      `json:"mode"           orm:"mode"           description:"preview 手动预览或 scheduled 自动检查"`
	Status        string      `json:"status"         orm:"status"         description:"业务状态，不等同本地后台账号启停状态"`
	ActorId       int64       `json:"actor_id"       orm:"actor_id"       description:"发起同步的后台用户；系统调度为 0"`
	LeaseUntil    *gtime.Time `json:"lease_until"    orm:"lease_until"    description:"运行租约截止；中断读取不可应用"`
	Snapshot      *gjson.Json `json:"snapshot"       orm:"snapshot"       description:"只用于有期限的同步执行预览的加密目录快照，不包含用户密码"`
	Summary       *gjson.Json `json:"summary"        orm:"summary"        description:"同步对象数量和撤销规模汇总"`
	ErrorMessage  string      `json:"error_message"  orm:"error_message"  description:"安全的批次失败原因，不含上游密钥或响应正文"`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:"创建时间"`
	FinishedAt    *gtime.Time `json:"finished_at"    orm:"finished_at"    description:"读取或应用完成时间"`
}
