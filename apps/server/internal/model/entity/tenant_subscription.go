// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantSubscription is the golang structure for table tenant_subscription.
type TenantSubscription struct {
	Id        string      `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	PackageId string      `json:"package_id" orm:"package_id" description:""`
	Status    string      `json:"status"     orm:"status"     description:""`
	StartAt   *gtime.Time `json:"start_at"   orm:"start_at"   description:""`
	ExpireAt  *gtime.Time `json:"expire_at"  orm:"expire_at"  description:""`
	AutoRenew bool        `json:"auto_renew" orm:"auto_renew" description:""`
	Remark    string      `json:"remark"     orm:"remark"     description:""`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:""`
	DeletedBy int64       `json:"deleted_by" orm:"deleted_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
	DeletedAt *gtime.Time `json:"deleted_at" orm:"deleted_at" description:""`
}
