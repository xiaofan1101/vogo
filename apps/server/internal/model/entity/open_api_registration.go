// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiRegistration is the golang structure for table open_api_registration.
type OpenApiRegistration struct {
	Id                  int64       `json:"id"                    orm:"id"                    description:""`
	TenantId            string      `json:"tenant_id"             orm:"tenant_id"             description:""`
	Code                string      `json:"code"                  orm:"code"                  description:""`
	GroupId             int64       `json:"group_id"              orm:"group_id"              description:"同租户分组强关系，事务内校验并锁定分组；禁止删除仍有接口的分组"`
	Name                string      `json:"name"                  orm:"name"                  description:""`
	NameEn              string      `json:"name_en"               orm:"name_en"               description:""`
	Status              int         `json:"status"                orm:"status"                description:""`
	AuthMode            string      `json:"auth_mode"             orm:"auth_mode"             description:""`
	PublicKey           string      `json:"public_key"            orm:"public_key"            description:"公开地址选择器，不是凭证；仅公开并启用时允许使用"`
	ConfigAppId         int64       `json:"config_app_id"         orm:"config_app_id"         description:"同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问"`
	ConfigEnvironmentId int64       `json:"config_environment_id" orm:"config_environment_id" description:"同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问"`
	NamespaceScopes     *gjson.Json `json:"namespace_scopes"      orm:"namespace_scopes"      description:"配置命名空间访问策略白名单；公开模式必须显式列出名称，不允许通配"`
	JobId               int64       `json:"job_id"                orm:"job_id"                description:"同租户任务权限引用；0 表示未配置，失效或失联拒绝执行"`
	Remark              string      `json:"remark"                orm:"remark"                description:""`
	CreatedBy           int64       `json:"created_by"            orm:"created_by"            description:"操作人弱引用；允许系统值 0 或人员删除后失联"`
	UpdatedBy           int64       `json:"updated_by"            orm:"updated_by"            description:"最后操作人弱引用；允许系统值 0 或人员删除后失联"`
	CreatedAt           *gtime.Time `json:"created_at"            orm:"created_at"            description:""`
	UpdatedAt           *gtime.Time `json:"updated_at"            orm:"updated_at"            description:""`
}
