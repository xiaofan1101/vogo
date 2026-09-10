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
	Id                      int64       `json:"id"                      orm:"id"                       description:""`
	TenantId                string      `json:"tenantId"                orm:"tenant_id"                description:""`
	Username                string      `json:"username"                orm:"username"                 description:"用户名"`
	Password                string      `json:"password"                orm:"password"                 description:"密码"`
	LocalLoginEnabled       bool        `json:"localLoginEnabled"       orm:"local_login_enabled"      description:"本地密码登录开关；目录账号默认关闭，不允许普通资料编辑修改"`
	IdentitySourceId        int64       `json:"identitySourceId"        orm:"identity_source_id"       description:"后台账号身份源；0 为本地账号；会员账号不使用该字段"`
	RealName                string      `json:"realName"                orm:"real_name"                description:"真实姓名"`
	Avatar                  string      `json:"avatar"                  orm:"avatar"                   description:"头像"`
	Email                   string      `json:"email"                   orm:"email"                    description:"邮箱"`
	Phone                   string      `json:"phone"                   orm:"phone"                    description:"手机号"`
	NotificationPreferences *gjson.Json `json:"notificationPreferences" orm:"notification_preferences" description:"站内消息推送偏好"`
	Gender                  int         `json:"gender"                  orm:"gender"                   description:"性别(0未知 1男 2女)"`
	DeptId                  int64       `json:"deptId"                  orm:"dept_id"                  description:"账号权限部门，0 表示未指定；与员工组织归属独立"`
	PostIds                 string      `json:"postIds"                 orm:"post_ids"                 description:"岗位ID列表(逗号分隔)"`
	ValidFrom               *gtime.Time `json:"validFrom"               orm:"valid_from"               description:"账号生效时间"`
	ValidUntil              *gtime.Time `json:"validUntil"              orm:"valid_until"              description:"账号失效时间"`
	Status                  int         `json:"status"                  orm:"status"                   description:""`
	Sort                    int         `json:"sort"                    orm:"sort"                     description:""`
	Remark                  string      `json:"remark"                  orm:"remark"                   description:""`
	CreatedBy               int64       `json:"createdBy"               orm:"created_by"               description:""`
	UpdatedBy               int64       `json:"updatedBy"               orm:"updated_by"               description:""`
	DeletedBy               int64       `json:"deletedBy"               orm:"deleted_by"               description:""`
	CreatedAt               *gtime.Time `json:"createdAt"               orm:"created_at"               description:""`
	UpdatedAt               *gtime.Time `json:"updatedAt"               orm:"updated_at"               description:""`
	DeletedAt               *gtime.Time `json:"deletedAt"               orm:"deleted_at"               description:""`
	MustChangePassword      bool        `json:"mustChangePassword"      orm:"must_change_password"     description:"是否要求用户下次登录后先修改密码"`
	LockedUntil             *gtime.Time `json:"lockedUntil"             orm:"locked_until"             description:"登录锁定截止时间；为空或早于当前时间表示未锁定，手动解除时间同时作为失败计数重置点"`
	DeleteBatchId           int64       `json:"deleteBatchId"           orm:"delete_batch_id"          description:"当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑"`
}
