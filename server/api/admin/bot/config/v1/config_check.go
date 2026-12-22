package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CheckReq struct {
	g.Meta `path:"/check" method:"post" transaction:"service" tags:"机器人" summary:"用表单里的凭据连接平台，测试机器人应用"`
	Target
}

type CheckRes struct{}
