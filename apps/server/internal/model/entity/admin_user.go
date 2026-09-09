// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminUser is the golang structure for table admin_user.
type AdminUser struct {
	Id                      int64       `json:"id"                       orm:"id"                       description:""`                                           //
	TenantId                string      `json:"tenant_id"                orm:"tenant_id"                description:""`                                           //
	Username                string      `json:"username"                 orm:"username"                 description:"用户名"`                                        // 用户名
	Password                string      `json:"password"                 orm:"password"                 description:"密码"`                                         // 密码
	LocalLoginEnabled       bool        `json:"local_login_enabled"      orm:"local_login_enabled"      description:"本地密码登录开关；目录账号默认关闭，不允许普通资料编辑修改"`              // 本地密码登录开关；目录账号默认关闭，不允许普通资料编辑修改
	IdentitySourceId        int64       `json:"identity_source_id"       orm:"identity_source_id"       description:"后台账号身份源；0 为本地账号；会员账号不使用该字段"`                 // 后台账号身份源；0 为本地账号；会员账号不使用该字段
	RealName                string      `json:"real_name"                orm:"real_name"                description:"真实姓名"`                                       // 真实姓名
	Avatar                  string      `json:"avatar"                   orm:"avatar"                   description:"头像"`                                         // 头像
	Email                   string      `json:"email"                    orm:"email"                    description:"邮箱"`                                         // 邮箱
	Phone                   string      `json:"phone"                    orm:"phone"                    description:"手机号"`                                        // 手机号
	NotificationPreferences *gjson.Json `json:"notification_preferences" orm:"notification_preferences" description:"站内消息推送偏好"`                                   // 站内消息推送偏好
	Gender                  int         `json:"gender"                   orm:"gender"                   description:"性别(0未知 1男 2女)"`                              // 性别(0未知 1男 2女)
	DeptId                  int64       `json:"dept_id"                  orm:"dept_id"                  description:"部门ID"`                                       // 部门ID
	PostIds                 string      `json:"post_ids"                 orm:"post_ids"                 description:"岗位ID列表(逗号分隔)"`                               // 岗位ID列表(逗号分隔)
	ValidFrom               *gtime.Time `json:"valid_from"               orm:"valid_from"               description:"账号生效时间"`                                     // 账号生效时间
	ValidUntil              *gtime.Time `json:"valid_until"              orm:"valid_until"              description:"账号失效时间"`                                     // 账号失效时间
	Status                  int         `json:"status"                   orm:"status"                   description:""`                                           //
	Sort                    int         `json:"sort"                     orm:"sort"                     description:""`                                           //
	Remark                  string      `json:"remark"                   orm:"remark"                   description:""`                                           //
	CreatedBy               int64       `json:"created_by"               orm:"created_by"               description:""`                                           //
	UpdatedBy               int64       `json:"updated_by"               orm:"updated_by"               description:""`                                           //
	DeletedBy               int64       `json:"deleted_by"               orm:"deleted_by"               description:""`                                           //
	CreatedAt               *gtime.Time `json:"created_at"               orm:"created_at"               description:""`                                           //
	UpdatedAt               *gtime.Time `json:"updated_at"               orm:"updated_at"               description:""`                                           //
	DeletedAt               *gtime.Time `json:"deleted_at"               orm:"deleted_at"               description:""`                                           //
	MustChangePassword      bool        `json:"must_change_password"     orm:"must_change_password"     description:"是否要求用户下次登录后先修改密码"`                           // 是否要求用户下次登录后先修改密码
	LockedUntil             *gtime.Time `json:"locked_until"             orm:"locked_until"             description:"登录锁定截止时间；为空或早于当前时间表示未锁定，手动解除时间同时作为失败计数重置点"`  // 登录锁定截止时间；为空或早于当前时间表示未锁定，手动解除时间同时作为失败计数重置点
	DeleteBatchId           int64       `json:"delete_batch_id"          orm:"delete_batch_id"          description:"当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑"` // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
}
