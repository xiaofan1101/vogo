// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AlertBot is the golang structure of table alert_bot for DAO operations like Where/Data.
type AlertBot struct {
	g.Meta    `orm:"table:alert_bot, do:true"`
	Id        any         //
	TenantId  any         //
	Name      any         //
	Platform  any         //
	Status    any         //
	Settings  *gjson.Json // 加密的机器人配置（群机器人地址、机器人应用两种，各自启停）；密钥和完整地址不回显
	Remark    any         //
	CreatedBy any         //
	UpdatedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
}
