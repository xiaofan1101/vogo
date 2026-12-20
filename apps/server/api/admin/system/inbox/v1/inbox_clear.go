package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ClearReq struct {
	g.Meta `path:"/inbox/clear" method:"post" tags:"消息中心" summary:"清空收件箱"`
}

type ClearRes struct{}
