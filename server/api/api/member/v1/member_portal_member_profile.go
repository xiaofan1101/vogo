package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PortalMemberProfileReq struct {
	g.Meta `path:"/member/profile" method:"get" tags:"官网会员" summary:"获取官网会员资料" auth:"memberSession"`
}

type PortalMemberProfileRes struct {
	MustChangePassword bool   `json:"mustChangePassword"`
	MfaSetupRequired   bool   `json:"mfaSetupRequired"`
	Id                 int64  `json:"id,string"`
	TenantId           string `json:"tenantId"`
	UserId             string `json:"userId"`
	Username           string `json:"username"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	EmailVerified      bool   `json:"emailVerified" dc:"邮箱是否已在会员中心用验证码验证；找回密码只发到已验证的邮箱"`
	// EmailChangeAvailable 为 false 时平台邮件服务未配置，会员中心的更换邮箱入口置灰并说明原因。
	EmailChangeAvailable bool   `json:"emailChangeAvailable" dc:"平台邮件服务可用，可以在会员中心更换邮箱"`
	Nickname             string `json:"nickname"`
	RealName             string `json:"realName"`
	AvatarAttachmentId   int64  `json:"avatarAttachmentId,string"`
	AvatarUrl            string `json:"avatarUrl"`
	Gender               int    `json:"gender"`
	Birthday             string `json:"birthday"`
	LevelId              int64  `json:"levelId,string"`
	GroupId              int64  `json:"groupId,string"`
	Points               int64  `json:"points"`
	Balance              int64  `json:"balance"`
	Status               int    `json:"status"`
	RegisterAt           string `json:"registerAt"`
	RegisterIp           string `json:"registerIp"`
	// DeletedRetentionYears 是注销后账号保留的年数，满期后清除个人数据。
	DeletedRetentionYears int `json:"deletedRetentionYears" dc:"注销后账号保留的年数"`
	// DeletedReleaseDays 是注销后的冷静期天数：期间用原来的登录方式重新登录即恢复，满期释放账号名、手机号和第三方账号，本人不能再恢复。
	DeletedReleaseDays int `json:"deletedReleaseDays" dc:"注销后的冷静期天数"`
	// TenantInMaintenance 为 true 时租户在维护中，会员只能查看、不能修改，页面顶部显示提示条。
	TenantInMaintenance bool `json:"tenantInMaintenance" dc:"租户维护中：只能查看、不能修改"`
}
