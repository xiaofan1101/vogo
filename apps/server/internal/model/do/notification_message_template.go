// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// NotificationMessageTemplate is the golang structure of table notification_message_template for DAO operations like Where/Data.
type NotificationMessageTemplate struct {
	g.Meta    `orm:"table:notification_message_template, do:true"`
	Id        any         //
	TenantId  any         //
	Code      any         //
	Name      any         //
	Title     any         //
	Content   any         //
	Channels  *gjson.Json // 发布时建议的渠道；应用模板不绕过发送权限和渠道启用校验
	Status    any         //
	Remark    any         //
	CreatedBy any         // 创建人弱引用，可为系统0
	UpdatedBy any         // 更新人弱引用，可失联
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
}
