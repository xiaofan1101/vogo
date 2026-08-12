// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigAccessKeyLocator is the golang structure for table config_access_key_locator.
type ConfigAccessKeyLocator struct {
	KeyId         string      `json:"key_id"         orm:"key_id"         description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:""`
	AppId         int64       `json:"app_id"         orm:"app_id"         description:""`
	EnvironmentId int64       `json:"environment_id" orm:"environment_id" description:""`
	Status        int         `json:"status"         orm:"status"         description:""`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"     orm:"updated_at"     description:""`
}
