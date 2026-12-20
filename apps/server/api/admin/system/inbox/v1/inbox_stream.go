package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type StreamReq struct {
	g.Meta `path:"/inbox/stream" method:"get" tags:"消息中心" summary:"订阅收件箱消息" transaction:"service"`
}

type StreamRes struct{}
