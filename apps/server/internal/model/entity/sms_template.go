// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SmsTemplate is the golang structure for table sms_template.
type SmsTemplate struct {
	Id                 int64       `json:"id"                   orm:"id"                   description:""`
	TenantId           string      `json:"tenant_id"            orm:"tenant_id"            description:""`
	Code               string      `json:"code"                 orm:"code"                 description:""`
	Name               string      `json:"name"                 orm:"name"                 description:""`
	Content            string      `json:"content"              orm:"content"              description:""`
	ProviderTemplateId string      `json:"provider_template_id" orm:"provider_template_id" description:""`
	Signature          string      `json:"signature"            orm:"signature"            description:""`
	Status             int         `json:"status"               orm:"status"               description:""`
	Remark             string      `json:"remark"               orm:"remark"               description:""`
	CreatedBy          int64       `json:"created_by"           orm:"created_by"           description:""`
	UpdatedBy          int64       `json:"updated_by"           orm:"updated_by"           description:""`
	DeletedBy          int64       `json:"deleted_by"           orm:"deleted_by"           description:""`
	CreatedAt          *gtime.Time `json:"created_at"           orm:"created_at"           description:""`
	UpdatedAt          *gtime.Time `json:"updated_at"           orm:"updated_at"           description:""`
	DeletedAt          *gtime.Time `json:"deleted_at"           orm:"deleted_at"           description:""`
}
