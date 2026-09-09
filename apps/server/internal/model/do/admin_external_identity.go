// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminExternalIdentity is the golang structure of table admin_external_identity for DAO operations like Where/Data.
type AdminExternalIdentity struct {
	g.Meta           `orm:"table:admin_external_identity, do:true"`
	Id               any         //
	TenantId         any         // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId         any         // 同租户 admin_identity_source.id；身份源仅停用不硬删除
	EmployeeId       any         // 目录身份创建时关联的员工 ID；纯登录身份为 0
	EmploymentStatus any         // 目录员工状态，与后台登录准入状态分开
	ExternalId       any         // 来源内稳定身份标识，覆盖撤销记录的唯一性阻止已删除用户被同步重建
	UserId           any         // 有效绑定为同租户强关系；撤销后允许账号硬删除并置空，禁止同步自动重新准入
	Username         any         // 目录登录名称快照；不是绑定标识
	DisplayName      any         // 目录姓名快照
	Status           any         // 业务状态，不等同本地后台账号启停状态
	VerifiedAt       *gtime.Time // 最近成功确认准入的时间
	ValidUntil       *gtime.Time // 目录身份状态验证结果截止时间
	SourceVersion    any         // 本次身份验证或同步绑定的来源配置版本
	Snapshot         *gjson.Json // 同步预览密文或最小身份资料；不存储用户密码
	Reason           any         // 脱敏后的冲突或状态原因
	DeleteBatchId    any         // 可选本地删除审计批次；不用于自动恢复身份
	CreatedAt        *gtime.Time // 创建时间
	UpdatedAt        *gtime.Time // 更新时间
}
