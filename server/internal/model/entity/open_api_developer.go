// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiDeveloper is the golang structure for table open_api_developer.
type OpenApiDeveloper struct {
	Id                  int64       `json:"id"                    orm:"id"                    description:""`
	TenantId            string      `json:"tenant_id"             orm:"tenant_id"             description:""`
	MemberId            int64       `json:"member_id"             orm:"member_id"             description:"租户会员，可撤销引用：会员停用或删除后开发者的应用全部拒绝调用，资料保留"`
	DisplayName         string      `json:"display_name"          orm:"display_name"          description:""`
	ContactName         string      `json:"contact_name"          orm:"contact_name"          description:""`
	Website             string      `json:"website"               orm:"website"               description:""`
	AgreementVersion    string      `json:"agreement_version"     orm:"agreement_version"     description:"同意的开发者协议版本"`
	AgreementAcceptedAt *gtime.Time `json:"agreement_accepted_at" orm:"agreement_accepted_at" description:""`
	Status              int         `json:"status"                orm:"status"                description:"1 启用、2 停用；停用后开发者的应用全部拒绝调用"`
	Remark              string      `json:"remark"                orm:"remark"                description:""`
	CreatedBy           int64       `json:"created_by"            orm:"created_by"            description:"操作人弱引用；开发者自己填写时为 0"`
	UpdatedBy           int64       `json:"updated_by"            orm:"updated_by"            description:"最后操作的管理员弱引用；开发者自己修改时为 0"`
	CreatedAt           *gtime.Time `json:"created_at"            orm:"created_at"            description:""`
	UpdatedAt           *gtime.Time `json:"updated_at"            orm:"updated_at"            description:""`
}
