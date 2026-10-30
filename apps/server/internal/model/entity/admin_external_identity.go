// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminExternalIdentity is the golang structure for table admin_external_identity.
type AdminExternalIdentity struct {
	Id               int64       `json:"id"                orm:"id"                description:""`
	TenantId         string      `json:"tenant_id"         orm:"tenant_id"         description:"可信租户上下文，显式查询条件与强制 RLS 同时生效"`
	SourceId         int64       `json:"source_id"         orm:"source_id"         description:"同租户 admin_identity_source.id；身份源仅停用不硬删除"`
	EmployeeId       int64       `json:"employee_id"       orm:"employee_id"       description:"目录身份创建时关联的员工 ID；纯登录身份为 0"`
	EmploymentStatus string      `json:"employment_status" orm:"employment_status" description:"目录员工状态，与后台登录准入状态分开"`
	ExternalId       string      `json:"external_id"       orm:"external_id"       description:"来源内稳定身份标识，覆盖撤销记录的唯一性阻止已删除用户被同步重建"`
	UserId           int64       `json:"user_id"           orm:"user_id"           description:"有效绑定为同租户强关系；撤销后允许账号硬删除并置空，禁止同步自动重新准入"`
	Username         string      `json:"username"          orm:"username"          description:"目录登录名称快照；不是绑定标识"`
	DisplayName      string      `json:"display_name"      orm:"display_name"      description:"目录姓名快照"`
	Status           string      `json:"status"            orm:"status"            description:"业务状态，不等同本地后台账号启停状态"`
	VerifiedAt       *gtime.Time `json:"verified_at"       orm:"verified_at"       description:"最近成功确认准入的时间"`
	ValidUntil       *gtime.Time `json:"valid_until"       orm:"valid_until"       description:"目录身份状态验证结果截止时间"`
	SourceVersion    int64       `json:"source_version"    orm:"source_version"    description:"本次身份验证或同步绑定的来源配置版本"`
	Snapshot         *gjson.Json `json:"snapshot"          orm:"snapshot"          description:"同步预览密文或最小身份资料；不存储用户密码"`
	Reason           string      `json:"reason"            orm:"reason"            description:"脱敏后的冲突或状态原因"`
	DeleteBatchId    int64       `json:"delete_batch_id"   orm:"delete_batch_id"   description:"可选本地删除审计批次；不用于自动恢复身份"`
	CreatedAt        *gtime.Time `json:"created_at"        orm:"created_at"        description:"创建时间"`
	UpdatedAt        *gtime.Time `json:"updated_at"        orm:"updated_at"        description:"更新时间"`
}
