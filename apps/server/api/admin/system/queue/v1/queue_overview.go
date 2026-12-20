package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"业务队列" summary:"获取业务队列概览"`
}

type OverviewRes struct {
	Items []OverviewItem `json:"items"`
}
