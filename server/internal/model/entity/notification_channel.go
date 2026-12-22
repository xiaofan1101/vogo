// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// NotificationChannel is the golang structure for table notification_channel.
type NotificationChannel struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Channel   string      `json:"channel"    orm:"channel"    description:""`
	Status    int         `json:"status"     orm:"status"     description:""`
	Settings  *gjson.Json `json:"settings"   orm:"settings"   description:"加密的SMTP、短信、机器人或Webhook配置；密钥和完整网关URL不回显"`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:"操作人弱引用，允许系统0或人员清理后失联"`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:"最后操作人弱引用，允许人员清理后失联"`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
}
