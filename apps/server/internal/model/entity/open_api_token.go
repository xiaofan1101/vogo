// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiToken is the golang structure for table open_api_token.
type OpenApiToken struct {
	Id                  int64       `json:"id"                    orm:"id"                    description:""`
	TenantId            string      `json:"tenant_id"             orm:"tenant_id"             description:""`
	Name                string      `json:"name"                  orm:"name"                  description:""`
	TokenKey            string      `json:"token_key"             orm:"token_key"             description:""`
	SecretHash          string      `json:"secret_hash"           orm:"secret_hash"           description:"高熵随机 Token 的 SHA-256 摘要，禁止向接口返回"`
	RoleId              int64       `json:"role_id"               orm:"role_id"               description:"同租户可撤销权限引用；角色失效或失联立即拒绝调用"`
	Status              int         `json:"status"                orm:"status"                description:""`
	ExpiresAt           *gtime.Time `json:"expires_at"            orm:"expires_at"            description:""`
	LastUsedAt          *gtime.Time `json:"last_used_at"          orm:"last_used_at"          description:""`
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
