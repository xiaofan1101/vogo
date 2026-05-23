// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AppConfig is the golang structure for table app_config.
type AppConfig struct {
	Id          int64       `json:"id"           orm:"id"           description:""`
	ConfigKey   string      `json:"config_key"   orm:"config_key"   description:""`
	ConfigValue string      `json:"config_value" orm:"config_value" description:""`
	ValueType   string      `json:"value_type"   orm:"value_type"   description:""`
	Status      int         `json:"status"       orm:"status"       description:""`
	Sort        int         `json:"sort"         orm:"sort"         description:""`
	Remark      string      `json:"remark"       orm:"remark"       description:""`
	CreatedBy   int64       `json:"created_by"   orm:"created_by"   description:""`
	UpdatedBy   int64       `json:"updated_by"   orm:"updated_by"   description:""`
	DeletedBy   int64       `json:"deleted_by"   orm:"deleted_by"   description:""`
	CreatedAt   *gtime.Time `json:"created_at"   orm:"created_at"   description:""`
	UpdatedAt   *gtime.Time `json:"updated_at"   orm:"updated_at"   description:""`
	DeletedAt   *gtime.Time `json:"deleted_at"   orm:"deleted_at"   description:""`
}
