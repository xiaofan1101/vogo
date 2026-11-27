// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantQuota is the golang structure for table tenant_quota.
type TenantQuota struct {
	Id         string      `json:"id"          orm:"id"          description:""`
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:""`
	QuotaKey   string      `json:"quota_key"   orm:"quota_key"   description:"配额项: max_users/max_storage/rate_limit_scale"`
	QuotaValue int64       `json:"quota_value" orm:"quota_value" description:"覆盖值：max_users/max_storage 为 0 表示不限制；rate_limit_scale 为后台限流倍率（1-1000，租户额度=每账号额度×倍率）"`
	Status     int         `json:"status"      orm:"status"      description:""`
	Sort       int         `json:"sort"        orm:"sort"        description:""`
	Remark     string      `json:"remark"      orm:"remark"      description:""`
	CreatedBy  int64       `json:"created_by"  orm:"created_by"  description:""`
	UpdatedBy  int64       `json:"updated_by"  orm:"updated_by"  description:""`
	DeletedBy  int64       `json:"deleted_by"  orm:"deleted_by"  description:""`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:""`
	UpdatedAt  *gtime.Time `json:"updated_at"  orm:"updated_at"  description:""`
	DeletedAt  *gtime.Time `json:"deleted_at"  orm:"deleted_at"  description:""`
}
