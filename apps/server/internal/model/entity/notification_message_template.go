// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// NotificationMessageTemplate is the golang structure for table notification_message_template.
type NotificationMessageTemplate struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Code      string      `json:"code"       orm:"code"       description:""`
	Name      string      `json:"name"       orm:"name"       description:""`
	Title     string      `json:"title"      orm:"title"      description:""`
	Content   string      `json:"content"    orm:"content"    description:""`
	Channels  *gjson.Json `json:"channels"   orm:"channels"   description:"发布时建议的渠道；应用模板不绕过发送权限和渠道启用校验"`
	Status    int         `json:"status"     orm:"status"     description:""`
	Remark    string      `json:"remark"     orm:"remark"     description:""`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:"创建人弱引用，可为系统0"`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:"更新人弱引用，可失联"`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
}
