package model

import "github.com/gogf/gf/v2/os/gtime"

// CurrentUserProfile 是个人中心显示的当前账号资料；部门、岗位、角色和登录时间只读。
type CurrentUserProfile struct {
	IdentitySourceId int64
	UserId           int64
	Username         string
	RealName         string
	Email            string
	Phone            string
	Gender           int
	DeptName         string
	PostNames        []string
	RoleNames        []string
	LastLoginAt      *gtime.Time
	CreatedAt        *gtime.Time
}

type UpdateCurrentUserProfileInput struct {
	RealName string
	Email    string
	Phone    string
	Gender   int
}

// UserAvatarUploadOutput 是上传的头像图片：附件 ID 和签名访问地址，ExpiresAt 是地址的过期时间（Unix 秒）。
type UserAvatarUploadOutput struct {
	AttachmentId int64
	URL          string
	ExpiresAt    int64
}

type NotificationPreferences struct {
	AccountSecurity bool `json:"accountSecurity"`
	SystemMessage   bool `json:"systemMessage"`
	TodoTask        bool `json:"todoTask"`
}
