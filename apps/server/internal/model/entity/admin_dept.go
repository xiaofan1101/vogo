// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminDept is the golang structure for table admin_dept.
type AdminDept struct {
	Id               int64       `json:"id"                 orm:"id"                 description:""`                                           //
	TenantId         string      `json:"tenant_id"          orm:"tenant_id"          description:""`                                           //
	IdentitySourceId int64       `json:"identity_source_id" orm:"identity_source_id" description:"组织同步来源；0 为手工部门，来源部门禁止手工修改组织归属"`              // 组织同步来源；0 为手工部门，来源部门禁止手工修改组织归属
	Pid              int64       `json:"pid"                orm:"pid"                description:"父级ID"`                                       // 父级ID
	Level            int         `json:"level"              orm:"level"              description:"层级深度"`                                       // 层级深度
	TreePath         string      `json:"tree_path"          orm:"tree_path"          description:"关系路径"`                                       // 关系路径
	Name             string      `json:"name"               orm:"name"               description:"部门名称"`                                       // 部门名称
	Leader           string      `json:"leader"             orm:"leader"             description:"负责人"`                                        // 负责人
	Phone            string      `json:"phone"              orm:"phone"              description:"联系电话"`                                       // 联系电话
	Email            string      `json:"email"              orm:"email"              description:"邮箱"`                                         // 邮箱
	Status           int         `json:"status"             orm:"status"             description:""`                                           //
	Sort             int         `json:"sort"               orm:"sort"               description:""`                                           //
	Remark           string      `json:"remark"             orm:"remark"             description:""`                                           //
	CreatedBy        int64       `json:"created_by"         orm:"created_by"         description:""`                                           //
	UpdatedBy        int64       `json:"updated_by"         orm:"updated_by"         description:""`                                           //
	DeletedBy        int64       `json:"deleted_by"         orm:"deleted_by"         description:""`                                           //
	CreatedAt        *gtime.Time `json:"created_at"         orm:"created_at"         description:""`                                           //
	UpdatedAt        *gtime.Time `json:"updated_at"         orm:"updated_at"         description:""`                                           //
	DeletedAt        *gtime.Time `json:"deleted_at"         orm:"deleted_at"         description:""`                                           //
	DeleteBatchId    int64       `json:"delete_batch_id"    orm:"delete_batch_id"    description:"当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑"` // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
