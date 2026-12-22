package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StartBindReq struct {
	g.Meta `path:"/bind-group" method:"post" transaction:"service" tags:"机器人" summary:"开始绑定钉钉群，返回要在群里发的 6 位数字"`
	Target
}

type StartBindRes struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	ExpiresAt string `json:"expiresAt"`
}
