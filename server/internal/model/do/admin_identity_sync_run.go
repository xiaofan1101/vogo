// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentitySyncRun is the golang structure of table admin_identity_sync_run for DAO operations like Where/Data.
type AdminIdentitySyncRun struct {
	g.Meta        `orm:"table:admin_identity_sync_run, do:true"`
	Id            any         //
	TenantId      any         // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId      any         // 同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除
	SourceVersion any         // 本次身份验证或同步绑定的来源配置版本
	Mode          any         // preview 手动预览或 scheduled 自动检查
	Status        any         // 业务状态，不等同本地后台账号启停状态
	ActorId       any         // 发起同步的后台用户；系统调度为 0
	LeaseUntil    *gtime.Time // 运行租约截止；中断读取不可应用
	Snapshot      *gjson.Json // 只用于有期限的同步执行预览的加密目录快照，不包含用户密码
	Summary       *gjson.Json // 同步对象数量和撤销规模汇总
	ErrorMessage  any         // 安全的批次失败原因，不含上游密钥或响应正文
	CreatedAt     *gtime.Time // 创建时间
	FinishedAt    *gtime.Time // 读取或应用完成时间
}
