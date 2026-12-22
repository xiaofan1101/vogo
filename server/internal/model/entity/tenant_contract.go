// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantContract is the golang structure for table tenant_contract.
type TenantContract struct {
	Id            string      `json:"id"             orm:"id"             description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	OrderId       string      `json:"order_id"       orm:"order_id"       description:""`
	Name          string      `json:"name"           orm:"name"           description:""`
	AttachmentId  int64       `json:"attachment_id"  orm:"attachment_id"  description:""`
	AttachmentUrl string      `json:"attachment_url" orm:"attachment_url" description:""`
	Status        string      `json:"status"         orm:"status"         description:"状态: draft草稿 reviewing审核中 approved已通过 rejected已驳回 signed已签署 archived已归档"`
	Remark        string      `json:"remark"         orm:"remark"         description:""`
	CreatedBy     int64       `json:"created_by"     orm:"created_by"     description:""`
	UpdatedBy     int64       `json:"updated_by"     orm:"updated_by"     description:""`
	DeletedBy     int64       `json:"deleted_by"     orm:"deleted_by"     description:""`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"     orm:"updated_at"     description:""`
	DeletedAt     *gtime.Time `json:"deleted_at"     orm:"deleted_at"     description:""`
	ReviewedBy    int64       `json:"reviewed_by"    orm:"reviewed_by"    description:""`
	ReviewedAt    *gtime.Time `json:"reviewed_at"    orm:"reviewed_at"    description:"审核时间"`
	ArchivedAt    *gtime.Time `json:"archived_at"    orm:"archived_at"    description:"归档时间"`
}
