// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowDefinition is the golang structure for table flow_definition.
type FlowDefinition struct {
	Id                 int64       `json:"id"                   orm:"id"                   description:""`
	TenantId           string      `json:"tenant_id"            orm:"tenant_id"            description:""`
	Code               string      `json:"code"                 orm:"code"                 description:""`
	Name               string      `json:"name"                 orm:"name"                 description:""`
	Category           string      `json:"category"             orm:"category"             description:""`
	Description        string      `json:"description"          orm:"description"          description:""`
	Enabled            bool        `json:"enabled"              orm:"enabled"              description:""`
	Draft              *gjson.Json `json:"draft"                orm:"draft"                description:"结构可变的表单字段及审批节点配置，发布时严格校验"`
	Revision           int         `json:"revision"             orm:"revision"             description:""`
	PublishedVersionId int64       `json:"published_version_id" orm:"published_version_id" description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	CreatedBy          int64       `json:"created_by"           orm:"created_by"           description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	UpdatedBy          int64       `json:"updated_by"           orm:"updated_by"           description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	CreatedAt          *gtime.Time `json:"created_at"           orm:"created_at"           description:""`
	UpdatedAt          *gtime.Time `json:"updated_at"           orm:"updated_at"           description:""`
}
