// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowVersion is the golang structure for table flow_version.
type FlowVersion struct {
	Id           int64       `json:"id"            orm:"id"            description:""`
	TenantId     string      `json:"tenant_id"     orm:"tenant_id"     description:""`
	DefinitionId int64       `json:"definition_id" orm:"definition_id" description:"同租户强关系，写入时验证，随父记录清理"`
	Version      int         `json:"version"       orm:"version"       description:""`
	Name         string      `json:"name"          orm:"name"          description:""`
	Category     string      `json:"category"      orm:"category"      description:""`
	Config       *gjson.Json `json:"config"        orm:"config"        description:""`
	CreatedBy    int64       `json:"created_by"    orm:"created_by"    description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	CreatedAt    *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
}
