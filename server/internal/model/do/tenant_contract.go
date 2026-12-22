// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantContract is the golang structure of table tenant_contract for DAO operations like Where/Data.
type TenantContract struct {
	g.Meta        `orm:"table:tenant_contract, do:true"`
	Id            any         //
	TenantId      any         //
	OrderId       any         //
	Name          any         //
	AttachmentId  any         //
	AttachmentUrl any         //
	Status        any         // 状态: draft草稿 reviewing审核中 approved已通过 rejected已驳回 signed已签署 archived已归档
	Remark        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	ReviewedBy    any         //
	ReviewedAt    *gtime.Time // 审核时间
	ArchivedAt    *gtime.Time // 归档时间
}
