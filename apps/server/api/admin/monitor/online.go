package monitor

import "github.com/gogf/gf/v2/frame/g"

// OnlineListReq 在线用户列表请求
type OnlineListReq struct {
	g.Meta `path:"/list" method:"get" tags:"在线用户" summary:"获取在线用户列表" transaction:"service"`
}

// OnlineListRes 在线用户列表响应
type OnlineListRes struct {
	Items []OnlineItem `json:"items"`
	Total int          `json:"total"`
}

// OnlineItem 在线用户项
type OnlineItem struct {
	UserId    int64  `json:"userId,string"`
	Username  string `json:"username"`
	RealName  string `json:"realName"`
	Ip        string `json:"ip"`
	UserAgent string `json:"userAgent"`
	LoginTime string `json:"loginTime"`
}

// OnlineKickReq 踢出在线用户请求
type OnlineKickReq struct {
	g.Meta `path:"/kick" method:"post" tags:"在线用户" summary:"踢出在线用户" transaction:"service"`
	UserId int64 `json:"userId" v:"required#monitor.user_id_required"`
}

// OnlineKickRes 踢出在线用户响应
type OnlineKickRes struct{}
