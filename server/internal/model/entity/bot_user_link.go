// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// BotUserLink is the golang structure for table bot_user_link.
type BotUserLink struct {
	Id             int64       `json:"id"               orm:"id"               description:""`
	TenantId       string      `json:"tenant_id"        orm:"tenant_id"        description:""`
	Platform       string      `json:"platform"         orm:"platform"         description:""`
	Scope          string      `json:"scope"            orm:"scope"            description:"平台用户编号的适用范围：飞书、Lark 是 App ID，企业微信、钉钉是企业编号（没填时是应用标识）"`
	UserId         int64       `json:"user_id"          orm:"user_id"          description:"后台账号弱引用，账号永久删除后可失联，90天后清理"`
	PlatformUserId string      `json:"platform_user_id" orm:"platform_user_id" description:"平台用户编号；空串表示查过、没找到"`
	ContactHash    string      `json:"contact_hash"     orm:"contact_hash"     description:"查找时手机号和邮箱的哈希；账号改了手机号或邮箱后重新查"`
	MissCount      int         `json:"miss_count"       orm:"miss_count"       description:"这次查找平台回答查无此人的次数；企业微信出错太多会停用查找接口，按范围和时间累计"`
	CheckedAt      *gtime.Time `json:"checked_at"       orm:"checked_at"       description:""`
	CreatedAt      *gtime.Time `json:"created_at"       orm:"created_at"       description:""`
	UpdatedAt      *gtime.Time `json:"updated_at"       orm:"updated_at"       description:""`
}
