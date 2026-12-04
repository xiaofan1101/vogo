// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Tenant is the golang structure for table tenant.
type Tenant struct {
	Id                  string      `json:"id"                     orm:"id"                     description:""`
	Name                string      `json:"name"                   orm:"name"                   description:""`
	Status              int         `json:"status"                 orm:"status"                 description:"状态: 1启用 2停用 3已过期 4宽限期"`
	Remark              string      `json:"remark"                 orm:"remark"                 description:""`
	CreatedAt           *gtime.Time `json:"created_at"             orm:"created_at"             description:""`
	UpdatedAt           *gtime.Time `json:"updated_at"             orm:"updated_at"             description:""`
	PackageId           string      `json:"package_id"             orm:"package_id"             description:"关联套餐ID"`
	ContactName         string      `json:"contact_name"           orm:"contact_name"           description:"联系人姓名"`
	ContactPhone        string      `json:"contact_phone"          orm:"contact_phone"          description:"联系人电话"`
	ContactEmail        string      `json:"contact_email"          orm:"contact_email"          description:"联系人邮箱"`
	Domain              string      `json:"domain"                 orm:"domain"                 description:"独立域名"`
	ExpireAt            *gtime.Time `json:"expire_at"              orm:"expire_at"              description:"到期时间"`
	GraceDays           int         `json:"grace_days"             orm:"grace_days"             description:"宽限天数"`
	Sort                int         `json:"sort"                   orm:"sort"                   description:"排序"`
	CreatedBy           int64       `json:"created_by"             orm:"created_by"             description:""`
	UpdatedBy           int64       `json:"updated_by"             orm:"updated_by"             description:""`
	DeletedBy           int64       `json:"deleted_by"             orm:"deleted_by"             description:""`
	DeletedAt           *gtime.Time `json:"deleted_at"             orm:"deleted_at"             description:""`
	ArchiveStatus       string      `json:"archive_status"         orm:"archive_status"         description:"归档状态: active/archived/purging/purged"`
	ArchivedAt          *gtime.Time `json:"archived_at"            orm:"archived_at"            description:"归档完成时间"`
	PurgeAfter          *gtime.Time `json:"purge_after"            orm:"purge_after"            description:"允许清理租户数据的最早时间"`
	QuotaMaxUsers       int64       `json:"quota_max_users"        orm:"quota_max_users"        description:"用户数配额覆盖值；为空时用套餐的值，0 表示不限"`
	QuotaMaxStorage     int64       `json:"quota_max_storage"      orm:"quota_max_storage"      description:"存储配额覆盖值；为空时用套餐的值，0 表示不限"`
	QuotaRateLimitScale int         `json:"quota_rate_limit_scale" orm:"quota_rate_limit_scale" description:"后台限流倍率（1-1000，租户额度=每账号额度×倍率）；为空时用默认倍率 10"`
}
