package v1

import "github.com/gogf/gf/v2/frame/g"

// GetUserInfoReq 获取用户信息请求
type GetUserInfoReq struct {
	g.Meta `path:"/admin/user/info" method:"get" tags:"用户" summary:"获取当前用户信息"`
}

// GetUserInfoRes 用户信息响应
type GetUserInfoRes struct {
	UserId   int64    `json:"userId"`
	Username string   `json:"username"`
	RealName string   `json:"realName"`
	Avatar   string   `json:"avatar"`
	Roles    []string `json:"roles"`
	HomePath string   `json:"homePath"`
	Desc     string   `json:"desc"`
}
