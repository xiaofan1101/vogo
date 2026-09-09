// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentityOrgUnit is the golang structure for table admin_identity_org_unit.
type AdminIdentityOrgUnit struct {
	Id               int64       `json:"id"                 orm:"id"                 description:""`
	TenantId         string      `json:"tenant_id"          orm:"tenant_id"          description:"可信租户上下文，显式查询条件与强制 RLS 同时生效"`
	SourceId         int64       `json:"source_id"          orm:"source_id"          description:"同租户 admin_identity_source.id；身份源仅停用不硬删除"`
	ExternalId       string      `json:"external_id"        orm:"external_id"        description:"来源内稳定对象 ID，改名移动不改变绑定"`
	ParentExternalId string      `json:"parent_external_id" orm:"parent_external_id" description:"来源组织父 ID；空值为导入根"`
	DeptId           int64       `json:"dept_id"            orm:"dept_id"            description:"同租户生成部门的强关系，源部门失联只标记缺失，业务部门保留历史"`
	Status           string      `json:"status"             orm:"status"             description:"业务状态，不等同本地后台账号启停状态"`
	UpdatedAt        *gtime.Time `json:"updated_at"         orm:"updated_at"         description:"更新时间"`
	ExternalName     string      `json:"external_name"      orm:"external_name"      description:"来源部门名称，用于查看来源树"`
}
