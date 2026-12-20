package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetUserInfoReq 获取用户信息请求
type GetUserInfoReq struct {
	g.Meta `path:"/info" method:"get" tags:"用户" summary:"获取当前用户信息"`
}

// GetUserInfoRes 用户信息响应
type GetUserInfoRes struct {
	UserId                         int64    `json:"userId,string"`
	TenantId                       string   `json:"tenantId"`
	Username                       string   `json:"username"`
	RealName                       string   `json:"realName"`
	Avatar                         string   `json:"avatar" dc:"头像的签名访问地址，没有头像时为空"`
	AvatarExpiresAt                int64    `json:"avatarExpiresAt" dc:"头像访问地址的过期时间（Unix 秒），前端在此之前重新读取"`
	Roles                          []string `json:"roles"`
	HomePath                       string   `json:"homePath"`
	Desc                           string   `json:"desc"`
	SessionPasswordChangeRequested bool     `json:"sessionPasswordChangeRequested" dc:"本次登录受管理员的改密要求限制，需先修改密码；要求是在本次登录之后才设的不算"`
	MustChangePassword             bool     `json:"mustChangePassword"`
	PasswordExpired                bool     `json:"passwordExpired" dc:"本地密码超过有效天数，需先修改密码"`
	MfaSetupRequired               bool     `json:"mfaSetupRequired" dc:"租户或个人策略要求开启二次验证而账号尚未绑定，需先完成绑定"`
	LocalPassword                  bool     `json:"localPassword" dc:"是否有本地登录密码，用于本人确认联系方式和关闭验证器"`
	// TenantMaintenance 不为空时租户在维护中，只能查看、不能修改：tenant 平台给这个租户设的维护，platform 平台整体维护。
	TenantMaintenance          string `json:"tenantMaintenance" dc:"维护范围：tenant 这个租户单独设的维护，platform 平台整体维护；不在维护中时为空"`
	TenantMaintenanceStartedAt string `json:"tenantMaintenanceStartedAt" dc:"租户进入维护的时间，不在维护中时为空"`
}
