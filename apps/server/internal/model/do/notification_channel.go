// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// NotificationChannel is the golang structure of table notification_channel for DAO operations like Where/Data.
type NotificationChannel struct {
	g.Meta    `orm:"table:notification_channel, do:true"`
	Id        any         //
	TenantId  any         //
	Channel   any         //
	Status    any         //
	Settings  *gjson.Json // 加密的SMTP或短信HTTP网关配置，密钥禁止回显
	CreatedBy any         // 操作人弱引用，允许系统0或人员清理后失联
	UpdatedBy any         // 最后操作人弱引用，允许人员清理后失联
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
}
