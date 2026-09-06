// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberNotice is the golang structure of table tenant_member_notice for DAO operations like Where/Data.
type TenantMemberNotice struct {
	g.Meta        `orm:"table:tenant_member_notice, do:true"`
	Id            any         //
	TenantId      any         //
	Title         any         //
	Content       any         //
	TargetType    any         //
	TargetIds     *gjson.Json //
	Status        any         //
	PublishedAt   *gtime.Time //
	Sort          any         //
	Remark        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	DeleteBatchId any         // 所属主记录删除批次；独立删除为空
}
