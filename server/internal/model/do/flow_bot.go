// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowBot is the golang structure of table flow_bot for DAO operations like Where/Data.
type FlowBot struct {
	g.Meta    `orm:"table:flow_bot, do:true"`
	Id        any         //
	TenantId  any         //
	Platform  any         //
	Status    any         //
	Settings  *gjson.Json // 加密的机器人应用配置；密钥不回显
	CreatedBy any         //
	UpdatedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
}
