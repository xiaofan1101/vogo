// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiToken is the golang structure for table open_api_token.
type OpenApiToken struct {
	Id              int64       `json:"id"                orm:"id"                description:""`
	TenantId        string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	AppId           int64       `json:"app_id"            orm:"app_id"            description:"所属应用，同租户强引用；删除应用时同事务删除"`
	Name            string      `json:"name"              orm:"name"              description:""`
	TokenKey        string      `json:"token_key"         orm:"token_key"         description:""`
	SecretHash      string      `json:"secret_hash"       orm:"secret_hash"       description:"高熵随机 Token 的 SHA-256 摘要，禁止向接口返回"`
	Status          int         `json:"status"            orm:"status"            description:""`
	ExpiresAt       *gtime.Time `json:"expires_at"        orm:"expires_at"        description:""`
	LastUsedAt      *gtime.Time `json:"last_used_at"      orm:"last_used_at"      description:""`
	ExpiryReminded  int         `json:"expiry_reminded"   orm:"expiry_reminded"   description:"已发的到期提醒档位：0 未提醒，30、7 为到期前天数"`
	Remark          string      `json:"remark"            orm:"remark"            description:""`
	CreatedBy       int64       `json:"created_by"        orm:"created_by"        description:"操作人弱引用；允许系统值 0 或人员删除后失联"`
	CreatedByMember int64       `json:"created_by_member" orm:"created_by_member" description:"开发者签发时的会员 ID，弱引用；管理员签发时为 0"`
	UpdatedBy       int64       `json:"updated_by"        orm:"updated_by"        description:"最后操作人弱引用；允许系统值 0 或人员删除后失联"`
	CreatedAt       *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt       *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
}
