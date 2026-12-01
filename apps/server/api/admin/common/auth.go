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

// LogoutReq 退出登录请求
type LogoutReq struct {
	g.Meta `path:"/logout" method:"post" tags:"认证" summary:"退出登录" transaction:"service"`
}

// LogoutRes 退出登录响应
type LogoutRes struct{}

// UnlockScreenReq 锁屏解锁请求：由服务端核对当前账号的登录密码。
type UnlockScreenReq struct {
	g.Meta   `path:"/unlock" method:"post" tags:"认证" summary:"锁屏解锁" transaction:"service"`
	Password string `json:"password" v:"required|max-length:128#请输入登录密码|密码不能超过128个字符"`
}

// UnlockScreenRes 锁屏解锁响应
type UnlockScreenRes struct{}

// GetAccessCodesReq 获取权限码请求
type GetAccessCodesReq struct {
	g.Meta `path:"/codes" method:"get" tags:"认证" summary:"获取权限码"`
}

// GetAccessCodesRes 获取权限码响应 - 直接返回 []string 数组
type GetAccessCodesRes []string
