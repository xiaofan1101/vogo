package v1

import "github.com/gogf/gf/v2/frame/g"

type PortalMemberRegisterReq struct {
	g.Meta   `path:"/member/register" method:"post" tags:"官网会员" summary:"官网会员注册"`
	TenantId string `json:"tenantId"`
	Username string `json:"username" v:"required#账号不能为空"`
	Password string `json:"password" v:"required#密码不能为空"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Nickname string `json:"nickname"`
	RealName string `json:"realName"`
	Birthday string `json:"birthday"`
}

type PortalMemberRegisterRes struct{}

type PortalMemberLoginReq struct {
	g.Meta   `path:"/member/login" method:"post" tags:"官网会员" summary:"官网会员登录"`
	TenantId string `json:"tenantId"`
	Username string `json:"username" v:"required#账号不能为空"`
	Password string `json:"password" v:"required#密码不能为空"`
}

type PortalMemberLoginRes struct {
	AccessToken string `json:"accessToken"`
	TenantId    string `json:"tenantId"`
	MemberId    int64  `json:"memberId,string"`
	UserId      string `json:"userId"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname"`
}

type PortalMemberProfileReq struct {
	g.Meta `path:"/member/profile" method:"get" tags:"官网会员" summary:"获取官网会员资料"`
}

type PortalMemberProfileRes struct {
	Id                 int64  `json:"id,string"`
	TenantId           string `json:"tenantId"`
	UserId             string `json:"userId"`
	Username           string `json:"username"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	Nickname           string `json:"nickname"`
	RealName           string `json:"realName"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId,string"`
	AvatarUrl          string `json:"avatarUrl"`
	Gender             int    `json:"gender"`
	Birthday           string `json:"birthday"`
	LevelId            int64  `json:"levelId,string"`
	GroupId            int64  `json:"groupId,string"`
	Points             int64  `json:"points"`
	Balance            int64  `json:"balance"`
	Status             int    `json:"status"`
	RegisterAt         string `json:"registerAt"`
	RegisterIp         string `json:"registerIp"`
}
