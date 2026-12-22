// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiAccessLocator is the golang structure for table open_api_access_locator.
type OpenApiAccessLocator struct {
	KeyId     string      `json:"key_id"     orm:"key_id"     description:""`
	Kind      string      `json:"kind"       orm:"kind"       description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	RecordId  int64       `json:"record_id"  orm:"record_id"  description:"kind 指定的同租户主记录强引用；创建删除在同一事务，无外键"`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
}
