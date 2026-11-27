package common

import "github.com/gogf/gf/v2/frame/g"

// LoginReq 登录请求
type LoginReq struct {
	g.Meta   `path:"/login" method:"post" tags:"认证" summary:"用户登录"`
	Username string `json:"username" v:"required|max-length:64#用户名不能为空|用户名不能超过64个字符"`
	Password string `json:"password" v:"required|max-length:128#密码不能为空|密码不能超过128个字符"`
	TenantId string `json:"tenantId" d:"default" v:"max-length:32#租户编号不能超过32个字符"`
}

// LoginRes 登录响应
type LoginRes struct {
	UserId             int64    `json:"userId,string"`
	TenantId           string   `json:"tenantId"`
	Username           string   `json:"username"`
	RealName           string   `json:"realName"`
	Avatar             string   `json:"avatar"`
	Roles              []string `json:"roles"`
	AccessToken        string   `json:"accessToken"`
	MustChangePassword bool     `json:"mustChangePassword"`
	SessionId          string   `json:"-"`
}

// RefreshTokenReq 刷新 Token 请求
type RefreshTokenReq struct {
	g.Meta `path:"/refresh" method:"post" tags:"认证" summary:"刷新 Token"`
}

// RefreshTokenRes 刷新 Token 响应
type RefreshTokenRes struct {
	Data   string `json:"data"`
	Status int    `json:"status"`
}

// LogoutReq 退出登录请求
type LogoutReq struct {
	g.Meta `path:"/logout" method:"post" tags:"认证" summary:"退出登录" transaction:"service"`
}

// LogoutRes 退出登录响应
type LogoutRes struct{}

// GetAccessCodesReq 获取权限码请求
type GetAccessCodesReq struct {
	g.Meta `path:"/codes" method:"get" tags:"认证" summary:"获取权限码"`
}

// GetAccessCodesRes 获取权限码响应 - 直接返回 []string 数组
type GetAccessCodesRes []string
