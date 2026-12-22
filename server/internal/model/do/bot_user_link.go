// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// BotUserLink is the golang structure of table bot_user_link for DAO operations like Where/Data.
type BotUserLink struct {
	g.Meta         `orm:"table:bot_user_link, do:true"`
	Id             any         //
	TenantId       any         //
	Platform       any         //
	Scope          any         // 平台用户编号的适用范围：飞书、Lark 是 App ID，企业微信、钉钉是企业编号（没填时是应用标识）
	UserId         any         // 后台账号弱引用，账号永久删除后可失联，90天后清理
	PlatformUserId any         // 平台用户编号；空串表示查过、没找到
	ContactHash    any         // 查找时手机号和邮箱的哈希；账号改了手机号或邮箱后重新查
	MissCount      any         // 这次查找平台回答查无此人的次数；企业微信出错太多会停用查找接口，按范围和时间累计
	CheckedAt      *gtime.Time //
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
}
