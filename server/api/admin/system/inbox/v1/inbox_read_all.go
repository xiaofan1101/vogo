package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ReadAllReq struct {
	g.Meta `path:"/inbox/read-all" method:"post" tags:"消息中心" summary:"全部标记已读"`
}

type ReadAllRes struct{}
