// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUser is the golang structure of table admin_user for DAO operations like Where/Data.
type AdminUser struct {
	g.Meta                  `orm:"table:admin_user, do:true"`
	Id                      any         //
	TenantId                any         //
	Username                any         // 用户名
	Password                any         // 密码
	RealName                any         // 真实姓名
	Avatar                  any         // 头像
	Email                   any         // 邮箱
	Phone                   any         // 手机号
	Gender                  any         // 性别(0未知 1男 2女)
	DeptId                  any         // 部门ID
	PostIds                 any         // 岗位ID列表(逗号分隔)
	Status                  any         //
	Sort                    any         //
	Remark                  any         //
	CreatedBy               any         //
	UpdatedBy               any         //
	DeletedBy               any         //
	CreatedAt               *gtime.Time //
	UpdatedAt               *gtime.Time //
	DeletedAt               *gtime.Time //
	MustChangePassword      any         // 是否要求用户下次登录后先修改密码
	NotificationPreferences *gjson.Json // 站内消息推送偏好
	ValidFrom               *gtime.Time // 账号生效时间
	ValidUntil              *gtime.Time // 账号失效时间
}
