// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminEmployee is the golang structure for table admin_employee.
type AdminEmployee struct {
	Id                int64       `json:"id"                  orm:"id"                  description:"员工主键"`
	TenantId          string      `json:"tenant_id"           orm:"tenant_id"           description:"可信租户标识，强制 RLS 隔离"`
	PrimaryIdentityId int64       `json:"primary_identity_id" orm:"primary_identity_id" description:"资料主身份，同租户外部身份强关系；本地维护人员为 NULL"`
	UserId            int64       `json:"user_id"             orm:"user_id"             description:"可选的同租户后台账号；软删除保留，硬删除时目录人员解除关联、本地人员随账号移除"`
	PrimaryDeptId     int64       `json:"primary_dept_id"     orm:"primary_dept_id"     description:"员工主部门，0 表示待确认，不直接授予数据权限"`
	PrimaryMode       string      `json:"primary_mode"        orm:"primary_mode"        description:"主部门依据：pending/single/upstream/manual"`
	MergedIntoId      int64       `json:"merged_into_id"      orm:"merged_into_id"      description:"显式关联后的目标员工 ID，0 表示当前主记录"`
	Version           int64       `json:"version"             orm:"version"             description:"同步及人工调整的乐观锁版本"`
	CreatedBy         int64       `json:"created_by"          orm:"created_by"          description:"创建人"`
	UpdatedBy         int64       `json:"updated_by"          orm:"updated_by"          description:"最后操作人"`
	CreatedAt         *gtime.Time `json:"created_at"          orm:"created_at"          description:"创建时间"`
	UpdatedAt         *gtime.Time `json:"updated_at"          orm:"updated_at"          description:"更新时间"`
}
