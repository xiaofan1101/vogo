package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// LiveReq 是存活检查：进程能处理请求就返回 200，不检查任何依赖。
type LiveReq struct {
	g.Meta `path:"/health/live" method:"get" tags:"系统" summary:"存活检查"`
}

// LiveRes 是存活检查结果，status 固定为 ok。
type LiveRes struct {
	Status string `json:"status" dc:"固定为 ok"`
}
