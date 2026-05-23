// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantPackageSyncRecord is the golang structure for table tenant_package_sync_record.
type TenantPackageSyncRecord struct {
	Id             string      `json:"id"              orm:"id"              description:""`
	PackageId      string      `json:"package_id"      orm:"package_id"      description:""`
	PackageVersion int         `json:"package_version" orm:"package_version" description:""`
	TenantCount    int         `json:"tenant_count"    orm:"tenant_count"    description:""`
	AddOnly        bool        `json:"add_only"        orm:"add_only"        description:""`
	OperatorId     int64       `json:"operator_id"     orm:"operator_id"     description:""`
	Status         string      `json:"status"          orm:"status"          description:""`
	Error          string      `json:"error"           orm:"error"           description:""`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
}
